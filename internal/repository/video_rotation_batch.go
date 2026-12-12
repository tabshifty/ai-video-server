package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

// ErrRotationBatchState indicates the requested operation conflicts with the batch state.
var ErrRotationBatchState = errors.New("当前批次无法执行此操作，请刷新后重试")

// RotationSelectionIDs fixes the membership of the current list filter in one query.
func (r *VideoRepository) RotationSelectionIDs(ctx context.Context, filter models.AdminVideoFilter) ([]uuid.UUID, error) {
	where, args := adminVideoWhereClause(filter)
	query := "SELECT v.id FROM videos v LEFT JOIN users us ON us.id=v.user_id WHERE " + where +
		" ORDER BY " + adminVideoOrderClause(filter.SortBy, filter.SortOrder) + ", v.id"
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// CreateRotationBatch persists an idempotent draft from explicit members or a finished batch.
func (r *VideoRepository) CreateRotationBatch(ctx context.Context, id, owner uuid.UUID, ids []uuid.UUID, retryOf uuid.UUID) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "INSERT INTO video_rotation_batches(id,requested_by) VALUES($1,$2) ON CONFLICT DO NOTHING", id, owner)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var existingOwner uuid.UUID
			if err = tx.QueryRow(ctx, "SELECT requested_by FROM video_rotation_batches WHERE id=$1", id).Scan(&existingOwner); err != nil {
				return err
			}
			if existingOwner != owner {
				return pgx.ErrNoRows
			}
			return nil
		}
		if retryOf != uuid.Nil {
			var angle int
			if err = tx.QueryRow(ctx, "SELECT angle FROM video_rotation_batches WHERE id=$1 AND finished_at IS NOT NULL", retryOf).Scan(&angle); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "UPDATE video_rotation_batches SET angle=$2 WHERE id=$1", id, angle); err != nil {
				return err
			}
			tag, err = tx.Exec(ctx, `
				INSERT INTO video_rotation_batch_items(batch_id,video_id,title,position,version)
				SELECT $1,video_id,title,position,version FROM video_rotation_batch_items
				WHERE batch_id=$2 AND status='failed' AND version <> ''`, id, retryOf)
		} else {
			tag, err = tx.Exec(ctx, `
				INSERT INTO video_rotation_batch_items(batch_id,video_id,title,position)
				SELECT $1,x.video_id,COALESCE(v.title,''),min(x.position)
				FROM unnest($2::uuid[]) WITH ORDINALITY AS x(video_id,position)
				LEFT JOIN videos v ON v.id=x.video_id
				GROUP BY x.video_id,v.title`, id, ids)
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w：没有可预检的视频", ErrRotationBatchState)
		}
		return nil
	})
}

// PendingRotationBatchPreviews selects a bounded amount of recoverable probe work.
func (r *VideoRepository) PendingRotationBatchPreviews(ctx context.Context, limit int) ([]models.RotationBatchItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT i.id,i.batch_id,i.video_id,i.version
		FROM video_rotation_batches b JOIN video_rotation_batch_items i ON i.batch_id=b.id
		WHERE b.submitted_at IS NULL AND b.previewed_at IS NULL AND i.status='checking'
		ORDER BY b.created_at,i.position LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (item models.RotationBatchItem, err error) {
		err = row.Scan(&item.ID, &item.BatchID, &item.VideoID, &item.Version)
		return item, err
	})
}

// SaveRotationBatchPreview records one probe and completes the preview after the last result.
func (r *VideoRepository) SaveRotationBatchPreview(ctx context.Context, item models.RotationBatchItem, status, version, reason string, estimatedBytes int64) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		// Serialize the last-item check across probe workers.
		var id uuid.UUID
		err := tx.QueryRow(ctx, "SELECT id FROM video_rotation_batches WHERE id=$1 AND previewed_at IS NULL AND submitted_at IS NULL FOR UPDATE", item.BatchID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `
			UPDATE video_rotation_batch_items SET status=$2,version=$3,reason=$4,temporary_bytes=$5
			WHERE id=$1 AND status='checking'`, item.ID, status, version, reason, estimatedBytes); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE video_rotation_batches SET previewed_at=NOW() WHERE id=$1
			AND NOT EXISTS (SELECT 1 FROM video_rotation_batch_items WHERE batch_id=$1 AND status='checking')`, id)
		return err
	})
}

// ConfirmRotationBatch freezes the reviewed draft and queues only ready items.
func (r *VideoRepository) ConfirmRotationBatch(ctx context.Context, id, owner uuid.UUID, angle int) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var oldAngle int
		var previewed, submitted bool
		err := tx.QueryRow(ctx, `
			SELECT COALESCE(angle,0),previewed_at IS NOT NULL,submitted_at IS NOT NULL
			FROM video_rotation_batches WHERE id=$1 AND requested_by=$2 FOR UPDATE`, id, owner).Scan(&oldAngle, &previewed, &submitted)
		if err != nil {
			return err
		}
		if !previewed || (oldAngle != 0 && oldAngle != angle) {
			return ErrRotationBatchState
		}
		if submitted {
			return nil
		}
		tag, err := tx.Exec(ctx, "UPDATE video_rotation_batch_items SET status='queued' WHERE batch_id=$1 AND status='ready'", id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w：没有可旋转的视频", ErrRotationBatchState)
		}
		_, err = tx.Exec(ctx, "UPDATE video_rotation_batches SET angle=$2,submitted_at=NOW() WHERE id=$1", id, angle)
		return err
	})
}

// DeleteRotationBatchDraft removes an unconfirmed preview owned by the caller.
func (r *VideoRepository) DeleteRotationBatchDraft(ctx context.Context, id, owner uuid.UUID) error {
	_, err := r.pool.Exec(ctx, "DELETE FROM video_rotation_batches WHERE id=$1 AND requested_by=$2 AND submitted_at IS NULL", id, owner)
	return err
}

// DeleteExpiredRotationBatchDrafts discards abandoned previews independently of submitted results.
func (r *VideoRepository) DeleteExpiredRotationBatchDrafts(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, "DELETE FROM video_rotation_batches WHERE submitted_at IS NULL AND previewed_at < NOW() - INTERVAL '1 day'")
	return err
}

// ActiveRotationBatchIDs lists submitted work for the worker coordinator.
func (r *VideoRepository) ActiveRotationBatchIDs(ctx context.Context) ([]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT b.id FROM video_rotation_batches b
		WHERE b.submitted_at IS NOT NULL AND b.finished_at IS NULL
		AND NOT EXISTS (
			SELECT 1 FROM video_rotation_batch_items i JOIN video_rotation_jobs j ON j.id=i.id
			WHERE i.batch_id=b.id AND i.status='starting'
			AND (j.status IN ('queued','running') OR (j.status='cleanup' AND j.error_message=''))
		) ORDER BY b.submitted_at,b.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// ClaimRotationBatchItem retrieves the in-flight item or claims the next queued item.
func (r *VideoRepository) ClaimRotationBatchItem(ctx context.Context, id uuid.UUID) (item models.RotationBatchItem, err error) {
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT requested_by,angle FROM video_rotation_batches
			WHERE id=$1 AND submitted_at IS NOT NULL AND finished_at IS NULL FOR UPDATE`, id).Scan(&item.RequestedBy, &item.Angle); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		err := tx.QueryRow(ctx, `
			SELECT id,video_id,status,version FROM video_rotation_batch_items
			WHERE batch_id=$1 AND status IN ('starting','queued')
			ORDER BY (status='starting') DESC, position LIMIT 1`, id).Scan(&item.ID, &item.VideoID, &item.Status, &item.Version)
		if errors.Is(err, pgx.ErrNoRows) {
			_, err = tx.Exec(ctx, "UPDATE video_rotation_batches SET finished_at=NOW() WHERE id=$1", id)
			return err
		}
		if err != nil {
			return err
		}
		item.BatchID = id
		if item.Status == "queued" {
			_, err = tx.Exec(ctx, "UPDATE video_rotation_batch_items SET status='starting' WHERE id=$1", item.ID)
		}
		return err
	})
	return item, err
}

// CompleteRotationBatchItem records the terminal outcome of a claimed item.
func (r *VideoRepository) CompleteRotationBatchItem(ctx context.Context, item models.RotationBatchItem, status, reason string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE video_rotation_batch_items SET status=$2,reason=$3 WHERE id=$1 AND status='starting'`, item.ID, status, reason)
	return err
}

const stoppedRotationJob = "批次已停止，视频未开始旋转"

// StopRotationBatch stops pending items while leaving a running job to finish.
func (r *VideoRepository) StopRotationBatch(ctx context.Context, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var finished bool
		err := tx.QueryRow(ctx, `
			SELECT finished_at IS NOT NULL FROM video_rotation_batches WHERE id=$1 AND submitted_at IS NOT NULL FOR UPDATE`, id).Scan(&finished)
		if err != nil || finished {
			return err
		}
		// StartRotation and this update compete for the same job row. Only a queued
		// job can be stopped, and a stopped job never enters the worker's running state.
		if _, err = tx.Exec(ctx, `UPDATE video_rotation_jobs j SET status='failed',error_message=$2,updated_at=NOW()
			FROM video_rotation_batch_items i WHERE i.batch_id=$1 AND i.status='starting' AND i.id=j.id AND j.status='queued'`, id, stoppedRotationJob); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE video_rotation_batch_items i SET status='stopped'
			WHERE i.batch_id=$1 AND (i.status='queued' OR (i.status='starting' AND NOT EXISTS (
				SELECT 1 FROM video_rotation_jobs j WHERE j.id=i.id AND j.error_message <> $2
			)))`, id, stoppedRotationJob); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE video_rotation_batches SET finished_at=NOW() WHERE id=$1
			AND NOT EXISTS (SELECT 1 FROM video_rotation_batch_items WHERE batch_id=$1 AND status='starting')`, id)
		return err
	})
}

const rotationBatchSummary = `
	SELECT b.id,COALESCE(b.angle,0),b.created_at,b.previewed_at,b.submitted_at,b.finished_at,
	       COALESCE(max(i.temporary_bytes),0),count(i.id),
	       count(*) FILTER (WHERE i.status='checking'),count(*) FILTER (WHERE i.status='ready'),
	       count(*) FILTER (WHERE i.status='queued'),count(*) FILTER (WHERE i.status='starting'),
	       count(*) FILTER (WHERE i.status='cleanup' AND j.status IS DISTINCT FROM 'succeeded'),
	       count(*) FILTER (WHERE i.status='succeeded' OR (i.status='cleanup' AND j.status='succeeded')),
	       count(*) FILTER (WHERE i.status='skipped'),
	       count(*) FILTER (WHERE i.status='failed'),count(*) FILTER (WHERE i.status='stopped')
	FROM video_rotation_batches b LEFT JOIN video_rotation_batch_items i ON i.batch_id=b.id
	LEFT JOIN video_rotation_jobs j ON j.id=i.id AND i.status='cleanup'`

func scanRotationBatch(row pgx.Row) (b models.RotationBatch, err error) {
	err = row.Scan(&b.ID, &b.Angle, &b.CreatedAt, &b.PreviewedAt, &b.SubmittedAt, &b.FinishedAt, &b.TemporaryBytes,
		&b.Counts.Total, &b.Counts.Checking, &b.Counts.Ready, &b.Counts.Queued, &b.Counts.Starting, &b.Counts.Cleanup,
		&b.Counts.Succeeded, &b.Counts.Skipped, &b.Counts.Failed, &b.Counts.Stopped)
	return b, err
}

// RecentRotationBatches returns all active submissions and the most recently finished batch.
func (r *VideoRepository) RecentRotationBatches(ctx context.Context) ([]models.RotationBatch, error) {
	rows, err := r.pool.Query(ctx, rotationBatchSummary+`
		WHERE (b.submitted_at IS NOT NULL AND b.finished_at IS NULL)
		  OR b.id=(SELECT id FROM video_rotation_batches WHERE finished_at IS NOT NULL ORDER BY finished_at DESC,id LIMIT 1)
		GROUP BY b.id ORDER BY (b.finished_at IS NULL) DESC,COALESCE(b.finished_at,b.submitted_at) DESC,b.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.RotationBatch, error) {
		return scanRotationBatch(row)
	})
}

// RotationBatchDetail returns a consistent summary and one page of item results.
func (r *VideoRepository) RotationBatchDetail(ctx context.Context, id, viewer uuid.UUID, status string, page, size int) (batch models.RotationBatch, items []models.RotationBatchItem, total int, err error) {
	err = pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		batch, err = scanRotationBatch(tx.QueryRow(ctx, rotationBatchSummary+`
			WHERE b.id=$1 AND (b.requested_by=$2 OR b.submitted_at IS NOT NULL) GROUP BY b.id`, id, viewer))
		if err != nil {
			return err
		}
		if status == "skipped" {
			total = batch.Counts.Skipped
		} else {
			total = batch.Counts.Total
		}
		if page-1 > total/size {
			items = []models.RotationBatchItem{}
			return nil
		}
		rows, err := tx.Query(ctx, `
			SELECT i.id,i.video_id,i.title,
			       CASE WHEN i.status IN ('starting','cleanup') THEN COALESCE(j.status,i.status) ELSE i.status END,
			       CASE WHEN i.status IN ('starting','cleanup') THEN COALESCE(j.error_message,i.reason) ELSE i.reason END,
			       i.temporary_bytes,COALESCE(j.progress,0)
			FROM video_rotation_batch_items i LEFT JOIN video_rotation_jobs j ON j.id=i.id
			WHERE i.batch_id=$1 AND ($2='' OR i.status=$2) ORDER BY i.position LIMIT $3 OFFSET $4`, id, status, size, int64(page-1)*int64(size))
		if err != nil {
			return err
		}
		items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (item models.RotationBatchItem, err error) {
			err = row.Scan(&item.ID, &item.VideoID, &item.Title, &item.Status, &item.Reason, &item.TemporaryBytes, &item.Progress)
			return item, err
		})
		return err
	})
	return batch, items, total, err
}
