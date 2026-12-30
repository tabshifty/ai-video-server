package handlers

import (
	"strings"

	"github.com/gin-gonic/gin"

	"video-server/internal/cloud"
	"video-server/internal/middleware"
	"video-server/internal/repository"
	"video-server/internal/response"
)

func (a *API) registerTVMetadata(v1, admin *gin.RouterGroup) {
	v1.GET("/tv/art/:filename", a.tvArtwork)
	admin.GET("/tv/metadata", a.searchTVMetadata)
	series := admin.Group("/tv/series/:id")
	series.POST("/scrape", a.scrapeTVMetadata)
	series.PUT("", a.editTVSeries)
	series.PUT("/watch-interval", a.editTVWatchInterval)
	series.DELETE("", a.deleteTVSeries)
	series.PUT("/seasons", a.editTVSeasonEnd)
	series.PUT("/episodes/:episode", a.editTVEpisode)
}

func (a *API) editTVWatchInterval(c *gin.Context) {
	id, valid := parseUUID(c.Param("id"))
	var in struct {
		Revision int `json:"revision" binding:"min=1"`
		Minutes  int `json:"watch_interval_minutes" binding:"min=30,max=10080"`
	}
	if !valid || c.ShouldBindJSON(&in) != nil {
		bad(c, "追更间隔须为 30 分钟至 7 天之间的整数分钟")
		return
	}
	if err := a.repo.SetTVWatchInterval(c.Request.Context(), id, in.Revision, in.Minutes); err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"saved": true})
}

func (a *API) tvArtwork(c *gin.Context) {
	if a.scrapeSvc == nil {
		c.Status(404)
		return
	}
	p, err := a.scrapeSvc.TVArtwork(c.Request.Context(), c.Param("filename"), a.repo)
	if err != nil {
		c.Status(404)
		return
	}
	c.Header("Cache-Control", "public, max-age=86400")
	c.Header("X-Content-Type-Options", "nosniff")
	c.File(p)
}

func (a *API) searchTVMetadata(c *gin.Context) {
	var in struct {
		Title  string `form:"title" binding:"max=150"`
		Year   int    `form:"year" binding:"min=0,max=9999"`
		TMDBID int    `form:"tmdb_id" binding:"min=0,max=2147483647"`
	}
	if c.ShouldBindQuery(&in) != nil || (in.TMDBID == 0 && strings.TrimSpace(in.Title) == "") {
		bad(c, "请填写剧名或 TMDB 电视剧编号")
		return
	}
	if a.scrapeSvc == nil {
		bad(c, "资料服务未配置，可先手工建剧")
		return
	}
	ctx := c.Request.Context()
	items, err := a.scrapeSvc.SearchTVMetadata(ctx, in.Title, in.Year, in.TMDBID)
	if err != nil {
		bad(c, "查询失败，请检查 TMDB 编号、密钥和网络，或先手工建剧")
		return
	}
	ids := make([]int, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.TMDBID)
	}
	links, err := a.repo.LinkedSeries(ctx, ids)
	if err != nil {
		seriesError(c, err)
		return
	}
	for i, item := range items {
		if id, found := links[item.TMDBID]; found {
			items[i].SeriesID = &id
		}
	}
	ok(c, gin.H{"items": items})
}

func (a *API) scrapeTVMetadata(c *gin.Context) {
	var in struct {
		Revision    int  `json:"revision" binding:"min=1"`
		TMDBID      int  `json:"tmdb_id" binding:"min=1,max=2147483647"`
		MissingOnly bool `json:"missing_only"`
	}
	id, valid := parseUUID(c.Param("id"))
	if !valid || c.ShouldBindJSON(&in) != nil {
		bad(c, "请刷新剧库并选择有效的 TMDB 电视剧编号")
		return
	}
	if a.scrapeSvc == nil {
		bad(c, "资料服务未配置，已有分集仍可播放")
		return
	}
	ctx := c.Request.Context()
	current, err := a.repo.SeriesDetail(ctx, id)
	if err != nil {
		seriesError(c, err)
		return
	}
	if in.Revision != current.Revision {
		seriesError(c, repository.ErrSeriesConflict)
		return
	}
	links, err := a.repo.LinkedSeries(ctx, []int{in.TMDBID})
	if err != nil {
		seriesError(c, err)
		return
	}
	if existing, found := links[in.TMDBID]; found && existing != id {
		response.JSON(c, 409, "该编号已匹配其他剧，请从原剧补集", gin.H{"series_id": existing})
		return
	}
	d, err := a.scrapeSvc.FetchTVMetadata(ctx, current, in.TMDBID, in.MissingOnly)
	if err != nil {
		bad(c, "资料暂不可用，请检查 TMDB 编号、密钥和网络，已有分集保留")
		return
	}
	if err = a.repo.SaveTVMetadata(ctx, d); err != nil {
		seriesError(c, err)
		return
	}
	saved, err := a.repo.SeriesDetail(ctx, id)
	if err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"warnings": saved.Warnings})
}

func (a *API) editTVSeries(c *gin.Context) {
	id, valid := parseUUID(c.Param("id"))
	var in repository.SeriesInfo
	if !valid || c.ShouldBindJSON(&in) != nil {
		bad(c, "请检查剧名、年份和海报")
		return
	}
	in.ID = id
	if err := a.repo.EditSeries(c.Request.Context(), in); err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"saved": true})
}

func (a *API) deleteTVSeries(c *gin.Context) {
	id, valid := parseUUID(c.Param("id"))
	var in struct {
		Revision int `json:"revision" binding:"min=1"`
	}
	if !valid || c.ShouldBindJSON(&in) != nil {
		bad(c, "请刷新后确认删除")
		return
	}
	if err := a.repo.DeleteSeries(c.Request.Context(), id, in.Revision); err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"deleted": true})
}

func (a *API) editTVSeasonEnd(c *gin.Context) {
	id, valid := parseUUID(c.Param("id"))
	var in struct {
		Revision  int   `json:"revision" binding:"min=1"`
		Season    int   `json:"season" binding:"min=1,max=999"`
		Completed *bool `json:"completed" binding:"required"`
	}
	if !valid || c.ShouldBindJSON(&in) != nil {
		bad(c, "请选择季并确认是否季终")
		return
	}
	if err := a.repo.SetSeasonEnd(c.Request.Context(), id, in.Revision, in.Season, *in.Completed); err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"saved": true})
}

func (a *API) editTVEpisode(c *gin.Context) {
	id, valid := parseUUID(c.Param("id"))
	episode, found := parseUUID(c.Param("episode"))
	var in struct {
		repository.EpisodeRepair
		Token string `json:"token"`
	}
	if !valid || !found || c.ShouldBindJSON(&in) != nil || (in.Action == "replace") != (in.Token != "") {
		bad(c, "请检查分集与换绑文件")
		return
	}
	var file *cloud.DriveFile
	if in.Action == "replace" {
		owner, logged := middleware.UserIDFromContext(c)
		if !logged {
			response.Error(c, 401, "请先登录")
			return
		}
		file = a.checkedEpisodeSource(c, owner, in.Token)
		if file == nil {
			return
		}
	}
	if err := a.repo.RepairEpisode(c.Request.Context(), id, episode, in.EpisodeRepair, file); err != nil {
		seriesError(c, err)
		return
	}
	ok(c, gin.H{"saved": true})
}
