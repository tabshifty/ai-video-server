package handlers

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/middleware"
	"video-server/internal/models"
	"video-server/internal/response"
)

type dramaPlaybackRepository interface {
	ListPlayableDramas(context.Context, int, int) ([]models.PlayableDrama, int, error)
	GetDrama(context.Context, uuid.UUID) (models.Drama, error)
	ListPlayableDramaEpisodes(context.Context, uuid.UUID) ([]models.DramaEpisode, error)
	GetDramaProgress(context.Context, uuid.UUID, uuid.UUID) (*models.DramaProgress, error)
	SaveDramaProgress(context.Context, uuid.UUID, uuid.UUID, models.DramaProgress) error
}

func (a *API) dramaPlayback() dramaPlaybackRepository {
	if a.dramaPlaybackRepo != nil {
		return a.dramaPlaybackRepo
	}
	return a.repo
}

// ListPlayableDramas serves the account-authenticated TV catalog.
func (a *API) ListPlayableDramas(c *gin.Context) {
	if _, valid := middleware.UserIDFromContext(c); !valid {
		response.Error(c, 401, "请先登录")
		return
	}
	page, size := parsePage(c.Query("page"), 1), parsePageSize(c.Query("page_size"), 24)
	items, total, err := a.dramaPlayback().ListPlayableDramas(c.Request.Context(), page, size)
	if err != nil {
		response.Error(c, 1201, "短剧列表加载失败")
		return
	}
	ok(c, gin.H{"items": items, "total": total})
}

// PlayableDramaDetail serves ready episodes and resolves the account's resume target.
func (a *API) PlayableDramaDetail(c *gin.Context) {
	userID, valid := middleware.UserIDFromContext(c)
	if !valid {
		response.Error(c, 401, "请先登录")
		return
	}
	id, valid := parseUUID(c.Param("id"))
	if !valid {
		bad(c, "短剧编号无效")
		return
	}
	d, err := a.dramaPlayback().GetDrama(c.Request.Context(), id)
	if err != nil {
		writeDramaError(c, err)
		return
	}
	episodes, err := a.dramaPlayback().ListPlayableDramaEpisodes(c.Request.Context(), id)
	if err != nil {
		response.Error(c, 1202, "短剧集加载失败")
		return
	}
	ready := make([]models.DramaEpisode, 0, len(episodes))
	for _, e := range episodes {
		if e.Status == "ready" {
			e.ThumbnailURL = episodeThumbnailURL(e)
			ready = append(ready, e)
		}
	}
	progress, err := a.dramaPlayback().GetDramaProgress(c.Request.Context(), userID, id)
	if err != nil {
		response.Error(c, 1202, "续播记录加载失败")
		return
	}
	videoID, seconds := resolveDramaResume(ready, progress)
	ok(c, gin.H{"id": d.ID, "title": d.Title, "episodes": ready, "resume_video_id": videoID, "resume_seconds": seconds})
}

// SaveDramaProgress accepts progress only for the authenticated user's drama episode.
func (a *API) SaveDramaProgress(c *gin.Context) {
	userID, valid := middleware.UserIDFromContext(c)
	if !valid {
		response.Error(c, 401, "请先登录")
		return
	}
	id, valid := parseUUID(c.Param("id"))
	if !valid {
		bad(c, "短剧编号无效")
		return
	}
	var p models.DramaProgress
	if err := c.ShouldBindJSON(&p); err != nil || p.VideoID == uuid.Nil || p.WatchSeconds < 0 || p.WatchSeconds > 86400 {
		bad(c, "观看记录无效")
		return
	}
	if err := a.dramaPlayback().SaveDramaProgress(c.Request.Context(), userID, id, p); err != nil {
		writeDramaError(c, err)
		return
	}
	ok(c, gin.H{"saved": true})
}

func resolveDramaResume(episodes []models.DramaEpisode, p *models.DramaProgress) (uuid.UUID, int) {
	if len(episodes) == 0 {
		return uuid.Nil, 0
	}
	if p != nil {
		for i, e := range episodes {
			if e.VideoID != p.VideoID {
				continue
			}
			if p.Completed {
				if i+1 < len(episodes) {
					return episodes[i+1].VideoID, 0
				}
				break
			}
			seconds := p.WatchSeconds
			if seconds < 0 {
				seconds = 0
			}
			if e.DurationSeconds > 0 && seconds >= e.DurationSeconds {
				seconds = e.DurationSeconds - 1
			}
			return e.VideoID, seconds
		}
	}
	return episodes[0].VideoID, 0
}
