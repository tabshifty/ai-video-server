package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/middleware"
	"video-server/internal/response"
	"video-server/internal/services"
)

// registerLTXDrive 由管理端路由的角色中间件统一保护。
func (a *API) registerLTXDrive(g *gin.RouterGroup) {
	g.GET("/target", a.ltxTarget)
	g.POST("/target/check", a.ltxTarget)
	g.POST("/target/save", a.ltxTarget)
	g.POST("/resources/:id/preview", a.ltxPreview)
}

func (a *API) ltxTarget(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctx := c.Request.Context()
	previous, err := a.repo.LTXTarget(ctx)
	if err != nil {
		response.Error(c, 500, "读取 LTX 保存位置失败")
		return
	}
	if c.Request.Method == http.MethodGet {
		ok(c, previous)
		return
	}
	if !a.requireDrive(c) {
		return
	}
	save := strings.HasSuffix(c.FullPath(), "/save")
	var in struct {
		Account string `json:"account"`
		ID      string `json:"id"`
		Create  bool   `json:"create"`
	}
	if save && (c.ShouldBindJSON(&in) != nil || in.Account == "" || in.Create != (in.ID == "")) {
		bad(c, "请先核对 115 目录并确认操作")
		return
	}
	target, err := services.ResolveLTXTarget(ctx, a.drive, in.Account, in.Create)
	if err != nil {
		bad(c, err.Error())
		return
	}
	if target.ID != "" {
		if err = services.CheckLTXTarget(ctx, a.drive, target); err != nil {
			bad(c, err.Error())
			return
		}
	}
	if save {
		if target.ID == "" || !in.Create && target.ID != in.ID {
			response.Error(c, 409, "目标目录已变化，请重新核对")
			return
		}
		if err = a.repo.SaveLTXTarget(ctx, previous, target); err != nil {
			response.Error(c, 409, "未保存目录，请刷新核对")
			return
		}
		previous = target
	}
	matched := target.ID != "" && target == previous
	message := "已找到目标，请确认保存"
	switch {
	case target.ID == "":
		message = "缺少目标目录，确认后将创建"
	case matched:
		message = "已核实当前 115 账号与专用目录"
	case previous.ID != "":
		message = "当前账号或目录与已保存位置不同，请核对后再保存"
	}
	ok(c, gin.H{"account": target.Account, "id": target.ID, "path": target.Path, "missing": target.ID == "", "matched": matched, "message": message})
}

func (a *API) ltxPreview(c *gin.Context) {
	if !a.requireDrive(c) {
		return
	}
	c.Header("Cache-Control", "no-store")
	ctx := c.Request.Context()
	owner, found := middleware.UserIDFromContext(c)
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	var in struct {
		Candidate uuid.UUID `json:"candidate_id"`
		Revision  int64     `json:"revision"`
	}
	if !found || err != nil || id < 1 || c.ShouldBindJSON(&in) != nil || in.Candidate == uuid.Nil || in.Revision < 1 {
		bad(c, "请选择当前资源的视频候选")
		return
	}
	task, err := a.repo.LTXPreviewTask(ctx, id, in.Revision, in.Candidate)
	if err != nil {
		response.Error(c, 409, "候选已变化，请刷新后重新选择")
		return
	}
	file, err := services.VerifyLTXFile(ctx, a.repo, a.drive, task, in.Candidate)
	if err != nil {
		response.Error(c, 409, "无法核实当前文件和目录，请重新扫描")
		return
	}
	token := a.drive.PreviewToken(owner, file)
	if token == "" {
		response.Error(c, 503, "暂时无法生成预览，请稍后重试")
		return
	}
	ok(c, gin.H{"token": token})
}
