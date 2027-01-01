package repository

import (
	"context"
	"errors"
	"path"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

// LTXDriveFiles 列出当前扫描的候选，排除同表中的通用磁力批次。
func (r *VideoRepository) LTXDriveFiles(ctx context.Context, taskID int64) ([]models.LTXDriveFile, error) {
	rows, err := r.pool.Query(ctx, `SELECT f.id,relative_path,size_bytes,duration,ltx_code,ltx_reason,suspect
 FROM cloud_magnet_files f JOIN cloud_download_tasks t ON t.id=f.task_id
 WHERE task_id=$1 AND t.source='ltx' AND t.status='completed' ORDER BY size_bytes DESC,relative_path`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.LTXDriveFile{}
	for rows.Next() {
		var f models.LTXDriveFile
		if err = rows.Scan(&f.ID, &f.Path, &f.Size, &f.Duration, &f.Code, &f.Reason, &f.Suspect); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// LTXTarget 读取 LTX 专用保存目录，空对象表示未配置。
func (r *VideoRepository) LTXTarget(ctx context.Context) (models.CloudTarget, error) {
	var t models.CloudTarget
	err := r.pool.QueryRow(ctx, "SELECT target FROM ltx_settings WHERE singleton").Scan(&t)
	return t, err
}

// SaveLTXTarget 持久化已核实的保存目录，防止旧请求覆盖其他管理员的设置。
func (r *VideoRepository) SaveLTXTarget(ctx context.Context, previous, target models.CloudTarget) error {
	tag, err := r.pool.Exec(ctx, `UPDATE ltx_settings SET target=$1,quota_total=NULL,quota_remaining=NULL,quota_checked_at=NULL,
 monthly_total=CASE WHEN coalesce(target->>'account',$3)=$3 THEN monthly_total ELSE 0 END
 WHERE singleton AND target=$2`, target, previous, target.Account)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("目录设置已变化，请重新核对")
	}
	return nil
}

// LTXPreviewTask 要求候选属于指定条目的当前快照。
func (r *VideoRepository) LTXPreviewTask(ctx context.Context, resourceID, revision int64, candidateID uuid.UUID) (int64, error) {
	var task int64
	err := r.pool.QueryRow(ctx, `SELECT e.task_id FROM ltx_entries e JOIN cloud_magnet_files f ON e.task_id=f.task_id
 JOIN ltx_settings s ON s.target=e.target
 WHERE e.resource_id=$1 AND e.revision=$2 AND f.id=$3 AND e.state='review' AND e.lease IS NULL`, resourceID, revision, candidateID).Scan(&task)
	return task, err
}

// LTXFileSnapshot 仅向后端返回原始网盘身份，供重新核验。
func (r *VideoRepository) LTXFileSnapshot(ctx context.Context, taskID int64, candidateID uuid.UUID) (models.CloudDownloadTask, cloud.DriveFile, error) {
	var f cloud.DriveFile
	t, err := NewCloudDownloadRepository(r.pool).GetByID(ctx, taskID)
	if err != nil {
		return t, f, err
	}
	if t.Source != models.CloudDownloadSourceLTX || t.Status != models.CloudDownloadCompleted || !t.CloudOnly {
		return t, f, errors.New("未找到可用的 LTX 任务")
	}
	f.Account = t.CloudUserID
	var relative string
	err = r.pool.QueryRow(ctx, `SELECT file_id,ltx_parent,pick_code,sha1,relative_path,size_bytes,duration,seen_at,ltx_file_name FROM cloud_magnet_files
 WHERE task_id=$1 AND id=$2`, taskID, candidateID).Scan(&f.ID, &f.Parent, &f.Pick, &f.SHA, &relative, &f.Size, &f.Duration, &f.SeenAt, &f.Name)
	if err == nil && f.Name == "" {
		// 旧单文件快照的相对路径就是完整原名。旧目录候选仍按原规则复核，不匹配时重扫。
		f.Name = relative
		if f.ID != t.CloudFileID {
			f.Name = path.Base(relative)
		}
	}
	return t, f, err
}

var (
	ErrLTXSubmissionPaused  = errors.New("自动入库已暂停，等待恢复")
	ErrLTXSubmissionChanged = errors.New("资源、链接或目标目录已变化，请重新核对")
)

// ltxSubmissionAllowed 在外部检查结束后、提交权生效前最后复核，已发出的任务不受暂停影响。
func ltxSubmissionAllowed(ctx context.Context, tx pgx.Tx, t models.CloudDownloadTask) error {
	var enabled, manual bool
	err := tx.QueryRow(ctx, `SELECT e.origin='manual' OR e.origin='new' AND s.auto_new OR e.origin='history' AND s.auto_history AND (SELECT history FROM cloud_guard_ltx),e.origin='manual'
 FROM ltx_settings s JOIN ltx_entries e ON e.target=s.target JOIN ltx_resources r ON r.id=e.resource_id
 JOIN ltx_links l ON l.resource_id=r.id AND l.id=e.link_id
 WHERE e.task_id=$1 AND s.target=$2 AND r.active AND l.active AND l.error=''
 AND l.info_hash=$3 AND l.protocol=$4 AND l.raw_url=$5
 FOR UPDATE OF s FOR SHARE OF r, l`, t.ID, t.Target, t.InfoHash, t.Protocol, t.SourceURL).Scan(&enabled, &manual)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrLTXSubmissionChanged
	}
	if err != nil || manual {
		return err
	}
	if !enabled {
		return ErrLTXSubmissionPaused
	}
	q, err := readLTXQuota(tx.QueryRow(ctx, ltxQuotaQuery))
	if err != nil {
		return err
	}
	if q.monthLeft == 0 {
		return ErrLTXQuota
	}
	// 先取得提交权再访问 115。即使回执丢失也记一次，查原任务不重复记账。
	tag, err := tx.Exec(ctx, `UPDATE ltx_attempts SET auto_submitted_at=now() WHERE task_id=$1 AND auto_submitted_at IS NULL`, t.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errLTXChanged
	}
	_, err = tx.Exec(ctx, "UPDATE ltx_settings SET quota_remaining=quota_remaining-1")
	return err
}

// UpdateLTXTask 对提交、查询和完成使用同一状态及版本检查。任务完成和整份候选在同一事务交付。
func (r *VideoRepository) UpdateLTXTask(ctx context.Context, prev models.CloudDownloadTask, next *models.CloudDownloadTask, files []models.LTXDriveFile, lease uuid.UUID) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if next.Status == models.CloudDownloadSubmitting {
			if err := ltxSubmissionAllowed(ctx, tx, prev); err != nil {
				return err
			}
		}
		// 与认领及人工操作按相同顺序锁定资源、任务。只有当前租约可以改写进度和整份候选。
		var current int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM ltx_entries WHERE task_id=$1 AND target=$2
 AND lease=$3 AND lease_end>clock_timestamp() AND state='downloading'
 FOR UPDATE`, prev.ID, prev.Target, lease).Scan(&current); err != nil {
			return err
		}
		var updated time.Time
		err := tx.QueryRow(ctx, `UPDATE cloud_download_tasks SET
 status=$4, updated_at=clock_timestamp(),started_at=coalesce(started_at,now()),
 finished_at=CASE WHEN $4 IN ('failed','completed') THEN coalesce(finished_at,now()) END,
 progress_percent=$5,progress_updated_at=now(),error_message=nullif($6,''),cloud_file_id=nullif($7,''),
 cloud_parent_id=nullif($8,''),cloud_user_id=nullif($9,''),cloud_file_category=$10,pick_code=nullif($11,''),
 declared_name=$12,declared_size=$13
 WHERE id=$1 AND status=$2 AND updated_at=$3 AND source='ltx' AND cloud_only AND ingest_batch_id IS NULL AND target_folder=$14 AND info_hash=$15
 RETURNING updated_at`, prev.ID, prev.Status, prev.UpdatedAt, next.Status, next.ProgressPercent, next.ErrorMessage, next.CloudFileID, next.CloudParentID, next.CloudUserID, next.CloudFileCategory, next.PickCode, next.DeclaredName, next.DeclaredSize, prev.Target, prev.InfoHash).Scan(&updated)
		if err != nil {
			return err
		}
		next.UpdatedAt = updated
		if next.Status != models.CloudDownloadCompleted {
			return nil
		}
		if _, err = tx.Exec(ctx, "DELETE FROM cloud_magnet_files WHERE task_id=$1", prev.ID); err != nil {
			return err
		}
		if len(files) == 0 {
			return nil
		}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"cloud_magnet_files"}, []string{"id", "task_id", "file_id", "relative_path", "pick_code", "sha1", "size_bytes", "duration", "suspect", "seen_at", "ltx_parent", "ltx_code", "ltx_reason", "ltx_file_name"}, pgx.CopyFromSlice(len(files), func(i int) ([]any, error) {
			item := files[i]
			f := item.File
			return []any{item.ID, prev.ID, f.ID, item.Path, f.Pick, cloudVideoSHA(f.SHA), f.Size, f.Duration, item.Suspect, f.SeenAt, f.Parent, item.Code, item.Reason, f.Name}, nil
		}))
		return err
	})
}

// MarkLTXScanning 只展示所处阶段，完整扫描成功后才会替换可选文件。
func (r *VideoRepository) MarkLTXScanning(ctx context.Context, taskID int64, lease uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `WITH scanning AS (
 UPDATE ltx_entries SET reason='115 已下载，正在核对目录与扫描正片',updated_at=now()
 WHERE task_id=$1 AND lease=$2 AND lease_end>clock_timestamp() AND state='downloading' RETURNING task_id)
 UPDATE ltx_attempts SET state='扫描中',reason='核对本次下载的文件' WHERE task_id IN (SELECT task_id FROM scanning)`, taskID, lease)
	if err == nil && tag.RowsAffected() != 1 {
		return errLTXChanged
	}
	return err
}
