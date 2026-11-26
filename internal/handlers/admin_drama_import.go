package handlers

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/middleware"
	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/response"
)

// dramaImportService starts one 115 archive/directory import into a drama.
type dramaImportService interface {
	Create(ctx context.Context, taskID int64, in models.DramaImportCreateInput, createdBy *uuid.UUID) (models.DramaImportBatch, bool, error)
	Preview(ctx context.Context, taskID int64) (models.DramaImportPreview, error)
}

func (a *API) SetDramaImportService(svc dramaImportService) {
	a.dramaImportSvc = svc
}

func (a *API) AdminCreateDramaImport(c *gin.Context) {
	if a.dramaImportSvc == nil {
		response.Error(c, 1301, "115 短剧导入未启用")
		return
	}
	taskID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || taskID <= 0 {
		bad(c, "invalid task id")
		return
	}
	var req struct {
		DramaID         string `json:"drama_id"`
		Password        string `json:"password"`
		ReplaceExisting bool   `json:"replace_existing"`
		EpisodeNo       int    `json:"episode_no"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		bad(c, "invalid payload")
		return
	}
	dramaID, parseErr := uuid.Parse(strings.TrimSpace(req.DramaID))
	if parseErr != nil {
		bad(c, "短剧ID无效")
		return
	}
	userID, okUser := middleware.UserIDFromContext(c)
	if !okUser {
		response.Error(c, 401, "unauthorized")
		return
	}
	batch, existing, err := a.dramaImportSvc.Create(c.Request.Context(), taskID, models.DramaImportCreateInput{
		DramaID:         dramaID,
		Password:        req.Password,
		ReplaceExisting: req.ReplaceExisting,
		EpisodeNo:       req.EpisodeNo,
	}, &userID)
	if err != nil {
		response.Error(c, 1302, err.Error())
		return
	}
	ok(c, gin.H{"batch": batch, "existing": existing})
}

func (a *API) AdminPreviewDramaImport(c *gin.Context) {
	if a.dramaImportSvc == nil {
		response.Error(c, 1301, "115 短剧导入未启用")
		return
	}
	taskID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || taskID <= 0 {
		bad(c, "invalid task id")
		return
	}
	preview, err := a.dramaImportSvc.Preview(c.Request.Context(), taskID)
	if err != nil {
		response.Error(c, 1305, err.Error())
		return
	}
	ok(c, preview)
}

func (a *API) AdminDramaImportBatch(c *gin.Context) {
	batchID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid batch id")
		return
	}
	a.writeDramaImportBatch(c, batchID)
}

func (a *API) AdminDramaImportByTask(c *gin.Context) {
	taskID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || taskID <= 0 {
		bad(c, "invalid task id")
		return
	}
	batch, found, err := a.repo.GetDramaImportBatchByTask(c.Request.Context(), taskID)
	if err != nil {
		response.Error(c, 1303, err.Error())
		return
	}
	if !found {
		ok(c, gin.H{"batch": nil})
		return
	}
	files, err := a.repo.ListDramaImportFiles(c.Request.Context(), batch.ID)
	if err != nil {
		response.Error(c, 1304, err.Error())
		return
	}
	batch.Files = files
	ok(c, gin.H{"batch": batch})
}

func (a *API) writeDramaImportBatch(c *gin.Context, batchID uuid.UUID) {
	batch, err := a.repo.GetDramaImportBatch(c.Request.Context(), batchID)
	if err != nil {
		if errors.Is(err, repository.ErrDramaImportNotFound) {
			response.Error(c, 404, "导入批次不存在")
			return
		}
		response.Error(c, 1303, err.Error())
		return
	}
	files, err := a.repo.ListDramaImportFiles(c.Request.Context(), batchID)
	if err != nil {
		response.Error(c, 1304, err.Error())
		return
	}
	batch.Files = files
	ok(c, batch)
}
