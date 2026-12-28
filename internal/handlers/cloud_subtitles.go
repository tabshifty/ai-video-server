package handlers

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"video-server/internal/middleware"
	"video-server/internal/response"
	"video-server/internal/services"
)

func (a *API) RunSubtitleScans(ctx context.Context, logger *slog.Logger) {
	var dir services.SubtitleDirectory
	var until time.Time
	for ctx.Err() == nil {
		if !a.drive.Guard().Wait(ctx) {
			return
		}
		id, lease, err := a.repo.ClaimSubtitleScan(ctx)
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
				logger.Warn("领取字幕扫描失败", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Second):
			}
			continue
		}
		if time.Now().After(until) {
			dir = services.SubtitleDirectory{}
			until = time.Now().Add(time.Minute)
		}
		run, cancel := context.WithTimeout(ctx, 3*time.Minute)
		file, err := a.repo.CloudSource(run, id)
		if err == nil {
			_, err = a.subtitleSvc.ScanSidecars(run, a.drive, id, file, &dir)
		}
		cancel()
		note := ""
		if err != nil {
			note = "自动关联未完成，可手动重扫"
			logger.Warn(note, "video", id)
		}
		if err = a.repo.FinishSubtitleScan(ctx, id, lease, note); err != nil && ctx.Err() == nil {
			logger.Warn("写入字幕扫描结果失败", "video", id)
		}
	}
}

func (a *API) AdminCloudSubtitles(c *gin.Context) {
	if !a.requireDrive(c) {
		return
	}
	id, valid := parseUUID(c.Param("id"))
	var in struct {
		Action string
		Token  string
		Index  *int
	}
	if !valid || c.ShouldBindJSON(&in) != nil {
		bad(c, "无效的字幕请求")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Minute)
	defer cancel()
	file, err := a.repo.CloudSource(ctx, id)
	if err != nil {
		bad(c, "没有可用的 115 原片")
		return
	}
	switch in.Action {
	case "attach":
		owner, _ := middleware.UserIDFromContext(c)
		sub, found := a.drive.SelectedSubtitle(owner, in.Token)
		if !found || sub.Account != file.Account {
			bad(c, "选择已失效、账号不符或字幕超过大小限制")
			return
		}
		err = a.subtitleSvc.AttachSidecar(ctx, a.drive, id, file, sub, true)
	case "scan":
		var matched int
		matched, err = a.subtitleSvc.ScanSidecars(ctx, a.drive, id, file, &services.SubtitleDirectory{})
		note := ""
		if err != nil {
			note = "字幕扫描失败，请检查目录和登录状态后重试"
		}
		if e := a.repo.SetSubtitleScanNote(ctx, id, file, note); e != nil {
			response.Error(c, 1044, "更新字幕状态失败")
			return
		}
		if err == nil {
			ok(c, gin.H{"matched": matched})
			return
		}
	case "probe", "extract":
		tracks, e := a.subtitleSvc.CloudEmbedded(ctx, a.drive, id, file, in.Action, in.Index)
		if e != nil {
			response.Error(c, 1044, e.Error())
			return
		}
		ok(c, gin.H{"tracks": tracks})
		return
	default:
		bad(c, "未知字幕操作")
		return
	}
	if err != nil {
		response.Error(c, 1044, "字幕关联未完成，请检查目录、字幕文件和 115 登录状态")
		return
	}
	ok(c, gin.H{})
}
