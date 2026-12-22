package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"video-server/internal/models"
	"video-server/internal/services"
)

func (a *API) registerMovieScrape(admin *gin.RouterGroup) {
	g := admin.Group("/movie-scrape")
	g.GET("/network", func(c *gin.Context) {
		p, err := a.repo.TMDBPolicy(c.Request.Context())
		if err != nil {
			bad(c, "读取 TMDB 网络配置失败")
			return
		}
		ok(c, p)
	})
	g.PUT("/network", func(c *gin.Context) {
		var p models.AVSitePolicy
		if c.ShouldBindJSON(&p) != nil {
			bad(c, "网络配置格式无效")
			return
		}
		if p.Mode != "proxy" {
			p.Proxy = ""
		}
		if err := services.ValidateTMDBPolicy(p); err != nil {
			bad(c, err.Error())
			return
		}
		if err := a.repo.SetTMDBPolicy(c.Request.Context(), p); err != nil {
			bad(c, "保存网络配置失败")
			return
		}
		ok(c, p)
	})
	g.GET("/check", func(c *gin.Context) {
		msg, err := a.scrapeSvc.CheckTMDB(c.Request.Context())
		if err != nil {
			bad(c, err.Error())
			return
		}
		ok(c, gin.H{"message": msg})
	})
	g.GET("/poster", func(c *gin.Context) {
		mime, b, err := a.scrapeSvc.MoviePreviewImage(c.Request.Context(), c.Query("path"))
		if err != nil {
			c.Status(http.StatusBadGateway)
			return
		}
		c.Header("Cache-Control", "private, max-age=3600")
		c.Data(http.StatusOK, mime, b)
	})
	g.GET("/reviews", func(c *gin.Context) {
		rows, err := a.repo.MovieReviews(c.Request.Context())
		if err != nil {
			bad(c, "读取电影任务失败")
			return
		}
		ok(c, rows)
	})
	g.POST("/retry/:id", func(c *gin.Context) {
		id, valid := parseUUID(c.Param("id"))
		if !valid || a.repo.RetryMovieJob(c.Request.Context(), id) != nil {
			bad(c, "无法重试，请刷新任务")
			return
		}
		ok(c, gin.H{"queued": true})
	})
	g.POST("/missing", func(c *gin.Context) {
		n, err := a.repo.QueueMissingMovies(c.Request.Context())
		if err != nil {
			bad(c, "补刮入队失败")
			return
		}
		ok(c, gin.H{"count": n})
	})
}
