package services

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/cloudguard"
	"video-server/internal/repository"
	"video-server/internal/tvskip"
)

// RunTVSkip 优先复用已有指纹。无任务时低频检查，读取失败不自动重试。
func RunTVSkip(ctx context.Context, repo *repository.VideoRepository, drive *cloud.Drive, downloadDir string, logger *slog.Logger) {
	for ctx.Err() == nil {
		err := processTVSkip(ctx, repo, drive, downloadDir)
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

func processTVSkip(ctx context.Context, repo *repository.VideoRepository, source tvSkipSource, downloadDir string) error {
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
	sampling, cancel := context.WithDeadline(ctx, job.Deadline)
	defer cancel()
	// 避免换源后继续消耗旧片源流量。网络请求和数据库事务互不占用对方的连接。
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-sampling.Done():
				return
			case <-ticker.C:
				probe, stop := context.WithTimeout(sampling, 2*time.Second)
				active, e := repo.TVSkipActive(probe, job.Ticket)
				if active && e == nil {
					active = job.Lease.Active(probe)
				}
				stop()
				if e != nil || !active {
					cancel()
					return
				}
			}
		}
	}()
	result := analyzeTVSkip(sampling, source, job, downloadDir)
	if result.Risk != "" {
		result.Failure = ""
	} else if errors.Is(sampling.Err(), context.Canceled) || job.Midnight && sampling.Err() != nil {
		// 播放让行、停机或跨日：丢弃未完成的指纹，保留实际开销，重新排队。
		result.Deferred = true
		result.Failure = ""
	} else if errors.Is(sampling.Err(), context.DeadlineExceeded) {
		result.Failure = "取样超时，请稍后重试"
	}
	cancel()
	<-done
	var billErr error
	if result.Risk != "" {
		if e := repo.CloudGuard().Report(context.WithoutCancel(ctx), cloudguard.Verification); e != nil {
			billErr = e
		}
	}
	result.ElapsedMS = time.Since(start).Milliseconds()
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	if err = repo.EndTVSkip(finish, job.Ticket, result); err != nil {
		return err
	}
	if billErr != nil {
		return billErr
	}
	if result.Risk != "" {
		return errors.New(result.Risk)
	}
	if result.Failure != "" {
		return errors.New(result.Failure)
	}
	return nil
}
