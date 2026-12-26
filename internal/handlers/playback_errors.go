package handlers

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/middleware"
	"video-server/internal/models"
)

var (
	tvEntries   = []string{"long", "short", "remote", "drama"}
	tvDevice    = regexp.MustCompile(`^[\p{L}\p{N} ._()+-]{1,80}$`)
	tvSecret    = regexp.MustCompile(`(?i)cookie|bearer|authorization|token|https?://`)
	tvVersion   = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)
	tvErrorCode = regexp.MustCompile(`^(ERROR_CODE_[A-Z0-9_]{1,64}|STARTUP_TIMEOUT|ROUTE_BLOCKED|SOURCE_MISSING|DETAIL_FAILED)$`)
	tvCause     = regexp.MustCompile(`^([A-Za-z0-9_]{1,65}(Exception|Error))?$`)
	tvDecoder   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,96}$`)
	tvCodec     = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	tvVideoMIME = regexp.MustCompile(`^video/[a-z0-9.+_-]{1,48}$`)
	tvAudioMIME = regexp.MustCompile(`^audio/[a-z0-9.+_-]{1,48}$`)
)

func validPlaybackDiagnostics(d *models.PlaybackDiagnostics) bool {
	if d == nil {
		return true
	}
	valid := func(pattern *regexp.Regexp, value string) bool {
		return value == "" || pattern.MatchString(value) && !tvSecret.MatchString(value)
	}
	return valid(tvDecoder, d.VideoDecoder) && valid(tvDecoder, d.AudioDecoder) &&
		valid(tvCodec, d.VideoCodec) && valid(tvCodec, d.AudioCodec) &&
		valid(tvVideoMIME, d.VideoMIME) && valid(tvAudioMIME, d.AudioMIME) &&
		d.Width >= 0 && d.Width <= 32768 && d.Height >= 0 && d.Height <= 32768 &&
		d.FrameRate >= 0 && d.FrameRate <= 1000 && d.Channels >= 0 && d.Channels <= 64 &&
		d.SampleRate >= 0 && d.SampleRate <= 768000 &&
		slices.Contains([]string{"", "video", "audio"}, d.FailedTrack) &&
		slices.Contains([]string{"", "handled", "exceeds", "type", "subtype", "drm"}, d.FormatSupport)
}

func validPlaybackReport(e models.PlaybackError) bool {
	return e.VideoID != uuid.Nil && slices.Contains(tvEntries, e.Entry) &&
		tvDevice.MatchString(e.Device) && strings.TrimSpace(e.Device) != "" && tvVersion.MatchString(e.Version) &&
		tvErrorCode.MatchString(e.Code) && tvCause.MatchString(e.Cause) &&
		!tvSecret.MatchString(e.Device+e.Code+e.Cause) && validPlaybackDiagnostics(e.Diagnostics) &&
		e.PositionMS >= 0 && e.PositionMS <= 1<<42 && e.Retries >= 0 && e.Retries <= 10000 &&
		(e.HTTPStatus == 0 || e.HTTPStatus >= 100 && e.HTTPStatus <= 599)
}

// RecordPlaybackError 只接收登录客户端的有限诊断字段，不接收异常原文、地址和请求头。
func (a *API) RecordPlaybackError(c *gin.Context) {
	user, authed := middleware.UserIDFromContext(c)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2048)
	var e models.PlaybackError
	if !authed || c.ShouldBindJSON(&e) != nil || !validPlaybackReport(e) {
		bad(c, "播放错误记录格式无效")
		return
	}
	saved, err := a.repo.RecordPlaybackError(c.Request.Context(), user, e)
	if err != nil {
		bad(c, "播放错误记录保存失败")
		return
	}
	ok(c, gin.H{"saved": saved})
}

// PlaybackErrors 只在管理端路由提供查询。
func (a *API) PlaybackErrors(c *gin.Context) {
	f := models.PlaybackErrorFilter{Device: strings.TrimSpace(c.Query("device")), Video: strings.TrimSpace(c.Query("video")), Entry: c.Query("entry")}
	for key, target := range map[string]**time.Time{"from": &f.From, "to": &f.To} {
		if value := c.Query(key); value != "" {
			t, err := time.Parse(time.RFC3339, value)
			if err != nil {
				bad(c, "时间格式无效")
				return
			}
			*target = &t
		}
	}
	before, err := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
	if err != nil || before < 0 || len(f.Device) > 240 || len(f.Video) > 600 ||
		f.From != nil && f.To != nil && !f.From.Before(*f.To) ||
		f.Entry != "" && f.Entry != "cloud" && !slices.Contains(tvEntries, f.Entry) {
		bad(c, "筛选条件无效")
		return
	}
	f.Before = before
	limit := parsePageSize(c.Query("limit"), 30)
	items, err := a.repo.PlaybackErrors(c.Request.Context(), f, limit+1)
	if err != nil {
		bad(c, "播放错误日志读取失败")
		return
	}
	c.Header("Cache-Control", "no-store")
	ok(c, gin.H{"items": items[:min(limit, len(items))], "has_more": len(items) > limit})
}

func (a *API) cloudPlaybackError(c *gin.Context, code string, status int, err error) {
	id, parseErr := uuid.Parse(c.Param("id"))
	user, authed := middleware.UserIDFromContext(c)
	if parseErr != nil || !authed || errors.Is(c.Request.Context().Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return
	}
	reason := cloud.PlaybackFailureReason(err)
	if a.logger != nil {
		a.logger.Warn("云端取流失败", "video_id", id, "stage", code, "status", status, "reason", reason)
	}
	if a.repo == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 350*time.Millisecond)
	defer cancel()
	_, saveErr := a.repo.RecordPlaybackError(ctx, user, models.PlaybackError{VideoID: id, Entry: "cloud", Code: code, Cause: reason, HTTPStatus: status})
	if saveErr != nil && a.logger != nil {
		a.logger.Warn("取流错误记录保存失败", "video_id", id)
	}
}
