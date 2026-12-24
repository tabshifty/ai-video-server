package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/middleware"
	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/response"
)

// 只有创建配集批次的管理员能追加来源、查状态和重试。
func (a *API) registerTVImports(admin *gin.RouterGroup) {
	g := admin.Group("/tv/batches/:id/imports")
	g.GET("", a.tvImportList)
	g.POST("/magnets", a.tvImportMagnets)
	g.POST("/share/list", a.tvImportShare(false))
	g.POST("/share/receive", a.tvImportShare(true))
	g.POST("/:job/retry", a.tvImportRetry)
}

func (a *API) tvImportScope(c *gin.Context) (owner, batch uuid.UUID, allowed bool) {
	c.Header("Cache-Control", "no-store")
	owner, logged := middleware.UserIDFromContext(c)
	batch, valid := parseUUID(c.Param("id"))
	if !logged || !valid || a.repo.OwnsTVImportBatch(c.Request.Context(), owner, batch) != nil {
		response.Error(c, 404, "找不到这个配集批次，请刷新后再试")
		return
	}
	return owner, batch, true
}

func (a *API) tvImportList(c *gin.Context) {
	owner, batch, allowed := a.tvImportScope(c)
	if !allowed {
		return
	}
	list, err := a.repo.TVImports(c.Request.Context(), owner, batch)
	if err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"items": list})
}

func (a *API) tvImportRetry(c *gin.Context) {
	owner, batch, allowed := a.tvImportScope(c)
	if !allowed || !a.requireDrive(c) {
		return
	}
	id, valid := parseUUID(c.Param("job"))
	if !valid {
		bad(c, "任务编号无效")
		return
	}
	task, err := a.repo.RetryTVImport(c.Request.Context(), owner, batch, id)
	if err != nil {
		response.Error(c, 409, "任务状态已变化，请刷新后核对")
		return
	}
	if task != 0 {
		if !a.requireCloudDownload(c) {
			return
		}
		if _, err := a.cloudDownload.Retry(c.Request.Context(), task); err != nil {
			response.Error(c, 409, "请在 115 云下载中核对原任务状态")
			return
		}
	}
	ok(c, gin.H{"retry": true})
}

func (a *API) tvImportMagnets(c *gin.Context) {
	owner, batch, allowed := a.tvImportScope(c)
	if !allowed || !a.requireDrive(c) || !a.requireCloudDownload(c) {
		return
	}
	var input struct {
		Target  models.CloudTarget `json:"target"`
		Links   []string           `json:"links"`
		Confirm bool               `json:"confirm"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
	if c.ShouldBindJSON(&input) != nil || !input.Confirm || input.Target.ID == "" || len(input.Links) == 0 || len(input.Links) > models.CloudDownloadBatchLimit {
		bad(c, "请确认保存目录，每次提交 1 至 50 条磁力链")
		return
	}
	if !a.confirmDriveTarget(c, input.Target) {
		return
	}
	queued, reused := 0, 0
	rejected := []int{}
	for i, raw := range input.Links {
		link, err := cloud.ParseLink(raw)
		if err != nil || link.Kind != cloud.KindMagnet || len(raw) > 8192 || strings.ContainsAny(strings.TrimSpace(raw), "\r\n") {
			rejected = append(rejected, i+1)
			continue
		}
		task, created, err := a.repo.AddTVMagnet(c.Request.Context(), owner, batch, input.Target, link)
		if err != nil {
			rejected = append(rejected, i+1)
			continue
		}
		if !created {
			reused++
			continue
		}
		queued++
		// 先提交数据库事务再唤醒原云下载队列，入队中断由现有下载任务巡检恢复。
		if q, yes := a.cloudDownload.(interface {
			EnqueueCommittedTask(models.CloudDownloadTask) error
		}); yes {
			_ = q.EnqueueCommittedTask(task)
		}
	}
	ok(c, gin.H{"submitted": queued, "reused": reused, "rejected": rejected})
}

func (a *API) tvImportShare(receive bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		owner, batch, allowed := a.tvImportScope(c)
		if !allowed || !a.requireDrive(c) {
			return
		}
		var input struct {
			Target    models.CloudTarget `json:"target"`
			Link      string             `json:"link"`
			Password  string             `json:"password"`
			Directory string             `json:"dir"`
			Page      int                `json:"page"`
			Item      cloud.ShareEntry   `json:"item"`
			Confirm   bool               `json:"confirm"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
		if c.ShouldBindJSON(&input) != nil || input.Target.ID == "" || receive && (!input.Confirm || input.Item.ID == "") {
			bad(c, "请选择 115 保存目录，确认要转存的文件或文件夹")
			return
		}
		link, err := cloud.ParseShare(input.Link, input.Password)
		if err != nil {
			bad(c, err.Error())
			return
		}
		if !a.confirmDriveTarget(c, input.Target) {
			return
		}
		ctx := c.Request.Context()
		account := input.Target.Account
		items, total, err := a.drive.ShareItems(ctx, account, link, input.Directory, input.Page)
		if err != nil {
			bad(c, err.Error())
			return
		}
		if !receive {
			ok(c, gin.H{"items": items, "total": total})
			return
		}
		// 重新读取分享页，文件编号、名称和大小都以服务端核实结果为准。
		for _, entry := range items {
			if entry.ID != input.Item.ID || entry.Name != input.Item.Name || entry.Folder != input.Item.Folder || entry.Size != input.Item.Size {
				continue
			}
			digest, err := a.drive.ShareFingerprint(ctx, account, link, entry)
			if err != nil {
				bad(c, err.Error())
				return
			}
			err = a.submitTVShare(ctx, owner, batch, input.Target, link, entry, digest)
			if errors.Is(err, repository.ErrTVShareExists) {
				response.Error(c, 409, err.Error())
				return
			}
			if err != nil {
				response.Error(c, 409, "未能确认转存，请在批次检查任务，核对登录与目录权限后再试")
				return
			}
			ok(c, gin.H{"submitted": true})
			return
		}
		response.Error(c, 409, "分享内容已变化，请重新读取并确认")
	}
}

// submitTVShare 是唯一写入分享的路径。先持久化独立目录，再发送一次请求。
// 网络中断或服务重启后仅查询已记录目录，后台永远拿不到分享凭据。
func (a *API) submitTVShare(ctx context.Context, owner, batch uuid.UUID, target models.CloudTarget, link cloud.Share, e cloud.ShareEntry, digest string) error {
	id := uuid.New()
	name := "电视剧转存-" + id.String()[:12]
	target.Path += " / " + name
	if err := a.repo.BeginTVShare(ctx, owner, batch, id, target, link.ItemKey(e.ID), e, digest); err != nil {
		return err
	}
	job, cancel := context.WithTimeout(context.WithoutCancel(ctx), 90*time.Second)
	defer cancel()
	folder, err := a.drive.CreateFolder(job, target.Account, target.ID, name)
	if err != nil || !folder.Folder || folder.ID == target.ID {
		_ = a.repo.AbandonTVShare(job, id)
		return errors.New("无法确认独立转存目录")
	}
	if err := a.repo.SetTVShareDirectory(job, id, folder.ID); err != nil {
		return err
	}
	note := ""
	if err := a.drive.ReceiveShare(job, target.Account, folder.ID, link, e); err != nil {
		note = "115 未确认转存，请核对原账号、分享权限和网盘空间。将先检查实际结果。"
	}
	return a.repo.CheckTVShareLater(job, id, note)
}

func tvMagnetResult(t models.CloudDownloadTask, account string) (cloud.DriveFile, error) {
	invalid := errors.New("无法确认本次下载结果，请检查 115 账号后从网盘补选")
	if t.Status != models.CloudDownloadCompleted || t.Protocol != "magnet" || !t.CloudOnly || account == "" || t.CloudUserID != account ||
		t.Target.Account != "" && t.Target.Account != account || t.CloudFileID == "0" || !cloud.ValidFolderID(t.CloudFileID) ||
		t.CloudFileID == t.CloudParentID || t.CloudFileID == t.Target.ID {
		return cloud.DriveFile{}, invalid
	}
	f := taskDriveFile(t)
	f.Parent = t.CloudParentID
	f.SeenAt = time.Now()
	// 复用旧任务时实际父目录可能与请求目标不同，缺少真实父目录时不能排除 file_id 指向公共保存目录。
	switch t.CloudFileCategory {
	case 0:
		if !cloud.ValidFolderID(f.Parent) || f.Name == "" {
			return cloud.DriveFile{}, invalid
		}
		f.Folder = true
	case 1:
		if !f.Valid() {
			return cloud.DriveFile{}, invalid
		}
	default:
		return cloud.DriveFile{}, invalid
	}
	return f, nil
}
