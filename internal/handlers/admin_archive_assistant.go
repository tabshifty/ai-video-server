package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/response"
	"video-server/internal/services"
)

func (a *API) registerArchiveAssistant(admin *gin.RouterGroup) {
	group := admin.Group("/archive-import", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if a.archiveAssistant == nil {
			response.Error(c, 503, "整理服务暂不可用")
			c.Abort()
			return
		}
		limit := int64(16 << 10)
		if c.FullPath() == admin.BasePath()+"/archive-import/batches/:id/workspace/assistant/apply" {
			// 确认时每个被选文件携带一个编号和处理模式，模型请求仍只接受快照标识。
			limit = 4 << 20
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	})
	group.GET("/assistant", func(c *gin.Context) {
		cfg, err := a.archiveAssistant.Settings(c.Request.Context())
		assistantResponse(c, cfg, err)
	})
	group.PUT("/assistant", func(c *gin.Context) {
		var in services.ArchiveAIInput
		if c.ShouldBindJSON(&in) != nil {
			bad(c, "整理配置格式无效")
			return
		}
		cfg, err := a.archiveAssistant.SaveSettings(c.Request.Context(), in)
		assistantResponse(c, cfg, err)
	})
	group.POST("/assistant/models", func(c *gin.Context) {
		var in services.ArchiveAIInput
		if c.ShouldBindJSON(&in) != nil {
			bad(c, "请核对请求地址和密钥")
			return
		}
		list, err := a.archiveAssistant.Models(c.Request.Context(), in)
		assistantResponse(c, list, err)
	})
	group.POST("/batches/:id/workspace/assistant/preview", func(c *gin.Context) {
		id, ok := parseUUID(c.Param("id"))
		var in struct {
			services.ArchiveAIRequest
			CleanedNames bool `json:"cleaned_names"`
		}
		if !ok || c.ShouldBindJSON(&in) != nil || in.Version <= 0 {
			bad(c, "批次或草稿版本无效")
			return
		}
		// 旧页面承诺仅发送匿名统计，不能用旧版请求触发真实名称外发。
		if !in.CleanedNames {
			bad(c, "整理将发送清洗后的真实名称，请刷新页面查看说明后再生成")
			return
		}
		plan, err := a.archiveAssistant.Preview(c.Request.Context(), id, in.ArchiveAIRequest)
		assistantResponse(c, plan, err)
	})
	// 本地补齐单独走此接口，避免旧版本误将草稿送入模型。
	group.POST("/batches/:id/workspace/assistant/collections", func(c *gin.Context) {
		id, ok := parseUUID(c.Param("id"))
		var in services.ArchiveAIRequest
		if !ok || c.ShouldBindJSON(&in) != nil || in.Version <= 0 {
			bad(c, "批次或草稿版本无效")
			return
		}
		plan, err := a.archiveAssistant.PreviewCollections(c.Request.Context(), id, in)
		assistantResponse(c, plan, err)
	})
	group.POST("/batches/:id/workspace/assistant/apply", func(c *gin.Context) {
		id, ok := parseUUID(c.Param("id"))
		var in struct {
			ID     uuid.UUID                           `json:"id"`
			Titles []*services.ArchiveAITitleSelection `json:"titles"`
		}
		if !ok || c.ShouldBindJSON(&in) != nil || in.ID == uuid.Nil {
			bad(c, "批次或建议编号无效")
			return
		}
		result, err := a.archiveAssistant.Apply(c.Request.Context(), id, in.ID, in.Titles)
		writeArchiveWorkspace(c, result, err)
	})
}

func assistantResponse(c *gin.Context, data any, err error) {
	if err == nil {
		response.JSON(c, 0, "ok", data)
		return
	}
	code := 1071
	if errors.Is(err, services.ErrArchiveWorkspaceConflict) {
		code = 409
	}
	response.Error(c, code, err.Error())
}
