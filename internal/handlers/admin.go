package handlers

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"video-server/internal/middleware"
	"video-server/internal/models"
	"video-server/internal/queue"
	"video-server/internal/repository"
	"video-server/internal/response"
	"video-server/internal/services"
	"video-server/internal/utils"
)

func (a *API) AdminStats(c *gin.Context) {
	shorts, movies, avs, err := a.repo.CountVideosByType(c.Request.Context())
	if err != nil {
		response.Error(c, 1001, err.Error())
		return
	}
	totalUsers, err := a.repo.CountUsers(c.Request.Context())
	if err != nil {
		response.Error(c, 1002, err.Error())
		return
	}
	todayUploads, err := a.repo.CountTodayUploads(c.Request.Context())
	if err != nil {
		response.Error(c, 1003, err.Error())
		return
	}
	trend, err := a.repo.WeeklyUploadTrend(c.Request.Context())
	if err != nil {
		response.Error(c, 1004, err.Error())
		return
	}
	dramaCount, dramaEpisodeCount, err := a.repo.CountDramas(c.Request.Context())
	if err != nil {
		response.Error(c, 1008, err.Error())
		return
	}

	var queueLength int64
	var queueAvailable bool
	inspector := asynq.NewInspector(asynq.RedisClientOpt{Addr: a.redisAddr, Password: a.redisPassword})
	if qi, err := inspector.GetQueueInfo(a.asynqQueue); err == nil {
		queueAvailable = true
		queueLength = int64(qi.Pending + qi.Active + qi.Retry + qi.Scheduled)
	}
	_ = inspector.Close()

	var diskTotal uint64
	var diskFree uint64
	var fs syscall.Statfs_t
	if err := syscall.Statfs(a.storageRoot, &fs); err == nil {
		diskTotal = fs.Blocks * uint64(fs.Bsize)
		diskFree = fs.Bavail * uint64(fs.Bsize)
	}

	ok(c, models.AdminStats{
		TotalVideos:       shorts + movies + avs + dramaEpisodeCount,
		ShortVideos:       shorts,
		MovieVideos:       movies,
		AVVideos:          avs,
		DramaCount:        dramaCount,
		DramaEpisodeCount: dramaEpisodeCount,
		TotalUsers:        totalUsers,
		TodayUploads:      todayUploads,
		QueueLength:       queueLength,
		QueueAvailable:    queueAvailable,
		DiskTotalBytes:    diskTotal,
		DiskFreeBytes:     diskFree,
		WeeklyUploadTrend: trend,
	})
}

func (a *API) AdminVideos(c *gin.Context) {
	filter, valid := readAdminVideoFilter(c)
	if !valid {
		return
	}
	items, total, err := a.repo.AdminListVideos(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, 1005, err.Error())
		return
	}
	ok(c, gin.H{
		"items":       items,
		"total_count": total,
		"page":        filter.Page,
		"page_size":   filter.PageSize,
	})
}

func readAdminVideoFilter(c *gin.Context) (models.AdminVideoFilter, bool) {
	var collectionID *uuid.UUID
	if raw := strings.TrimSpace(c.Query("collection_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			bad(c, "视频合集ID格式错误")
			return models.AdminVideoFilter{}, false
		}
		collectionID = &id
	}

	var startTime *time.Time
	var endTime *time.Time
	if v := strings.TrimSpace(c.Query("start_time")); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			startTime = &t
		}
	}
	if v := strings.TrimSpace(c.Query("end_time")); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			endTime = &t
		}
	}

	return models.AdminVideoFilter{
		Page:         parsePage(c.Query("page"), 1),
		PageSize:     parsePageSize(c.Query("page_size"), 20),
		Keyword:      c.Query("q"),
		Type:         c.Query("type"),
		Status:       c.Query("status"),
		CollectionID: collectionID,
		User:         c.Query("user"),
		Tag:          c.Query("tag"),
		StartTime:    startTime,
		EndTime:      endTime,
		SortBy:       c.Query("sort_by"),
		SortOrder:    c.Query("sort_order"),
	}, true
}

func (a *API) AdminPendingDeleteShortVideos(c *gin.Context) {
	page := parsePage(c.Query("page"), 1)
	pageSize := parsePageSize(c.Query("page_size"), 20)

	items, total, err := a.repo.AdminListPendingDeleteShortVideos(c.Request.Context(), page, pageSize)
	if err != nil {
		response.Error(c, 1081, err.Error())
		return
	}
	ok(c, gin.H{
		"items":       items,
		"total_count": total,
		"page":        page,
		"page_size":   pageSize,
	})
}

func (a *API) AdminPopularVideoTags(c *gin.Context) {
	limit := 5
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			bad(c, "limit 必须为正整数")
			return
		}
		limit = n
	}
	if limit > 20 {
		limit = 20
	}
	items, err := a.repo.ListPopularVideoTags(c.Request.Context(), limit)
	if err != nil {
		response.Error(c, 1033, err.Error())
		return
	}
	ok(c, gin.H{
		"items": items,
		"limit": limit,
	})
}

func (a *API) AdminVideoTags(c *gin.Context) {
	limit := 10
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			bad(c, "limit 必须为正整数")
			return
		}
		limit = n
	}
	if limit > 20 {
		limit = 20
	}

	query := strings.TrimSpace(c.Query("q"))
	var (
		items []models.VideoTagStat
		err   error
	)
	if query == "" {
		items, err = a.repo.ListPopularVideoTags(c.Request.Context(), limit)
	} else {
		items, err = a.repo.SearchVideoTags(c.Request.Context(), query, limit)
	}
	if err != nil {
		response.Error(c, 1034, err.Error())
		return
	}
	ok(c, gin.H{
		"items": items,
		"q":     query,
		"limit": limit,
	})
}

func (a *API) AdminVideoDetail(c *gin.Context) {
	videoID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid video id")
		return
	}
	detail, err := a.repo.AdminVideoDetail(c.Request.Context(), videoID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(c, 404, "video not found")
			return
		}
		response.Error(c, 1006, err.Error())
		return
	}
	ok(c, detail)
}

func (a *API) AdminVideoPlayURL(c *gin.Context) {
	videoID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid video id")
		return
	}
	video, err := a.repo.GetVideoByID(c.Request.Context(), videoID)
	if err != nil {
		if repository.IsNotFound(err) {
			response.Error(c, 404, "video not found")
			return
		}
		response.Error(c, 1022, err.Error())
		return
	}
	if !adminCanPreviewVideoStatus(video.Status) {
		response.Error(c, 1023, "video not ready")
		return
	}

	exp := time.Now().Add(a.playSignTTL).Unix()
	sig := utils.SignVideoSource(a.playSignSecret, videoID, exp)
	ok(c, gin.H{
		"signed_url": fmt.Sprintf("/api/v1/videos/%s/source/signed?exp=%d&sig=%s", videoID.String(), exp, sig),
		"expires_at": exp,
	})
}

func adminCanPreviewVideoStatus(status string) bool {
	status = strings.ToLower(strings.TrimSpace(status))
	return status == "ready" || status == "pending_delete"
}

func (a *API) AdminMarkShortVideoPendingDelete(c *gin.Context) {
	videoID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid video id")
		return
	}
	video, alreadyPending, err := a.repo.MarkShortVideoPendingDelete(c.Request.Context(), videoID)
	if err != nil {
		writePendingDeleteWorkflowError(c, err)
		return
	}
	ok(c, gin.H{
		"video_id":        video.ID,
		"status":          video.Status,
		"already_pending": alreadyPending,
		"pending_delete":  true,
	})
}

func (a *API) AdminKeepPendingDeleteShortVideo(c *gin.Context) {
	videoID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid video id")
		return
	}
	video, err := a.repo.KeepPendingDeleteShortVideo(c.Request.Context(), videoID)
	if err != nil {
		writePendingDeleteWorkflowError(c, err)
		return
	}
	ok(c, gin.H{
		"video_id": video.ID,
		"status":   video.Status,
		"kept":     true,
	})
}

func writePendingDeleteWorkflowError(c *gin.Context, err error) {
	switch {
	case repository.IsNotFound(err):
		response.Error(c, 404, "video not found")
	case errors.Is(err, repository.ErrPendingDeleteOnlyForShort):
		bad(c, "仅短视频支持加入待删除列表")
	case errors.Is(err, repository.ErrPendingDeleteRequiresReady):
		bad(c, "只有已就绪短视频可以加入待删除列表")
	case errors.Is(err, repository.ErrPendingDeleteNotPending):
		bad(c, "短视频不在待删除列表中")
	default:
		response.Error(c, 1082, err.Error())
	}
}

func (a *API) AdminUpdateVideo(c *gin.Context) {
	videoID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid video id")
		return
	}
	var req struct {
		Title             string         `json:"title"`
		Description       string         `json:"description"`
		Thumbnail         string         `json:"thumbnail"`
		Tags              []string       `json:"tags"`
		Type              string         `json:"type"`
		AutoScrape        *bool          `json:"auto_scrape"`
		ActorIDs          *[]string      `json:"actor_ids"`
		ActorNames        *[]string      `json:"actor_names"`
		CollectionIDs     *[]string      `json:"collection_ids"`
		ImageCollectionID *string        `json:"image_collection_id"`
		Status            string         `json:"status"`
		Metadata          map[string]any `json:"metadata"`

		AVCollectionChanges *models.AVCollectionChanges `json:"av_collection_changes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		bad(c, "invalid payload")
		return
	}
	if req.Metadata == nil {
		req.Metadata = map[string]any{}
	}
	requestedStatus := strings.ToLower(strings.TrimSpace(req.Status))
	if requestedStatus == "pending_delete" {
		bad(c, "待删除短视频只能在待删除页保留或最终删除")
		return
	}

	video, err := a.repo.GetVideoByID(c.Request.Context(), videoID)
	if err != nil {
		if repository.IsNotFound(err) {
			response.Error(c, 404, "video not found")
			return
		}
		response.Error(c, 1007, err.Error())
		return
	}
	if requestedStatus != "" && video.Status == "pending_delete" {
		bad(c, "待删除短视频只能在待删除页保留或最终删除")
		return
	}

	targetType := strings.ToLower(strings.TrimSpace(req.Type))
	typeChanged := targetType != "" && targetType != video.Type
	if typeChanged {
		if ok, msg := validateAdminVideoTypeMigration(video.Type, targetType); !ok {
			bad(c, msg)
			return
		}
	}
	autoScrape := typeChanged
	if req.AutoScrape != nil {
		autoScrape = typeChanged && *req.AutoScrape
	}

	updateActors := req.ActorIDs != nil || req.ActorNames != nil
	updateCollections := req.CollectionIDs != nil
	if req.AVCollectionChanges != nil && (video.Type != "av" || updateCollections) {
		bad(c, "AV 合集仅支持单个 AV 视频编辑，不能与短视频合集同时修改")
		return
	}
	updateImageCollection := req.ImageCollectionID != nil
	var actorIDs []uuid.UUID
	var actorNames []string
	var collectionIDs []uuid.UUID
	var imageCollectionID *uuid.UUID
	if updateActors {
		if req.ActorIDs != nil {
			actorIDs, err = parseUUIDStrings(*req.ActorIDs)
			if err != nil {
				bad(c, "演员ID格式错误")
				return
			}
		}
		if req.ActorNames != nil {
			actorNames = normalizeActorNames(*req.ActorNames)
		}
	}
	if updateCollections {
		collectionIDs, err = parseUUIDStrings(*req.CollectionIDs)
		if err != nil {
			bad(c, "合集ID格式错误")
			return
		}
	}
	if updateImageCollection {
		rawID := strings.TrimSpace(*req.ImageCollectionID)
		if rawID != "" {
			parsedID, parseErr := uuid.Parse(rawID)
			if parseErr != nil {
				bad(c, "图片图集ID格式错误")
				return
			}
			imageCollectionID = &parsedID
		}
	}
	if typeChanged && targetType != "short" {
		updateCollections = true
		collectionIDs = nil
	}
	statusForAdminUpdate := req.Status
	if typeChanged && autoScrape {
		statusForAdminUpdate = ""
	}
	if err := a.repo.AdminUpdateVideo(c.Request.Context(), videoID, req.Title, req.Description, req.Thumbnail, req.Tags, req.Metadata, targetType, actorIDs, actorNames, updateActors, collectionIDs, updateCollections, imageCollectionID, updateImageCollection, statusForAdminUpdate, req.AVCollectionChanges); err != nil {
		if errors.Is(err, repository.ErrCollectionsOnlyForShort) {
			bad(c, "仅短视频支持合集")
			return
		}
		if errors.Is(err, repository.ErrAdminPendingDeleteStatusEdit) {
			bad(c, "待删除短视频只能在待删除页保留或最终删除")
			return
		}
		if errors.Is(err, repository.ErrDramaTypeImmutable) {
			bad(c, "短剧集不能修改视频类型")
			return
		}
		response.Error(c, 1007, err.Error())
		return
	}
	enqueuedAutoScrape := false
	if typeChanged && autoScrape {
		if a.enqueuer == nil {
			response.Error(c, 1008, "queue not configured")
			return
		}
		if err := a.repo.AdminUpdateVideoStatus(c.Request.Context(), videoID, "scraping"); err != nil {
			response.Error(c, 1008, err.Error())
			return
		}
		payload := queue.RetagScrapePayload{
			VideoID:    videoID.String(),
			TargetType: targetType,
		}
		if err := a.enqueuer.EnqueueScrapeRetag(payload); err != nil {
			_ = a.repo.AdminUpdateVideoStatus(c.Request.Context(), videoID, "uploaded")
			response.Error(c, 1008, err.Error())
			return
		}
		enqueuedAutoScrape = true
	}
	ok(c, gin.H{
		"updated":              true,
		"auto_scrape_enqueued": enqueuedAutoScrape,
	})
}

func (a *API) AdminBatchUpdateVideos(c *gin.Context) {
	var req struct {
		VideoIDs                []string `json:"video_ids"`
		Title                   string   `json:"title"`
		UpdateTitle             bool     `json:"update_title"`
		CollectionIDs           []string `json:"collection_ids"`
		UpdateCollectionIDs     bool     `json:"update_collection_ids"`
		ImageCollectionID       string   `json:"image_collection_id"`
		UpdateImageCollectionID bool     `json:"update_image_collection_id"`
		Tags                    []string `json:"tags"`
		UpdateTags              bool     `json:"update_tags"`
		TagsMode                string   `json:"tags_mode"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		bad(c, "invalid payload")
		return
	}
	videoIDs, err := parseUUIDStrings(req.VideoIDs)
	if err != nil {
		bad(c, "invalid video_ids")
		return
	}
	if len(videoIDs) == 0 {
		bad(c, "video_ids is required")
		return
	}

	patch := models.AdminBatchVideoPatch{
		UpdateTitle:             req.UpdateTitle,
		Title:                   req.Title,
		UpdateCollectionIDs:     req.UpdateCollectionIDs,
		UpdateImageCollectionID: req.UpdateImageCollectionID,
		UpdateTags:              req.UpdateTags,
		Tags:                    req.Tags,
		TagsMode:                strings.ToLower(strings.TrimSpace(req.TagsMode)),
	}
	if req.UpdateCollectionIDs {
		patch.CollectionIDs, err = parseUUIDStrings(req.CollectionIDs)
		if err != nil {
			bad(c, "合集ID格式错误")
			return
		}
	}
	if req.UpdateImageCollectionID {
		rawID := strings.TrimSpace(req.ImageCollectionID)
		if rawID != "" {
			parsedID, parseErr := uuid.Parse(rawID)
			if parseErr != nil {
				bad(c, "图片图集ID格式错误")
				return
			}
			patch.ImageCollectionID = &parsedID
		}
	}
	if patch.UpdateTags && patch.TagsMode == "" {
		patch.TagsMode = "replace"
	}
	if !patch.UpdateTitle && !patch.UpdateCollectionIDs && !patch.UpdateImageCollectionID && !patch.UpdateTags {
		bad(c, "至少选择一个要修改的字段")
		return
	}
	if patch.UpdateTags && patch.TagsMode != "replace" && patch.TagsMode != "append" && patch.TagsMode != "remove" {
		bad(c, "tags_mode must be one of: replace, append, remove")
		return
	}

	result := adminBatchUpdateResult{
		RequestedCount: len(videoIDs),
		Results:        make([]adminBatchUpdateResultItem, 0, len(videoIDs)),
	}
	for _, videoID := range videoIDs {
		item := adminBatchUpdateResultItem{VideoID: videoID}
		if err := a.repo.AdminBatchUpdateVideo(c.Request.Context(), videoID, patch); err != nil {
			item.Message = err.Error()
			if errors.Is(err, repository.ErrCollectionsOnlyForShort) {
				item.Message = "仅短视频支持合集"
			} else if errors.Is(err, repository.ErrAdminVideoTagsModeInvalid) {
				item.Message = "无效的标签修改模式"
			}
			result.FailureCount++
		} else {
			item.Updated = true
			result.SuccessCount++
		}
		result.Results = append(result.Results, item)
	}
	ok(c, result)
}

func (a *API) AdminDeleteVideo(c *gin.Context) {
	videoID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid video id")
		return
	}
	var recycleBy *uuid.UUID
	if values, set := c.GetQueryArray("recycle_cloud_file"); set {
		if len(values) != 1 || values[0] != "true" && values[0] != "false" {
			bad(c, "请确认是否将关联的 115 云盘文件移入回收站")
			return
		}
		if values[0] == "true" {
			owner, _ := middleware.UserIDFromContext(c)
			recycleBy = &owner
		}
	}
	if err := a.deleteVideoResources(c.Request.Context(), videoID, recycleBy); err != nil {
		response.Error(c, 1011, err.Error())
		return
	}
	ok(c, gin.H{"deleted": true, "video_id": videoID, "cloud_recycled": recycleBy != nil})
}

func (a *API) AdminBatchDeleteVideos(c *gin.Context) {
	var req struct {
		VideoIDs             []string    `json:"video_ids"`
		RecycleCloudVideoIDs []uuid.UUID `json:"recycle_cloud_video_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		bad(c, "invalid payload")
		return
	}
	if len(req.VideoIDs) == 0 {
		bad(c, "video_ids is required")
		return
	}

	videoIDs, err := parseUUIDStrings(req.VideoIDs)
	if err != nil {
		bad(c, "invalid video_ids")
		return
	}
	if len(videoIDs) == 0 {
		bad(c, "video_ids is required")
		return
	}

	// 只回收弹窗确认过的关联项，避免批量删除时连带刚完成关联的其他视频。
	recycle := make(map[uuid.UUID]bool, len(videoIDs))
	for _, id := range videoIDs {
		recycle[id] = false
	}
	for _, id := range req.RecycleCloudVideoIDs {
		if _, selected := recycle[id]; !selected {
			bad(c, "回收 115 文件的视频必须在本次删除范围内")
			return
		}
		recycle[id] = true
	}
	owner, _ := middleware.UserIDFromContext(c)
	result := deleteVideosIndividually(videoIDs, func(videoID uuid.UUID) error {
		if recycle[videoID] {
			return a.deleteVideoResources(c.Request.Context(), videoID, &owner)
		}
		return a.deleteVideoResources(c.Request.Context(), videoID, nil)
	})
	for i := range result.Results {
		item := &result.Results[i]
		item.CloudRecycled = item.Deleted && recycle[item.VideoID]
	}
	ok(c, result)
}

type adminBatchDeleteResult struct {
	RequestedCount int                          `json:"requested_count"`
	SuccessCount   int                          `json:"success_count"`
	FailureCount   int                          `json:"failure_count"`
	Results        []adminBatchDeleteResultItem `json:"results"`
}

type adminBatchDeleteResultItem struct {
	VideoID       uuid.UUID `json:"video_id"`
	Deleted       bool      `json:"deleted"`
	Message       string    `json:"message"`
	CloudRecycled bool      `json:"cloud_recycled,omitempty"`
}

type adminBatchUpdateResult struct {
	RequestedCount int                          `json:"requested_count"`
	SuccessCount   int                          `json:"success_count"`
	FailureCount   int                          `json:"failure_count"`
	Results        []adminBatchUpdateResultItem `json:"results"`
}

type adminBatchUpdateResultItem struct {
	VideoID uuid.UUID `json:"video_id"`
	Updated bool      `json:"updated"`
	Message string    `json:"message"`
}

func deleteVideosIndividually(videoIDs []uuid.UUID, deleteFn func(videoID uuid.UUID) error) adminBatchDeleteResult {
	result := adminBatchDeleteResult{
		RequestedCount: len(videoIDs),
		Results:        make([]adminBatchDeleteResultItem, 0, len(videoIDs)),
	}
	for _, videoID := range videoIDs {
		item := adminBatchDeleteResultItem{VideoID: videoID}
		if err := deleteFn(videoID); err != nil {
			item.Message = err.Error()
			result.FailureCount++
		} else {
			item.Deleted = true
			result.SuccessCount++
		}
		result.Results = append(result.Results, item)
	}
	return result
}

func (a *API) deleteVideoResources(ctx context.Context, videoID uuid.UUID, recycleBy *uuid.UUID) error {
	unlock, err := a.repo.LockVideoFiles(ctx, videoID)
	if err != nil {
		return err
	}
	defer unlock()
	video, err := a.repo.GetVideoByID(ctx, videoID)
	if err != nil {
		return err
	}
	subtitles, err := a.repo.ListVideoSubtitles(ctx, videoID)
	if err != nil {
		return err
	}
	if recycleBy != nil {
		if err := a.recycleVideoSource(ctx, *recycleBy, videoID); err != nil {
			return err
		}
		// 115 已明确回收，即使管理端断开也要完成本条视频的清理。
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
	}
	if err := a.repo.DeleteVideoByID(ctx, videoID); err != nil {
		if recycleBy != nil {
			return errors.New("115 文件已移入回收站，未能确认视频删除结果，请刷新后核对")
		}
		return err
	}
	_ = os.Remove(video.OriginalPath)
	_ = os.Remove(video.TranscodedPath)
	_ = os.Remove(video.ThumbnailPath)
	_ = os.Remove(services.SourcePlaybackPathFromMetadata(video.Metadata))
	for _, subtitle := range subtitles {
		if strings.TrimSpace(subtitle.StoredPath) != "" {
			_ = os.Remove(subtitle.StoredPath)
		}
	}
	return nil
}

func (a *API) AdminRetranscodeVideo(c *gin.Context) {
	videoID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid video id")
		return
	}
	a.enqueueAdminTranscode(c, videoID, 0)
}

// AdminRetryTranscode 仅重试指定视频当前仍失败的作业，旧任务保持只读。
func (a *API) AdminRetryTranscode(c *gin.Context) {
	jobID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	var req struct {
		VideoID uuid.UUID `json:"video_id"`
	}
	if err != nil || jobID <= 0 || c.ShouldBindJSON(&req) != nil || req.VideoID == uuid.Nil {
		bad(c, "请指定失败任务和对应的视频")
		return
	}
	a.enqueueAdminTranscode(c, req.VideoID, jobID)
}

func (a *API) enqueueAdminTranscode(c *gin.Context, videoID uuid.UUID, retryID int64) {
	if a.enqueuer == nil {
		response.Error(c, 1014, "队列未配置")
		return
	}
	unlock, lockErr := a.repo.LockVideoFiles(c.Request.Context(), videoID)
	if lockErr != nil {
		response.Error(c, 1093, lockErr.Error())
		return
	}
	defer unlock()
	video, err := a.repo.GetVideoByID(c.Request.Context(), videoID)
	if err != nil {
		response.Error(c, 1011, err.Error())
		return
	}
	if video.Type == "episode" {
		bad(c, "电视剧分集仅支持在剧库中维护")
		return
	}
	if services.SourcePlaybackPathFromMetadata(video.Metadata) != "" {
		response.Error(c, 1012, "当前视频保留了杜比视界原始播放源，禁止重转码")
		return
	}
	if video.Status == "pending_delete" {
		bad(c, "待删除短视频只能在待删除页保留或最终删除")
		return
	}
	inputPath, inputSource := selectRetranscodeInputPath(video)
	if inputPath == "" {
		response.Error(c, 1071, "未找到可用于重转码的源文件（原始文件与转码文件均不存在）")
		return
	}
	if retryID > 0 {
		claimed, err := a.repo.ClaimFailedTranscode(c.Request.Context(), videoID, retryID)
		if err != nil {
			response.Error(c, 1013, "核对任务失败，请刷新后查看")
			return
		}
		if !claimed {
			response.Error(c, 1013, "任务或视频状态已变化，请刷新后核对最新任务")
			return
		}
	} else if err := a.repo.UpdateVideoStatus(c.Request.Context(), videoID, "uploaded"); err != nil {
		response.Error(c, 1013, err.Error())
		return
	}

	payload := queue.TranscodePayload{
		VideoID:      videoID.String(),
		InputPath:    inputPath,
		OutputDir:    filepath.Join(a.storageRoot, "videos"),
		TargetFormat: "mp4",
	}
	if err := a.enqueuer.EnqueueTranscode(payload); err != nil {
		recovery, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 5*time.Second)
		defer cancel()
		if restore := a.repo.UpdateVideoStatus(recovery, videoID, video.Status); restore != nil {
			err = errors.Join(err, restore)
		}
		response.Error(c, 1014, err.Error())
		return
	}
	ok(c, gin.H{"enqueued": true, "video_id": videoID, "input_source": inputSource})
}

func (a *API) AdminUsers(c *gin.Context) {
	page := parsePage(c.Query("page"), 1)
	pageSize := parsePageSize(c.Query("page_size"), 20)
	items, total, err := a.repo.AdminListUsers(c.Request.Context(), page, pageSize)
	if err != nil {
		response.Error(c, 1015, err.Error())
		return
	}
	ok(c, gin.H{
		"items":       items,
		"total_count": total,
		"page":        page,
		"page_size":   pageSize,
	})
}

func (a *API) AdminActors(c *gin.Context) {
	page := parsePage(c.Query("page"), 1)
	pageSize := parsePageSize(c.Query("page_size"), 20)
	keyword := c.Query("q")
	var active *bool
	if raw := strings.TrimSpace(c.Query("active")); raw != "" {
		switch strings.ToLower(raw) {
		case "1", "true":
			v := true
			active = &v
		case "0", "false":
			v := false
			active = &v
		default:
			bad(c, "active 参数只能是 1 或 0")
			return
		}
	}

	items, total, err := a.repo.ListActors(c.Request.Context(), keyword, active, page, pageSize)
	if err != nil {
		response.Error(c, 1024, err.Error())
		return
	}
	ok(c, gin.H{
		"items":       items,
		"total_count": total,
		"page":        page,
		"page_size":   pageSize,
	})
}

func (a *API) AdminCollections(c *gin.Context) {
	page := parsePage(c.Query("page"), 1)
	pageSize := parsePageSize(c.Query("page_size"), 20)
	keyword := c.Query("q")
	var active *bool
	if raw := strings.TrimSpace(c.Query("active")); raw != "" {
		switch strings.ToLower(raw) {
		case "1", "true":
			v := true
			active = &v
		case "0", "false":
			v := false
			active = &v
		default:
			bad(c, "active 参数只能是 1 或 0")
			return
		}
	}

	items, total, err := a.repo.ListCollections(c.Request.Context(), keyword, active, page, pageSize)
	if err != nil {
		response.Error(c, 1029, err.Error())
		return
	}
	ok(c, gin.H{
		"items":       items,
		"total_count": total,
		"page":        page,
		"page_size":   pageSize,
	})
}

func (a *API) AdminCreateCollection(c *gin.Context) {
	var req models.AdminCollectionInput
	if err := c.ShouldBindJSON(&req); err != nil {
		bad(c, "invalid payload")
		return
	}
	item, err := a.repo.CreateCollection(c.Request.Context(), req)
	if err != nil {
		if repository.IsUniqueViolation(err) {
			response.Error(c, 1030, "合集名称已存在")
			return
		}
		response.Error(c, 1030, err.Error())
		return
	}
	ok(c, item)
}

func (a *API) AdminUpdateCollection(c *gin.Context) {
	collectionID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "合集ID格式错误")
		return
	}
	var req models.AdminCollectionInput
	if err := c.ShouldBindJSON(&req); err != nil {
		bad(c, "invalid payload")
		return
	}
	item, err := a.repo.UpdateCollection(c.Request.Context(), collectionID, req)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(c, 404, "合集不存在")
			return
		}
		if repository.IsUniqueViolation(err) {
			response.Error(c, 1031, "合集名称已存在")
			return
		}
		response.Error(c, 1031, err.Error())
		return
	}
	ok(c, item)
}

func (a *API) AdminDeleteCollection(c *gin.Context) {
	collectionID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "合集ID格式错误")
		return
	}
	detached, err := a.repo.DeleteCollection(c.Request.Context(), collectionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(c, 404, "合集不存在")
			return
		}
		response.Error(c, 1032, err.Error())
		return
	}
	ok(c, gin.H{
		"deleted":         true,
		"collection_id":   collectionID,
		"detached_videos": detached,
	})
}

func (a *API) AdminCreateActor(c *gin.Context) {
	var req models.AdminActorInput
	if err := c.ShouldBindJSON(&req); err != nil {
		bad(c, "invalid payload")
		return
	}
	actor, err := a.repo.CreateActor(c.Request.Context(), req)
	if err != nil {
		if repository.IsUniqueViolation(err) {
			payload := gin.H{
				"existing_actor_name": strings.TrimSpace(req.Name),
				"reason":              "duplicate_name",
			}
			if existing, lookupErr := a.repo.GetActorByName(c.Request.Context(), req.Name); lookupErr == nil {
				payload["existing_actor_id"] = existing.ID
				payload["existing_actor"] = existing
				payload["existing_actor_name"] = existing.Name
			}
			response.JSON(c, 1025, "演员名称已存在", payload)
			return
		}
		response.Error(c, 1028, err.Error())
		return
	}
	ok(c, actor)
}

func (a *API) AdminUpdateActor(c *gin.Context) {
	actorID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "演员ID格式错误")
		return
	}

	var req models.AdminActorInput
	if err := c.ShouldBindJSON(&req); err != nil {
		bad(c, "invalid payload")
		return
	}

	actor, err := a.repo.UpdateActor(c.Request.Context(), actorID, req)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(c, 404, "演员不存在")
			return
		}
		if repository.IsUniqueViolation(err) {
			response.Error(c, 1026, "演员名称已存在")
			return
		}
		response.Error(c, 1026, err.Error())
		return
	}
	ok(c, actor)
}

func (a *API) AdminUpdateUserRole(c *gin.Context) {
	userID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid user id")
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		bad(c, "invalid payload")
		return
	}
	req.Role = strings.ToLower(strings.TrimSpace(req.Role))
	if req.Role != "user" && req.Role != "admin" {
		bad(c, "role must be user or admin")
		return
	}
	callerID, found := middleware.UserIDFromContext(c)
	if found && callerID == userID && req.Role != "admin" {
		response.Error(c, 1016, "cannot downgrade current admin account")
		return
	}
	if err := a.repo.AdminUpdateUserRole(c.Request.Context(), userID, req.Role); err != nil {
		response.Error(c, 1017, err.Error())
		return
	}
	ok(c, gin.H{"updated": true})
}

func (a *API) AdminCreateUser(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		bad(c, "invalid payload")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.Role = strings.ToLower(strings.TrimSpace(req.Role))
	if req.Username == "" || req.Email == "" || len(req.Password) < 6 {
		bad(c, "username/email required and password length must be >= 6")
		return
	}
	if req.Role == "" {
		req.Role = "user"
	}
	if req.Role != "user" && req.Role != "admin" {
		bad(c, "role must be user or admin")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		response.Error(c, 1000, "failed to hash password")
		return
	}

	user := models.User{
		ID:           uuid.New(),
		Username:     req.Username,
		Email:        req.Email,
		PasswordHash: string(hash),
		Role:         req.Role,
	}
	if err := a.repo.CreateUser(c.Request.Context(), user); err != nil {
		if repository.IsUniqueViolation(err) {
			response.Error(c, 1001, "username or email already exists")
			return
		}
		response.Error(c, 1002, err.Error())
		return
	}

	ok(c, gin.H{"user_id": user.ID})
}

func (a *API) AdminTasks(c *gin.Context) {
	const (
		staleTaskStartedThreshold  = 15 * time.Minute
		staleTaskProgressThreshold = 5 * time.Minute
		staleTaskHealLimit         = 20
		staleTaskHealReason        = "转码任务长时间无进度，系统已自动标记失败"
	)
	now := time.Now()
	healed, healErr := a.repo.HealStaleRunningTranscodingJobs(
		c.Request.Context(),
		now.Add(-staleTaskStartedThreshold),
		now.Add(-staleTaskProgressThreshold),
		staleTaskHealLimit,
		staleTaskHealReason,
	)
	if healErr != nil {
		a.logger.Warn("heal stale running transcode jobs failed", "error", healErr)
	} else if healed > 0 {
		a.logger.Info("healed stale running transcode jobs", "count", healed)
	}

	status := strings.TrimSpace(c.Query("status"))
	page := parsePage(c.Query("page"), 1)
	pageSize := parsePageSize(c.Query("page_size"), 20)
	videoID := strings.TrimSpace(c.Query("video_id"))
	if videoID != "" {
		id, valid := parseUUID(videoID)
		if !valid {
			bad(c, "视频 ID 格式错误")
			return
		}
		videoID = id.String()
	}
	items, total, err := a.repo.AdminListTranscodingTasks(c.Request.Context(), status, videoID, page, pageSize)
	if err != nil {
		response.Error(c, 1018, err.Error())
		return
	}
	summary, err := a.repo.AdminTranscodeFailures(c.Request.Context(), videoID)
	if err != nil {
		response.Error(c, 1018, err.Error())
		return
	}
	ok(c, gin.H{
		"failure_summary": summary,
		"items":           items,
		"total_count":     total,
		"page":            page,
		"page_size":       pageSize,
	})
}

func (a *API) AdminStartOrphanFileScan(c *gin.Context) {
	if a.orphanFileScanRepo == nil {
		response.Error(c, 1068, "数据库未配置")
		return
	}
	if a.enqueuer == nil {
		response.Error(c, 1068, "队列未配置")
		return
	}

	prev, err := a.orphanFileScanRepo.BeginOrphanFileScan(c.Request.Context())
	if err != nil {
		if errors.Is(err, repository.ErrOrphanFileScanRunning) {
			response.Error(c, 1068, "已有孤儿文件扫描任务正在进行")
			return
		}
		response.Error(c, 1068, err.Error())
		return
	}

	if err := a.enqueuer.EnqueueOrphanFileScan(); err != nil {
		if restoreErr := a.orphanFileScanRepo.RestoreOrphanFileScan(c.Request.Context(), prev); restoreErr != nil {
			a.logger.Warn("restore orphan file scan after enqueue failure failed", "error", restoreErr)
		}
		response.Error(c, 1069, err.Error())
		return
	}

	ok(c, gin.H{
		"status": "pending",
	})
}

func (a *API) AdminLatestOrphanFileScan(c *gin.Context) {
	if a.orphanFileScanRepo == nil {
		response.Error(c, 1069, "数据库未配置")
		return
	}
	scan, err := a.orphanFileScanRepo.GetOrphanFileScan(c.Request.Context())
	if err != nil {
		response.Error(c, 1069, err.Error())
		return
	}
	ok(c, scan)
}

func (a *API) AdminDeleteLatestOrphanFileScan(c *gin.Context) {
	if a.orphanFileScanRepo == nil {
		response.Error(c, 1070, "数据库未配置")
		return
	}
	scan, err := a.orphanFileScanRepo.GetOrphanFileScan(c.Request.Context())
	if err != nil {
		response.Error(c, 1070, err.Error())
		return
	}
	if scan.Status != "completed" {
		response.Error(c, 1070, "仅可处理已完成且未清理的扫描，请刷新后核对")
		return
	}

	revision, err := time.Parse(time.RFC3339Nano, c.Query("revision"))
	if err != nil || !revision.Equal(scan.UpdatedAt) || int64(len(scan.Items)) != scan.OrphanFiles {
		response.Error(c, 1070, "扫描结果已变化或不完整，未执行删除，请刷新后重新核对")
		return
	}
	items := scan.Items
	// The scan is a snapshot: a rotation may have published one of these files since then.
	if a.repo != nil {
		refs, err := a.repo.CollectReferencedFilePaths(c.Request.Context(), a.storageRoot)
		if err != nil {
			response.Error(c, 1070, "重新核对文件引用失败，未执行删除")
			return
		}
		items = unreferencedOrphanItems(items, refs)
	}
	deletedCount, deleteErr := a.orphanFileScanRepo.DeleteOrphanFileScanFiles(c.Request.Context(), revision, func() (int64, error) {
		return deleteOrphanFileScanItems(items)
	})
	if deleteErr != nil {
		if deletedCount > 0 {
			response.Error(c, 1070, fmt.Sprintf("已删除 %d 个文件，未能完成清理或保存结果，请重新扫描核对", deletedCount))
			return
		}
		response.Error(c, 1070, deleteErr.Error())
		return
	}

	scan.Status = "deleted"
	scan.DeletedFiles = deletedCount
	ok(c, scan)
}

func unreferencedOrphanItems(items []models.AdminOrphanFileScanItem, refs map[string]struct{}) []models.AdminOrphanFileScanItem {
	result := make([]models.AdminOrphanFileScanItem, 0, len(items))
	for _, item := range items {
		if _, used := refs[filepath.Clean(strings.TrimSpace(item.FilePath))]; !used {
			result = append(result, item)
		}
	}
	return result
}

func deleteOrphanFileScanItems(items []models.AdminOrphanFileScanItem) (int64, error) {
	var deletedCount int64
	for _, item := range items {
		path := strings.TrimSpace(item.FilePath)
		if path == "" {
			continue
		}
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return deletedCount, err
		}
		// PostgreSQL 的时间戳精度为微秒，扫描后被替换的文件留待下次盘点。
		if !info.Mode().IsRegular() || info.Size() != item.SizeBytes || info.ModTime().UnixMicro() != item.ModTime.UnixMicro() {
			continue
		}
		if err := os.Remove(path); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return deletedCount, fmt.Errorf("删除孤儿文件失败: %s: %w", path, err)
		}
		deletedCount++
	}
	return deletedCount, nil
}

func (a *API) AdminSystemLogs(c *gin.Context) {
	file, err := os.Open(a.serverLogPath)
	if err != nil {
		if os.IsNotExist(err) {
			if c.Query("download") == "1" {
				c.Header("Content-Disposition", "attachment; filename=server.log")
				c.Header("Content-Type", "text/plain; charset=utf-8")
				c.Status(http.StatusOK)
				return
			}
			ok(c, gin.H{"lines": []string{}, "line_count": 0})
			return
		}
		response.Error(c, 1020, err.Error())
		return
	}
	defer file.Close()

	if c.Query("download") == "1" {
		c.Header("Content-Disposition", "attachment; filename=server.log")
		c.Header("Content-Type", "text/plain; charset=utf-8")
		c.Status(http.StatusOK)
		_, _ = io.Copy(c.Writer, file)
		return
	}

	maxLines := 1000
	if raw := c.Query("lines"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 5000 {
			maxLines = n
		}
	}

	lines, err := tailLines(file, maxLines)
	if err != nil {
		response.Error(c, 1021, err.Error())
		return
	}
	ok(c, gin.H{"lines": lines, "line_count": len(lines)})
}

func tailLines(f *os.File, n int) ([]string, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	scanner := bufio.NewScanner(f)
	lines := make([]string, 0, n)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
		if len(lines) > n {
			lines = lines[1:]
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

func selectRetranscodeInputPath(video models.Video) (inputPath, source string) {
	if path := firstExistingFile(video.OriginalPath); path != "" {
		return path, "original"
	}
	if path := firstExistingFile(video.TranscodedPath); path != "" {
		return path, "transcoded"
	}
	return "", ""
}

func firstExistingFile(path string) string {
	cleanPath := strings.TrimSpace(path)
	if cleanPath == "" {
		return ""
	}
	info, err := os.Stat(cleanPath)
	if err != nil || info.IsDir() {
		return ""
	}
	return cleanPath
}

func parseUUIDStrings(raw []string) ([]uuid.UUID, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]uuid.UUID, 0, len(raw))
	seen := map[uuid.UUID]struct{}{}
	for _, item := range raw {
		v := strings.TrimSpace(item)
		if v == "" {
			continue
		}
		id, err := uuid.Parse(v)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

func validateAdminVideoTypeMigration(currentType, targetType string) (bool, string) {
	if currentType != "short" {
		return false, "仅支持将短视频改为电影/AV"
	}
	if targetType != "movie" && targetType != "av" {
		return false, "type 仅支持 movie、av"
	}
	return true, ""
}
