package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"video-server/internal/cloud"
)

// ErrDriveRecycleBlocked 表示文件已被关联或已提交回收。
var ErrDriveRecycleBlocked = errors.New("文件已关联、内容重复或已提交回收，请刷新后确认")

// ClaimDriveRecycle 和发布播放源使用相同的文件锁。提交后才请求 115，不跨网络持有事务。
func (r *VideoRepository) ClaimDriveRecycle(ctx context.Context, owner uuid.UUID, f cloud.DriveFile) error {
	return r.claimDriveRecycle(ctx, owner, f, nil)
}

// VideoRecycleSource 只读取视频本身关联的单文件，转本地后仍保留此来源。
func (r *VideoRepository) VideoRecycleSource(ctx context.Context, id uuid.UUID) (cloud.DriveFile, error) {
	var f cloud.DriveFile
	err := r.pool.QueryRow(ctx, `SELECT s.account_id,s.file_id,s.pick_code,s.file_name,s.sha1,s.subtitle_parent,now()
FROM video_cloud_sources s JOIN videos v ON v.id=s.video_id
WHERE s.video_id=$1 AND v.type IN ('movie','av')`, id).
		Scan(&f.Account, &f.ID, &f.Pick, &f.Name, &f.SHA, &f.Parent, &f.SeenAt)
	return f, err
}

// ClaimVideoRecycle 仅在删除视频时放行该视频自己的引用，选择器仍拒绝所有关联项。
func (r *VideoRepository) ClaimVideoRecycle(ctx context.Context, owner, id uuid.UUID, f cloud.DriveFile) error {
	return r.claimDriveRecycle(ctx, owner, f, &id)
}

func (r *VideoRepository) claimDriveRecycle(ctx context.Context, owner uuid.UUID, f cloud.DriveFile, videoID *uuid.UUID) error {
	if !f.Recyclable() || owner == uuid.Nil {
		return ErrDriveRecycleBlocked
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, f.ID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
INSERT INTO cloud_drive_recycle(account_id,file_id,parent_id,requested_by,status)
SELECT $1,$2,$3,$4,'deleting'
WHERE ($7::uuid IS NULL OR EXISTS (
    SELECT FROM video_cloud_sources s JOIN videos v ON v.id=s.video_id
    WHERE s.video_id=$7 AND s.account_id=$1 AND s.file_id=$2 AND s.pick_code=$8
      AND (s.sha1='' OR s.sha1=$5) AND v.type IN ('movie','av')))
  AND NOT EXISTS (SELECT FROM video_cloud_sources
    WHERE account_id=$1 AND (file_id=$2 OR ($5<>'' AND sha1=$5)) AND video_id IS DISTINCT FROM $7::uuid)
  AND NOT EXISTS (SELECT FROM cloud_download_tasks WHERE protocol='drive' AND cloud_user_id=$1
    AND cloud_file_id=$2 AND status NOT IN ('completed','failed','blocked'))
  AND NOT EXISTS (SELECT FROM cloud_download_file_deletions WHERE file_id=$2 AND status IN ('deleting','deleted'))
ON CONFLICT (account_id,file_id) DO UPDATE SET parent_id=$3, requested_by=$4,
    requested_at=now(), status='deleting', finished_at=NULL
WHERE cloud_drive_recycle.status='failed'
   OR LEAST($6::timestamptz,now()) > COALESCE(cloud_drive_recycle.finished_at,cloud_drive_recycle.requested_at+interval '5 minutes')`,
		f.Account, f.ID, f.Parent, owner, cloudVideoSHA(f.SHA), f.SeenAt, videoID, f.Pick)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrDriveRecycleBlocked
	}
	return tx.Commit(ctx)
}

// FinishDriveRecycle 记录明确结果。请求超时等未知结果保留保护期，避免自动重发。
func (r *VideoRepository) FinishDriveRecycle(ctx context.Context, f cloud.DriveFile, deleted bool) error {
	status := "failed"
	if deleted {
		status = "deleted"
	}
	tag, err := r.pool.Exec(ctx, `UPDATE cloud_drive_recycle SET status=$3,finished_at=now()
WHERE account_id=$1 AND file_id=$2 AND status='deleting'`, f.Account, f.ID, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrDriveRecycleBlocked
	}
	return nil
}
