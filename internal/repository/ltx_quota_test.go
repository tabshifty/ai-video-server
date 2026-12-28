package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

func TestLTXQuotaAllocation(t *testing.T) {
	for _, tc := range []struct {
		name, date                                         string
		balance, monthUsed, submittedToday, dailyUsed, cap int64
		wantLimit, wantLeft, wantMonthLeft                 int64
	}{
		{"整月", "2026-12-01", 5000, 0, 0, 0, 0, 97, 97, 3000},
		{"月底按实际剩余天数加速", "2026-12-27", 2994, 30, 0, 0, 0, 299, 299, 1494},
		{"当日自动提交不重复扣减", "2026-12-27", 2894, 130, 100, 100, 0, 299, 199, 1394},
		{"其他入口消耗后收紧", "2026-12-27", 1990, 130, 100, 100, 0, 118, 18, 490},
		{"外部消耗超过今日余量", "2026-12-27", 1501, 130, 100, 100, 0, 21, 0, 1},
		{"手动调低不能透支", "2026-12-27", 2994, 30, 30, 30, 10, 10, 0, 1494},
		{"预算约束", "2026-12-27", 2000, 2900, 0, 0, 0, 20, 20, 100},
		{"用满六成", "2026-12-31", 2000, 3000, 0, 0, 0, 0, 0, 0},
		{"预留三成", "2026-12-31", 1500, 0, 0, 0, 0, 0, 0, 0},
		{"余额未知", "2026-12-27", -1, 0, 0, 0, 0, 0, 0, 0},
		{"闰年二月", "2028-02-28", 1505, 0, 0, 0, 0, 3, 3, 5},
		{"平年二月", "2027-02-28", 1505, 0, 0, 0, 0, 5, 5, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			date, err := time.Parse(time.DateOnly, tc.date)
			if err != nil {
				t.Fatal(err)
			}
			q := ltxQuota{day: date, total: 5000, remaining: tc.balance, share: 60, reserve: 30, cap: tc.cap,
				monthUsed: tc.monthUsed, submittedToday: tc.submittedToday, newUsed: tc.dailyUsed}
			q.allocate()
			if q.dailyLimit != tc.wantLimit || q.dailyLeft != tc.wantLeft || q.monthLeft != tc.wantMonthLeft {
				t.Fatalf("分配错误 %+v", q)
			}
		})
	}
}

func TestLTXQuotaScheduleAndRollover(t *testing.T) {
	db := cloudVideoTestPool(t)
	ctx := context.Background()
	r := NewVideoRepository(db)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(s string) { t.Helper(); _, err := db.Exec(ctx, s); check(err) }
	norm := func(s string) string { return strings.TrimSuffix(s, ".mp4") }
	claim := func(code string) *LTXWork {
		t.Helper()
		w, err := r.ClaimLTX(ctx, norm)
		check(err)
		if w == nil && code != "" || w != nil && w.Code != code {
			t.Fatalf("期望认领 %q，实际为 %v", code, w)
		}
		return w
	}
	exec(`UPDATE ltx_settings SET auto_new=true,auto_history=true,daily_limit=1,owner_id=gen_random_uuid(),
 target='{"id":"13","account":"9","path":"云盘链接/daily-ltx"}';
 INSERT INTO ltx_resources(code,historical) VALUES ('ABC-11',true),('ABC-13',false);
 UPDATE ltx_resources SET first_seen_at=now()-interval '1 day' WHERE code='ABC-13';
 INSERT INTO ltx_links(resource_id,protocol,info_hash,raw_url,file_name)
 SELECT id,'ed2k',md5(code),'ed2k://|file|'||code||'.mp4|1234567890|'||md5(code)||'|/',code||'.mp4' FROM ltx_resources`)
	check(r.CheckLTXLibrary(ctx, norm))
	claim("")
	target, err := r.LTXQuotaTarget(ctx)
	check(err)
	check(r.RecordLTXQuota(ctx, target, cloud.Quota{Total: 5000, SurplusKnown: true, Surplus: 4300}))
	w := claim("ABC-13")
	check(r.FinishLTX(ctx, w, "failed", "测试失败"))
	exec("UPDATE ltx_settings SET next_submit=now()")
	claim("")
	exec("UPDATE ltx_entries SET charged_date=charged_date-1; UPDATE ltx_settings SET daily_limit=2")
	claim("") // 尚未同步，不能用历史抢先占满名额。
	exec(`UPDATE ltx_sync_settings SET last_schedule=(now() AT TIME ZONE 'Asia/Shanghai')::date;
 INSERT INTO ltx_sync_runs(trigger) VALUES ('daily')`)
	claim("")
	exec(`UPDATE ltx_sync_runs SET status='success';
 INSERT INTO ltx_resources(code,historical) VALUES ('ABC-12',false),('ABC-14',false);
 UPDATE ltx_resources SET first_seen_at=now()-interval '1 day' WHERE code='ABC-14';
 INSERT INTO ltx_links(resource_id,protocol,info_hash,raw_url,file_name)
 SELECT id,'ed2k',md5(code),'ed2k://|file|'||code||'.mp4|1234567890|'||md5(code)||'|/',code||'.mp4' FROM ltx_resources WHERE id>2`)
	claim("") // 新增仍待查重。
	check(r.CheckLTXLibrary(ctx, norm))
	for _, code := range []string{"ABC-14", "ABC-12"} {
		check(r.FinishLTX(ctx, claim(code), "failed", "无来源"))
		exec("UPDATE ltx_settings SET next_submit=now()")
	}
	claim("")
	o, err := r.LTXOverview(ctx)
	check(err)
	if o.Stats["daily_used"] != 2 || o.Stats["history_used"] != 0 || o.Stats["history_pending"] != 1 || o.WaitingForSync {
		t.Fatal(o)
	}
	// 业务设置和账号保护须同时放行历史。
	exec("UPDATE ltx_settings SET daily_limit=3")
	claim("")
	exec(`UPDATE cloud_guard SET config=config||'{"allow_history":true}'`)
	w = claim("ABC-11")
	check(r.FinishLTX(ctx, w, "failed", "无来源"))
	// 模拟旧版本，验证已启动的新增及历史在迁移后共同记账。
	exec(readMigrationForTest(t, "0083_ltx_shared_quota.down.sql"))
	exec("UPDATE ltx_entries SET charged_date=NULL,charged_code=NULL WHERE origin='new'; UPDATE ltx_attempts SET created_at=created_at-interval '1 day' WHERE resource_id=2")
	exec(readMigrationForTest(t, "0083_ltx_shared_quota.up.sql"))
	o, err = r.LTXOverview(ctx)
	check(err)
	if !o.Settings.AutoHistory || !o.Settings.AutoNew || o.Settings.QuotaPercent != 60 || o.Settings.ReservePercent != 30 ||
		o.Stats["daily_used"] != 3 || o.Stats["history_used"] != 1 || o.Stats["new_used"] != 2 {
		t.Fatal(o)
	}
}

func TestLTXQuotaReserveAndConcurrentSubmission(t *testing.T) {
	db := cloudVideoTestPool(t)
	ctx := context.Background()
	r := NewVideoRepository(db)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(s string) { t.Helper(); _, err := db.Exec(ctx, s); check(err) }
	norm := func(s string) string { return strings.TrimSuffix(s, ".mp4") }
	exec(`UPDATE ltx_settings SET auto_new=true,owner_id=gen_random_uuid(),
 target='{"id":"13","account":"9","path":"云盘链接/daily-ltx"}';
 INSERT INTO ltx_resources(code,historical) VALUES('ABC-11',false),('ABC-12',false),('ABC-13',false);
 INSERT INTO ltx_links(resource_id,protocol,info_hash,raw_url,file_name)
 SELECT id,'ed2k',md5(code),'ed2k://|file|'||code||'.mp4|1234567890|'||md5(code)||'|/',code||'.mp4' FROM ltx_resources`)
	check(r.CheckLTXLibrary(ctx, norm))
	target, err := r.LTXQuotaTarget(ctx)
	check(err)
	if target.Account != "9" {
		t.Fatal(target)
	}
	record := func(total, remaining int64) {
		t.Helper()
		check(r.RecordLTXQuota(ctx, target, cloud.Quota{Total: total, SurplusKnown: true, Surplus: remaining}))
	}
	claim := func(want bool) *LTXWork {
		t.Helper()
		exec("UPDATE ltx_settings SET next_submit=now()")
		w, err := r.ClaimLTX(ctx, norm)
		check(err)
		if (w != nil) != want {
			t.Fatal(want, w)
		}
		return w
	}
	exec(`UPDATE cloud_guard SET config=config||'{"ltx_concurrency":2}'`)
	record(0, 100)
	claim(false)
	exec("UPDATE ltx_settings SET monthly_total=101")
	first := claim(true)
	second := claim(true)
	// 其他用途突然消耗到只剩一次可用，两个工作进程只能取得一次提交权。
	record(0, 32)
	authorize := func(w *LTXWork) error {
		next := w.Task
		next.Status = models.CloudDownloadSubmitting
		return r.UpdateLTXTask(ctx, w.Task, &next, nil, w.Lease)
	}
	results := make(chan error, 2)
	for _, w := range []*LTXWork{first, second} {
		go func() { results <- authorize(w) }()
	}
	a, b := <-results, <-results
	if !(a == nil && errors.Is(b, ErrLTXQuota) || b == nil && errors.Is(a, ErrLTXQuota)) {
		t.Fatalf("取得提交权次数错误 %v %v", a, b)
	}
	record(0, 32) // 迟到的旧余额不能冲销预扣。
	o, err := r.LTXOverview(ctx)
	check(err)
	if o.Stats["monthly_used"] != 1 || o.Stats["quota_remaining"] != 31 || o.Stats["monthly_limit"] != 60 ||
		o.Stats["quota_reserved"] != 31 || o.Stats["daily_left"] != 0 || o.QuotaNote == "" {
		t.Fatal(o)
	}
	claim(false)
	// 已提交的原任务继续查回执。手动操作也不占自动名额。
	exec(`UPDATE ltx_entries SET due=now(),lease=NULL,lease_end=NULL WHERE task_id IN (SELECT id FROM cloud_download_tasks WHERE status='submitting')`)
	active := claim(true)
	if active.Task.Status != "submitting" {
		t.Fatal(active)
	}
	check(r.FinishLTX(ctx, active, "review", "测试结束"))
	check(r.LTXAction(ctx, 3, uuid.New(), models.LTXAction{Action: "ingest", Revision: 1}, norm))
	manual := claim(true)
	check(authorize(manual))
	o, err = r.LTXOverview(ctx)
	check(err)
	if o.Stats["monthly_used"] != 1 || o.Stats["daily_used"] != 2 {
		t.Fatal(o)
	}
	exec(`UPDATE ltx_attempts SET auto_submitted_at=date_trunc('month',now() AT TIME ZONE 'Asia/Shanghai') AT TIME ZONE 'Asia/Shanghai' - interval '1 second'
 WHERE auto_submitted_at IS NOT NULL; UPDATE ltx_settings SET quota_checked_at=now()-interval '1 day'`)
	o, err = r.LTXOverview(ctx)
	check(err)
	if o.Stats["monthly_used"] != 0 || o.Stats["quota_remaining"] != -1 {
		t.Fatal(o)
	}
	other := target
	other.Account = "10"
	check(r.SaveLTXTarget(ctx, target, other))
	record(1000, 700)
	o, err = r.LTXOverview(ctx)
	check(err)
	if o.Stats["quota_remaining"] != -1 || o.Settings.MonthlyTotal != 0 {
		t.Fatal("旧账号的额度不能用于新账号", o)
	}
}
