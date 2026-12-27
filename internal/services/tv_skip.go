package services

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/repository"
	"video-server/internal/tvskip"
)

// RunTVSkip 优先复用已有指纹。无任务时低频检查，读取失败不自动重试。
func RunTVSkip(ctx context.Context, repo *repository.VideoRepository, drive *cloud.Drive, logger *slog.Logger) {
	for ctx.Err() == nil {
		err := processTVSkip(ctx, repo, drive)
		if err == nil {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			logger.Warn("电视剧跳过分析暂不可用", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(20 * time.Second):
		}
	}
}

func processTVSkip(ctx context.Context, repo *repository.VideoRepository, source tvSkipSource) error {
	match, err := repo.NextTVSkipMatch(ctx)
	if err == nil {
		var previous *tvskip.Fingerprint
		if match.HasPrevious && len(match.Peers) > 0 {
			previous = &match.Peers[0]
		}
		return repo.SaveTVSkipMatch(ctx, match, tvskip.Detect(match.Current, match.Peers, previous))
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	job, err := repo.ClaimTVSkip(ctx)
	if err != nil {
		return err
	}

	start := time.Now()
	sampling, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	// 避免换源后继续消耗旧片源流量。网络请求和数据库事务互不占用对方的连接。
	go func() {
		ticker := time.NewTicker(4 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-sampling.Done():
				return
			case <-ticker.C:
				active, e := repo.TVSkipActive(sampling, job.Ticket)
				if e != nil || !active {
					cancel()
					return
				}
			}
		}
	}()
	fp, size, reason := analyzeTVSkip(sampling, source, job.File)
	if errors.Is(sampling.Err(), context.DeadlineExceeded) {
		reason = "取样超过 10 分钟，请稍后重试"
	}
	cancel()
	// 关闭 worker 时也保留本次已完成的统计。旧票据无法修改新绑定。
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	if err = repo.FinishTVSkip(finish, job.Ticket, fp, size, time.Since(start).Milliseconds(), reason); err != nil {
		return err
	}
	if reason != "" {
		return errors.New(reason)
	}
	return nil
}
