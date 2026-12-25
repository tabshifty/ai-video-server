package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
)

type TVScan struct {
	Owner, Batch, Group, Lease uuid.UUID
	Name, Directory, Account   string
	Root, Auto                 bool
}

// ControlTVScan 租约撤销与版本更新在同一事务内。停止监控保留候选与人工选择。
func (r *VideoRepository) ControlTVScan(ctx context.Context, u, b, g uuid.UUID, rev int64, action string) error {
	if action != "scan" && action != "watch" && action != "pause" && action != "remove" {
		return ErrSeriesConflict
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if e := lockTVBatch(ctx, tx, u, b, rev); e != nil {
			return e
		}
		start := action == "scan" || action == "watch"
		tag, e := tx.Exec(ctx, `UPDATE tv_batch_groups SET watching=CASE WHEN $3='scan' THEN watching ELSE $3='watch' END,
 queued=$4,lease=NULL,lease_end=NULL,problem=CASE WHEN $3='remove' THEN '' ELSE problem END
 WHERE batch_id=$1 AND id=$2 AND directory<>'' AND ($3<>'watch' OR root OR confirmed AND series_id IS NOT NULL)`, b, g, action, start)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return ErrSeriesConflict
		}
		if !start {
			if _, e = tx.Exec(ctx, `UPDATE tv_batch_groups SET queued=false,lease=NULL,lease_end=NULL WHERE parent_id=$1 AND NOT watching`, g); e != nil {
				return e
			}
		}
		return bumpTV(ctx, tx, b)
	})
}

// ClaimTVScan 定时和手动任务共享同一队列。重启后可重新领取超时任务。
func (r *VideoRepository) ClaimTVScan(ctx context.Context) (j TVScan, err error) {
	err = r.pool.QueryRow(ctx, `WITH task AS (
 SELECT id FROM tv_batch_groups WHERE directory<>'' AND
 ((lease IS NULL AND (queued OR watching AND (last_scan IS NULL OR last_scan<now()-interval '30 minutes'))) OR lease_end<now())
 ORDER BY queued DESC,last_scan NULLS FIRST,id FOR UPDATE SKIP LOCKED LIMIT 1
 )
 UPDATE tv_batch_groups g SET lease=gen_random_uuid(),lease_end=now()+interval '15 minutes',queued=false,scanned=0,added=0,complete=false,problem=''
 FROM task,tv_batches b WHERE g.id=task.id AND b.id=g.batch_id
 RETURNING b.owner_id,b.id,g.id,g.lease,g.name,g.directory,g.account_id,g.root,
 g.confirmed AND g.series_id IS NOT NULL AND (g.watching OR EXISTS(SELECT FROM tv_batch_groups p WHERE p.id=g.parent_id AND p.watching))`).Scan(&j.Owner, &j.Batch, &j.Group, &j.Lease, &j.Name, &j.Directory, &j.Account, &j.Root, &j.Auto)
	return
}

func (r *VideoRepository) TVScanProgress(ctx context.Context, j TVScan, n int) error {
	tag, e := r.pool.Exec(ctx, "UPDATE tv_batch_groups SET scanned=$3,lease_end=now()+interval '15 minutes' WHERE id=$1 AND lease=$2", j.Group, j.Lease, n)
	if e == nil && tag.RowsAffected() == 0 {
		return ErrSeriesConflict
	}
	return e
}

func (r *VideoRepository) FailTVScan(ctx context.Context, j TVScan, problem string) error {
	_, e := r.pool.Exec(ctx, "UPDATE tv_batch_groups SET lease=NULL,lease_end=NULL,last_scan=now(),problem=$3,complete=false WHERE id=$1 AND lease=$2", j.Group, j.Lease, problem)
	return e
}

// FinishTVScan 只有有效租约可以交付结果，未知剧组不自动发布。
func (r *VideoRepository) FinishTVScan(ctx context.Context, j TVScan, folders []cloud.DriveFile, files []TVFile, inspect TVInspect) error {
	var ids []uuid.UUID
	var rev int64
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if e := lockTVBatch(ctx, tx, j.Owner, j.Batch, 0); e != nil {
			return e
		}
		tag, e := tx.Exec(ctx, `UPDATE tv_batch_groups SET last_scan=now(),complete=true,scanned=$3 WHERE id=$1 AND lease=$2 AND lease_end>now()`, j.Group, j.Lease, len(files)+len(folders))
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return ErrSeriesConflict
		}
		for _, item := range files {
			if len(item.SubtitleNames) == 0 {
				continue
			}
			if _, err := tx.Exec(ctx, `UPDATE video_cloud_sources SET subtitle_due=now(),subtitle_parent=$3 WHERE account_id=$1 AND file_id=$2 AND NOT localized AND subtitle_due IS NULL`, j.Account, item.File.ID, item.File.Parent); err != nil {
				return err
			}
		}
		if j.Root {
			for _, f := range folders {
				var child uuid.UUID
				if !f.Folder || f.Account != j.Account {
					return ErrSeriesConflict
				}
				if e := insertGroup(ctx, tx, j.Batch, TVFolder{Key: "dir:" + f.ID, Name: f.Name, Directory: f.ID, Account: f.Account, Source: "drive", Parent: &j.Group}, &child); e != nil {
					return e
				}
				if _, e := tx.Exec(ctx, `UPDATE tv_batch_groups SET parent_id=$2,queued=true WHERE id=$1 AND lease IS NULL`, child, j.Group); e != nil {
					return e
				}
			}
			if len(files) > 0 {
				var loose uuid.UUID
				if e := insertGroup(ctx, tx, j.Batch, TVFolder{Key: "loose:" + j.Directory, Name: "总目录散落文件", Account: j.Account, Source: "drive", Parent: &j.Group}, &loose); e != nil {
					return e
				}
				if _, e = insertTVFiles(ctx, tx, j.Batch, loose, files); e != nil {
					return e
				}
			}
		} else {
			ids, e = insertTVFiles(ctx, tx, j.Batch, j.Group, files)
			if e != nil {
				return e
			}
		}
		return tx.QueryRow(ctx, `UPDATE tv_batches SET revision=revision+1,updated_at=now() WHERE id=$1 RETURNING revision`, j.Batch).Scan(&rev)
	})
	if err != nil {
		return err
	}
	n := 0
	if j.Auto && len(ids) > 0 {
		n, err = r.publishTV(ctx, j.Owner, j.Batch, rev, ids, inspect, func(tx pgx.Tx, row TVRow) error {
			var safe bool
			e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tv_batch_groups g WHERE g.id=$1 AND g.lease=$2 AND g.lease_end>now()
 AND g.confirmed AND (g.watching OR EXISTS(SELECT FROM tv_batch_groups p WHERE p.id=g.parent_id AND p.watching))
 AND NOT EXISTS(SELECT FROM tv_episode_exclusions x WHERE x.series_id=g.series_id AND x.account_id=$3 AND x.file_id=$4)
 AND NOT EXISTS(SELECT FROM tv_batch_rows x WHERE x.account_id=$3 AND x.file_id=$4 AND x.id<>$5 AND (x.ignored OR x.published OR x.manual))
 AND NOT EXISTS(SELECT FROM tv_episodes ep WHERE ep.series_id=g.series_id AND ep.season=$6 AND ep.number=$7 AND ep.video_id IS NOT NULL))`, j.Group, j.Lease, row.File.Account, row.File.ID, row.ID, row.Season, row.Number).Scan(&safe)
			if e != nil {
				return e
			}
			if !safe {
				return ErrSeriesConflict
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	_, err = r.pool.Exec(ctx, "UPDATE tv_batch_groups SET lease=NULL,lease_end=NULL,added=$3 WHERE id=$1 AND lease=$2", j.Group, j.Lease, n)
	return err
}

// QueueTVFolder 相同导入结果重复回执不重排正在执行或已完成的任务。
func (r *VideoRepository) QueueTVFolder(ctx context.Context, u, b, g uuid.UUID) error {
	_, e := r.pool.Exec(ctx, `UPDATE tv_batch_groups g SET queued=true FROM tv_batches b WHERE b.id=g.batch_id AND b.owner_id=$1 AND b.id=$2 AND g.id=$3 AND g.directory<>'' AND g.lease IS NULL AND g.last_scan IS NULL`, u, b, g)
	return e
}

func (r *VideoRepository) TVPreviewFile(ctx context.Context, u, b, row uuid.UUID) (f cloud.DriveFile, err error) {
	err = r.pool.QueryRow(ctx, `SELECT account_id,file_id,pick,sha,filename,size FROM tv_batch_rows r JOIN tv_batches b ON b.id=r.batch_id WHERE b.owner_id=$1 AND b.id=$2 AND r.id=$3`, u, b, row).Scan(&f.Account, &f.ID, &f.Pick, &f.SHA, &f.Name, &f.Size)
	return
}
