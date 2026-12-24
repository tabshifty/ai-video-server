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
WHERE NOT EXISTS (SELECT FROM video_cloud_sources
    WHERE account_id=$1 AND (file_id=$2 OR ($5<>'' AND sha1=$5)))
  AND NOT EXISTS (SELECT FROM cloud_download_file_deletions WHERE file_id=$2 AND status IN ('deleting','deleted'))
ON CONFLICT (account_id,file_id) DO UPDATE SET parent_id=$3, requested_by=$4,
    requested_at=now(), status='deleting', finished_at=NULL
WHERE cloud_drive_recycle.status='failed'
   OR LEAST($6::timestamptz,now()) > COALESCE(cloud_drive_recycle.finished_at,cloud_drive_recycle.requested_at+interval '5 minutes')`,
		f.Account, f.ID, f.Parent, owner, cloudVideoSHA(f.SHA), f.SeenAt)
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
