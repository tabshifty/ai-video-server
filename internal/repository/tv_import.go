package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

// TVImportStatus 只展示管理员处理当前批次所需的状态。
type TVImportStatus struct {
	ID       uuid.UUID `json:"id"`
	TaskID   int64     `json:"task_id,omitempty"`
	Name     string    `json:"name"`
	State    string    `json:"state"`
	Path     string    `json:"path"`
	Progress float64   `json:"progress"`
	Reused   bool      `json:"reused"`
	Note     string    `json:"note"`
}

type TVImportJob struct {
	ID, Lease, Batch, Owner          uuid.UUID
	TaskID                           int64
	Account, Directory, Digest, Note string
	Entry                            cloud.ShareEntry
	Attempts                         int
}

func (r *VideoRepository) OwnsTVImportBatch(ctx context.Context, owner, batch uuid.UUID) error {
	var id uuid.UUID
	return r.pool.QueryRow(ctx, "SELECT id FROM tv_batches WHERE owner_id=$1 AND id=$2", owner, batch).Scan(&id)
}

// AddTVMagnet 与原磁力下载共用任务表和 BTIH 唯一键。配集关联与任务同事务创建，
// 重复提交不修改目标、不触发失败任务重试，也不设置电影批次的自动发布策略。
func (r *VideoRepository) AddTVMagnet(ctx context.Context, owner, batch uuid.UUID, target models.CloudTarget, link cloud.Link) (models.CloudDownloadTask, bool, error) {
	var t models.CloudDownloadTask
	var created bool
	if link.Kind != cloud.KindMagnet || link.InfoHash == "" || target.Account == "" {
		return t, false, cloud.ErrMalformedLink
	}
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var id uuid.UUID
		if err := tx.QueryRow(ctx, "SELECT id FROM tv_batches WHERE owner_id=$1 AND id=$2 FOR KEY SHARE", owner, batch).Scan(&id); err != nil {
			return err
		}
		var err error
		t, created, err = NewCloudDownloadRepositoryWithTx(tx).CreateOrGet(ctx, models.CloudDownloadTask{
			Protocol: string(link.Kind), InfoHash: link.InfoHash, SourceURL: link.Raw, Source: models.CloudDownloadSourceManual,
			DeclaredName: link.Name, DeclaredSize: link.SizeBytes, Status: models.CloudDownloadPending, CloudOnly: true, Target: target, CreatedBy: &owner,
		})
		if err != nil {
			return err
		}
		if !t.CloudOnly || t.Protocol != "magnet" || t.IngestBatchID != nil && t.MagnetState == "" ||
			t.CloudUserID != "" && t.CloudUserID != target.Account || t.Target.Account != "" && t.Target.Account != target.Account {
			return models.ErrCloudDownloadNotRetryable
		}
		_, err = tx.Exec(ctx, `INSERT INTO tv_import_jobs(batch_id,account_id,task_id,target_path,reused,state)
   VALUES($1,$2,$3,$4,$5,'waiting') ON CONFLICT(batch_id,task_id) DO NOTHING`, batch, target.Account, t.ID, t.Target.Path, !created)
		return err
	})
	return t, created, err
}

var ErrTVShareExists = errors.New("已提交过这项转存，请查看原批次或从网盘补选")

// BeginTVShare 先占位，防止多标签页同时写入。未取得目标编号的占位过期后可重新申请。
func (r *VideoRepository) BeginTVShare(ctx context.Context, owner, batch, id uuid.UUID, target models.CloudTarget, key string, e cloud.ShareEntry, digest string) error {
	tag, err := r.pool.Exec(ctx, `INSERT INTO tv_import_jobs(id,batch_id,account_id,target_path,share_key,entry_name,entry_size,entry_sha,entry_folder,digest,state,next_check)
 SELECT $3,id,$4,$5,$6,$7,$8,$9,$10,$11,'creating',now()+interval '2 minutes' FROM tv_batches WHERE owner_id=$1 AND id=$2
 ON CONFLICT(account_id,share_key) DO UPDATE SET id=excluded.id,batch_id=excluded.batch_id,target_path=excluded.target_path,
 entry_name=excluded.entry_name,entry_size=excluded.entry_size,entry_sha=excluded.entry_sha,entry_folder=excluded.entry_folder,
 digest=excluded.digest,next_check=excluded.next_check,created_at=now()
 WHERE tv_import_jobs.state='creating' AND tv_import_jobs.next_check<now()`, owner, batch, id, target.Account, target.Path, key, e.Name, e.Size, e.SHA, e.Folder, digest)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrTVShareExists
	}
	return err
}

func (r *VideoRepository) SetTVShareDirectory(ctx context.Context, id uuid.UUID, dir string) error {
	if dir == "0" || !cloud.ValidFolderID(dir) {
		return ErrSeriesConflict
	}
	tag, err := r.pool.Exec(ctx, `UPDATE tv_import_jobs SET state='receiving',destination=$2,next_check=now()+interval '2 minutes'
 WHERE id=$1 AND state='creating'`, id, dir)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrSeriesConflict
	}
	return err
}

// AbandonTVShare 仅在未发送转存且没有目标编号时解除占位。
func (r *VideoRepository) AbandonTVShare(ctx context.Context, id uuid.UUID) error {
	_, err := r.pool.Exec(ctx, "DELETE FROM tv_import_jobs WHERE id=$1 AND state='creating'", id)
	return err
}

func (r *VideoRepository) CheckTVShareLater(ctx context.Context, id uuid.UUID, note string) error {
	_, err := r.pool.Exec(ctx, `UPDATE tv_import_jobs SET state='waiting',note=$2,next_check=now()+interval '2 seconds'
 WHERE id=$1 AND state='receiving'`, id, note)
	return err
}

func (r *VideoRepository) TVImports(ctx context.Context, owner, batch uuid.UUID) ([]TVImportStatus, error) {
	rows, err := r.pool.Query(ctx, `SELECT j.id,coalesce(t.id,0),coalesce(t.declared_name,j.entry_name),
 CASE WHEN t.status IN ('failed','blocked') THEN 'download_failed'
      WHEN t.status<>'completed' THEN 'downloading'
      WHEN j.state='creating' AND j.next_check<now() THEN 'expired' ELSE j.state END,
 j.target_path,coalesce(t.progress_percent,0),j.reused,j.note
 FROM tv_import_jobs j JOIN tv_batches b ON j.batch_id=b.id LEFT JOIN cloud_download_tasks t ON j.task_id=t.id
 WHERE b.owner_id=$1 AND b.id=$2 ORDER BY j.created_at,j.id`, owner, batch)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (TVImportStatus, error) {
		var s TVImportStatus
		err := row.Scan(&s.ID, &s.TaskID, &s.Name, &s.State, &s.Path, &s.Progress, &s.Reused, &s.Note)
		return s, err
	})
}

// ClaimTVImport 只领取已经完成下载或已经提交转存的任务。重启与过期回收都只核对实际结果。
func (r *VideoRepository) ClaimTVImport(ctx context.Context) (TVImportJob, error) {
	var j TVImportJob
	err := r.pool.QueryRow(ctx, `WITH candidate AS (
  SELECT j.id,b.owner_id FROM tv_import_jobs j JOIN tv_batches b ON b.id=j.batch_id
  LEFT JOIN cloud_download_tasks t ON j.task_id=t.id
  WHERE j.state IN ('receiving','waiting','scanning') AND j.next_check<=now() AND (j.task_id IS NULL OR t.status='completed')
  ORDER BY j.next_check,j.id LIMIT 1 FOR UPDATE OF j SKIP LOCKED
 )
 UPDATE tv_import_jobs j SET lease=gen_random_uuid(),state='scanning',attempts=attempts+1,next_check=now()+interval '6 minutes'
 FROM candidate c WHERE j.id=c.id
 RETURNING j.id,j.lease,j.batch_id,c.owner_id,coalesce(j.task_id,0),j.account_id,j.destination,j.digest,j.note,
 j.entry_name,j.entry_size,j.entry_sha,j.entry_folder,j.attempts`).Scan(&j.ID, &j.Lease, &j.Batch, &j.Owner, &j.TaskID, &j.Account,
		&j.Directory, &j.Digest, &j.Note, &j.Entry.Name, &j.Entry.Size, &j.Entry.SHA, &j.Entry.Folder, &j.Attempts)
	return j, err
}

func (r *VideoRepository) FinishTVImport(ctx context.Context, j TVImportJob, note string, checkLater bool) error {
	state := "ready"
	if note != "" {
		state = "failed"
	}
	if checkLater && j.Attempts < 3 {
		state = "waiting"
	}
	tag, err := r.pool.Exec(ctx, `UPDATE tv_import_jobs SET state=$3,note=$4,lease=NULL,next_check=now()+interval '12 seconds'
 WHERE id=$1 AND lease=$2 AND state='scanning'`, j.ID, j.Lease, state, note)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrSeriesConflict
	}
	return err
}

// RetryTVImport 扫描失败时仅重新核对网盘。只有本批次新建且下载失败的任务可显式重试下载。
func (r *VideoRepository) RetryTVImport(ctx context.Context, owner, batch, id uuid.UUID) (int64, error) {
	var task int64
	err := r.pool.QueryRow(ctx, `UPDATE tv_import_jobs j SET state='waiting',attempts=0,next_check=now(),note=''
 FROM tv_batches b WHERE j.batch_id=b.id AND b.owner_id=$1 AND b.id=$2 AND j.id=$3 AND j.state='failed'
 RETURNING 0`, owner, batch, id).Scan(&task)
	if errors.Is(err, pgx.ErrNoRows) {
		err = r.pool.QueryRow(ctx, `SELECT t.id FROM tv_import_jobs j JOIN tv_batches b ON j.batch_id=b.id
  JOIN cloud_download_tasks t ON t.id=j.task_id
  WHERE b.owner_id=$1 AND b.id=$2 AND j.id=$3 AND NOT j.reused AND j.state='waiting'
  AND t.status IN ('failed','blocked') AND t.cloud_only AND t.protocol='magnet' AND t.ingest_batch_id IS NULL`, owner, batch, id).Scan(&task)
	}
	return task, err
}
