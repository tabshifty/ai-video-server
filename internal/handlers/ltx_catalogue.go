package handlers

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/response"
	"video-server/internal/services"
)

func (a *API) registerLTXCatalogue(g *gin.RouterGroup) {
	g.GET("/sync-settings", a.ltxSyncSettings)
	g.PUT("/sync-settings", a.ltxSyncSettings)
	g.POST("/sync-test", a.ltxSyncSettings)
	g.POST("/sync", a.ltxSync)
	g.GET("/sync-runs", a.ltxSyncRuns)
	g.GET("/resources", a.ltxResources)
	g.GET("/resources/:id", a.ltxResources)
}

func (a *API) ltxSyncSettings(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctx := c.Request.Context()
	prev, err := a.repo.LTXSyncSettings(ctx)
	if err != nil {
		response.Error(c, 500, "读取同步设置失败")
		return
	}
	if c.Request.Method == http.MethodGet {
		ok(c, prev)
		return
	}
	var in services.LTXSettingsInput
	if c.ShouldBindJSON(&in) != nil {
		bad(c, "请核对同步设置")
		return
	}
	if c.Request.Method == http.MethodPost && in.Time == "" {
		in.Time = prev.Time
	}
	cfg, err := services.BuildLTXSettings(prev, in, a.passwordVaultCipher)
	if err != nil {
		bad(c, err.Error())
		return
	}
	if c.Request.Method == http.MethodPost {
		start := time.Now()
		version, err := services.CheckLTXConnection(ctx, cfg, a.passwordVaultCipher)
		if err != nil {
			bad(c, err.Error())
			return
		}
		ok(c, gin.H{"version": version, "elapsed_ms": time.Since(start).Milliseconds()})
		return
	}
	if err = a.repo.SaveLTXSyncSettings(ctx, cfg); err != nil {
		response.Error(c, 500, "保存同步设置失败")
		return
	}
	ok(c, cfg)
}

func (a *API) ltxSync(c *gin.Context) {
	run, err := a.repo.QueueLTXSync(c.Request.Context())
	if err != nil {
		response.Error(c, 500, "无法安排清单同步")
		return
	}
	ok(c, run)
}

func (a *API) ltxSyncRuns(c *gin.Context) {
	page, size := parsePage(c.Query("page"), 1), parsePageSize(c.Query("page_size"), 20)
	if page > 1_000_000 {
		bad(c, "请核对同步记录页码")
		return
	}
	items, total, err := a.repo.LTXSyncRuns(c.Request.Context(), page, size)
	if err != nil {
		response.Error(c, 500, "读取同步记录失败")
		return
	}
	ok(c, gin.H{"items": items, "total_count": total, "page": page, "page_size": size})
}

func (a *API) ltxResources(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctx := c.Request.Context()
	filter := models.LTXCatalogueFilter{
		Page: parsePage(c.Query("page"), 1), PageSize: parsePageSize(c.Query("page_size"), 20),
		Query: c.Query("q"), Scope: c.Query("scope"), Protocol: c.Query("protocol"), State: c.Query("state"), Sort: c.Query("sort"), Order: c.Query("order"),
	}
	if id := c.Param("id"); id != "" {
		value, valid := parseInt64(id)
		if !valid {
			bad(c, "资源编号无效")
			return
		}
		filter = models.LTXCatalogueFilter{ID: value, Page: 1, PageSize: 1}
	}
	items, total, stats, err := a.repo.LTXCatalogue(ctx, filter)
	if errors.Is(err, repository.ErrLTXFilter) {
		bad(c, err.Error())
		return
	}
	if err != nil {
		response.Error(c, 500, "读取 LTX 资源失败")
		return
	}
	if filter.ID > 0 && len(items) == 0 {
		response.Error(c, 404, "资源不存在")
		return
	}
	ids := make([]int64, len(items))
	for i, row := range items {
		ids[i] = row.ID
	}
	workflows, err := a.repo.LTXWorkflows(ctx, ids)
	if err != nil {
		response.Error(c, 500, "读取资源进度失败")
		return
	}
	for i, row := range items {
		w := workflows[row.ID]
		if w != nil && filter.ID == 0 {
			// 单条记录的列表也只保留进度，译文和核实依据在详情按需读取。
			w.Fields, w.Matches, w.Candidates, w.Attempts = nil, nil, nil, nil
			w.ScrapeNote, w.TranslationNote = "", ""
		}
		items[i].Workflow = w
	}
	if filter.ID > 0 {
		ok(c, items[0])
		return
	}
	ok(c, gin.H{"items": items, "total_count": total, "page": filter.Page, "page_size": filter.PageSize, "stats": stats})
}
