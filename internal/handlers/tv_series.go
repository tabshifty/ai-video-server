package handlers

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/middleware"
	"video-server/internal/repository"
	"video-server/internal/response"
)

func seriesError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrSeriesConflict):
		response.Error(c, 409, err.Error())
	case errors.Is(err, pgx.ErrNoRows):
		response.Error(c, 404, "找不到这部电视剧，请刷新后重试")
	default:
		response.Error(c, 500, "剧库操作失败，请检查关联状态并重试")
	}
}

func (a *API) adminSeriesList(c *gin.Context) {
	items, err := a.repo.SeriesList(c.Request.Context(), true)
	if err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"items": items})
}

func (a *API) adminCreateSeries(c *gin.Context) {
	var in repository.SeriesInfo
	if c.ShouldBindJSON(&in) != nil || in.ID == uuid.Nil {
		bad(c, "请填写剧名和有效的年份")
		return
	}
	if err := a.repo.CreateSeries(c.Request.Context(), in); err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"id": in.ID})
}

func (a *API) adminSeriesDetail(c *gin.Context) {
	id, valid := parseUUID(c.Param("id"))
	if !valid {
		bad(c, "电视剧编号无效")
		return
	}
	s, err := a.repo.SeriesDetail(c.Request.Context(), id)
	if err != nil {
		seriesError(c, err)
		return
	}
	ok(c, s)
}

func (a *API) adminTVSkip(c *gin.Context) {
	id, valid := parseUUID(c.Param("id"))
	season, err := strconv.Atoi(c.Query("season"))
	if !valid || err != nil || season < 1 || season > 999 {
		bad(c, "请选择有效的电视剧和季号")
		return
	}
	out, err := a.repo.TVSkipStatus(c.Request.Context(), id, season)
	if err != nil {
		seriesError(c, err)
		return
	}
	ok(c, out)
}

func (a *API) adminChangeTVSkip(c *gin.Context) {
	id, valid := parseUUID(c.Param("id"))
	var in repository.TVSkipChange
	if !valid || c.ShouldBindJSON(&in) != nil || in.Season < 1 || in.Season > 999 {
		bad(c, "请检查季号和跳过设置")
		return
	}
	if (in.Action == "enable" || in.Action == "retry") && !a.requireDrive(c) {
		return
	}
	if err := a.repo.ChangeTVSkip(c.Request.Context(), id, in); err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"saved": true})
}

func (a *API) adminSaveEpisode(c *gin.Context) {
	owner, logged := middleware.UserIDFromContext(c)
	if !logged {
		response.Error(c, 401, "请先登录")
		return
	}
	id, valid := parseUUID(c.Param("id"))
	var in struct {
		repository.EpisodeInput
		Token string `json:"token"`
		Empty bool   `json:"empty"`
	}
	if !valid || c.ShouldBindJSON(&in) != nil || in.Empty == (in.Token != "") {
		bad(c, "请选择文件或明确保留空位")
		return
	}
	var file *cloud.DriveFile
	if !in.Empty {
		file = a.checkedEpisodeSource(c, owner, in.Token)
		if file == nil {
			return
		}
	}
	if err := a.repo.SaveEpisode(c.Request.Context(), owner, id, in.EpisodeInput, file); err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"saved": true})
}

func (a *API) checkedEpisodeSource(c *gin.Context, owner uuid.UUID, token string) *cloud.DriveFile {
	if !a.requireDrive(c) {
		return nil
	}
	f, found := a.drive.Selected(owner, token)
	if !found || !f.Valid() {
		bad(c, "文件选择已过期，请重新选择")
		return nil
	}
	if err := a.drive.InspectVideo(c.Request.Context(), &f); err != nil {
		bad(c, "无法核验 115 文件，请检查账号或重新选择")
		return nil
	}
	return &f
}
