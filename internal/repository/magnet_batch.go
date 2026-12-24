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

// MagnetFile 对外只返回候选编号和展示信息，播放凭据仅供后台核验。
type MagnetFile struct {
	ID      uuid.UUID       `json:"id"`
	Path    string          `json:"path"`
	Size    int64           `json:"size"`
	Suspect bool            `json:"suspect"`
	Linked  bool            `json:"linked"`
	File    cloud.DriveFile `json:"-"`
}

type MagnetMember struct {
	ID         int64        `json:"id"`
	Name       string       `json:"name"`
	Status     string       `json:"status"`
	TargetPath string       `json:"target_path,omitempty"`
	Progress   float64      `json:"progress"`
	State      string       `json:"state"`
	Note       string       `json:"note"`
	Files      []MagnetFile `json:"files"`
}

// ClaimMagnetScan 下载完成后独立认领扫描。工作进程退出后允许回收过期租约。
func (r *VideoRepository) ClaimMagnetScan(ctx context.Context) (int64, time.Time, error) {
	var id int64
	var lease time.Time
	err := r.pool.QueryRow(ctx, `
 UPDATE cloud_download_tasks SET magnet_state='scanning',updated_at=now()
 WHERE id=(SELECT id FROM cloud_download_tasks WHERE status='completed'
   AND (magnet_state='pending' OR (magnet_state='scanning' AND updated_at<now()-interval '6 minutes'))
   ORDER BY updated_at,id LIMIT 1 FOR UPDATE SKIP LOCKED)
 RETURNING id,updated_at`).Scan(&id, &lease)
	return id, lease, err
}

// FinishMagnetScan 替换完整快照。过期执行者不能覆盖后续扫描。
func (r *VideoRepository) FinishMagnetScan(ctx context.Context, id int64, lease time.Time, files []MagnetFile, note string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	state := "ready"
	if note != "" {
		state = "failed"
	}
	tag, err := tx.Exec(ctx, `UPDATE cloud_download_tasks SET magnet_state=$3,magnet_note=$4,updated_at=now()
 WHERE id=$1 AND updated_at=$2 AND magnet_state='scanning'`, id, lease, state, note)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("扫描状态已变化")
	}
	if _, err = tx.Exec(ctx, "DELETE FROM cloud_magnet_files WHERE task_id=$1", id); err != nil {
		return err
	}
	if len(files) > 0 {
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"cloud_magnet_files"}, []string{"task_id", "file_id", "relative_path", "pick_code", "sha1", "size_bytes", "duration", "suspect", "seen_at"}, pgx.CopyFromSlice(len(files), func(i int) ([]any, error) {
			item := files[i]
			f := item.File
			return []any{id, f.ID, item.Path, f.Pick, cloudVideoSHA(f.SHA), f.Size, f.Duration, item.Suspect, f.SeenAt}, nil
		}))
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *VideoRepository) RetryMagnetScan(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `UPDATE cloud_download_tasks SET magnet_state='pending',magnet_note='',updated_at=now()
 WHERE id=$1 AND status='completed' AND magnet_state IN ('failed','ready')`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("扫描已开始或任务尚未完成")
	}
	return nil
}

// MagnetMembers 每次按实际来源判定已关联，兼容手动从网盘入库的文件。
func (r *VideoRepository) MagnetMembers(ctx context.Context, batch uuid.UUID) ([]MagnetMember, error) {
	rows, err := r.pool.Query(ctx, `
 SELECT t.id,coalesce(t.declared_name,''),coalesce(t.target_folder->>'path',''),t.status,coalesce(t.progress_percent,0),t.magnet_state,
 CASE WHEN t.status IN ('failed','blocked') THEN coalesce(t.error_message,'') ELSE t.magnet_note END,
 f.id,coalesce(f.relative_path,''),coalesce(f.size_bytes,0),coalesce(f.suspect,false),
 EXISTS(SELECT FROM video_cloud_sources s WHERE s.account_id=t.cloud_user_id AND
  (s.file_id=f.file_id OR (f.sha1<>'' AND s.sha1=f.sha1)))
 FROM cloud_download_tasks t LEFT JOIN cloud_magnet_files f ON f.task_id=t.id AND t.magnet_state IN ('ready','failed')
 WHERE t.ingest_batch_id=$1 AND t.magnet_state<>'' ORDER BY t.id,f.relative_path,f.id`, batch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MagnetMember{}
	for rows.Next() {
		var m MagnetMember
		var f MagnetFile
		var fileID *uuid.UUID
		if err := rows.Scan(&m.ID, &m.Name, &m.TargetPath, &m.Status, &m.Progress, &m.State, &m.Note, &fileID, &f.Path, &f.Size, &f.Suspect, &f.Linked); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != m.ID {
			m.Files = []MagnetFile{}
			out = append(out, m)
		}
		if fileID != nil {
			f.ID = *fileID
			last := &out[len(out)-1]
			last.Files = append(last.Files, f)
		}
	}
	return out, rows.Err()
}

// MagnetSelection 仅从已完成扫描的快照中取得文件和原批次，忽略客户端传入的云盘标识。
func (r *VideoRepository) MagnetSelection(ctx context.Context, key uuid.UUID) (cloud.DriveFile, models.CloudIngestBatch, error) {
	var f cloud.DriveFile
	var batch uuid.UUID
	err := r.pool.QueryRow(ctx, `SELECT t.ingest_batch_id,t.cloud_user_id,f.file_id,f.pick_code,f.sha1,f.relative_path,f.size_bytes,f.duration,f.seen_at
 FROM cloud_magnet_files f JOIN cloud_download_tasks t ON t.id=f.task_id
 WHERE f.id=$1 AND t.magnet_state IN ('ready','failed') AND t.status='completed' AND t.cloud_only AND t.protocol='magnet'`, key).
		Scan(&batch, &f.Account, &f.ID, &f.Pick, &f.SHA, &f.Name, &f.Size, &f.Duration, &f.SeenAt)
	if err != nil {
		return f, models.CloudIngestBatch{}, err
	}
	f.Name = path.Base(f.Name)
	b, err := NewCloudIngestBatchRepository(r.pool).GetByID(ctx, batch)
	return f, b, err
}

func (r *VideoRepository) MagnetPreset(ctx context.Context, id uuid.UUID) (models.CloudIngestBatch, error) {
	b, err := NewCloudIngestBatchRepository(r.pool).GetByID(ctx, id)
	if err == nil && b.MagnetMode == "" {
		err = models.ErrCloudIngestBatchNotFound
	}
	return b, err
}

func (r *VideoRepository) PublishMagnet(ctx context.Context, owner *uuid.UUID, f cloud.DriveFile, b models.CloudIngestBatch) (uuid.UUID, bool, error) {
	if b.MagnetMode == "" || !b.CloudOnly {
		return uuid.Nil, false, errors.New("无效的磁力链批次")
	}
	return r.AddCloudVideo(ctx, owner, f, cloudBatchVideoInput(b, models.CloudDownloadTask{}), 0)
}
