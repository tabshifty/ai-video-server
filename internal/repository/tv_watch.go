package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
)

// TVScan 对应一次目录扫描。Requested 标识主动排队的任务，Auto 表示允许自动关联。
type TVScan struct {
	Owner, Batch, Group, Lease uuid.UUID
	Name, Directory, Account   string
	Root, Auto, Requested      bool
}

// SetTVWatchInterval 只调整整剧的检查周期，不开启目录追更，也不改变最近更新排序。
func (r *VideoRepository) SetTVWatchInterval(ctx context.Context, id uuid.UUID, revision, minutes int) error {
	if minutes < 30 || minutes > 7*24*60 || revision < 1 {
		return ErrSeriesConflict
	}
	tag, err := r.pool.Exec(ctx, `UPDATE tv_series SET watch_interval_minutes=$3,revision=revision+1
 WHERE id=$1 AND revision=$2`, id, revision, minutes)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrSeriesConflict
	}
	return err
}

// 总目录只为仍在其下且未单独暂停的剧提供追更。未确认的目录只能产生候选。
const tvAutoWatch = `(g.confirmed AND s.completed IS FALSE AND (g.watching OR (p.watching IS TRUE AND NOT g.watch_paused)))`

// 与发布保持相同的分组、剧锁顺序。完结时撤销自动任务，撤销完结时也禁止继承期间新增的总目录监控。
// 未追更目录上的手动重扫保留。资料写入失败会一同回滚。
func stopTVWatchOnStatusChange(ctx context.Context, tx pgx.Tx, info SeriesInfo, scrape bool) error {
	_, err := tx.Exec(ctx, `WITH affected AS (
 SELECT g.id,`+tvAutoWatch+` AS active FROM tv_batch_groups g
 JOIN tv_series s ON s.id=g.series_id LEFT JOIN tv_batch_groups p ON p.id=g.parent_id
 WHERE s.id=$1 AND s.revision=$2 AND s.completed<>$3 AND g.confirmed AND g.directory<>''
 AND (NOT $4 OR NOT ('completed'=ANY(s.manual_fields)))
 ORDER BY g.id FOR UPDATE OF g
 )
 UPDATE tv_batch_groups g SET watching=false,watch_paused=true,queued=g.queued AND NOT a.active,
 lease=CASE WHEN NOT a.active THEN g.lease END,lease_end=CASE WHEN NOT a.active THEN g.lease_end END
 FROM affected a WHERE g.id=a.id`, info.ID, info.Revision, info.Completed, scrape)
	return err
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
		if action == "watch" {
			// 并发完结可能正在撤销同一分组，拿到锁后再读取最新剧状态。
			if _, err := tx.Exec(ctx, "SELECT 1 FROM tv_batch_groups WHERE batch_id=$1 AND id=$2 FOR UPDATE", b, g); err != nil {
				return err
			}
		}
		start := action == "scan" || action == "watch"
		tag, e := tx.Exec(ctx, `UPDATE tv_batch_groups g SET watching=CASE WHEN $3='scan' THEN watching ELSE $3='watch' END,
 watch_paused=CASE WHEN $3='scan' THEN watch_paused ELSE NOT root AND $3<>'watch' END,
 queued=$4,lease=NULL,lease_end=NULL,problem=CASE WHEN $3='remove' THEN '' ELSE problem END
 WHERE batch_id=$1 AND id=$2 AND directory<>'' AND ($3<>'watch' OR root OR confirmed AND
 EXISTS(SELECT FROM tv_series s WHERE s.id=g.series_id AND NOT s.completed))`, b, g, action, start)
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
 SELECT g.id,g.queued,`+tvAutoWatch+` AS auto
 FROM tv_batch_groups g LEFT JOIN tv_batch_groups p ON p.id=g.parent_id
 LEFT JOIN tv_series s ON s.id=g.series_id
 WHERE g.directory<>'' AND (
   (g.lease IS NULL AND (g.queued OR (
     (g.root AND g.watching OR `+tvAutoWatch+`) AND
     (g.last_scan IS NULL OR g.last_scan<=now()-make_interval(mins=>COALESCE(s.watch_interval_minutes,30)))
   ))) OR g.lease_end<now())
 ORDER BY g.queued DESC,g.last_scan NULLS FIRST,g.id FOR UPDATE OF g SKIP LOCKED LIMIT 1
 )
 UPDATE tv_batch_groups g SET lease=gen_random_uuid(),lease_end=now()+interval '15 minutes',queued=false,scanned=0,added=0,complete=false,problem=''
 FROM task,tv_batches b WHERE g.id=task.id AND b.id=g.batch_id
 RETURNING b.owner_id,b.id,g.id,g.lease,g.name,g.directory,g.account_id,g.root,task.auto,task.queued`).Scan(
		&j.Owner, &j.Batch, &j.Group, &j.Lease, &j.Name, &j.Directory, &j.Account, &j.Root, &j.Auto, &j.Requested)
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
			seen := make([]uuid.UUID, 0, len(folders))
			for _, f := range folders {
				var child uuid.UUID
				if !f.Folder || f.Account != j.Account {
					return ErrSeriesConflict
				}
				if e := insertGroup(ctx, tx, j.Batch, TVFolder{Key: "dir:" + f.ID, Name: f.Name, Directory: f.ID, Account: f.Account, Source: "drive", Parent: &j.Group}, &child); e != nil {
					return e
				}
				seen = append(seen, child)
				// 定时扫描只发现新目录和待确认目录。已确认的剧由 ClaimTVScan 独立计算到期时间。
				if _, e := tx.Exec(ctx, `UPDATE tv_batch_groups g SET parent_id=$2,
 queued=queued OR (lease IS NULL AND NOT watch_paused AND ($3 OR NOT confirmed OR series_id IS NULL)
 AND NOT EXISTS(SELECT FROM tv_series s WHERE s.id=g.series_id AND s.completed))
 WHERE id=$1`, child, j.Group, j.Requested); e != nil {
					return e
				}
			}
			// 清单两次核对成功后，移出总目录的剧不再继承监控。独立开启的目录仍保留。
			if _, e := tx.Exec(ctx, `UPDATE tv_batch_groups SET parent_id=NULL
 WHERE parent_id=$1 AND directory<>'' AND NOT (id=ANY($2::uuid[]))`, j.Group, seen); e != nil {
				return e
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
			e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tv_batch_groups g
 JOIN tv_series s ON s.id=g.series_id LEFT JOIN tv_batch_groups p ON p.id=g.parent_id
 WHERE g.id=$1 AND g.lease=$2 AND g.lease_end>now() AND `+tvAutoWatch+`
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
