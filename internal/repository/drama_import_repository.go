package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
)

var ErrDramaImportNotFound = errors.New("drama import batch not found")

// CreateDramaImportBatch inserts a queued batch and fills its identity.
func (r *VideoRepository) CreateDramaImportBatch(ctx context.Context, b *models.DramaImportBatch) error {
	err := r.pool.QueryRow(ctx, `
INSERT INTO drama_import_batches
    (cloud_task_id, drama_id, source_path, source_kind, archive_format, status, replace_existing, created_by, episode_no)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
RETURNING id, created_at, updated_at
`, b.CloudTaskID, b.DramaID, b.SourcePath, b.SourceKind, b.ArchiveFormat, b.Status, b.ReplaceExisting, b.CreatedBy, b.EpisodeNo,
	).Scan(&b.ID, &b.CreatedAt, &b.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert drama import batch: %w", err)
	}
	return nil
}

const dramaImportSelectSQL = `
SELECT b.id, b.cloud_task_id, b.drama_id, COALESCE(d.title, ''),
       b.source_path, b.source_kind, b.archive_format, b.episode_no, b.status, b.replace_existing,
       b.total_files, b.imported_files, b.skipped_files, b.failed_files, b.error,
       b.created_by, b.created_at, b.updated_at, b.finished_at
FROM drama_import_batches b
LEFT JOIN dramas d ON d.id = b.drama_id`

func scanDramaImportBatch(row pgx.Row) (models.DramaImportBatch, error) {
	var b models.DramaImportBatch
	if err := row.Scan(&b.ID, &b.CloudTaskID, &b.DramaID, &b.DramaTitle,
		&b.SourcePath, &b.SourceKind, &b.ArchiveFormat, &b.EpisodeNo, &b.Status, &b.ReplaceExisting,
		&b.TotalFiles, &b.ImportedFiles, &b.SkippedFiles, &b.FailedFiles, &b.Error,
		&b.CreatedBy, &b.CreatedAt, &b.UpdatedAt, &b.FinishedAt); err != nil {
		return models.DramaImportBatch{}, err
	}
	return b, nil
}

// GetDramaImportBatch returns one batch without file rows.
func (r *VideoRepository) GetDramaImportBatch(ctx context.Context, id uuid.UUID) (models.DramaImportBatch, error) {
	b, err := scanDramaImportBatch(r.pool.QueryRow(ctx, dramaImportSelectSQL+" WHERE b.id=$1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return models.DramaImportBatch{}, ErrDramaImportNotFound
	}
	if err != nil {
		return models.DramaImportBatch{}, fmt.Errorf("get drama import batch: %w", err)
	}
	return b, nil
}

// GetDramaImportBatchByTask returns the batch already created for one 115 task.
func (r *VideoRepository) GetDramaImportBatchByTask(ctx context.Context, taskID int64) (models.DramaImportBatch, bool, error) {
	b, err := scanDramaImportBatch(r.pool.QueryRow(ctx, dramaImportSelectSQL+" WHERE b.cloud_task_id=$1", taskID))
	if errors.Is(err, pgx.ErrNoRows) {
		return models.DramaImportBatch{}, false, nil
	}
	if err != nil {
		return models.DramaImportBatch{}, false, fmt.Errorf("get drama import batch by task: %w", err)
	}
	return b, true, nil
}

// ListDramaImportFiles returns recorded file results ordered by insertion.
func (r *VideoRepository) ListDramaImportFiles(ctx context.Context, batchID uuid.UUID) ([]models.DramaImportFile, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, relative_path, episode_no, video_id, status, reason, created_at
FROM drama_import_files
WHERE batch_id=$1
ORDER BY id ASC
`, batchID)
	if err != nil {
		return nil, fmt.Errorf("list drama import files: %w", err)
	}
	defer rows.Close()

	items := make([]models.DramaImportFile, 0, 32)
	for rows.Next() {
		var f models.DramaImportFile
		if err := rows.Scan(&f.ID, &f.RelativePath, &f.EpisodeNo, &f.VideoID, &f.Status, &f.Reason, &f.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan drama import file: %w", err)
		}
		items = append(items, f)
	}
	return items, rows.Err()
}

// SetDramaImportBatchStatus updates status and error and touches updated_at.
func (r *VideoRepository) SetDramaImportBatchStatus(ctx context.Context, id uuid.UUID, status, errMsg string) error {
	tag, err := r.pool.Exec(ctx, `
UPDATE drama_import_batches SET status=$2, error=$3, updated_at=NOW() WHERE id=$1
`, id, status, errMsg)
	if err != nil {
		return fmt.Errorf("update drama import status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDramaImportNotFound
	}
	return nil
}

// SetDramaImportBatchTotal records how many video files were found.
func (r *VideoRepository) SetDramaImportBatchTotal(ctx context.Context, id uuid.UUID, total int) error {
	if _, err := r.pool.Exec(ctx, `
UPDATE drama_import_batches SET total_files=$2, updated_at=NOW() WHERE id=$1
`, id, total); err != nil {
		return fmt.Errorf("update drama import total: %w", err)
	}
	return nil
}

// UpdateDramaImportBatchProgress writes the running counters.
func (r *VideoRepository) UpdateDramaImportBatchProgress(ctx context.Context, id uuid.UUID, imported, skipped, failed int) error {
	if _, err := r.pool.Exec(ctx, `
UPDATE drama_import_batches
SET imported_files=$2, skipped_files=$3, failed_files=$4, updated_at=NOW()
WHERE id=$1
`, id, imported, skipped, failed); err != nil {
		return fmt.Errorf("update drama import progress: %w", err)
	}
	return nil
}

// FinishDramaImportBatch writes the terminal status and counters.
func (r *VideoRepository) FinishDramaImportBatch(ctx context.Context, id uuid.UUID, status, errMsg string, imported, skipped, failed int) error {
	tag, err := r.pool.Exec(ctx, `
UPDATE drama_import_batches
SET status=$2, error=$3, imported_files=$4, skipped_files=$5, failed_files=$6,
    updated_at=NOW(), finished_at=NOW()
WHERE id=$1
`, id, status, errMsg, imported, skipped, failed)
	if err != nil {
		return fmt.Errorf("finish drama import batch: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDramaImportNotFound
	}
	return nil
}

// AddDramaImportFile appends one per-file result.
func (r *VideoRepository) AddDramaImportFile(ctx context.Context, batchID uuid.UUID, file models.DramaImportFile) error {
	_, err := r.pool.Exec(ctx, `
INSERT INTO drama_import_files (batch_id, relative_path, episode_no, video_id, status, reason)
VALUES ($1,$2,$3,$4,$5,$6)
`, batchID, file.RelativePath, file.EpisodeNo, file.VideoID, file.Status, file.Reason)
	if err != nil {
		return fmt.Errorf("insert drama import file: %w", err)
	}
	return nil
}

// ResetDramaImportBatch clears per-file results and returns a failed or
// partial batch to queued so a corrected password can be retried.
func (r *VideoRepository) ResetDramaImportBatch(ctx context.Context, id uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin reset drama import tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM drama_import_files WHERE batch_id=$1`, id); err != nil {
		return fmt.Errorf("clear drama import files: %w", err)
	}
	tag, err := tx.Exec(ctx, `
UPDATE drama_import_batches
SET status='queued', error='', total_files=0, imported_files=0, skipped_files=0, failed_files=0,
    finished_at=NULL, updated_at=NOW()
WHERE id=$1
`, id)
	if err != nil {
		return fmt.Errorf("reset drama import batch: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDramaImportNotFound
	}
	return tx.Commit(ctx)
}

// ListDramaImportSummariesByTaskIDs returns the latest batch per 115 task.
func (r *VideoRepository) ListDramaImportSummariesByTaskIDs(ctx context.Context, taskIDs []int64) (map[int64]models.CloudDownloadDramaImportSummary, error) {
	out := make(map[int64]models.CloudDownloadDramaImportSummary, len(taskIDs))
	if len(taskIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
SELECT b.cloud_task_id, b.id, b.status, b.drama_id, COALESCE(d.title, ''),
       b.imported_files, b.failed_files
FROM drama_import_batches b
LEFT JOIN dramas d ON d.id = b.drama_id
WHERE b.cloud_task_id = ANY($1::bigint[])
`, taskIDs)
	if err != nil {
		return nil, fmt.Errorf("list drama import summaries: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var taskID int64
		var item models.CloudDownloadDramaImportSummary
		if err := rows.Scan(&taskID, &item.ID, &item.Status, &item.DramaID, &item.DramaTitle, &item.ImportedFiles, &item.FailedFiles); err != nil {
			return nil, fmt.Errorf("scan drama import summary: %w", err)
		}
		out[taskID] = item
	}
	return out, rows.Err()
}
