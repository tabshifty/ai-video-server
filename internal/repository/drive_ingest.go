package repository

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

// CreateDriveTask 原子保存入库批和可恢复的单文件身份，重复选择保留首次批次与资料。
func (r *CloudIngestBatchRepository) CreateDriveTask(ctx context.Context, batch models.CloudIngestBatch, file cloud.DriveFile, title string) (models.CloudDownloadTask, bool, error) {
	var empty models.CloudDownloadTask
	if batch.VideoType != "short" || batch.CloudOnly || !file.Valid() || file.Other {
		return empty, false, errors.New("只支持从网盘选择视频导入本地短视频库")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return empty, false, err
	}
	defer tx.Rollback(ctx)
	if err = lockCloudFile(ctx, tx, file); err != nil {
		return empty, false, err
	}
	sha := cloudVideoSHA(file.SHA)
	var linked bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM video_cloud_sources
WHERE account_id=$1 AND (file_id=$2 OR (sha1<>'' AND sha1=$3)))`, file.Account, file.ID, sha).Scan(&linked); err != nil {
		return empty, false, err
	}
	if linked {
		return empty, false, ErrPreIngestSourceExists
	}

	// 复用任务唯一索引，网盘身份与 ED2K、磁力链的内容哈希互不冲突。
	key := fmt.Sprintf("drive:%x", sha256.Sum256([]byte(file.Account+":"+file.ID)))
	tag, err := tx.Exec(ctx, `
INSERT INTO cloud_download_tasks (
    source,protocol,info_hash,source_url,declared_name,declared_size,created_by,ingest_batch_id,
    ingest_title,pick_code,cloud_file_id,cloud_parent_id,cloud_user_id,cloud_file_category,drive_sha1
) VALUES ('manual','drive',$1,'',$2,NULLIF($3::bigint,0),$4,$5,NULLIF($6,''),$7,$8,NULLIF($9,''),$10,1,$11)
ON CONFLICT (info_hash) DO NOTHING`,
		key, file.Name, file.Size, batch.CreatedBy, batch.ID, title, file.Pick, file.ID, file.Parent, file.Account, sha)
	if err != nil {
		return empty, false, fmt.Errorf("创建网盘本地下载任务: %w", err)
	}
	task, err := NewCloudDownloadRepositoryWithTx(tx).GetByInfoHash(ctx, key)
	if err != nil {
		return empty, false, err
	}
	return task, tag.RowsAffected() == 1, tx.Commit(ctx)
}
