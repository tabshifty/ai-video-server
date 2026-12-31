package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"video-server/internal/models"
)

// CloudDownloadRepository persists cloud download tasks.
type CloudDownloadRepository struct {
	pool      cloudDownloadDB
	lockTasks bool
}

type cloudDownloadDB interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// NewCloudDownloadRepositoryWithTx shares task persistence with an atomic integration operation.
func NewCloudDownloadRepositoryWithTx(tx pgx.Tx) *CloudDownloadRepository {
	return &CloudDownloadRepository{pool: tx, lockTasks: true}
}

// NewCloudDownloadRepository builds the repository.
func NewCloudDownloadRepository(pool *pgxpool.Pool) *CloudDownloadRepository {
	return &CloudDownloadRepository{pool: pool}
}

const cloudDownloadSelect = `
SELECT
    t.id,
    t.cloud_only, t.target_folder,t.magnet_state,t.magnet_note,
    EXISTS (
        SELECT 1 FROM video_cloud_sources s
        WHERE s.account_id = t.cloud_user_id AND s.file_id = t.cloud_file_id AND NOT s.localized
    ) AS cloud_playback_linked,
    t.pre_video_id,
    t.post_id,
    COALESCE(p.title, ''),
    t.source,
    t.protocol,
    t.info_hash,
    t.source_url,
    COALESCE(t.declared_name, ''),
    t.declared_size,
    t.status,
    COALESCE(t.blocked_reason, ''),
    COALESCE(t.error_message, ''),
    t.retry_count,
    COALESCE(t.pick_code, ''),
    COALESCE(t.cloud_file_id, ''),
    COALESCE(t.cloud_parent_id, ''),
    COALESCE(t.cloud_user_id, ''),
    COALESCE(t.cloud_file_category, 0),
    t.drive_sha1,
    COALESCE(t.cloud_status, ''),
    t.progress_percent,
    t.progress_updated_at,
    COALESCE(t.local_path, ''),
    t.download_triggered_at,
    t.guard_transfer,
    t.local_file_deleted_at,
    t.local_file_deleted_by,
    t.ingest_batch_id,
    COALESCE(t.ingest_title, ''),
    t.ingest_forced,
    t.created_by,
    t.created_at,
    t.updated_at,
    t.started_at,
    t.finished_at,
    t.archived_at
FROM cloud_download_tasks t
LEFT JOIN collected_forum_posts p ON p.id = t.post_id`

func scanCloudDownload(row interface{ Scan(...any) error }) (models.CloudDownloadTask, error) {
	var task models.CloudDownloadTask
	err := row.Scan(
		&task.ID,
		&task.CloudOnly, &task.Target, &task.MagnetState, &task.MagnetNote, &task.CloudPlaybackLinked, &task.PreVideoID, &task.PostID,
		&task.PostTitle,
		&task.Source,
		&task.Protocol,
		&task.InfoHash,
		&task.SourceURL,
		&task.DeclaredName,
		&task.DeclaredSize,
		&task.Status,
		&task.BlockedReason,
		&task.ErrorMessage,
		&task.RetryCount,
		&task.PickCode,
		&task.CloudFileID,
		&task.CloudParentID,
		&task.CloudUserID,
		&task.CloudFileCategory,
		&task.DriveSHA1,
		&task.CloudStatus,
		&task.ProgressPercent,
		&task.ProgressUpdatedAt,
		&task.LocalPath,
		&task.DownloadTriggeredAt,
		&task.GuardTransfer,
		&task.LocalFileDeletedAt,
		&task.LocalFileDeletedBy,
		&task.IngestBatchID,
		&task.IngestTitle,
		&task.IngestForced,
		&task.CreatedBy,
		&task.CreatedAt,
		&task.UpdatedAt,
		&task.StartedAt,
		&task.FinishedAt,
		&task.ArchivedAt,
	)
	return task, err
}

// CreateOrGet inserts a task unless the info hash is already tracked. The
// bool reports whether this call created the row.
func (r *CloudDownloadRepository) CreateOrGet(ctx context.Context, task models.CloudDownloadTask) (models.CloudDownloadTask, bool, error) {
	source := strings.TrimSpace(task.Source)
	if source == "" {
		// Match the column default; the service normally resolves the source
		// before reaching the repository.
		source = models.CloudDownloadSourceForumPost
	}
	tag, err := r.pool.Exec(ctx, `
INSERT INTO cloud_download_tasks (post_id, source, protocol, info_hash, source_url, declared_name, declared_size, status, created_by,cloud_only,ingest_batch_id,ingest_title,ingest_forced,target_folder,magnet_state)
VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, $9, $10, $11, NULLIF($12, ''), $13, $14, $15)
ON CONFLICT (info_hash) DO NOTHING`,
		task.PostID, source, task.Protocol, task.InfoHash, task.SourceURL, task.DeclaredName, task.DeclaredSize, task.Status, task.CreatedBy, task.CloudOnly, task.IngestBatchID, task.IngestTitle, task.IngestForced, task.Target, task.MagnetState)
	if err != nil {
		return models.CloudDownloadTask{}, false, fmt.Errorf("insert cloud download task: %w", err)
	}
	existing, err := r.GetByInfoHash(ctx, task.InfoHash)
	if err != nil {
		return models.CloudDownloadTask{}, false, err
	}
	return existing, tag.RowsAffected() > 0, nil
}

// GetByInfoHash returns a task by its normalized info hash.
func (r *CloudDownloadRepository) GetByInfoHash(ctx context.Context, infoHash string) (models.CloudDownloadTask, error) {
	query := cloudDownloadSelect + ` WHERE t.info_hash = $1`
	if r.lockTasks {
		query += ` FOR UPDATE OF t`
	}
	row := r.pool.QueryRow(ctx, query, infoHash)
	task, err := scanCloudDownload(row)
	if err != nil {
		return models.CloudDownloadTask{}, fmt.Errorf("get cloud download task by hash: %w", err)
	}
	return task, nil
}

// GetByID returns a task by primary key.
func (r *CloudDownloadRepository) GetByID(ctx context.Context, id int64) (models.CloudDownloadTask, error) {
	row := r.pool.QueryRow(ctx, cloudDownloadSelect+` WHERE t.id = $1`, id)
	task, err := scanCloudDownload(row)
	if err != nil {
		return models.CloudDownloadTask{}, fmt.Errorf("get cloud download task: %w", err)
	}
	return task, nil
}

// SetArchived 只修改列表可见性，不刷新用于判断下载心跳的 updated_at。
func (r *CloudDownloadRepository) SetArchived(ctx context.Context, ids []int64, archived bool) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE cloud_download_tasks
SET archived_at = CASE WHEN $2 THEN now() ELSE NULL END
WHERE id = ANY($1) AND source<>'ltx' AND (archived_at IS NOT NULL) <> $2`, ids, archived)
	if err != nil {
		return 0, fmt.Errorf("set cloud download archive: %w", err)
	}
	return tag.RowsAffected(), nil
}

// List 返回当前或已归档任务，计数和分页共用过滤条件。
func (r *CloudDownloadRepository) List(ctx context.Context, filter models.CloudDownloadFilter, page, pageSize int) ([]models.CloudDownloadTask, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	where := "WHERE t.archived_at IS NULL"
	if filter.Archived {
		where = "WHERE t.archived_at IS NOT NULL"
	}
	where += " AND t.source <> 'ltx'"
	args := []any{}
	if status := filter.Status; status != "" {
		args = append(args, status)
		where += fmt.Sprintf(" AND t.status = $%d", len(args))
	}
	if filter.Filename != "" {
		args = append(args, filter.Filename)
		where += fmt.Sprintf(" AND strpos(lower(t.declared_name), lower($%d::text)) > 0", len(args))
	}
	if batchID := filter.IngestBatchID; batchID != nil {
		args = append(args, *batchID)
		where += fmt.Sprintf(" AND t.ingest_batch_id = $%d", len(args))
	}

	var total int
	if err := r.pool.QueryRow(ctx, "SELECT COUNT(*) FROM cloud_download_tasks t "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count cloud download tasks: %w", err)
	}

	args = append(args, pageSize, (page-1)*pageSize)
	query := fmt.Sprintf("%s %s ORDER BY t.id DESC LIMIT $%d OFFSET $%d", cloudDownloadSelect, where, len(args)-1, len(args))
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list cloud download tasks: %w", err)
	}
	defer rows.Close()

	tasks := make([]models.CloudDownloadTask, 0, pageSize)
	for rows.Next() {
		task, err := scanCloudDownload(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan cloud download task: %w", err)
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return tasks, total, nil
}

// SetStatus updates the lifecycle status and the human-facing reason fields.
func (r *CloudDownloadRepository) SetStatus(ctx context.Context, id int64, status, blockedReason, errorMessage string) error {
	_, err := r.pool.Exec(ctx, `
UPDATE cloud_download_tasks SET
    status = $2,
    blocked_reason = NULLIF($3, ''),
    error_message = NULLIF($4, ''),
    started_at = CASE WHEN $2 IN ('submitting', 'queued', 'downloading') AND started_at IS NULL THEN now() ELSE started_at END,
    finished_at = CASE WHEN $2 IN ('completed', 'failed') THEN now() ELSE finished_at END,
    updated_at = now()
WHERE id = $1 AND NOT (cloud_only AND status='completed')`, id, status, blockedReason, errorMessage)
	if err != nil {
		return fmt.Errorf("set cloud download status: %w", err)
	}
	return nil
}

// Touch refreshes updated_at without changing the lifecycle state. The worker
// calls it periodically while waiting on a long 115 task or a local file, so
// the reconciler can tell a live attempt from an abandoned one.
func (r *CloudDownloadRepository) Touch(ctx context.Context, id int64) error {
	_, err := r.pool.Exec(ctx, `
UPDATE cloud_download_tasks SET updated_at = now()
WHERE id = $1 AND status NOT IN ('completed', 'failed')`, id)
	if err != nil {
		return fmt.Errorf("touch cloud download task: %w", err)
	}
	return nil
}

// RequeueStale atomically takes ownership of a stale non-terminal row and
// moves it back to pending with a fresh retry generation. The conditional
// update prevents two reconciler instances from recovering the same row, and
// preserving download_triggered_at avoids triggering a second native download
// when the worker resumes an already-started transfer.
func (r *CloudDownloadRepository) RequeueStale(ctx context.Context, id int64, staleBefore time.Time) (int, bool, error) {
	var retryCount int
	err := r.pool.QueryRow(ctx, `
UPDATE cloud_download_tasks SET
    status = 'pending',
    retry_count = retry_count + 1,
    blocked_reason = NULL,
    error_message = NULL,
    finished_at = NULL,
    updated_at = now()
WHERE id = $1
  AND status IN ('submitting', 'queued', 'ready', 'downloading')
  AND updated_at < $2
RETURNING retry_count`, id, staleBefore).Scan(&retryCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("requeue stale cloud download task: %w", err)
	}
	return retryCount, true, nil
}

// SetProgress records the 115-side percentage.
func (r *CloudDownloadRepository) SetProgress(ctx context.Context, id int64, percent float64, cloudStatus string) error {
	_, err := r.pool.Exec(ctx, `
UPDATE cloud_download_tasks SET
    progress_percent = $2,
    cloud_status = NULLIF($3, ''),
    progress_updated_at = now(),
    updated_at = now()
WHERE id = $1 AND NOT (cloud_only AND status='completed')`, id, percent, cloudStatus)
	if err != nil {
		return fmt.Errorf("set cloud download progress: %w", err)
	}
	return nil
}

// SetReady records the pick code and the actual 115 cloud file identity once
// 115 reports the file is available.
func (r *CloudDownloadRepository) SetReady(ctx context.Context, id int64, pickCode, cloudFileID, cloudParentID, cloudUserID string, cloudFileCategory int) error {
	_, err := r.pool.Exec(ctx, `
UPDATE cloud_download_tasks SET
    pick_code = COALESCE(NULLIF($2, ''), pick_code),
    cloud_file_id = COALESCE(NULLIF($3, ''), cloud_file_id),
    cloud_parent_id = COALESCE(NULLIF($4, ''), cloud_parent_id),
    cloud_user_id = COALESCE(NULLIF($5, ''), cloud_user_id),
    cloud_file_category = CASE WHEN $6 > 0 THEN $6 ELSE cloud_file_category END,
    status = $7,
    progress_percent = 100,
    progress_updated_at = now(),
    updated_at = now()
WHERE id = $1 AND NOT (cloud_only AND status='completed')`, id, pickCode, cloudFileID, cloudParentID, cloudUserID, cloudFileCategory, models.CloudDownloadReady)
	if err != nil {
		return fmt.Errorf("set cloud download ready: %w", err)
	}
	return nil
}

// SetCloudFileIDs stores the lazily resolved 115 delete_file_id/wp_path_id for
// historical tasks that predate these columns.
func (r *CloudDownloadRepository) SetCloudFileIDs(ctx context.Context, id int64, cloudFileID, cloudParentID, cloudUserID string, cloudFileCategory int) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE cloud_download_tasks SET
    cloud_file_id = COALESCE(NULLIF($2, ''), cloud_file_id),
    cloud_parent_id = COALESCE(NULLIF($3, ''), cloud_parent_id),
    cloud_user_id = COALESCE(NULLIF($4, ''), cloud_user_id),
    cloud_file_category = CASE WHEN $5 > 0 THEN $5 ELSE cloud_file_category END,
    updated_at = now()
WHERE id = $1
  AND (cloud_file_id IS NULL OR cloud_file_id = '' OR cloud_file_id = $2)`, id, cloudFileID, cloudParentID, cloudUserID, cloudFileCategory)
	if err != nil {
		return false, fmt.Errorf("set cloud download file ids: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// MarkLocalFileDeleted records an explicit admin deletion of the downloaded
// file. It never changes the download status and is idempotent: an existing
// timestamp is kept so the first actor and time survive retries.
func (r *CloudDownloadRepository) MarkLocalFileDeleted(ctx context.Context, id int64, deletedBy *uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `
UPDATE cloud_download_tasks SET
    local_file_deleted_at = COALESCE(local_file_deleted_at, now()),
    local_file_deleted_by = COALESCE(local_file_deleted_by, $2),
    updated_at = now()
WHERE id = $1`, id, deletedBy)
	if err != nil {
		return fmt.Errorf("mark cloud download local file deleted: %w", err)
	}
	return nil
}

// SetLocalPath records the downloaded file path and completes the task.
func (r *CloudDownloadRepository) SetLocalPath(ctx context.Context, id int64, localPath string) error {
	_, err := r.pool.Exec(ctx, `
UPDATE cloud_download_tasks SET
    local_path = NULLIF($2, ''), guard_transfer=NULL,
    local_file_deleted_at = NULL,
    local_file_deleted_by = NULL,
    status = $3,
    finished_at = now(),
    updated_at = now()
WHERE id = $1`, id, localPath, models.CloudDownloadCompleted)
	if err != nil {
		return fmt.Errorf("set cloud download local path: %w", err)
	}
	return nil
}

// ClaimDownloadTrigger atomically claims the one-shot native download trigger.
// A redelivered or concurrent job that loses the claim must not trigger again.
func (r *CloudDownloadRepository) ClaimDownloadTrigger(ctx context.Context, id int64, previous *time.Time) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE cloud_download_tasks SET
    download_triggered_at = now(),
    updated_at = now()
WHERE id = $1 AND status = 'ready' AND guard_transfer IS NULL
  AND download_triggered_at IS NOT DISTINCT FROM $2::timestamptz`, id, previous)
	if err != nil {
		return false, fmt.Errorf("claim cloud download trigger: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// ListUnfinished returns tasks that may still need a worker job. Used by the
// startup/periodic reconciliation; terminal and manually blocked rows are
// intentionally excluded. The retry_count is needed to build the asynq task
// ID: a manual retry bumps it and therefore gets a fresh unique ID.
func (r *CloudDownloadRepository) ListUnfinished(ctx context.Context, limit int) ([]models.CloudDownloadTask, error) {
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	query := cloudDownloadSelect + `
 WHERE t.source <> 'ltx' AND t.status IN ('pending', 'submitting', 'queued', 'ready', 'downloading')
 ORDER BY t.updated_at ASC
 LIMIT $1`
	rows, err := r.pool.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("list unfinished cloud download tasks: %w", err)
	}
	defer rows.Close()

	tasks := make([]models.CloudDownloadTask, 0, limit)
	for rows.Next() {
		task, err := scanCloudDownload(rows)
		if err != nil {
			return nil, fmt.Errorf("scan unfinished cloud download task: %w", err)
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return tasks, nil
}

// BumpRetry increments the retry counter and requeues a failed/blocked task.
// The bool reports whether this call won the conditional update; a concurrent
// retry that already moved the row must not enqueue a second job.
func (r *CloudDownloadRepository) BumpRetry(ctx context.Context, id int64) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE cloud_download_tasks SET
    retry_count = retry_count + 1,
    status = 'pending',
    blocked_reason = NULL,
    error_message = NULL,
    finished_at = NULL,
    updated_at = now()
WHERE id = $1 AND source <> 'ltx' AND status IN ('failed', 'blocked')`, id)
	if err != nil {
		return false, fmt.Errorf("retry cloud download: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// ReopenDownload starts a new local transfer only for the completed attempt
// inspected by the admin. Preserve the original path and deletion audit until
// SetLocalPath confirms the file is back.
func (r *CloudDownloadRepository) ReopenDownload(ctx context.Context, id int64, retryCount int) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE cloud_download_tasks SET
    retry_count = retry_count + 1, status = 'pending',
    download_triggered_at = NULL, finished_at = NULL,
    progress_percent = NULL, progress_updated_at = NULL, cloud_status = NULL,
    blocked_reason = NULL, error_message = NULL, updated_at = now()
WHERE id = $1 AND source <> 'ltx' AND status = 'completed' AND retry_count = $2
  AND NOT EXISTS (SELECT 1 FROM cloud_download_imports WHERE task_id = $1 AND status NOT IN ('failed','imported','skipped_existing'))
  AND NOT EXISTS (SELECT 1 FROM drama_import_batches WHERE cloud_task_id = $1 AND status NOT IN ('failed','completed'))
  AND NOT EXISTS (SELECT 1 FROM cloud_download_file_deletions WHERE task_id = $1 AND status = 'deleting')`, id, retryCount)
	if err != nil {
		return false, fmt.Errorf("reopen cloud download: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// ForumED2KLinks returns the original links of one visible forum post.
func (r *CloudDownloadRepository) ForumED2KLinks(ctx context.Context, postID uuid.UUID) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
SELECT r.value
FROM collected_forum_post_resources r
JOIN collected_forum_posts p ON p.id = r.post_id
WHERE r.post_id = $1 AND r.kind = 'ed2k'
  AND p.filter_decision = 'included' AND p.inspection_status IN ('inspected', 'restricted')`, postID)
	if err != nil {
		return nil, fmt.Errorf("load forum links: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// StatusByHashes returns the compact status map used by the forum list.
func (r *CloudDownloadRepository) StatusByHashes(ctx context.Context, infoHashes []string) (map[string]models.CloudDownloadStatus, error) {
	out := make(map[string]models.CloudDownloadStatus, len(infoHashes))
	if len(infoHashes) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
SELECT t.info_hash, t.id, t.status, COALESCE(t.blocked_reason, ''),
       t.ingest_batch_id,
       CASE WHEN d.status = 'completed' THEN 'imported'
            WHEN d.status IN ('queued','extracting','importing') THEN 'queued'
            ELSE COALESCE(i.status, '') END,
       t.local_file_deleted_at IS NOT NULL
FROM cloud_download_tasks t
LEFT JOIN cloud_download_imports i ON i.task_id = t.id
LEFT JOIN drama_import_batches d ON d.cloud_task_id = t.id
WHERE t.info_hash = ANY($1) AND t.source<>'ltx'`, infoHashes)
	if err != nil {
		return nil, fmt.Errorf("cloud download statuses: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var hash string
		var status models.CloudDownloadStatus
		if err := rows.Scan(&hash, &status.TaskID, &status.Status, &status.BlockedReason,
			&status.IngestBatchID, &status.ImportStatus, &status.LocalFileDeleted); err != nil {
			return nil, fmt.Errorf("scan cloud download status: %w", err)
		}
		out[hash] = status
	}
	return out, rows.Err()
}

// CompleteMagnet 原子保存 115 实际结果，不以磁力链声明的名称或大小识别视频。
func (r *CloudDownloadRepository) CompleteMagnet(ctx context.Context, id int64, result models.CloudDownloadTask) error {
	_, err := r.pool.Exec(ctx, `
UPDATE cloud_download_tasks SET status='completed', progress_percent=100, progress_updated_at=now(),
    finished_at=now(), updated_at=now(), blocked_reason=NULL, error_message=NULL,
    declared_name=$2, declared_size=$3, cloud_file_id=$4, cloud_parent_id=$5,
    cloud_user_id=$6, cloud_file_category=$7, pick_code=$8
WHERE id=$1 AND source<>'ltx' AND cloud_only AND protocol='magnet' AND (ingest_batch_id IS NULL OR magnet_state='pending')
  AND status IN ('pending','submitting','queued','ready')`, id, result.DeclaredName, result.DeclaredSize, result.CloudFileID, result.CloudParentID, result.CloudUserID, result.CloudFileCategory, result.PickCode)
	return err
}
