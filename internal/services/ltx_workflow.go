package services

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
)

// RunLTXMatching 首次同步和只读核对不需要启用 115 云下载。
func RunLTXMatching(ctx context.Context, r *repository.VideoRepository, logger *slog.Logger) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := r.CheckLTXLibrary(ctx, RecognizeAVCode); err != nil && ctx.Err() == nil {
			logger.Warn("LTX 片库核对暂时失败")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RunLTXDownloads 由任务进程对云端状态短轮询。数据库限制发起间隔和全局在途量。
func (s *CloudDownloadService) RunLTXDownloads(ctx context.Context, r *repository.VideoRepository, d *cloud.Drive, logger *slog.Logger) {
	go s.runLTXQuota(ctx, r, logger)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	slots := make(chan struct{}, 8)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if !d.Guard().Wait(ctx) {
			return
		}
		select {
		case slots <- struct{}{}:
		default:
			continue
		}
		w, err := r.ClaimLTX(ctx, RecognizeAVCode)
		if err != nil || w == nil {
			<-slots
			if err != nil && ctx.Err() == nil {
				logger.Warn("LTX 入库任务认领失败")
			}
			continue
		}
		go func() {
			defer func() { <-slots }()
			job, cancel := context.WithTimeout(ctx, 5*time.Minute)
			defer cancel()
			if err := s.handleLTXWork(job, r, d, w); err != nil && ctx.Err() == nil {
				logger.Warn("LTX 任务等待复核", "resource", w.ID, "task", w.Task.ID)
			}
		}()
	}
}

// 额度不足时没有下载可以触发查询。独立刷新以发现跨日、充值和其他入口的消耗，避免阻塞原任务核对。
func (s *CloudDownloadService) runLTXQuota(ctx context.Context, r *repository.VideoRepository, logger *slog.Logger) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if s.client != nil && !s.client.Guard.Wait(ctx) {
			return
		}
		job, cancel := context.WithTimeout(ctx, 25*time.Second)
		err := s.refreshLTXQuota(job, r)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Warn("暂时无法核实 LTX 的 115 云下载额度")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *CloudDownloadService) refreshLTXQuota(ctx context.Context, r *repository.VideoRepository) error {
	target, err := r.LTXQuotaTarget(ctx)
	if err != nil || target.Account == "" || s.ensureSession == nil {
		return err
	}
	session, state, err := s.ensureSession(ctx)
	if err != nil {
		return errors.Join(err, r.RecordLTXQuota(ctx, target, cloud.Quota{}))
	}
	defer session.Close()
	if !state.LoggedIn || state.UserID != target.Account {
		return r.RecordLTXQuota(ctx, target, cloud.Quota{})
	}
	_, err = checkLTXQuota(ctx, r, session, target)
	return err
}

func (s *CloudDownloadService) handleLTXWork(ctx context.Context, r *repository.VideoRepository, d *cloud.Drive, w *repository.LTXWork) error {
	result, err := s.PollLTX(ctx, r, d, w.Task, w.Code, w.MinFree, w.Lease)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return r.FinishLTX(ctx, w, "downloading", "暂时无法确认 115 结果，稍后核对")
	}
	if result.State != "ready" {
		return r.FinishLTX(ctx, w, result.State, result.Message)
	}
	f, err := VerifyLTXFile(ctx, r, d, w.Task.ID, result.CandidateID)
	if err != nil {
		return r.FinishLTX(ctx, w, "review", "发布前文件复核失败，请重新扫描")
	}
	if err = r.PublishLTX(ctx, w.ID, w.Lease, uuid.Nil, models.LTXAction{CandidateID: result.CandidateID}, f, RecognizeAVCode); err != nil {
		return r.FinishLTX(ctx, w, "review", "关联未完成，请重新核对目录、文件和已有影片")
	}
	return nil
}
