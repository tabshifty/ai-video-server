package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/middleware"
	"video-server/internal/models"
	"video-server/internal/response"
)

// cloudDownloadService is the admin-facing contract for cloud downloads.
type cloudDownloadService interface {
	SubmitMagnet(context.Context, string, models.CloudTarget, *uuid.UUID) (models.CloudDownloadTask, bool, error)
	Submit(ctx context.Context, postID *uuid.UUID, rawLink string, createdBy *uuid.UUID, source string) (models.CloudDownloadTask, bool, error)
	SubmitBatch(ctx context.Context, links []string, createdBy *uuid.UUID) (models.CloudDownloadBatchResult, error)
	SubmitIngestBatch(ctx context.Context, input models.CloudIngestBatchInput, createdBy *uuid.UUID) (models.CloudIngestBatch, models.CloudDownloadBatchResult, error)
	SubmitDriveIngestBatch(context.Context, models.CloudIngestBatchInput, []cloud.DriveFile, uuid.UUID) (models.CloudIngestBatch, models.CloudDownloadBatchResult, error)
	Retry(ctx context.Context, id int64) (models.CloudDownloadTask, error)
	Redownload(ctx context.Context, id int64) (models.CloudDownloadTask, error)
	ForceRetry(ctx context.Context, id int64) (models.CloudDownloadTask, error)
	List(ctx context.Context, filter models.CloudDownloadFilter, page, pageSize int) ([]models.CloudDownloadTask, int, error)
	SetArchived(ctx context.Context, ids []int64, archived bool) (int64, error)
	StatusByHashes(ctx context.Context, hashes []string) (map[string]models.CloudDownloadStatus, error)
	BrowserState(ctx context.Context) cloud.State
	LoginQR(ctx context.Context) (string, error)
}

// cloudIngestBatchList reads batch ingest presets for the filter dropdown.
type cloudIngestBatchList interface {
	ListSummaries(ctx context.Context, limit int) ([]models.CloudIngestBatchSummary, error)
}

// SetCloudIngestBatchRepository wires the optional batch ingest filter source.
func (a *API) SetCloudIngestBatchRepository(repo cloudIngestBatchList) {
	a.ingestBatches = repo
}

// SetCloudDownloadService wires the service. The admin routes are always
// registered; requireCloudDownload returns 503 when the service is nil, which
// keeps CLOUD_DOWNLOAD_ENABLED=false a real off switch without a raw 404.
func (a *API) SetCloudDownloadService(svc cloudDownloadService) {
	a.cloudDownload = svc
}

func (a *API) requireCloudDownload(c *gin.Context) bool {
	if a.cloudDownload == nil {
		response.Error(c, 503, "云下载功能未启用")
		return false
	}
	return true
}

// AdminCloudDownloadList lists cloud download tasks.
func (a *API) AdminCloudDownloadList(c *gin.Context) {
	if !a.requireCloudDownload(c) {
		return
	}
	page := parsePage(c.Query("page"), 1)
	pageSize := parsePageSize(c.Query("page_size"), 20)
	status := strings.TrimSpace(c.Query("status"))
	batchID, _, batchErr := parseOptionalUUID(c.Query("ingest_batch_id"))
	if batchErr != nil {
		response.Error(c, 400, "ingest_batch_id 无效")
		return
	}
	archived, err := strconv.ParseBool(c.DefaultQuery("archived", "false"))
	if err != nil {
		response.Error(c, 400, "归档筛选参数无效")
		return
	}
	filename := strings.TrimSpace(c.Query("q"))
	if !utf8.ValidString(filename) || strings.ContainsRune(filename, 0) {
		response.Error(c, 400, "文件名包含无效字符")
		return
	}
	if utf8.RuneCountInString(filename) > 200 {
		response.Error(c, 400, "文件名最多 200 个字符")
		return
	}
	filter := models.CloudDownloadFilter{Filename: filename, Status: status, IngestBatchID: batchID, Archived: archived}
	items, total, err := a.cloudDownload.List(c.Request.Context(), filter, page, pageSize)
	if err != nil {
		response.Error(c, 500, err.Error())
		return
	}
	ok(c, gin.H{"items": items, "total_count": total, "page": page, "page_size": pageSize})
}

// AdminCloudDownloadArchive 批量归档或取消归档，重复提交不会反转状态。
func (a *API) AdminCloudDownloadArchive(c *gin.Context) {
	if !a.requireCloudDownload(c) {
		return
	}
	var req struct {
		TaskIDs  []int64 `json:"task_ids" binding:"required,min=1,max=100,dive,gt=0"`
		Archived *bool   `json:"archived" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "请选择 1 至 100 个有效任务并指定归档状态")
		return
	}
	updated, err := a.cloudDownload.SetArchived(c.Request.Context(), req.TaskIDs, *req.Archived)
	if err != nil {
		response.Error(c, 500, "更新云下载任务归档状态失败")
		return
	}
	ok(c, gin.H{"updated_count": updated})
}

// AdminCloudDownloadCreate parses one link and schedules it.
func (a *API) AdminCloudDownloadCreate(c *gin.Context) {
	if !a.requireCloudDownload(c) {
		return
	}
	var req struct {
		// collected_forum_posts.id is a UUID; using int64 here would reject
		// every real forum row before the request reaches the service.
		PostID *uuid.UUID `json:"post_id"`
		Link   string     `json:"link"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "参数错误")
		return
	}
	if strings.TrimSpace(req.Link) == "" {
		response.Error(c, 400, "link 不能为空")
		return
	}
	var createdBy *uuid.UUID
	if userID, okUser := middleware.UserIDFromContext(c); okUser {
		createdBy = &userID
	}
	source := models.CloudDownloadSourceManual
	if req.PostID != nil {
		source = models.CloudDownloadSourceForumPost
	}
	task, created, err := a.cloudDownload.Submit(c.Request.Context(), req.PostID, req.Link, createdBy, source)
	if err != nil {
		if errors.Is(err, cloud.ErrEmptyLink) ||
			errors.Is(err, cloud.ErrUnsupportedLink) ||
			errors.Is(err, cloud.ErrMalformedLink) {
			response.Error(c, 400, err.Error())
			return
		}
		response.Error(c, 500, err.Error())
		return
	}
	ok(c, gin.H{"task": task, "created": created})
}

// AdminCloudDownloadBatchCreate explicitly submits up to 50 links. It returns
// one outcome per link and never waits for 115.
func (a *API) AdminCloudDownloadBatchCreate(c *gin.Context) {
	if !a.requireCloudDownload(c) {
		return
	}
	var req struct {
		Links []string `json:"links"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "参数错误")
		return
	}
	if len(req.Links) == 0 {
		response.Error(c, 400, "links 不能为空")
		return
	}
	if len(req.Links) > models.CloudDownloadBatchLimit {
		response.Error(c, 400, fmt.Sprintf("单次最多 %d 条链接", models.CloudDownloadBatchLimit))
		return
	}
	var createdBy *uuid.UUID
	if userID, okUser := middleware.UserIDFromContext(c); okUser {
		createdBy = &userID
	}
	// Keep the request 1:1 with the response: empty entries are invalid items,
	// not silently removed (their indexes are used in duplicate messages).
	if !a.confirmLocalBatch(c, req.Links, nil) {
		return
	}
	result, err := a.cloudDownload.SubmitBatch(c.Request.Context(), req.Links, createdBy)
	if err != nil {
		response.Error(c, 500, err.Error())
		return
	}
	ok(c, result)
}

// AdminCloudDownloadStatuses returns the compact status map for a hash batch.
func (a *API) AdminCloudDownloadStatuses(c *gin.Context) {
	if !a.requireCloudDownload(c) {
		return
	}
	var req struct {
		InfoHashes []string `json:"info_hashes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "参数错误")
		return
	}
	if len(req.InfoHashes) > 200 {
		req.InfoHashes = req.InfoHashes[:200]
	}
	hashes := make([]string, 0, len(req.InfoHashes))
	for _, hash := range req.InfoHashes {
		hash = strings.ToLower(strings.TrimSpace(hash))
		if hash != "" {
			hashes = append(hashes, hash)
		}
	}
	statuses, err := a.cloudDownload.StatusByHashes(c.Request.Context(), hashes)
	if err != nil {
		response.Error(c, 500, err.Error())
		return
	}
	ok(c, gin.H{"statuses": statuses})
}

// AdminCloudDownloadForceRetry deletes the 115 task and resubmits the link.
func (a *API) AdminCloudDownloadForceRetry(c *gin.Context) {
	if a.cloudDownload == nil {
		response.Error(c, 1090, "cloud download is disabled")
		return
	}
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		bad(c, "invalid task id")
		return
	}
	task, err := a.cloudDownload.ForceRetry(c.Request.Context(), id)
	if err != nil {
		response.Error(c, 1091, err.Error())
		return
	}
	ok(c, gin.H{"task": task})
}

// AdminCloudDownloadRedownload restores missing local staging without resetting imports.
func (a *API) AdminCloudDownloadRedownload(c *gin.Context) {
	if !a.requireCloudDownload(c) {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Error(c, 400, "任务 id 无效")
		return
	}
	task, err := a.cloudDownload.Redownload(c.Request.Context(), id)
	switch {
	case errors.Is(err, models.ErrCloudDownloadNotFound):
		response.Error(c, 404, "云下载任务不存在")
	case errors.Is(err, models.ErrCloudDownloadNotRetryable):
		response.Error(c, 409, "任务状态已变化、正在清理或导入尚未结束，请刷新列表")
	case errors.Is(err, models.ErrCloudLocalFileExists):
		response.Error(c, 409, err.Error())
	case errors.Is(err, models.ErrCloudLocalFileUnavailable):
		response.Error(c, 409, "原文件路径不在下载目录内，请检查下载目录配置")
	case err != nil:
		response.Error(c, 500, err.Error())
	default:
		ok(c, gin.H{"task": task})
	}
}

// AdminCloudDownloadRetry requeues a failed or blocked task.
func (a *API) AdminCloudDownloadRetry(c *gin.Context) {
	if !a.requireCloudDownload(c) {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Error(c, 400, "任务 id 无效")
		return
	}
	task, err := a.cloudDownload.Retry(c.Request.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, models.ErrCloudDownloadNotFound):
			response.Error(c, 404, err.Error())
		case errors.Is(err, models.ErrCloudDownloadNotRetryable):
			response.Error(c, 409, err.Error())
		default:
			response.Error(c, 500, err.Error())
		}
		return
	}
	ok(c, gin.H{"task": task})
}

// AdminCloudDownloadBrowser reports browser/session/quota state.
func (a *API) AdminCloudDownloadBrowser(c *gin.Context) {
	if !a.requireCloudDownload(c) {
		return
	}
	interval := 300
	if a.repo != nil && a.drive != nil && a.drive.Guard() != nil {
		g, err := a.repo.CloudGuard().State(c.Request.Context())
		if err == nil {
			interval = g.Config.PollSeconds
			if c.Query("automatic") == "1" && (g.Risk != "" || g.WaitSeconds > 0 || g.Paused) {
				ok(c, gin.H{"suspended": true, "poll_seconds": interval})
				return
			}
		}
	}
	state := a.cloudDownload.BrowserState(c.Request.Context())
	c.Header("Cache-Control", "no-store")
	ok(c, gin.H{
		"poll_seconds":  interval,
		"up":            state.Up,
		"logged_in":     state.LoggedIn,
		"page_url":      state.PageURL,
		"quota":         state.Quota,
		"session_error": state.SessionError,
	})
}

// AdminCloudDownloadLoginQR returns a short-lived 115 login QR image.
func (a *API) AdminCloudDownloadLoginQR(c *gin.Context) {
	if !a.requireCloudDownload(c) {
		return
	}
	image, err := a.cloudDownload.LoginQR(c.Request.Context())
	if err != nil {
		response.Error(c, 500, err.Error())
		return
	}
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, private")
	ok(c, gin.H{"image": image, "expires_in_seconds": 120})
}

// AdminCloudDownloadIngestBatchCreate is the explicit 批量入库 action: one
// batch preset, one task per confirmed link, auto-import after each download.
func (a *API) AdminCloudDownloadIngestBatchCreate(c *gin.Context) {
	a.createIngestBatch(c, false)
}

func (a *API) driveMagnetBatchCreate(c *gin.Context) {
	if !a.requireDrive(c) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	a.createIngestBatch(c, true)
}

func (a *API) createIngestBatch(c *gin.Context, magnet bool) {
	if !a.requireCloudDownload(c) {
		return
	}
	var req models.CloudIngestBatchInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "参数错误")
		return
	}
	if magnet {
		req.CloudOnly = true
		req.TitleMode = models.CloudIngestTitleFilename
		if req.MagnetMode == "" {
			req.MagnetMode = "smart"
		}
	} else if req.MagnetMode != "" {
		bad(c, "请从磁力链下载入口提交")
		return
	}
	if len(req.Links) == 0 {
		response.Error(c, 400, "links 不能为空")
		return
	}
	if len(req.Links) > models.CloudDownloadBatchLimit {
		response.Error(c, 400, fmt.Sprintf("单次最多 %d 条链接", models.CloudDownloadBatchLimit))
		return
	}
	var createdBy *uuid.UUID
	if userID, okUser := middleware.UserIDFromContext(c); okUser {
		createdBy = &userID
	}
	if req.CloudOnly && !a.confirmDriveTarget(c, req.Target) {
		return
	}
	if !req.CloudOnly {
		var links []string
		for _, item := range req.Links {
			links = append(links, item.Link)
		}
		if !a.confirmLocalBatch(c, links, nil) {
			return
		}
	}
	batch, result, err := a.cloudDownload.SubmitIngestBatch(c.Request.Context(), req, createdBy)
	if err != nil {
		if errors.Is(err, models.ErrCloudIngestBatchInvalidInput) {
			response.Error(c, 400, err.Error())
			return
		}
		response.Error(c, 500, err.Error())
		return
	}
	writeIngestBatch(c, batch, result)
}

func writeIngestBatch(c *gin.Context, batch models.CloudIngestBatch, result models.CloudDownloadBatchResult) {
	payload := gin.H{"items": result.Items, "summary": result.Summary}
	// 全部链接无效时不会落批行，此时不返回 batch，避免前端按空 id 跳转。
	if batch.ID != uuid.Nil {
		payload["batch"] = batch
	}
	ok(c, payload)
}

// AdminCloudDownloadIngestBatchList lists recent batch ingests for filtering.
func (a *API) AdminCloudDownloadIngestBatchList(c *gin.Context) {
	if !a.requireCloudDownload(c) {
		return
	}
	if a.ingestBatches == nil {
		response.Error(c, 503, "云下载功能未启用")
		return
	}
	limit := parsePageSize(c.Query("limit"), 50)
	items, err := a.ingestBatches.ListSummaries(c.Request.Context(), limit)
	if err != nil {
		response.Error(c, 500, err.Error())
		return
	}
	ok(c, gin.H{"items": items})
}

// parseOptionalUUID parses a query value that may be absent.
func parseOptionalUUID(raw string) (*uuid.UUID, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, false, nil
	}
	parsed, err := uuid.Parse(trimmed)
	if err != nil {
		return nil, false, err
	}
	return &parsed, true, nil
}
