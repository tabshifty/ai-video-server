package services

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
	"video-server/internal/repository"
)

// RunLTXSync 认领手动和每日检查。只更新目录，115 提交另有独立开关。
func RunLTXSync(ctx context.Context, r *repository.VideoRepository, logger *slog.Logger, vault *PasswordVaultCipher) {
	for ctx.Err() == nil {
		run, err := r.ClaimLTXSync(ctx, time.Now())
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			if ctx.Err() == nil {
				logger.Warn("无法认领 LTX 同步任务")
			}
		default:
			executeLTXSync(ctx, r, run, logger, vault)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func executeLTXSync(ctx context.Context, r *repository.VideoRepository, run models.LTXSyncRun, logger *slog.Logger, vault *PasswordVaultCipher) {
	// 整批超时早于租约到期时间，避免一边下载一边被其他 worker 接管。
	job, cancel := context.WithTimeout(ctx, 7*time.Minute)
	defer cancel()
	reason := "读取同步设置失败"
	cfg, err := r.LTXSyncSettings(job)
	if err != nil {
		run.RetryNotBefore = time.Now()
	} else {
		c, err := ltxClient(cfg, vault)
		if err != nil {
			reason = err.Error()
		} else {
			defer c.CloseIdleConnections()
			reason = syncLTXVersion(job, r, &run, c, cfg.Version)
		}
	}
	if reason == "" || ctx.Err() != nil {
		return
	}
	done, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	if err := r.FailLTXSync(done, run, reason); err != nil {
		logger.Warn("无法记录 LTX 同步失败", "run", run.ID)
	}
}

// 仅向外传递已脱敏的故障描述，数据库错误可能包含原始来源或代理信息。
func syncLTXVersion(ctx context.Context, r *repository.VideoRepository, run *models.LTXSyncRun, c *http.Client, last string) string {
	obj, err := ltxVersion(ctx, c)
	var items []models.LTXResourceRow
	if err == nil {
		run.Version = obj.SHA
		if last != obj.SHA {
			items, err = ltxSnapshot(ctx, c, obj)
		}
	}
	if err != nil {
		var temporary *ltxTransientError
		if errors.As(err, &temporary) {
			run.RetryNotBefore = temporary.notBefore
		}
		return err.Error()
	}
	err = r.FinishLTXSync(ctx, *run, items)
	if errors.Is(err, repository.ErrLTXSnapshotShrink) {
		return err.Error()
	}
	if err != nil {
		run.RetryNotBefore = time.Now()
		return "快照保存失败或当前任务已失效，请重新检查"
	}
	return ""
}
