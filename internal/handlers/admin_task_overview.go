package handlers

import (
	"context"

	"github.com/gin-gonic/gin"

	"video-server/internal/models"
	"video-server/internal/response"
)

// 首页只能读取列表和失败摘要。任务页独有的超时修复不能随首页访问触发。
type taskOverviewReader interface {
	AdminListTranscodingTasks(context.Context, string, string, int, int) ([]models.AdminTaskListItem, int, error)
	AdminTranscodeFailures(context.Context, string) (models.TranscodeFailureSummary, error)
}

func taskOverview(reader taskOverviewReader) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		rows, total, err := reader.AdminListTranscodingTasks(ctx, "running", "", 1, 3)
		if err != nil {
			response.Error(c, 1018, "读取运行中任务失败")
			return
		}
		summary, err := reader.AdminTranscodeFailures(ctx, "")
		if err != nil {
			response.Error(c, 1018, "读取转码失败摘要失败")
			return
		}
		items := make([]gin.H, 0, len(rows))
		for _, row := range rows {
			items = append(items, gin.H{
				"id": row.ID, "video_id": row.VideoID, "video_title": row.VideoTitle,
				"progress_percent": row.ProgressPercent,
			})
		}
		ok(c, gin.H{"items": items, "total_count": total, "failure_summary": summary})
	}
}
