package handlers

import (
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/repository"
	"video-server/internal/response"
)

func (a *API) adminTVSkipGuard(c *gin.Context) {
	out, err := a.repo.TVSkipGuard(c.Request.Context())
	if err != nil {
		seriesError(c, err)
		return
	}
	ok(c, out)
}

func (a *API) saveTVSkipGuard(c *gin.Context) {
	var in struct {
		DailyGB         int   `json:"daily_gb"`
		DailyEpisodes   int   `json:"daily_episodes"`
		Mbps            int   `json:"mbps"`
		IntervalMinutes int   `json:"interval_minutes"`
		PausePlaying    *bool `json:"pause_playing"`
		PreferLocal     *bool `json:"prefer_local"`
	}
	if c.ShouldBindJSON(&in) != nil || in.PausePlaying == nil || in.PreferLocal == nil {
		bad(c, "请完整填写分析保护设置")
		return
	}
	cfg := repository.TVSkipConfig{DailyGB: in.DailyGB, DailyEpisodes: in.DailyEpisodes, Mbps: in.Mbps, IntervalMinutes: in.IntervalMinutes, PausePlaying: *in.PausePlaying, PreferLocal: *in.PreferLocal}
	if !cfg.Valid() {
		bad(c, "请检查流量、集数、带宽和间隔的取值范围")
		return
	}
	if err := a.repo.SaveTVSkipConfig(c.Request.Context(), cfg); err != nil {
		seriesError(c, err)
		return
	}
	a.adminTVSkipGuard(c)
}

func (a *API) resumeTVSkip(c *gin.Context) {
	var in struct {
		RiskID uuid.UUID `json:"risk_id"`
	}
	if c.ShouldBindJSON(&in) != nil || in.RiskID == uuid.Nil {
		bad(c, "请先确认需要解除的保护")
		return
	}
	if err := a.repo.ResumeTVSkip(c.Request.Context(), in.RiskID); err != nil {
		if errors.Is(err, repository.ErrSeriesConflict) {
			response.Error(c, 409, "保护状态已变化，请刷新后重新确认")
			return
		}
		seriesError(c, err)
		return
	}
	a.adminTVSkipGuard(c)
}

func (a *API) tvPlaybackHeartbeat(c *gin.Context) {
	if err := a.repo.TouchTVPlayback(c.Request.Context()); err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"saved": true})
}
