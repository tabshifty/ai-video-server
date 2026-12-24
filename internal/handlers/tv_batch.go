package handlers

import (
	"context"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"log/slog"
	"strings"
	"time"
	"video-server/internal/cloud"
	"video-server/internal/middleware"
	"video-server/internal/repository"
	"video-server/internal/services"
)

func (a *API) registerTVBatches(admin *gin.RouterGroup) {
	batches := admin.Group("/tv/batches")
	batches.GET("", a.tvBatches)
	batches.POST("", a.createTVBatch)
	batches.GET("/:id", a.tvBatch)
	batches.PUT("/:id", a.editTVBatch)
	batches.POST("/:id/append", a.addTVFiles)
	batches.POST("/:id/scan", a.tvScanAction)
	batches.POST("/:id/publish", a.publishTVBatch)
	batches.GET("/:id/preview/:row/:part", a.previewTVFile)
}
func (a *API) tvBatches(c *gin.Context) {
	u, _ := middleware.UserIDFromContext(c)
	items, err := a.repo.TVBatches(c.Request.Context(), u)
	if err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"items": items})
}
func (a *API) createTVBatch(c *gin.Context) {
	u, _ := middleware.UserIDFromContext(c)
	var in struct {
		SeriesID uuid.UUID `json:"series_id"`
		Season   int       `json:"season"`
	}
	if c.ShouldBindJSON(&in) != nil {
		bad(c, "请检查剧和季号")
		return
	}
	id, e := a.repo.CreateTVBatch(c.Request.Context(), u, in.SeriesID, in.Season)
	if e != nil {
		seriesError(c, e)
		return
	}
	ok(c, gin.H{"id": id})
}
func batchParams(c *gin.Context) (uuid.UUID, uuid.UUID, bool) {
	u, logged := middleware.UserIDFromContext(c)
	b, valid := parseUUID(c.Param("id"))
	if !logged || !valid {
		bad(c, "配集批次无效")
		return u, b, false
	}
	return u, b, true
}
func (a *API) tvBatch(c *gin.Context) {
	u, b, valid := batchParams(c)
	if !valid {
		return
	}
	data, e := a.repo.TVBatch(c.Request.Context(), u, b)
	if e != nil {
		seriesError(c, e)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	ok(c, data)
}
func (a *API) editTVBatch(c *gin.Context) {
	u, b, valid := batchParams(c)
	if !valid {
		return
	}
	var in repository.TVEdits
	if c.ShouldBindJSON(&in) != nil {
		bad(c, "配集内容无效")
		return
	}
	if e := a.repo.EditTVBatch(c.Request.Context(), u, b, in); e != nil {
		seriesError(c, e)
		return
	}
	ok(c, gin.H{"saved": true})
}
func (a *API) addTVFiles(c *gin.Context) {
	u, b, valid := batchParams(c)
	if !valid {
		return
	}
	var in struct {
		Tokens                   []string
		Account, Directory, Name string
		Root, Split              bool
	}
	if c.ShouldBindJSON(&in) != nil || len(in.Tokens) > 500 || len(in.Name) > 1024 {
		bad(c, "请检查文件选择或目录")
		return
	}
	ctx := c.Request.Context()
	if in.Split {
		id, e := a.repo.AddTVGroup(ctx, u, b, repository.TVFolder{Account: "manual", Key: uuid.NewString(), Source: "manual", Name: strings.TrimSpace(in.Name)})
		if e != nil {
			seriesError(c, e)
			return
		}
		ok(c, gin.H{"id": id})
		return
	}
	if !a.requireDrive(c) {
		return
	}
	if in.Directory != "" {
		if in.Directory == "0" || in.Account == "" || in.Name == "" {
			bad(c, "请选择具体剧、季或总目录")
			return
		}
		if _, e := a.drive.Folders(ctx, in.Directory, in.Account, 1); e != nil {
			bad(c, "无法确认 115 账号和目录，请重新选择")
			return
		}
		e := a.attachTVFolder(ctx, u, b, "drive", cloud.DriveFile{Account: in.Account, Folder: true, ID: in.Directory, Name: in.Name}, in.Root)
		if e != nil {
			seriesError(c, e)
			return
		}
	} else {
		if len(in.Tokens) == 0 {
			bad(c, "请选择视频文件")
			return
		}
		var files []repository.TVFile
		account := ""
		for _, token := range in.Tokens {
			f, found := a.drive.Selected(u, token)
			if !found || !f.Valid() || account != "" && f.Account != account {
				bad(c, "文件选择已过期或账号发生变化，请重新选择")
				return
			}
			account = f.Account
			files = append(files, repository.TVFile{File: f})
		}
		if e := a.appendTVFiles(ctx, u, b, "drive", files); e != nil {
			seriesError(c, e)
			return
		}
	}
	ok(c, gin.H{"saved": true})
}
func (a *API) appendTVFiles(ctx context.Context, u, b uuid.UUID, source string, files []repository.TVFile) error {
	if len(files) == 0 {
		return repository.ErrSeriesConflict
	}
	names := map[string]string{"drive": "网盘补选", "share": "分享转存", "magnet": "磁力下载"}
	g, e := a.repo.AddTVGroup(ctx, u, b, repository.TVFolder{Account: files[0].File.Account, Key: "files:" + source, Source: source, Name: names[source]})
	if e != nil {
		return e
	}
	return a.repo.AddTVFiles(ctx, u, b, g, files)
}
func (a *API) attachTVFolder(ctx context.Context, u, b uuid.UUID, source string, f cloud.DriveFile, root bool) error {
	key := "dir:" + f.ID
	if root {
		key = "root:" + f.ID
	}
	g, e := a.repo.AddTVGroup(ctx, u, b, repository.TVFolder{Account: f.Account, Key: key, Name: f.Name, Directory: f.ID, Root: root, Source: source})
	if e != nil {
		return e
	}
	return a.repo.QueueTVFolder(ctx, u, b, g)
}
func (a *API) appendTVImport(ctx context.Context, u, b uuid.UUID, source string, f cloud.DriveFile) error {
	if f.Folder {
		return a.attachTVFolder(ctx, u, b, source, f, false)
	}
	return a.appendTVFiles(ctx, u, b, source, []repository.TVFile{{File: f}})
}
func (a *API) previewTVFile(c *gin.Context) {
	u, b, valid := batchParams(c)
	if !valid || !a.requireDrive(c) {
		return
	}
	row, valid := parseUUID(c.Param("row"))
	if !valid {
		bad(c, "无效的候选编号")
		return
	}
	f, e := a.repo.TVPreviewFile(c.Request.Context(), u, b, row)
	if e != nil {
		seriesError(c, e)
		return
	}
	a.drivePart(c, f)
}
func (a *API) publishTVBatch(c *gin.Context) {
	u, b, valid := batchParams(c)
	if !valid || !a.requireDrive(c) {
		return
	}
	var in struct {
		Revision int64
		IDs      []uuid.UUID
	}
	if c.ShouldBindJSON(&in) != nil || in.Revision <= 0 || len(in.IDs) == 0 {
		bad(c, "请勾选可确认的分集")
		return
	}
	n, e := a.repo.PublishTVBatch(c.Request.Context(), u, b, in.Revision, in.IDs, a.drive.InspectVideo)
	if e != nil {
		seriesError(c, e)
		return
	}
	ok(c, gin.H{"added": n})
}
func (a *API) tvScanAction(c *gin.Context) {
	u, b, valid := batchParams(c)
	if !valid {
		return
	}
	var in struct {
		Revision int64
		ID       uuid.UUID
		Action   string
	}
	if c.ShouldBindJSON(&in) != nil || in.Revision <= 0 {
		bad(c, "请刷新配集预览")
		return
	}
	if e := a.repo.ControlTVScan(c.Request.Context(), u, b, in.ID, in.Revision, in.Action); e != nil {
		seriesError(c, e)
		return
	}
	ok(c, gin.H{"saved": true})
}

// RunTVScans 单实例顺序访问 115，跨实例靠数据库租约互斥。
func (a *API) RunTVScans(ctx context.Context, logger *slog.Logger) {
	for ctx.Err() == nil {
		j, e := a.repo.ClaimTVScan(ctx)
		if e != nil {
			if !errors.Is(e, pgx.ErrNoRows) && ctx.Err() == nil {
				logger.Warn("暂时无法领取电视剧扫描任务")
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
				continue
			}
		}
		scan, cancel := context.WithTimeout(ctx, 12*time.Minute)
		dirs, files, e := services.ReadTVDirectory(scan, a.drive, j, func(n int) error { return a.repo.TVScanProgress(scan, j, n) })
		problem := "扫描未完成，请检查 115 账号、目录或分页变化后重扫"
		if e == nil {
			e = a.repo.FinishTVScan(scan, j, dirs, files, a.drive.InspectVideo)
			problem = "配集结果已变化，请刷新后核对或重扫"
		}
		cancel()
		if e != nil && ctx.Err() == nil {
			_ = a.repo.FailTVScan(ctx, j, problem)
		}
	}
}
