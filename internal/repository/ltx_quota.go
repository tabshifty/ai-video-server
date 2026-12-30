package repository

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

// ErrLTXQuota 表示提交前发现已达到月预算或预留线，原任务保留到额度恢复。
var ErrLTXQuota = errors.New("115 自动入库额度不足，等待额度恢复")

// 日名额按首次建任务的番号统计。月配额按本账号取得自动提交权的次数统计，包含换源。
type ltxQuota struct {
	day                                                    time.Time
	total, remaining, cap, fallback, share, reserve        int64
	monthUsed, submittedToday, newUsed, historyUsed        int64
	monthLimit, monthLeft, reserved, dailyLimit, dailyLeft int64
	waitForSync                                            bool
	note                                                   string
}

const ltxQuotaFresh = `quota_checked_at > now()-interval '10 minutes'
 AND (quota_checked_at AT TIME ZONE 'Asia/Shanghai')::date=` + ltxToday

// 管理端、认领与发出前的复核使用同一口径。调度写操作先锁定设置行。
const ltxQuotaQuery = `SELECT ` + ltxToday + `, coalesce(s.quota_total,0),
 CASE WHEN ` + ltxQuotaFresh + ` THEN coalesce(s.quota_remaining,-1) ELSE -1 END,
 coalesce(least(nullif(s.daily_limit,0),(SELECT daily FROM cloud_guard_ltx)),0),s.monthly_total,s.quota_percent,s.reserve_percent,
 a.used,a.today,c.added,c.history,
 s.auto_new AND s.auto_history AND (SELECT history FROM cloud_guard_ltx) AND (
   (sync.enabled AND (sync.last_schedule IS DISTINCT FROM ` + ltxToday + ` OR sync.pending_attempt>0))
   OR EXISTS(SELECT FROM ltx_sync_runs WHERE status IN ('queued','running'))
   OR EXISTS(SELECT FROM ltx_resources r LEFT JOIN ltx_entries e ON r.id=e.resource_id
             WHERE r.active AND NOT r.historical AND (e.resource_id IS NULL OR e.state='unchecked')))
 FROM ltx_settings s CROSS JOIN ltx_sync_settings sync
 CROSS JOIN LATERAL (
   SELECT count(*) used,count(*) FILTER(WHERE a.auto_submitted_at >= ` + ltxToday + `::timestamp AT TIME ZONE 'Asia/Shanghai') today
   FROM ltx_attempts a JOIN cloud_download_tasks t ON t.id=a.task_id
   WHERE a.auto_submitted_at >= date_trunc('month',now() AT TIME ZONE 'Asia/Shanghai') AT TIME ZONE 'Asia/Shanghai'
   AND t.target_folder->>'account'=s.target->>'account'
 ) a CROSS JOIN (
   SELECT count(*) FILTER(WHERE NOT historical) added,count(*) FILTER(WHERE historical) history
   FROM ltx_entries e JOIN ltx_resources r ON r.id=e.resource_id WHERE e.charged_date=` + ltxToday + `
 ) c`

func readLTXQuota(row pgx.Row) (ltxQuota, error) {
	var q ltxQuota
	err := row.Scan(&q.day, &q.total, &q.remaining, &q.cap, &q.fallback, &q.share, &q.reserve,
		&q.monthUsed, &q.submittedToday, &q.newUsed, &q.historyUsed, &q.waitForSync)
	if err == nil {
		q.allocate()
	}
	return q, err
}

func (q *ltxQuota) allocate() {
	if q.total == 0 {
		q.total = q.fallback
	}
	switch {
	case q.remaining < 0:
		q.note = "等待核实 115 剩余额度，自动提交已暂停"
		return
	case q.total <= 0:
		q.note = "115 未返回月总额，请在管理自动入库中填写备用月总额"
		return
	case q.remaining > q.total || q.total > (math.MaxInt64-99)/100:
		q.note = "115 总额与余额不一致，请核对月总额"
		return
	}
	q.monthLimit = q.total * q.share / 100
	q.reserved = (q.total*q.reserve + 99) / 100
	q.monthLeft = max(0, min(q.monthLimit-q.monthUsed, q.remaining-q.reserved))
	// 余额已扣除本日自动提交，先加回再按含今天的天数分配，避免每提交一次又缩减今日上限。
	days := int64(time.Date(q.day.Year(), q.day.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day() - q.day.Day() + 1)
	q.dailyLimit = (q.monthLeft + q.submittedToday + days - 1) / days
	if q.cap > 0 {
		q.dailyLimit = min(q.dailyLimit, q.cap)
	}
	q.dailyLeft = max(0, min(q.monthLeft, q.dailyLimit-q.newUsed-q.historyUsed))
	switch {
	case q.monthUsed >= q.monthLimit:
		q.note = "本月 LTX 自动提交已达分配上限"
	case q.remaining <= q.reserved:
		q.note = "115 剩余额度已到预留线，暂停自动提交"
	}
}

func (q ltxQuota) overview(o *models.LTXOverview) {
	stats := o.Stats
	stats["daily_limit"], stats["daily_used"], stats["daily_left"] = q.dailyLimit, q.newUsed+q.historyUsed, q.dailyLeft
	stats["new_used"], stats["history_used"], stats["history_left"] = q.newUsed, q.historyUsed, q.dailyLeft
	stats["monthly_limit"], stats["monthly_used"], stats["monthly_left"] = q.monthLimit, q.monthUsed, q.monthLeft
	stats["quota_total"], stats["quota_remaining"], stats["quota_reserved"] = q.total, q.remaining, q.reserved
	o.WaitingForSync = q.waitForSync
	if o.Settings.AutoNew || o.Settings.AutoHistory {
		o.QuotaNote = q.note
	}
}

// LTXQuotaTarget 仅在自动入库已开启且需要刷新额度时请求对应的 115 账号。
func (r *VideoRepository) LTXQuotaTarget(ctx context.Context) (models.CloudTarget, error) {
	var t models.CloudTarget
	err := r.pool.QueryRow(ctx, `SELECT target FROM ltx_settings WHERE (auto_new OR auto_history AND (SELECT history FROM cloud_guard_ltx))
 AND target->>'account'<>'' AND target->>'id'<>''
 AND (quota_checked_at IS NULL OR quota_remaining IS NULL OR quota_checked_at<=now()-interval '5 minutes'
 OR (quota_checked_at AT TIME ZONE 'Asia/Shanghai')::date<>`+ltxToday+`)`).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, nil
	}
	return t, err
}

// RecordLTXQuota 只接受已核对账号的查询。刚取得提交权的次数先在本地扣除，避免迟到的查询覆盖预扣。
func (r *VideoRepository) RecordLTXQuota(ctx context.Context, target models.CloudTarget, q cloud.Quota) error {
	var remaining *int64
	if q.SurplusKnown && q.Surplus >= 0 {
		remaining = &q.Surplus
	}
	_, err := r.pool.Exec(ctx, `UPDATE ltx_settings SET quota_total=$2,quota_checked_at=now(),
 quota_remaining=CASE WHEN $3::bigint IS NOT NULL AND quota_remaining IS NOT NULL AND quota_total=$2
   AND (quota_checked_at AT TIME ZONE 'Asia/Shanghai')::date=`+ltxToday+`
   AND EXISTS(SELECT FROM ltx_attempts WHERE auto_submitted_at>=now()-interval '1 minute')
   THEN least(quota_remaining,$3) ELSE $3 END
 WHERE target=$1`, target, q.Total, remaining)
	return err
}
