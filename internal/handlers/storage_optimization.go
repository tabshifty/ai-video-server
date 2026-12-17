package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"video-server/internal/queue"
	"video-server/internal/services"
)

func (a *API) SetTranscodeService(svc *services.TranscodeService) { a.transcode = svc }

func (a *API) AdminStorageOptimization(c *gin.Context) {
	id, valid := parseUUID(c.Param("id"))
	if !valid || a.transcode == nil {
		bad(c, "视频 ID 无效或转码服务未就绪")
		return
	}
	var input struct {
		Revision string `json:"revision" binding:"required,len=64,hexadecimal"`
	}
	if c.Request.Method == http.MethodPost && c.ShouldBindJSON(&input) != nil {
		bad(c, "请重新预估可节省空间")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	unlock, e := a.repo.LockVideoFiles(ctx, id)
	if e != nil {
		bad(c, "视频正忙，请稍后重试")
		return
	}
	defer unlock()
	rotation, e := a.repo.LatestRotation(ctx, id)
	if e != nil || rotation != nil && (rotation.Status == "queued" || rotation.Status == "running" || rotation.Status == "cleanup") {
		bad(c, "请等待方向修正完成后再预估")
		return
	}
	v, e := a.repo.GetVideoByID(ctx, id)
	if e != nil {
		bad(c, "无法读取视频")
		return
	}
	estimate, e := a.transcode.PreviewStorage(ctx, v)
	if e != nil {
		bad(c, e.Error())
		return
	}
	if c.Request.Method == http.MethodGet {
		c.Header("Cache-Control", "no-store")
		ok(c, estimate)
		return
	}
	if input.Revision != estimate.Revision {
		bad(c, "视频或编码策略已变化，请重新预估")
		return
	}
	if e = a.enqueuer.EnqueueTranscode(queue.TranscodePayload{VideoID: id.String(), OptimizeRevision: estimate.Revision}); e != nil {
		bad(c, "未能加入优化队列，请检查是否已提交")
		return
	}
	ok(c, gin.H{"enqueued": true, "video_id": id})
}
