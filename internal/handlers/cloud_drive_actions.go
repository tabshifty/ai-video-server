package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/middleware"
	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/response"
	"video-server/internal/services"
)

func taskDriveFile(t models.CloudDownloadTask) cloud.DriveFile {
	f := cloud.DriveFile{ID: t.CloudFileID, Account: t.CloudUserID, Pick: t.PickCode, Name: t.DeclaredName}
	if t.DeclaredSize != nil {
		f.Size = *t.DeclaredSize
	}
	return f
}

func magnetResult(t models.CloudDownloadTask) string {
	if !t.DriveMagnet() || t.Status != models.CloudDownloadCompleted {
		return ""
	}
	if t.CloudPlaybackLinked {
		return "linked"
	}
	if t.CloudFileCategory == 1 {
		if taskDriveFile(t).Valid() {
			return "video"
		}
		return "other"
	}
	if t.CloudUserID != "" && cloud.ValidFolderID(t.CloudFileID) && t.CloudFileID != "0" && t.CloudFileID != t.CloudParentID {
		return "folder"
	}
	return "unknown"
}

func writeMagnet(c *gin.Context, t models.CloudDownloadTask, reused bool) {
	c.Header("Cache-Control", "no-store")
	ok(c, gin.H{
		"id": t.ID, "declared_name": t.DeclaredName, "status": t.Status,
		"progress_percent": t.ProgressPercent, "result": magnetResult(t),
		"target_path": t.Target.Path, "reused": reused,
	})
}

// 在任务入队前确认目标目录仍可访问，并且登录账号没有变化。
func (a *API) confirmDriveTarget(c *gin.Context, target models.CloudTarget) bool {
	if target == (models.CloudTarget{}) {
		return true
	}
	if !services.ValidCloudTarget(target) {
		bad(c, "请重新选择 115 保存目录")
		return false
	}
	if !a.requireDrive(c) {
		return false
	}
	if _, err := a.drive.Folders(c.Request.Context(), target.ID, target.Account, 1); err != nil {
		response.Error(c, 400, "无法确认 115 保存目录，请检查账号并重新选择目录："+err.Error())
		return false
	}
	return true
}

func (a *API) driveMagnetCreate(c *gin.Context) {
	if !a.requireDrive(c) || !a.requireCloudDownload(c) {
		return
	}
	var input struct {
		Link   string             `json:"link"`
		Target models.CloudTarget `json:"target"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	if c.ShouldBindJSON(&input) != nil {
		bad(c, "请粘贴一条磁力链")
		return
	}
	if !a.confirmDriveTarget(c, input.Target) {
		return
	}
	owner, _ := middleware.UserIDFromContext(c)
	t, created, err := a.cloudDownload.SubmitMagnet(c.Request.Context(), input.Link, input.Target, &owner)
	switch {
	case errors.Is(err, cloud.ErrEmptyLink), errors.Is(err, cloud.ErrUnsupportedLink), errors.Is(err, cloud.ErrMalformedLink):
		bad(c, "请粘贴一条含有效 BTIH 的 magnet 磁力链")
	case errors.Is(err, models.ErrCloudDownloadNotRetryable):
		response.Error(c, 409, "该磁力链已有其他下载任务，请在 115 云下载中查看")
	case err != nil:
		response.Error(c, 500, "提交磁力链失败，请在 115 云下载中检查任务")
	default:
		writeMagnet(c, t, !created)
	}
}

func (a *API) readDriveMagnet(c *gin.Context, raw string) (models.CloudDownloadTask, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		bad(c, "磁力链任务编号无效")
		return models.CloudDownloadTask{}, false
	}
	t, err := a.driveTasks.GetByID(c.Request.Context(), id)
	if err != nil || !t.DriveMagnet() {
		response.Error(c, 404, "未找到磁力链任务")
		return t, false
	}
	return t, true
}

func (a *API) driveMagnetStatus(c *gin.Context) {
	if !a.requireDrive(c) {
		return
	}
	if t, found := a.readDriveMagnet(c, c.Param("id")); found {
		writeMagnet(c, t, false)
	}
}

func (a *API) driveRecycle(c *gin.Context) {
	if !a.requireDrive(c) {
		return
	}
	var input struct {
		Token   string `json:"token"`
		Confirm bool   `json:"confirm"`
	}
	if c.ShouldBindJSON(&input) != nil || !input.Confirm {
		bad(c, "请确认移入 115 回收站")
		return
	}
	owner, _ := middleware.UserIDFromContext(c)
	f, found := a.drive.RecycleSelection(owner, input.Token)
	if !found {
		bad(c, "文件选择失效或父目录未知，请重新选择")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	if err := a.repo.ClaimDriveRecycle(ctx, owner, f); err != nil {
		if errors.Is(err, repository.ErrDriveRecycleBlocked) {
			response.Error(c, 409, err.Error())
		} else {
			response.Error(c, 500, "无法确认关联状态，已阻止回收")
		}
		return
	}
	if code, err := a.recycleClaimedFile(ctx, f); err != nil {
		response.Error(c, code, err.Error())
		return
	}
	ok(c, gin.H{"deleted": true})
}

func (a *API) recycleVideoSource(ctx context.Context, owner, videoID uuid.UUID) error {
	if a.drive == nil || owner == uuid.Nil {
		return errors.New("无法回收 115 文件，请检查管理员登录和 115 浏览器配置")
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	f, err := a.repo.VideoRecycleSource(ctx, videoID)
	if err != nil || !f.Valid() {
		return errors.New("无法确认视频关联的 115 文件，请刷新后核对")
	}
	// 早期入库的播放源没有记录父目录，只允许通过原账号和文件详情补齐。
	if f.Parent == "" {
		if err := a.drive.InspectVideo(ctx, &f); err != nil || !f.Recyclable() {
			return errors.New("无法确认 115 文件和父目录，请检查登录及文件状态")
		}
	}
	if err := a.repo.ClaimVideoRecycle(ctx, owner, videoID, f); err != nil {
		return errors.New("115 文件关联已变化或正在回收，请刷新并核对回收站")
	}
	_, err = a.recycleClaimedFile(ctx, f)
	return err
}

// 选择器与视频删除共用 115 响应校验和回收记录，结果不明时保留认领。
func (a *API) recycleClaimedFile(ctx context.Context, f cloud.DriveFile) (int, error) {
	result, err := a.drive.Recycle(ctx, f)
	// 只有账号或文件校验不通过、或 115 明确拒绝时才立即放开保护。
	if result != nil && (err != nil || result.HTTPStatus != 200 || !result.JSONParsed ||
		result.State && (result.Error != "" || result.Errno != "" && result.Errno != "0" || result.ErrType != "" && result.ErrType != "0")) {
		return 502, errors.New("未确认回收结果，请检查账号和 115 回收站，5 分钟后刷新再试")
	}
	deleted := result != nil && result.State
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer stop()
	if err := a.repo.FinishDriveRecycle(finish, f, deleted); err != nil {
		return 500, errors.New("未能记录结果，请刷新并核对 115 回收站")
	}
	if result == nil {
		return 409, errors.New("115 账号或文件校验失败，未移入回收站，请检查登录并重新选择")
	}
	if !deleted {
		return 502, errors.New("115 未确认移入回收站，请刷新后检查")
	}
	return 0, nil
}

func (a *API) driveMagnetBatch(c *gin.Context) {
	if !a.requireDrive(c) {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		bad(c, "批次编号无效")
		return
	}
	ctx := c.Request.Context()
	b, err := a.repo.MagnetPreset(ctx, id)
	if err != nil {
		response.Error(c, 404, "未找到磁力链批次")
		return
	}
	members, err := a.repo.MagnetMembers(ctx, id)
	if err != nil {
		response.Error(c, 500, "读取选片结果失败")
		return
	}
	c.Header("Cache-Control", "no-store")
	ok(c, gin.H{"batch": b, "members": members})
}

func (a *API) driveMagnetRescan(c *gin.Context) {
	if !a.requireDrive(c) {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		bad(c, "任务编号无效")
		return
	}
	if err := a.repo.RetryMagnetScan(c.Request.Context(), id); err != nil {
		response.Error(c, 409, "扫描已开始或任务尚未完成")
		return
	}
	ok(c, gin.H{"queued": true})
}

func (a *API) driveMagnetImport(c *gin.Context) {
	if !a.requireDrive(c) {
		return
	}
	key, err := uuid.Parse(c.Param("id"))
	if err != nil {
		bad(c, "选片编号无效")
		return
	}
	owner, _ := middleware.UserIDFromContext(c)
	ctx := c.Request.Context()
	file, b, err := a.repo.MagnetSelection(ctx, key)
	if err != nil {
		bad(c, "选片已失效，请刷新批次")
		return
	}
	id, duplicate, err := services.ImportMagnetFile(ctx, a.repo, a.drive, &owner, &file, b)
	if err != nil {
		response.Error(c, 409, "关联失败，请检查文件、账号及入库资料")
		return
	}
	ok(c, gin.H{"id": id, "duplicate": duplicate})
}
