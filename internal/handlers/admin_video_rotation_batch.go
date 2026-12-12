package handlers

import (
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"video-server/internal/middleware"
	"video-server/internal/repository"
	"video-server/internal/response"
)

// AdminRotationSelection freezes the full filtered selection at the time of the request.
func (a *API) AdminRotationSelection(c *gin.Context) {
	filter, valid := readAdminVideoFilter(c)
	if !valid {
		return
	}
	ids, err := a.repo.RotationSelectionIDs(c.Request.Context(), filter)
	if err != nil {
		a.rotationBatchError(c, err, "获取筛选结果失败")
		return
	}
	ok(c, gin.H{"video_ids": ids})
}

// AdminCreateRotationBatch starts automatic preview for a selection or retry.
func (a *API) AdminCreateRotationBatch(c *gin.Context) {
	owner, valid := middleware.UserIDFromContext(c)
	if !valid {
		bad(c, "管理员身份无效")
		return
	}
	var req struct {
		ID       uuid.UUID   `json:"id"`
		VideoIDs []uuid.UUID `json:"video_ids"`
		RetryOf  uuid.UUID   `json:"retry_of"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.ID == uuid.Nil || (req.RetryOf == uuid.Nil) == (len(req.VideoIDs) == 0) {
		bad(c, "请选择视频或指定一个需要重试的批次")
		return
	}
	for _, id := range req.VideoIDs {
		if id == uuid.Nil {
			bad(c, "视频标识无效")
			return
		}
	}
	if err := a.repo.CreateRotationBatch(c.Request.Context(), req.ID, owner, req.VideoIDs, req.RetryOf); err != nil {
		a.rotationBatchError(c, err, "创建批量预检失败")
		return
	}
	ok(c, gin.H{"id": req.ID})
}

// AdminRecentRotationBatches returns active batches and the latest finished batch.
func (a *API) AdminRecentRotationBatches(c *gin.Context) {
	items, err := a.repo.RecentRotationBatches(c.Request.Context())
	if err != nil {
		a.rotationBatchError(c, err, "读取最近旋转批次失败")
		return
	}
	ok(c, gin.H{"items": items})
}

// AdminRotationBatchDetail returns summary and paginated item results.
func (a *API) AdminRotationBatchDetail(c *gin.Context) {
	id, owner, valid := rotationBatchRequest(c)
	if !valid {
		return
	}
	state := c.Query("status")
	if state != "" && state != "skipped" {
		bad(c, "批次筛选条件无效")
		return
	}
	batch, items, total, err := a.repo.RotationBatchDetail(c.Request.Context(), id, owner, state,
		parsePage(c.Query("page"), 1), parsePageSize(c.Query("page_size"), 20))
	if err != nil {
		a.rotationBatchError(c, err, "读取旋转批次失败")
		return
	}
	ok(c, gin.H{"batch": batch, "items": items, "total_count": total})
}

// AdminConfirmRotationBatch queues the inspected, compatible subset.
func (a *API) AdminConfirmRotationBatch(c *gin.Context) {
	id, owner, valid := rotationBatchRequest(c)
	if !valid {
		return
	}
	var req struct {
		Angle int `json:"angle"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (req.Angle != 90 && req.Angle != 180 && req.Angle != 270) {
		bad(c, "请选择顺时针 90°、180°或逆时针 90°")
		return
	}
	if err := a.repo.ConfirmRotationBatch(c.Request.Context(), id, owner, req.Angle); err != nil {
		a.rotationBatchError(c, err, "确认旋转批次失败")
		return
	}
	ok(c, gin.H{"id": id})
}

// AdminDeleteRotationBatchDraft discards a preview that was never submitted.
func (a *API) AdminDeleteRotationBatchDraft(c *gin.Context) {
	id, owner, valid := rotationBatchRequest(c)
	if !valid {
		return
	}
	if err := a.repo.DeleteRotationBatchDraft(c.Request.Context(), id, owner); err != nil {
		a.rotationBatchError(c, err, "取消预检失败")
		return
	}
	ok(c, gin.H{"id": id})
}

// AdminStopRotationBatch stops items that have not been claimed.
func (a *API) AdminStopRotationBatch(c *gin.Context) {
	id, _, valid := rotationBatchRequest(c)
	if !valid {
		return
	}
	if err := a.repo.StopRotationBatch(c.Request.Context(), id); err != nil {
		a.rotationBatchError(c, err, "停止剩余任务失败")
		return
	}
	ok(c, gin.H{"id": id})
}

func rotationBatchRequest(c *gin.Context) (uuid.UUID, uuid.UUID, bool) {
	id, valid := parseUUID(c.Param("id"))
	owner, authorized := middleware.UserIDFromContext(c)
	if !valid || id == uuid.Nil || !authorized {
		bad(c, "批次标识或管理员身份无效")
		return uuid.Nil, uuid.Nil, false
	}
	return id, owner, true
}

func (a *API) rotationBatchError(c *gin.Context, err error, message string) {
	switch {
	case repository.IsNotFound(err):
		response.Error(c, 1092, "旋转批次不存在或不可访问")
	case errors.Is(err, repository.ErrRotationBatchState):
		response.Error(c, 1092, err.Error())
	default:
		a.logger.Error(message, "error", err)
		response.Error(c, 1092, message)
	}
}
