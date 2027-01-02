package handlers

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http"
	"video-server/internal/response"
)

func (a *API) EnableAVSubtitles() { a.avSubtitlesEnabled = true }

type avSubmit struct {
	Videos  []uuid.UUID `json:"video_ids"`
	Replace *uuid.UUID  `json:"replace_subtitle_id"`
}

func (s avSubmit) valid() bool {
	if len(s.Videos) < 1 || len(s.Videos) > 100 || s.Replace != nil && (len(s.Videos) != 1 || *s.Replace == uuid.Nil) {
		return false
	}
	seen := map[uuid.UUID]bool{}
	for _, v := range s.Videos {
		if v == uuid.Nil || seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}

func (a *API) AdminEnqueueAVSubtitles(c *gin.Context) {
	if !a.avSubtitlesEnabled {
		bad(c, "未配置 M6 字幕服务")
		return
	}
	var req avSubmit
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := c.ShouldBindJSON(&req); err != nil || !req.valid() {
		bad(c, "每次可选 1 至 100 部不同的 AV，重新生成限单部")
		return
	}
	items, err := a.repo.EnqueueAVSubtitles(c.Request.Context(), req.Videos, req.Replace)
	if err != nil {
		response.Error(c, 1042, "字幕任务提交失败，请刷新队列")
		return
	}
	ok(c, gin.H{"items": items})
}
func (a *API) AdminAVSubtitleJobs(c *gin.Context) {
	var video *uuid.UUID
	if raw := c.Query("video_id"); raw != "" {
		id, valid := parseUUID(raw)
		if !valid {
			bad(c, "视频编号无效")
			return
		}
		video = &id
	}
	jobs, err := a.repo.AVSubtitleJobs(c.Request.Context(), video)
	if err != nil {
		response.Error(c, 1040, "无法读取字幕任务")
		return
	}
	ok(c, gin.H{"enabled": a.avSubtitlesEnabled, "items": jobs})
}
func (a *API) AdminCancelAVSubtitle(c *gin.Context) {
	id, valid := parseUUID(c.Param("id"))
	if !valid {
		bad(c, "任务编号无效")
		return
	}
	if err := a.repo.CancelAVSubtitle(c.Request.Context(), id); err != nil {
		response.Error(c, 1042, "任务已结束或无法取消，请刷新队列")
		return
	}
	ok(c, gin.H{"id": id})
}
