package handlers

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/middleware"
	"video-server/internal/repository"
	"video-server/internal/response"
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
	batches.POST("/:id/replace", a.replaceTVBatch)
	batches.GET("/:id/qualities/:row", a.tvBatchQualities)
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
		Root                     bool
	}
	if c.ShouldBindJSON(&in) != nil || len(in.Tokens) > 500 || len(in.Name) > 1024 {
		bad(c, "请检查文件选择或目录")
		return
	}
	ctx := c.Request.Context()
	if !a.requireDrive(c) {
		return
	}
	var group uuid.UUID
	var err error
	if in.Directory != "" {
		if in.Directory == "0" || in.Account == "" || in.Name == "" {
			bad(c, "请选择具体剧、季或总目录")
			return
		}
		if _, e := a.drive.Folders(ctx, in.Directory, in.Account, 1); e != nil {
			bad(c, "无法确认 115 账号和目录，请重新选择")
			return
		}
		group, err = a.attachTVFolder(ctx, u, b, "drive", cloud.DriveFile{Account: in.Account, Folder: true, ID: in.Directory, Name: in.Name}, in.Root)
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
		group, err = a.appendTVFiles(ctx, u, b, "drive", files)
	}
	if err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"saved": true, "group_id": group})
}

func (a *API) appendTVFiles(ctx context.Context, u, b uuid.UUID, source string, files []repository.TVFile) (uuid.UUID, error) {
	if len(files) == 0 {
		return uuid.Nil, repository.ErrSeriesConflict
	}
	names := map[string]string{"drive": "网盘补选", "share": "分享转存", "magnet": "磁力下载"}
	g, e := a.repo.AddTVGroup(ctx, u, b, repository.TVFolder{Account: files[0].File.Account, Key: "files:" + source, Source: source, Name: names[source]})
	if e != nil {
		return uuid.Nil, e
	}
	return g, a.repo.AddTVFiles(ctx, u, b, g, files)
}

func (a *API) attachTVFolder(ctx context.Context, u, b uuid.UUID, source string, f cloud.DriveFile, root bool) (uuid.UUID, error) {
	key := "dir:" + f.ID
	if root {
		key = "root:" + f.ID
	}
	g, e := a.repo.AddTVGroup(ctx, u, b, repository.TVFolder{Account: f.Account, Key: key, Name: f.Name, Directory: f.ID, Root: root, Source: source})
	if e != nil {
		return uuid.Nil, e
	}
	return g, a.repo.QueueTVFolder(ctx, u, b, g)
}

func (a *API) appendTVImport(ctx context.Context, u, b uuid.UUID, source string, f cloud.DriveFile) error {
	if f.Folder {
		_, err := a.attachTVFolder(ctx, u, b, source, f, false)
		return err
	}
	_, err := a.appendTVFiles(ctx, u, b, source, []repository.TVFile{{File: f}})
	return err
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

// 只按需读取两份在线主清单，不下载原文件或播放分片。
func (a *API) tvBatchQualities(c *gin.Context) {
	u, batch, valid := batchParams(c)
	if !valid || !a.requireDrive(c) {
		return
	}
	row, rowOK := parseUUID(c.Param("row"))
	episode, episodeOK := parseUUID(c.Query("episode_id"))
	rev, err := strconv.Atoi(c.Query("revision"))
	if !rowOK || !episodeOK || err != nil || rev < 1 {
		bad(c, "请刷新换源预览")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	old, next, err := a.repo.TVReplacementSources(ctx, u, batch, repository.TVReplacement{ID: row, EpisodeID: episode, Revision: rev})
	if err != nil {
		seriesError(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	candidate, err := a.drive.Qualities(ctx, next)
	var current []cloud.Quality
	if old.Pick != "" && !cloud.RiskStop(err) && ctx.Err() == nil {
		current, err = a.drive.Qualities(ctx, old)
	}
	if err != nil && len(current) == 0 && len(candidate) == 0 {
		response.Error(c, 502, "未能读取 115 在线画质，请检查转码状态和登录")
		return
	}
	ok(c, gin.H{"current": current, "candidate": candidate})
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

func (a *API) replaceTVBatch(c *gin.Context) {
	u, b, valid := batchParams(c)
	if !valid || !a.requireDrive(c) {
		return
	}
	var in struct {
		Revision int64                      `json:"revision"`
		Items    []repository.TVReplacement `json:"items"`
	}
	if c.ShouldBindJSON(&in) != nil || in.Revision <= 0 || len(in.Items) == 0 || len(in.Items) > 9999 {
		bad(c, "请勾选同一季内需要换源的分集")
		return
	}
	n, e := a.repo.ReplaceTVBatch(c.Request.Context(), u, b, in.Revision, in.Items, a.drive.InspectVideo)
	if e != nil {
		seriesError(c, e)
		return
	}
	ok(c, gin.H{"replaced": n})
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
		if !a.drive.Guard().Wait(ctx) {
			return
		}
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
