package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
)

// LTXSyncSettings 同步进程和配置页面共用独立网络设置。
func (r *VideoRepository) LTXSyncSettings(ctx context.Context) (models.LTXSyncSettings, error) {
	var s models.LTXSyncSettings
	err := r.pool.QueryRow(ctx, `SELECT enabled,sync_time,proxy_enabled,proxy_url,proxy_auth,version,row_count FROM ltx_sync_settings`).Scan(&s.Enabled, &s.Time, &s.ProxyEnabled, &s.ProxyURL, &s.ProxyAuth, &s.Version, &s.RowCount)
	s.HasProxyAuth = s.ProxyAuth != ""
	return s, err
}

// SaveLTXSyncSettings 修改同步计划时不覆盖版本和最近一次已触发的业务日期。
func (r *VideoRepository) SaveLTXSyncSettings(ctx context.Context, s models.LTXSyncSettings) error {
	_, err := r.pool.Exec(ctx, `UPDATE ltx_sync_settings SET enabled=$1,sync_time=$2,proxy_enabled=$3,proxy_url=$4,proxy_auth=$5`, s.Enabled, s.Time, s.ProxyEnabled, s.ProxyURL, s.ProxyAuth)
	return err
}

const ltxRunColumns = "id,trigger,status,version,baseline,total,added,updated,removed,restored,error,started_at,finished_at"

func scanLTXRun(row pgx.Row) (models.LTXSyncRun, error) {
	var run models.LTXSyncRun
	err := row.Scan(&run.ID, &run.Trigger, &run.Status, &run.Version, &run.Baseline, &run.Total, &run.Added, &run.Updated, &run.Removed, &run.Restored, &run.Error, &run.StartedAt, &run.FinishedAt)
	return run, err
}

// QueueLTXSync 多次点击立即同步只会返回同一条未完成的检查。
func (r *VideoRepository) QueueLTXSync(ctx context.Context) (models.LTXSyncRun, error) {
	return scanLTXRun(r.pool.QueryRow(ctx, `INSERT INTO ltx_sync_runs(trigger) VALUES ('manual')
 ON CONFLICT ((TRUE)) WHERE status IN ('queued','running') DO UPDATE SET trigger=ltx_sync_runs.trigger
 RETURNING `+ltxRunColumns))
}

// LTXSyncRuns 返回按启动顺序倒排的同步记录。
func (r *VideoRepository) LTXSyncRuns(ctx context.Context, page, size int) ([]models.LTXSyncRun, int, error) {
	var count int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM ltx_sync_runs").Scan(&count); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, "SELECT "+ltxRunColumns+" FROM ltx_sync_runs ORDER BY id DESC LIMIT $1 OFFSET $2", size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	runs := make([]models.LTXSyncRun, 0, size)
	for rows.Next() {
		run, err := scanLTXRun(rows)
		if err != nil {
			return nil, 0, err
		}
		runs = append(runs, run)
	}
	if err = rows.Err(); err != nil {
		return nil, 0, err
	}
	// 只为当前失败显示仍有效的计划。手动补同步或修改开关后，旧日志保留原始错误。
	if page == 1 && len(runs) > 0 && runs[0].Status == "failed" {
		var hint string
		err = r.pool.QueryRow(ctx, `SELECT CASE
 WHEN NOT enabled OR pending_attempt=0 OR last_schedule IS DISTINCT FROM `+ltxToday+` THEN ''
 WHEN retry_at IS NULL OR (retry_at AT TIME ZONE 'Asia/Shanghai')::date<>last_schedule
 THEN '。今天不再自动重试，可点击「立即同步」'
 ELSE '。第 '||pending_attempt||' 次自动重试最早于北京时间 '||
 to_char(retry_at AT TIME ZONE 'Asia/Shanghai','HH24:MI:SS')||' 执行' END FROM ltx_sync_settings`).Scan(&hint)
		if err != nil {
			return nil, 0, err
		}
		runs[0].Error += hint
	}
	return runs, count, nil
}

// ClaimLTXSync 同一业务日按失败时保存的时间重试。新的一天只按当天计划触发。
func (r *VideoRepository) ClaimLTXSync(ctx context.Context, now time.Time) (models.LTXSyncRun, error) {
	var run models.LTXSyncRun
	local := now.In(time.FixedZone("北京时间", 8*3600))
	_, err := r.pool.Exec(ctx, `WITH due AS (
 UPDATE ltx_sync_settings SET last_schedule=$1::date, retry_at=NULL,
 pending_attempt=CASE WHEN last_schedule=$1::date THEN pending_attempt+1 ELSE 1 END
 WHERE enabled AND ((sync_time <= $2 AND (last_schedule IS NULL OR last_schedule<$1::date))
   OR (last_schedule=$1::date AND retry_at<=$3 AND NOT EXISTS (
       SELECT FROM ltx_sync_runs WHERE status IN ('queued','running'))))
 RETURNING 1)
 INSERT INTO ltx_sync_runs(trigger) SELECT 'daily' FROM due ON CONFLICT DO NOTHING`, local.Format(time.DateOnly), local.Format("15:04"), now)
	if err != nil {
		return run, err
	}
	run.Lease = uuid.New()
	err = r.pool.QueryRow(ctx, `UPDATE ltx_sync_runs SET status='running',lease=$1,lease_until=now()+interval '8 minutes'
 WHERE id=(SELECT id FROM ltx_sync_runs WHERE status='queued' OR status='running' AND lease_until < now()
 FOR UPDATE SKIP LOCKED LIMIT 1) RETURNING id,trigger,started_at`, run.Lease).Scan(&run.ID, &run.Trigger, &run.StartedAt)
	run.Status = "running"
	return run, err
}

// FailLTXSync 保留上一次成功版本。失败记录与重试时间一起提交，过期执行者不能改写计划。
func (r *VideoRepository) FailLTXSync(ctx context.Context, run models.LTXSyncRun, reason string) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		// 与成功路径保持相同的锁顺序。手动同步可提前恢复，不消耗定时重试次数。
		var attempt int
		if err := tx.QueryRow(ctx, "SELECT pending_attempt FROM ltx_sync_settings FOR UPDATE").Scan(&attempt); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE ltx_sync_runs SET status='failed',version=$3,error=$4,finished_at=now(),lease=NULL,lease_until=NULL
 WHERE id=$1 AND lease=$2 AND lease_until>now() AND status='running'`, run.ID, run.Lease, run.Version, reason)
		delays := [...]time.Duration{5 * time.Minute, 15 * time.Minute, time.Hour}
		if err != nil || tag.RowsAffected() == 0 || attempt < 1 || attempt > len(delays) || run.RetryNotBefore.IsZero() {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE ltx_sync_settings
 SET retry_at=greatest(retry_at,now()+$1::interval,$2::timestamptz)`, delays[attempt-1], run.RetryNotBefore)
		return err
	})
}

// ErrLTXSnapshotShrink 表示来源大规模缺失，需要先核对上游。
var ErrLTXSnapshotShrink = errors.New("快照为空或资源数骤降，请核实上游清单")

// FinishLTXSync 只提交完整快照，条目首次发现、可用来源及同步结果在同一事务内生效。
func (r *VideoRepository) FinishLTXSync(ctx context.Context, run models.LTXSyncRun, items []models.LTXResourceRow) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var last string
		var n int
		err := tx.QueryRow(ctx, `SELECT version,row_count FROM ltx_sync_settings FOR UPDATE`).Scan(&last, &n)
		if err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, `SELECT id FROM ltx_sync_runs WHERE id=$1 AND lease=$2 AND lease_until>now() AND status='running' FOR UPDATE`, run.ID, run.Lease).Scan(&run.ID); err != nil {
			return err
		}
		run.Total = n
		run.Status = "unchanged"
		if run.Version != last {
			if len(items) == 0 || len(items)*5 < n*4 && n-len(items) > 1 {
				return ErrLTXSnapshotShrink
			}
			run.Total = len(items)
			run.Baseline = last == ""
			run.Status = "success"
			if err = stageLTX(ctx, tx, items); err != nil {
				return fmt.Errorf("准备 LTX 快照: %w", err)
			}
			if err = mergeLTX(ctx, tx, &run); err != nil {
				return fmt.Errorf("应用 LTX 快照: %w", err)
			}
		}
		// 手动补同步和版本无变化也能确认当天清单，清除尚未触发的重试。
		if _, err = tx.Exec(ctx, `UPDATE ltx_sync_settings SET version=$1,row_count=$2,pending_attempt=0,retry_at=NULL`, run.Version, run.Total); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE ltx_sync_runs SET status=$2,version=$3,baseline=$4,total=$5,added=$6,updated=$7,removed=$8,restored=$9,
   finished_at=now(),lease=NULL,lease_until=NULL WHERE id=$1`, run.ID, run.Status, run.Version, run.Baseline, run.Total, run.Added, run.Updated, run.Removed, run.Restored)
		return err
	})
}

func stageLTX(ctx context.Context, tx pgx.Tx, items []models.LTXResourceRow) error {
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE ltx_stage(
 code text PRIMARY KEY, title text, title_zh text, actors text, date text, maker text, cover text, url text,
 score double precision, votes integer, shot text, added_at text, director text,row_hash text,links_hash text) ON COMMIT DROP;
 CREATE TEMP TABLE ltx_link_stage(code text,protocol text,info_hash text,raw_url text,file_name text,size_bytes bigint,position integer,error text) ON COMMIT DROP`); err != nil {
		return err
	}
	links := make([][]any, 0, len(items))
	_, err := tx.CopyFrom(ctx, pgx.Identifier{"ltx_stage"}, []string{"code", "title", "title_zh", "actors", "date", "maker", "cover", "url", "score", "votes", "shot", "added_at", "director", "row_hash", "links_hash"}, pgx.CopyFromSlice(len(items), func(i int) ([]any, error) {
		v := items[i]
		for _, l := range v.Links {
			links = append(links, []any{v.Code, l.Protocol, l.InfoHash, l.RawURL, l.FileName, l.SizeBytes, l.Position, l.Error})
		}
		return []any{v.Code, v.Title, v.TitleZH, v.Actors, v.Date, v.Maker, v.Cover, v.URL, v.Score, v.Votes, v.Shot, v.AddedAt, v.Director, v.RowHash, v.LinksHash}, nil
	}))
	if err != nil {
		return err
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"ltx_link_stage"}, []string{"code", "protocol", "info_hash", "raw_url", "file_name", "size_bytes", "position", "error"}, pgx.CopyFromRows(links))
	return err
}

func mergeLTX(ctx context.Context, tx pgx.Tx, run *models.LTXSyncRun) error {
	// 和查重、认领共用设置行锁，防止刚补链的条目被旧快照的查重结果重新写回等待。
	if _, err := tx.Exec(ctx, "SELECT FROM ltx_settings FOR UPDATE"); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE r.id IS NULL),count(*) FILTER (WHERE r.active AND r.row_hash<>s.row_hash),
 count(*) FILTER (WHERE NOT r.active) FROM ltx_stage s LEFT JOIN ltx_resources r USING(code)`).Scan(&run.Added, &run.Updated, &run.Restored); err != nil {
		return err
	}
	if run.Baseline {
		run.Added = 0
	}
	removed, err := tx.Exec(ctx, `UPDATE ltx_resources r SET active=false WHERE active AND NOT EXISTS(SELECT FROM ltx_stage s WHERE s.code=r.code)`)
	if err != nil {
		return err
	}
	run.Removed = int(removed.RowsAffected())

	_, err = tx.Exec(ctx, `INSERT INTO ltx_resources AS r(code,title,title_zh,actors,date,maker,cover,url,score,votes,shot,added_at,director,row_hash,links_hash,historical,version)
 SELECT code,title,title_zh,actors,NULLIF(date,'')::date,maker,cover,url,score,votes,shot,NULLIF(added_at,'')::date,director,row_hash,links_hash,$1,$2 FROM ltx_stage
 ON CONFLICT(code) DO UPDATE SET title=excluded.title,title_zh=excluded.title_zh,actors=excluded.actors,date=excluded.date,
 maker=excluded.maker,cover=excluded.cover,url=excluded.url,score=excluded.score,votes=excluded.votes,
 shot=excluded.shot,added_at=excluded.added_at,director=excluded.director,row_hash=excluded.row_hash,
 links_updated_at=CASE WHEN r.links_hash<>excluded.links_hash THEN now() ELSE r.links_updated_at END,
 links_hash=excluded.links_hash,active=true,version=excluded.version`, run.Baseline, run.Version)
	if err != nil {
		return err
	}

	// 保留有效链接编号和历史尝试，旧来源只停用。未通过解析的占位行不参与下载。
	_, err = tx.Exec(ctx, `DELETE FROM ltx_links WHERE info_hash='';
 UPDATE ltx_links l SET active=false FROM ltx_resources r
 WHERE r.id=l.resource_id AND l.active AND NOT EXISTS (
  SELECT 1 FROM ltx_link_stage s WHERE s.code=r.code AND s.protocol=l.protocol AND s.info_hash=l.info_hash);
 INSERT INTO ltx_links AS l(resource_id,protocol,info_hash,raw_url,file_name,size_bytes,position,error)
 SELECT r.id,s.protocol,s.info_hash,s.raw_url,s.file_name,s.size_bytes,s.position,s.error FROM ltx_link_stage s JOIN ltx_resources r USING(code)
 ON CONFLICT(resource_id,protocol,info_hash) WHERE info_hash<>'' DO UPDATE SET active=true,raw_url=excluded.raw_url,
 file_name=excluded.file_name,size_bytes=excluded.size_bytes,position=excluded.position,error=excluded.error
 WHERE NOT l.active OR (l.raw_url,l.file_name,l.size_bytes,l.position,l.error) IS DISTINCT FROM
 (excluded.raw_url,excluded.file_name,excluded.size_bytes,excluded.position,excluded.error)`)
	if err != nil {
		return err
	}

	// 空链接和全部解析失败的有效来源摘要相同，按来源行是否存在判断变化。
	// 先交回查重，保留原来的新增或历史归属，不覆盖人工决定和下载记录。
	_, err = tx.Exec(ctx, `UPDATE ltx_entries e SET state='unchecked',reason='',retry_new_links=false,
 revision=revision+1,updated_at=now() FROM ltx_resources r
 WHERE e.resource_id=r.id AND r.active AND e.task_id IS NULL AND e.lease IS NULL AND e.video_id IS NULL
 AND (e.state IN ('available','waiting_links') OR (e.state='failed' AND e.reason='没有未尝试的有效来源'))
 AND (e.state='waiting_links') IS DISTINCT FROM `+ltxMissingLinks)
	return err
}
