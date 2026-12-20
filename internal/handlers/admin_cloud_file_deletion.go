package handlers

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/middleware"
	"video-server/internal/models"
	"video-server/internal/response"
)

// cloudFileDeletionService is the admin-facing contract for moving a 115
// cloud source file to the recycle bin.
type cloudFileDeletionService interface {
	DeleteCloudFile(ctx context.Context, taskID int64, requestedBy *uuid.UUID) (models.CloudDownloadTask, error)
}

// SetCloudFileDeletionService wires the manual cleanup service.
func (a *API) SetCloudFileDeletionService(svc cloudFileDeletionService) {
	a.cloudFileDeletion = svc
}

func (a *API) requireCloudFileDeletion(c *gin.Context) bool {
	if a.cloudFileDeletion == nil {
		response.Error(c, 503, "115 云盘清理功能未启用")
		return false
	}
	return true
}

// AdminCloudDownloadDeleteCloudFile moves one completed task's actual 115 file
// to the 115 recycle bin. The request must explicitly carry confirm=true.
func (a *API) AdminCloudDownloadDeleteCloudFile(c *gin.Context) {
	if !a.requireCloudDownload(c) || !a.requireCloudFileDeletion(c) {
		return
	}
	taskID, okID := parseInt64(c.Param("id"))
	if !okID {
		response.Error(c, 400, "任务 id 无效")
		return
	}
	var req struct {
		Confirm bool `json:"confirm"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || !req.Confirm {
		response.Error(c, 400, "请确认移入 115 回收站")
		return
	}
	var requestedBy *uuid.UUID
	if userID, okUser := middleware.UserIDFromContext(c); okUser {
		requestedBy = &userID
	}
	task, err := a.cloudFileDeletion.DeleteCloudFile(c.Request.Context(), taskID, requestedBy)
	if err != nil {
		respondCloudFileDeletionError(c, err)
		return
	}
	ok(c, gin.H{"task": task})
}

// AdminCloudDownloadBatchDeleteCloudFile moves up to 50 completed tasks'
// actual 115 files to the recycle bin. It returns one outcome per unique task
// and never hides successful moves when another task fails.
func (a *API) AdminCloudDownloadBatchDeleteCloudFile(c *gin.Context) {
	if !a.requireCloudDownload(c) || !a.requireCloudFileDeletion(c) {
		return
	}
	var req struct {
		TaskIDs []int64 `json:"task_ids"`
		Confirm bool    `json:"confirm"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || !req.Confirm {
		response.Error(c, 400, "请确认移入 115 回收站")
		return
	}
	if len(req.TaskIDs) == 0 || len(req.TaskIDs) > models.CloudFileDeletionBatchLimit {
		response.Error(c, 400, "参数错误")
		return
	}
	ids := make([]int64, 0, len(req.TaskIDs))
	seen := make(map[int64]struct{}, len(req.TaskIDs))
	for _, taskID := range req.TaskIDs {
		if taskID <= 0 {
			response.Error(c, 400, "任务 id 无效")
			return
		}
		if _, ok := seen[taskID]; ok {
			continue
		}
		seen[taskID] = struct{}{}
		ids = append(ids, taskID)
	}
	var requestedBy *uuid.UUID
	if userID, okUser := middleware.UserIDFromContext(c); okUser {
		requestedBy = &userID
	}
	result := models.CloudDownloadFileDeletionBatchResult{
		Items: make([]models.CloudDownloadFileDeletionBatchItem, 0, len(ids)),
	}
	for _, taskID := range ids {
		item := models.CloudDownloadFileDeletionBatchItem{TaskID: taskID}
		task, err := a.cloudFileDeletion.DeleteCloudFile(c.Request.Context(), taskID, requestedBy)
		if err != nil {
			item.Status = models.CloudFileBatchFailed
			item.Message = cloudFileDeletionErrorMessage(err)
			result.Summary.Failed++
		} else {
			item.Status = models.CloudFileBatchDeleted
			item.Task = &task
			result.Summary.Deleted++
		}
		result.Items = append(result.Items, item)
		result.Summary.Total++
	}
	ok(c, result)
}

func cloudFileDeletionErrorMessage(err error) string {
	switch {
	case errors.Is(err, models.ErrCloudFileDeleteReferenced):
		return models.ErrCloudFileDeleteReferenced.Error()
	case errors.Is(err, models.ErrCloudFileDeleteNotFound):
		return "云下载任务不存在"
	case errors.Is(err, models.ErrCloudFileDeleteNotCompleted):
		return "云下载任务尚未完成"
	case errors.Is(err, models.ErrCloudFileDeleteInProgress):
		return "该任务的 115 云盘文件正在移入回收站，请稍后刷新"
	case errors.Is(err, models.ErrCloudFileDeleteUnavailable):
		return "无法定位或校验 115 云盘文件，可能缺少文件标识、账号不一致或不是普通文件"
	case errors.Is(err, models.ErrCloudFileDeleteLocalMissing):
		return "本地文件不存在且没有已完成的导入记录，不能删除唯一的 115 源文件"
	case errors.Is(err, models.ErrCloudFileDeleteBrowserDown):
		return "115 浏览器未运行，请先打开并登录 115 浏览器"
	case errors.Is(err, models.ErrCloudFileDeleteLoginRequired):
		return "115 登录已过期，请先在管理端扫码登录后重试"
	case errors.Is(err, models.ErrCloudFileDeleteTimeout):
		return "115 云盘删除请求超时，请先确认回收站状态后再重试"
	case errors.Is(err, models.ErrCloudFileDeleteFailed):
		return "115 拒绝移入回收站，请稍后重试"
	default:
		return "移入 115 回收站失败，请稍后重试"
	}
}

func respondCloudFileDeletionError(c *gin.Context, err error) {
	status := 500
	switch {
	case errors.Is(err, models.ErrCloudFileDeleteNotFound):
		status = 404
	case errors.Is(err, models.ErrCloudFileDeleteNotCompleted):
		status = 409
	case errors.Is(err, models.ErrCloudFileDeleteInProgress):
		status = 409
	case errors.Is(err, models.ErrCloudFileDeleteReferenced), errors.Is(err, models.ErrCloudFileDeleteUnavailable):
		status = 409
	case errors.Is(err, models.ErrCloudFileDeleteLocalMissing):
		status = 410
	case errors.Is(err, models.ErrCloudFileDeleteBrowserDown):
		status = 503
	case errors.Is(err, models.ErrCloudFileDeleteLoginRequired):
		status = 503
	case errors.Is(err, models.ErrCloudFileDeleteTimeout):
		status = 504
	case errors.Is(err, models.ErrCloudFileDeleteFailed):
		status = 502
	}
	response.Error(c, status, cloudFileDeletionErrorMessage(err))
}
