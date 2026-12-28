package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"video-server/internal/models"
)

const ltxToday = "(now() AT TIME ZONE 'Asia/Shanghai')::date"

// LTXOverview 目录状态按条目计，处理量和容量按去重后的番号计。
func (r *VideoRepository) LTXOverview(ctx context.Context) (models.LTXOverview, error) {
	var o models.LTXOverview
	s := &o.Settings
	err := r.pool.QueryRow(ctx, `SELECT auto_new,auto_history,auto_translate,concurrency,interval_seconds,wait_minutes,reserve_gb,
 daily_limit,monthly_total,quota_percent,reserve_percent,
 recheck OR EXISTS(SELECT FROM ltx_resources r LEFT JOIN ltx_entries e ON e.resource_id=r.id WHERE r.active AND (e.resource_id IS NULL OR e.state='unchecked')),problem FROM ltx_settings`).Scan(
		&s.AutoNew, &s.AutoHistory, &s.AutoTranslate, &s.Concurrency, &s.Interval, &s.WaitMinutes, &s.ReserveGB,
		&s.DailyLimit, &s.MonthlyTotal, &s.QuotaPercent, &s.ReservePercent, &o.Checking, &o.Problem)
	if err != nil {
		return o, err
	}
	err = r.pool.QueryRow(ctx, `WITH items AS (
 SELECT coalesce(nullif(e.normalized,''),r.code) code,r.historical,e.origin,e.state,e.task_id,r.first_seen_at,r.id
 FROM ltx_resources r LEFT JOIN ltx_entries e ON e.resource_id=r.id WHERE r.active
 ), sizes AS (
 SELECT i.code, max(l.size_bytes) AS bytes FROM items i LEFT JOIN ltx_links l ON l.resource_id=i.id AND l.active AND l.error=''
 WHERE i.state='available' GROUP BY i.code
 )
 SELECT jsonb_build_object(
 'history_protected',(SELECT CASE WHEN history THEN 0 ELSE 1 END FROM cloud_guard_ltx),
 'total',count(*),'distinct_codes',count(distinct code),'task_count',count(distinct task_id),
 'covered_codes',count(distinct code) FILTER(WHERE state IN ('linked','matched')),
 'today_new',count(*) FILTER(WHERE NOT historical AND (first_seen_at AT TIME ZONE 'Asia/Shanghai')::date=`+ltxToday+`),
 'review',count(*) FILTER(WHERE state='review'),'matched',count(*) FILTER(WHERE state='matched'),
 'linked',count(*) FILTER(WHERE state='linked'),'available',count(*) FILTER(WHERE state='available'),
 'waiting_links',count(*) FILTER(WHERE state='waiting_links'),
 'failed',count(*) FILTER(WHERE state='failed'),'ignored',count(*) FILTER(WHERE state='ignored'),
 'queued',count(*) FILTER(WHERE state='queued'),'downloading',count(*) FILTER(WHERE state='downloading'),
 'background_wait',(SELECT count(*) FROM items i JOIN cloud_download_tasks t ON t.id=i.task_id
   WHERE i.state='downloading' AND `+ltxBackgroundWait+`),
 'blocked',count(*) FILTER(WHERE state='blocked'),
 'new_pending',count(distinct code) FILTER(WHERE (NOT historical AND state='available') OR (origin='new' AND state IN ('queued','blocked'))),
 'history_pending',count(distinct code) FILTER(WHERE (historical AND state='available') OR (origin='history' AND state IN ('queued','blocked'))),
 'estimated_bytes',(SELECT coalesce(sum(bytes),0) FROM sizes),'unknown_sizes',(SELECT count(*) FROM sizes WHERE bytes IS NULL)
 ) FROM items`).Scan(&o.Stats)
	if err != nil {
		return o, err
	}
	q, err := readLTXQuota(r.pool.QueryRow(ctx, ltxQuotaQuery))
	if err == nil {
		q.overview(&o)
	}
	return o, err
}

// SaveLTXSettings 保持目标目录与来源网络配置不变。
func (r *VideoRepository) SaveLTXSettings(ctx context.Context, s models.LTXSettings, owner uuid.UUID) error {
	if !s.ValidQuota() || s.Concurrency < 1 || s.Concurrency > 8 || s.Interval < 1 || s.Interval > 3600 ||
		s.WaitMinutes < 1 || s.WaitMinutes > 1440 || s.ReserveGB < 0 || s.ReserveGB > 1000000 {
		return errors.New("请核对配额、并发、提交间隔、入盘等待上限及空间保护值")
	}
	tag, err := r.pool.Exec(ctx, `UPDATE ltx_settings SET auto_new=$1,auto_history=$2,auto_translate=$3,concurrency=$4,
 interval_seconds=$5,wait_minutes=$6,reserve_gb=$7,owner_id=$8,daily_limit=$9,monthly_total=$10,
 quota_percent=$11,reserve_percent=$12 WHERE NOT ($1 OR $2) OR coalesce(target->>'id','')<>''`,
		s.AutoNew, s.AutoHistory, s.AutoTranslate, s.Concurrency, s.Interval, s.WaitMinutes, s.ReserveGB, owner,
		s.DailyLimit, s.MonthlyTotal, s.QuotaPercent, s.ReservePercent)
	if err == nil && tag.RowsAffected() != 1 {
		return errors.New("请先设置并确认 115 专用目录")
	}
	return err
}

// LTXRecheck 请求下一轮重新匹配已有影片，不改变人工决定。
func (r *VideoRepository) LTXRecheck(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, "UPDATE ltx_settings SET recheck=true")
	return err
}

// LTXWorkflows 批量返回进度，响应中不带网盘会话、原始链接和文件凭据。
func (r *VideoRepository) LTXWorkflows(ctx context.Context, ids []int64) (map[int64]*models.LTXWorkflow, error) {
	out := make(map[int64]*models.LTXWorkflow, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT e.resource_id,e.state,e.revision,e.effective_code,e.normalized,e.reason,e.video_id,e.task_id,e.matches,
 coalesce(j.state,CASE WHEN e.state='linked' THEN '待补排' ELSE '' END),coalesce(j.message,''),CASE WHEN e.translate_lease IS NOT NULL AND e.translate_until>now() THEN '翻译中' ELSE e.translation_state END,e.translation_note,e.fields,e.origin,t.progress_percent,coalesce(t.status,''),
 e.state='downloading' AND `+ltxBackgroundWait+`,
 coalesce(t.status='failed' OR (t.status='pending' AND NOT EXISTS(SELECT FROM ltx_links l WHERE l.id=e.link_id AND l.active AND l.error='')),false),
 coalesce((SELECT jsonb_agg(jsonb_build_object('link_id',a.link_id,'reason',a.reason,'state',a.state) ORDER BY a.id)
 FROM ltx_attempts a WHERE a.resource_id=e.resource_id),'[]') FROM ltx_entries e
 LEFT JOIN av_jobs j ON j.id=e.av_job_id LEFT JOIN cloud_download_tasks t ON t.id=e.task_id
 WHERE e.resource_id=ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		w := new(models.LTXWorkflow)
		if err := rows.Scan(&id, &w.State, &w.Revision, &w.EffectiveCode, &w.Normalized, &w.Reason, &w.VideoID, &w.TaskID, &w.Matches, &w.ScrapeState, &w.ScrapeNote, &w.TranslationState, &w.TranslationNote, &w.Fields, &w.Origin, &w.Progress, &w.TaskStatus, &w.BackgroundWait, &w.CanChangeSource, &w.Attempts); err != nil {
			return nil, err
		}
		out[id] = w
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 1 {
		if w := out[ids[0]]; w != nil && w.TaskID != nil && (w.State == "review" || w.State == "failed") {
			w.Candidates, err = r.LTXDriveFiles(ctx, *w.TaskID)
		}
	}
	return out, err
}
