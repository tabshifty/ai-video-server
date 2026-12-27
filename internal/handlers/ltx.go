package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/middleware"
	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/response"
	"video-server/internal/services"
)

func (a *API) registerLTX(admin *gin.RouterGroup) {
	g := admin.Group("/ltx", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	})
	a.registerLTXCatalogue(g)
	a.registerLTXDrive(g)
	g.GET("/overview", func(c *gin.Context) {
		out, err := a.repo.LTXOverview(c.Request.Context())
		if err != nil {
			response.Error(c, 500, "读取资源库统计失败")
			return
		}
		ok(c, out)
	})
	g.POST("/recheck", func(c *gin.Context) {
		if err := a.repo.LTXRecheck(c.Request.Context()); err != nil {
			response.Error(c, 500, "暂时无法核对资源")
			return
		}
		ok(c, true)
	})
	g.POST("/settings", func(c *gin.Context) {
		owner, found := middleware.UserIDFromContext(c)
		if !found {
			bad(c, "请核对调度设置")
			return
		}
		previous, err := a.repo.LTXOverview(c.Request.Context())
		if err != nil {
			response.Error(c, 500, "无法读取入库设置")
			return
		}
		// 旧版管理页未提交的等待上限与配额设置沿用已保存的值。
		old := previous.Settings
		settings := models.LTXSettings{WaitMinutes: old.WaitMinutes, DailyLimit: old.DailyLimit,
			MonthlyTotal: old.MonthlyTotal, QuotaPercent: old.QuotaPercent, ReservePercent: old.ReservePercent}
		if c.ShouldBindJSON(&settings) != nil || !settings.ValidQuota() {
			bad(c, "请核对调度设置，等待上限须为 1 至 1440 的整数分钟，分配和预留比例之和不能超过 100%")
			return
		}
		enabling := settings.AutoNew && !previous.Settings.AutoNew || settings.AutoHistory && !previous.Settings.AutoHistory
		if enabling && !a.checkLTXDrive(c) {
			return
		}
		if err := a.repo.SaveLTXSettings(c.Request.Context(), settings, owner); err != nil {
			bad(c, "保存失败，请检查目录与调度范围")
			return
		}
		ok(c, settings)
	})
	g.POST("/resources/:id/action", a.ltxAction)
}

func (a *API) checkLTXDrive(c *gin.Context) bool {
	if !a.requireDrive(c) || !a.requireCloudDownload(c) {
		return false
	}
	ctx := c.Request.Context()
	t, err := a.repo.LTXTarget(ctx)
	if err != nil || t.ID == "" || services.CheckLTXTarget(ctx, a.drive, t) != nil {
		bad(c, "请核对已登录的 115 账号和云盘链接/daily-ltx 目录")
		return false
	}
	return true
}

func (a *API) ltxAction(c *gin.Context) {
	var in models.LTXAction
	owner, found := middleware.UserIDFromContext(c)
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if !found || err != nil || id < 1 || c.ShouldBindJSON(&in) != nil || in.Revision < 1 {
		bad(c, "请等待片库核对完成并刷新资源")
		return
	}
	ctx := c.Request.Context()
	if in.Action == "correct" {
		raw := strings.ToUpper(strings.TrimSpace(in.Code))
		in.Code = services.OriginalAVCode(raw)
		if in.Code == "" || strings.ReplaceAll(raw, "-", "") != strings.ReplaceAll(in.Code, "-", "") {
			bad(c, "请填写唯一有效的番号")
			return
		}
	}
	switch in.Action {
	case "ingest", "retry", "rescan":
		if !a.checkLTXDrive(c) {
			return
		}
	case "bind":
		if !a.requireDrive(c) {
			return
		}
		task, e := a.repo.LTXPreviewTask(ctx, id, in.Revision, in.CandidateID)
		if e != nil {
			response.Error(c, 409, "候选已变化，请刷新后重选")
			return
		}
		f, e := services.VerifyLTXFile(ctx, a.repo, a.drive, task, in.CandidateID)
		if e != nil {
			response.Error(c, 409, "无法核实来源账号、目录或文件，请重新扫描")
			return
		}
		err = a.repo.PublishLTX(ctx, id, uuid.Nil, owner, in, f, services.RecognizeAVCode)
	}
	if in.Action != "bind" {
		err = a.repo.LTXAction(ctx, id, owner, in, services.RecognizeAVCode)
	}
	if errors.Is(err, repository.ErrLTXAction) {
		bad(c, err.Error())
		return
	}
	if err != nil {
		response.Error(c, 409, "操作未完成，请刷新并核对当前任务、资料及来源")
		return
	}
	ok(c, true)
}
