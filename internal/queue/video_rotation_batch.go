package queue

import (
	"context"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
	"video-server/internal/services"
)

// RunRotationBatchPreviews probes drafts in bounded groups and resumes interrupted previews.
func (p *Processor) RunRotationBatchPreviews(ctx context.Context) {
	service := services.NewVideoRotationService(p.repo, p.storageRoot)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	purge := time.NewTicker(time.Hour)
	defer purge.Stop()

	for ctx.Err() == nil {
		items, err := p.repo.PendingRotationBatchPreviews(ctx, 4)
		if err == nil {
			var group errgroup.Group
			for _, item := range items {
				group.Go(func() error { return service.PreviewBatchItem(ctx, item) })
			}
			err = group.Wait()
		}
		if err != nil && ctx.Err() == nil {
			p.logger.Warn("rotation batch preview failed", "error", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-purge.C:
			if err := p.repo.DeleteExpiredRotationBatchDrafts(ctx); err != nil && ctx.Err() == nil {
				p.logger.Warn("rotation draft cleanup failed", "error", err)
			}
		case <-ticker.C:
		}
	}
}

// RunRotationBatches recovers submitted batches and queues their current items.
func (p *Processor) RunRotationBatches(ctx context.Context) {
	service := services.NewVideoRotationService(p.repo, p.storageRoot)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for ctx.Err() == nil {
		ids, err := p.repo.ActiveRotationBatchIDs(ctx)
		if err != nil && ctx.Err() == nil {
			p.logger.Warn("rotation batch recovery failed", "error", err)
		}
		for _, id := range ids {
			if ctx.Err() != nil {
				return
			}
			jobID, err := service.AdvanceBatch(ctx, id)
			if err != nil {
				p.logger.Warn("rotation batch advance failed", "batch_id", id, "error", err)
				continue
			}
			if jobID != uuid.Nil {
				if err = p.enqueuer.EnqueueTranscode(TranscodePayload{RotationJobID: jobID.String()}); err != nil {
					p.logger.Warn("batch rotation wakeup deferred to reconciler", "job_id", jobID, "error", err)
				}
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
