package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/middleware"
	"video-server/internal/queue"
	"video-server/internal/repository"
	"video-server/internal/response"
	"video-server/internal/services"
)

func (a *API) UploadInit(c *gin.Context) {
	userID, okUser := middleware.UserIDFromContext(c)
	if !okUser {
		response.Error(c, 401, "unauthorized")
		return
	}
	role, okRole := middleware.RoleFromContext(c)
	if !okRole {
		response.Error(c, 401, "unauthorized")
		return
	}

	var req struct {
		Filename          string   `json:"filename"`
		FileSize          int64    `json:"file_size"`
		ChunkSize         int64    `json:"chunk_size"`
		TotalChunks       int      `json:"total_chunks"`
		Hash              string   `json:"hash"`
		Type              string   `json:"type"`
		Title             string   `json:"title"`
		Description       string   `json:"description"`
		Tags              []string `json:"tags"`
		ActorIDs          []string `json:"actor_ids"`
		ActorNames        []string `json:"actor_names"`
		ImageCollectionID string   `json:"image_collection_id"`
		SiteCategory      string   `json:"site_category"`
		CollectionIDs     []string `json:"collection_ids"`
		DramaID           string   `json:"drama_id"`
		EpisodeNo         int      `json:"episode_no"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		bad(c, "invalid payload")
		return
	}
	req.Type = strings.ToLower(strings.TrimSpace(req.Type))
	if req.Type != "short" && req.Type != "movie" && req.Type != "av" && req.Type != "drama" {
		bad(c, "type must be one of: short, movie, av, drama")
		return
	}
	if role != "admin" && req.Type != "short" {
		response.Error(c, 403, "insufficient role for video type")
		return
	}

	var dramaID uuid.UUID
	if req.Type == "drama" {
		parsed, parseErr := uuid.Parse(strings.TrimSpace(req.DramaID))
		if parseErr != nil {
			bad(c, "短剧ID无效")
			return
		}
		if req.EpisodeNo <= 0 || req.EpisodeNo > 9999 {
			bad(c, "短剧集号必须在 1 到 9999 之间")
			return
		}
		if _, err := a.repo.GetDrama(c.Request.Context(), parsed); err != nil {
			if errors.Is(err, repository.ErrDramaNotFound) {
				bad(c, "短剧不存在")
				return
			}
			response.Error(c, 2001, err.Error())
			return
		}
		if len(req.CollectionIDs) > 0 {
			bad(c, "短剧集不能加入短视频合集")
			return
		}
		if strings.TrimSpace(req.ImageCollectionID) != "" {
			bad(c, "短剧集不能关联图片图集")
			return
		}
		dramaID = parsed
	} else if strings.TrimSpace(req.DramaID) != "" || req.EpisodeNo != 0 {
		bad(c, "只有短剧集可以指定短剧和集号")
		return
	}
	if !isSHA256Hex(req.Hash) {
		bad(c, "invalid hash")
		return
	}
	if req.FileSize <= 0 || req.ChunkSize <= 0 || req.TotalChunks <= 0 {
		bad(c, "invalid chunk payload")
		return
	}
	if a.maxVideoSize > 0 && req.FileSize > a.maxVideoSize {
		bad(c, "file size exceeds limit")
		return
	}
	normalizedActorIDs, err := normalizeActorIDStrings(req.ActorIDs)
	if err != nil {
		bad(c, "演员ID格式错误")
		return
	}
	normalizedActorNames := normalizeActorNames(req.ActorNames)
	imageCollectionID, err := parseUploadImageCollectionID(req.ImageCollectionID)
	if err != nil {
		bad(c, "图片图集ID格式错误")
		return
	}
	normalizedCollectionIDs, err := normalizeCollectionIDStrings(req.CollectionIDs)
	if err != nil {
		bad(c, "合集ID格式错误")
		return
	}
	if err := validateCollectionStringsForType(req.Type, normalizedCollectionIDs); err != nil {
		bad(c, "仅短视频支持合集")
		return
	}

	imageCollectionIDRaw := ""
	if imageCollectionID != nil {
		imageCollectionIDRaw = imageCollectionID.String()
	}
	if len(normalizedCollectionIDs) > 0 || imageCollectionID != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
		defer cancel()
		release, err := a.repo.LockCollectionReferenceFiles(ctx)
		if err != nil {
			response.Error(c, 2001, err.Error())
			return
		}
		defer release()
		ids := make([]uuid.UUID, 0, len(normalizedCollectionIDs))
		for _, raw := range normalizedCollectionIDs {
			ids = append(ids, uuid.MustParse(raw))
		}
		if _, err = a.repo.ResolveCollectionIDs(ctx, ids); err != nil {
			bad(c, "视频合集不存在，请刷新后重新选择")
			return
		}
		if imageCollectionID != nil {
			if _, err = a.repo.ResolveVideoImageCollectionID(ctx, []uuid.UUID{*imageCollectionID}); err != nil {
				bad(c, "图片合集不存在，请刷新后重新选择")
				return
			}
		}
	}

	session, err := a.chunkUpload.Init(
		c.Request.Context(),
		userID,
		req.Filename,
		req.FileSize,
		req.ChunkSize,
		req.TotalChunks,
		req.Hash,
		req.Type,
		req.Title,
		req.Description,
		req.Tags,
		normalizedActorIDs,
		normalizedActorNames,
		imageCollectionIDRaw,
		req.SiteCategory,
		normalizedCollectionIDs,
	)
	if err != nil {
		response.Error(c, 2001, err.Error())
		return
	}
	if req.Type == "drama" {
		if _, err := a.chunkUpload.Annotate(session.ID, map[string]any{
			"drama_id":   dramaID.String(),
			"episode_no": req.EpisodeNo,
		}); err != nil {
			_ = a.chunkUpload.Abort(session.ID)
			response.Error(c, 2001, err.Error())
			return
		}
	}
	ok(c, gin.H{
		"upload_session_id": session.ID,
		"uploaded_chunks":   []int{},
		"total_chunks":      session.TotalChunks,
	})
}

func (a *API) UploadChunk(c *gin.Context) {
	sessionID := strings.TrimSpace(c.Query("session_id"))
	chunkRaw := strings.TrimSpace(c.Query("chunk_index"))
	chunkIndex, err := strconv.Atoi(chunkRaw)
	if sessionID == "" || err != nil {
		bad(c, "session_id and chunk_index are required")
		return
	}
	session, err := a.chunkUpload.SaveChunk(c.Request.Context(), sessionID, chunkIndex, c.Request.Body)
	if err != nil {
		response.Error(c, 2002, err.Error())
		return
	}
	uploaded := make([]int, 0, len(session.Uploaded))
	for idx := range session.Uploaded {
		uploaded = append(uploaded, idx)
	}
	ok(c, gin.H{
		"upload_session_id": session.ID,
		"uploaded_chunks":   uploaded,
		"total_chunks":      session.TotalChunks,
	})
}

func (a *API) UploadComplete(c *gin.Context) {
	userID, okUser := middleware.UserIDFromContext(c)
	if !okUser {
		response.Error(c, 401, "unauthorized")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		bad(c, "invalid payload")
		return
	}
	session, mergedPath, err := a.chunkUpload.Complete(c.Request.Context(), req.SessionID)
	if err != nil {
		response.Error(c, 2003, err.Error())
		return
	}
	if session.UserID != userID.String() {
		_ = os.Remove(mergedPath)
		response.Error(c, 403, "forbidden")
		return
	}

	actorIDs := make([]uuid.UUID, 0, len(session.ActorIDs))
	for _, rawID := range session.ActorIDs {
		id, parseErr := uuid.Parse(rawID)
		if parseErr != nil {
			_ = os.Remove(mergedPath)
			response.Error(c, 2004, "上传会话中的演员ID无效")
			return
		}
		actorIDs = append(actorIDs, id)
	}
	collectionIDs := make([]uuid.UUID, 0, len(session.CollectionIDs))
	for _, rawID := range session.CollectionIDs {
		id, parseErr := uuid.Parse(rawID)
		if parseErr != nil {
			_ = os.Remove(mergedPath)
			response.Error(c, 2004, "上传会话中的合集ID无效")
			return
		}
		collectionIDs = append(collectionIDs, id)
	}
	imageCollectionID, err := parseUploadImageCollectionID(session.ImageCollectionID)
	if err != nil {
		_ = os.Remove(mergedPath)
		response.Error(c, 2004, "上传会话中的图片图集ID无效")
		return
	}

	var dramaID uuid.UUID
	var dramaEpisodeNo int
	var unlockReplaced func()
	if session.Type == "drama" {
		dramaID, dramaEpisodeNo, err = dramaBindingFromSession(session)
		if err != nil {
			_ = os.Remove(mergedPath)
			_ = a.chunkUpload.Abort(req.SessionID)
			response.Error(c, 2004, err.Error())
			return
		}
		// 替换前先锁住旧集文件，避免与转码/旋转任务同时操作同一目录。
		if oldVideoID, found, lookupErr := a.repo.FindDramaEpisodeVideoID(c.Request.Context(), dramaID, dramaEpisodeNo); lookupErr != nil {
			_ = os.Remove(mergedPath)
			_ = a.chunkUpload.Abort(req.SessionID)
			response.Error(c, 2004, lookupErr.Error())
			return
		} else if found {
			unlock, lockErr := a.repo.LockVideoFiles(c.Request.Context(), oldVideoID)
			if lockErr != nil {
				_ = os.Remove(mergedPath)
				_ = a.chunkUpload.Abort(req.SessionID)
				response.Error(c, 409, "该集正在转码或处理中，请稍后重试")
				return
			}
			unlockReplaced = unlock
		}
	}
	if unlockReplaced != nil {
		defer unlockReplaced()
	}

	result, err := a.uploadSvc.SaveUploadedFile(c.Request.Context(), services.LocalUploadInput{
		UserID:            userID,
		FilePath:          mergedPath,
		Filename:          session.Filename,
		FileSize:          session.FileSize,
		Title:             session.Title,
		Desc:              session.Description,
		Type:              session.Type,
		Tags:              session.Tags,
		ActorIDs:          actorIDs,
		ActorNames:        normalizeActorNames(session.ActorNames),
		CollectionIDs:     collectionIDs,
		ImageCollectionID: imageCollectionID,
		SiteCategory:      session.SiteCategory,
		Hash:              session.Hash,
		DramaID:           dramaID,
		EpisodeNo:         dramaEpisodeNo,
	}, a.maxVideoSize)
	if err != nil {
		_ = os.Remove(mergedPath)
		switch {
		case errors.Is(err, services.ErrHashMismatch):
			bad(c, "hash mismatch")
		case errors.Is(err, services.ErrFileTooLarge):
			bad(c, "file size exceeds limit")
		case errors.Is(err, services.ErrInvalidType):
			bad(c, "invalid type")
		case errors.Is(err, services.ErrHashTypeConflict):
			response.Error(c, 409, "hash exists with another video type")
		case errors.Is(err, services.ErrDramaFileExists):
			response.Error(c, 409, "该文件已在视频库中，短剧集不可重复使用")
		case errors.Is(err, repository.ErrCollectionsOnlyForShort):
			bad(c, "仅短视频支持合集")
		default:
			response.Error(c, 2004, err.Error())
		}
		return
	}

	if result.AlreadyExists {
		_ = os.Remove(mergedPath)
		_ = a.chunkUpload.Abort(req.SessionID)
		ok(c, existingUploadPayload(result))
		return
	}

	// 先入队再绑定集：入队失败时旧集仍完整保留，新视频可直接丢弃。
	if (session.Type == "short" || session.Type == "drama") && result.Enqueue {
		payload := queue.TranscodePayload{
			VideoID:      result.VideoID.String(),
			InputPath:    result.InputPath,
			OutputDir:    result.OutputDir,
			TargetFormat: result.TargetFormat,
		}
		if err := a.enqueuer.EnqueueTranscode(payload); err != nil {
			if session.Type == "drama" {
				_ = a.repo.DeleteVideoByID(c.Request.Context(), result.VideoID)
				a.removeDramaVideoFiles(result.VideoID)
				_ = os.Remove(mergedPath)
				_ = a.chunkUpload.Abort(req.SessionID)
			}
			response.Error(c, 2005, err.Error())
			return
		}
	}

	if session.Type == "drama" {
		title := strings.TrimSpace(session.Title)
		if title == "" {
			title = fmt.Sprintf("第%d集", dramaEpisodeNo)
		}
		oldVideoID, linkErr := a.repo.ReplaceDramaEpisode(c.Request.Context(), dramaID, dramaEpisodeNo, result.VideoID, title)
		if linkErr != nil {
			_ = a.repo.DeleteVideoByID(c.Request.Context(), result.VideoID)
			a.removeDramaVideoFiles(result.VideoID)
			_ = os.Remove(mergedPath)
			_ = a.chunkUpload.Abort(req.SessionID)
			switch {
			case errors.Is(linkErr, repository.ErrDramaNotFound):
				response.Error(c, 404, "短剧不存在")
			case errors.Is(linkErr, repository.ErrDramaEpisodeVideoInvalid):
				response.Error(c, 400, "短剧集视频类型无效")
			default:
				response.Error(c, 2004, "绑定短剧集失败: "+linkErr.Error())
			}
			return
		}
		if oldVideoID != uuid.Nil {
			a.removeDramaVideoFiles(oldVideoID)
		}
	}

	if session.Type == "movie" || session.Type == "av" {
		payload := queue.ScrapePayload{
			VideoID:  result.VideoID.String(),
			FilePath: result.InputPath,
			Filename: session.Filename,
			Type:     session.Type,
		}
		if session.Type == "movie" {
			if err := a.enqueuer.EnqueueScrapeMovie(payload); err != nil {
				response.Error(c, 2006, err.Error())
				return
			}
		} else {
			if err := a.enqueuer.EnqueueScrapeAV(payload); err != nil {
				response.Error(c, 2006, err.Error())
				return
			}
		}
	}
	_ = a.chunkUpload.Abort(req.SessionID)

	respStatus := result.Status
	if session.Type == "movie" || session.Type == "av" {
		respStatus = "scraping"
	}
	c.JSON(http.StatusAccepted, gin.H{
		"code": 0,
		"msg":  "upload accepted",
		"data": gin.H{
			"video_id": result.VideoID,
			"status":   respStatus,
		},
	})
}

func (a *API) UploadAbort(c *gin.Context) {
	sessionID := strings.TrimSpace(c.Param("id"))
	if sessionID == "" {
		bad(c, "invalid session id")
		return
	}
	if err := a.chunkUpload.Abort(sessionID); err != nil && !os.IsNotExist(err) {
		response.Error(c, 2007, err.Error())
		return
	}
	ok(c, gin.H{"aborted": true})
}

func normalizeActorIDStrings(rawIDs []string) ([]string, error) {
	if len(rawIDs) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(rawIDs))
	seen := map[string]struct{}{}
	for _, raw := range rawIDs {
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			return nil, err
		}
		key := id.String()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	return out, nil
}

func normalizeActorNames(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, len(raw))
	seen := map[string]struct{}{}
	for _, item := range raw {
		name := strings.Join(strings.Fields(strings.TrimSpace(item)), " ")
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}
	return out
}

func normalizeCollectionIDStrings(rawIDs []string) ([]string, error) {
	if len(rawIDs) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(rawIDs))
	seen := map[string]struct{}{}
	for _, raw := range rawIDs {
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			return nil, err
		}
		key := id.String()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	return out, nil
}

func validateCollectionStringsForType(typ string, collectionIDs []string) error {
	if len(collectionIDs) == 0 {
		return nil
	}
	if strings.ToLower(strings.TrimSpace(typ)) != "short" {
		return errCollectionsOnlyForShort
	}
	return nil
}

// dramaBindingFromSession reads the drama binding written by UploadInit.
func dramaBindingFromSession(session services.ChunkSession) (uuid.UUID, int, error) {
	rawID, _ := session.Extra["drama_id"].(string)
	dramaID, err := uuid.Parse(strings.TrimSpace(rawID))
	if err != nil {
		return uuid.Nil, 0, errors.New("上传会话缺少有效的短剧ID，请重新上传")
	}
	episodeNo := 0
	switch value := session.Extra["episode_no"].(type) {
	case float64:
		episodeNo = int(value)
	case int:
		episodeNo = value
	case int64:
		episodeNo = int(value)
	}
	if episodeNo <= 0 {
		return uuid.Nil, 0, errors.New("上传会话缺少有效的短剧集号，请重新上传")
	}
	return dramaID, episodeNo, nil
}

// removeDramaVideoFiles removes per-video media and subtitle directories.
func (a *API) removeDramaVideoFiles(videoID uuid.UUID) {
	for _, dir := range []string{
		filepath.Join(a.storageRoot, "videos", videoID.String()),
		filepath.Join(a.storageRoot, "subtitles", videoID.String()),
	} {
		if err := os.RemoveAll(dir); err != nil {
			a.logger.Warn("delete drama video files failed", "video_id", videoID, "dir", dir, "error", err)
		}
	}
}
