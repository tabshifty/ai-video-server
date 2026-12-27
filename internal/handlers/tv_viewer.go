package handlers

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/middleware"
	"video-server/internal/repository"
	"video-server/internal/response"
)

func (a *API) viewerCatalog(c *gin.Context) {
	user, logged := middleware.UserIDFromContext(c)
	if !logged {
		response.Error(c, 401, "请先登录")
		return
	}
	items, err := a.repo.ViewerCatalog(c.Request.Context(), user)
	if err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"items": items})
}

func viewerTarget(c *gin.Context) (uuid.UUID, uuid.UUID, bool) {
	user, logged := middleware.UserIDFromContext(c)
	if !logged {
		response.Error(c, 401, "请先登录")
		return uuid.Nil, uuid.Nil, false
	}
	id, valid := parseUUID(c.Param("id"))
	if !valid {
		bad(c, "电视剧编号无效")
	}
	return user, id, valid
}

func (a *API) viewerDetail(c *gin.Context) {
	user, id, valid := viewerTarget(c)
	if !valid {
		return
	}
	s, err := a.repo.ViewerDetail(c.Request.Context(), user, id)
	if err != nil {
		seriesError(c, err)
		return
	}
	ok(c, s)
}

func (a *API) viewerFavorite(c *gin.Context) {
	user, id, valid := viewerTarget(c)
	if !valid {
		return
	}
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if c.ShouldBindJSON(&in) != nil || in.Enabled == nil {
		bad(c, "请指定收藏状态")
		return
	}
	if err := a.repo.ViewerFavorite(c.Request.Context(), user, id, *in.Enabled); err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"enabled": *in.Enabled})
}

func (a *API) viewerStart(c *gin.Context) {
	user, id, valid := viewerTarget(c)
	if !valid {
		return
	}
	var in struct {
		Episode  uuid.UUID `json:"episode_id"`
		Video    uuid.UUID `json:"video_id"`
		Revision int       `json:"revision"`
	}
	if c.ShouldBindJSON(&in) != nil || in.Episode == uuid.Nil || in.Video == uuid.Nil {
		bad(c, "请指定可播放的分集")
		return
	}
	session, err := a.repo.ViewerStartAtRevision(c.Request.Context(), user, id, in.Episode, in.Video, in.Revision)
	if err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"session": session})
}

func (a *API) viewerProgress(c *gin.Context) {
	user, id, valid := viewerTarget(c)
	if !valid {
		return
	}
	var in repository.ViewerReport
	if c.ShouldBindJSON(&in) != nil || in.Sequence <= 0 || in.Sequence > 2147483647 || in.Seconds < 0 || in.Duration < 0 || in.Seconds > 2147483647 || in.Duration > 2147483647 {
		bad(c, "进度参数无效")
		return
	}
	if err := a.repo.ViewerProgress(c.Request.Context(), user, id, in); err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"saved": true})
}
