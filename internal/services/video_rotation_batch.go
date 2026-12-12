package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"video-server/internal/models"
	"video-server/internal/repository"
)

// PreviewBatchItem checks the current input without creating a rotation job.
func (s *VideoRotationService) PreviewBatchItem(ctx context.Context, item models.RotationBatchItem) error {
	save := func(status, version, reason string, estimatedBytes int64) error {
		return s.repo.SaveRotationBatchPreview(ctx, item, status, version, reason, estimatedBytes)
	}
	v, err := s.repo.GetVideoByID(ctx, item.VideoID)
	if repository.IsNotFound(err) {
		return save("skipped", "", "视频已删除", 0)
	}
	if err != nil {
		return err
	}
	info, err := s.rotationInput(v)
	if err != nil {
		return save("skipped", "", err.Error(), 0)
	}
	version := rotationVersion(v, info)
	if item.Version != "" && item.Version != version {
		return save("skipped", "", rotationInputChanged, 0)
	}
	probeCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	p, err := probeRotationFile(probeCtx, v.TranscodedPath)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(probeCtx.Err(), context.DeadlineExceeded) {
		return save("skipped", "", "探测超时，无法确认是否支持旋转标记", 0)
	}
	if err != nil {
		return save("skipped", "", err.Error(), 0)
	}
	if !p.Lossless {
		return save("skipped", "", "需要重新编码，无法仅修改旋转标记", 0)
	}
	return save("ready", version, "", rotationSpaceEstimate(p, info.Size(), "lossless"))
}

// AdvanceBatch admits at most one item and returns a newly persisted job to wake.
func (s *VideoRotationService) AdvanceBatch(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	unlock, err := s.repo.LockRotationBatch(ctx, id)
	if errors.Is(err, repository.ErrVideoMutationBusy) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, err
	}
	defer unlock()

	item, err := s.repo.ClaimRotationBatchItem(ctx, id)
	if err != nil || item.ID == uuid.Nil {
		return uuid.Nil, err
	}
	job, err := s.repo.RotationByID(ctx, item.ID)
	if err == nil {
		if job.VideoID != item.VideoID || job.RequestedBy != item.RequestedBy || job.Angle != item.Angle || job.Mode != "lossless" {
			return uuid.Nil, s.repo.CompleteRotationBatchItem(ctx, item, "skipped", "作业标识冲突")
		}
		switch job.Status {
		case "succeeded":
			err = s.repo.CompleteRotationBatchItem(ctx, item, "succeeded", "")
		case "cleanup":
			if job.ErrorMessage != "" {
				// 清理留给现有恢复流程，避免已发布的条目阻塞整个批次。
				err = s.repo.CompleteRotationBatchItem(ctx, item, "cleanup", job.ErrorMessage)
			}
		case "failed":
			status := "failed"
			if strings.HasPrefix(job.ErrorMessage, rotationInputChanged) {
				status = "skipped"
			}
			err = s.repo.CompleteRotationBatchItem(ctx, item, status, job.ErrorMessage)
		}
		return uuid.Nil, err
	}
	if !repository.IsNotFound(err) {
		return uuid.Nil, err
	}

	job, err = s.submit(ctx, item.VideoID, item.RequestedBy, item.ID, item.Angle, "lossless", item.Version, false, id)
	if err == nil {
		return job.ID, nil
	}
	if ctx.Err() != nil {
		return uuid.Nil, ctx.Err()
	}
	var admission *rotationAdmissionError
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, repository.ErrRotationBatchState):
		err = nil // 停止操作已经保存了该条目的结果。
	case errors.As(err, &admission):
		err = s.repo.CompleteRotationBatchItem(ctx, item, admission.status, admission.msg)
	case errors.Is(err, repository.ErrVideoMutationBusy),
		errors.As(err, &pgErr) && pgErr.ConstraintName == "video_rotation_active":
		err = s.repo.CompleteRotationBatchItem(ctx, item, "skipped", "视频已有正在处理的任务")
	case repository.IsNotFound(err):
		err = s.repo.CompleteRotationBatchItem(ctx, item, "skipped", "视频已删除")
	}
	return uuid.Nil, err
}
