package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
)

func TestLTXSyncRetrySchedule(t *testing.T) {
	db := cloudVideoTestPool(t)
	ctx := context.Background()
	r := NewVideoRepository(db)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// 调度时钟选在实际时间之后，检查数据库记录的退避间隔，无需等待。
	day := time.Now().UTC().Truncate(24 * time.Hour).Add(25 * time.Hour)
	for i, delay := range []time.Duration{5 * time.Minute, 15 * time.Minute, time.Hour, 0} {
		run, err := r.ClaimLTXSync(ctx, day.Add(time.Duration(i)*time.Hour))
		check(err)
		if run.Trigger != "daily" {
			t.Fatal(run.Trigger)
		}
		run.RetryNotBefore = time.Now()
		check(r.FailLTXSync(ctx, run, "临时故障"))
		var attempt int
		var retry *time.Time
		var finished time.Time
		check(db.QueryRow(ctx, `SELECT pending_attempt,retry_at,finished_at FROM ltx_sync_settings
 CROSS JOIN ltx_sync_runs WHERE id=$1`, run.ID).Scan(&attempt, &retry, &finished))
		if attempt != i+1 || (delay == 0) != (retry == nil) || retry != nil && retry.Sub(finished) != delay {
			t.Fatalf("第 %d 次检查失败，期望间隔 %v，实际序号 %d、重试时间 %v、结束时间 %v", i+1, delay, attempt, retry, finished)
		}
		r = NewVideoRepository(db)
	}
	for _, at := range []time.Time{day.Add(6 * time.Hour), day.Add(24*time.Hour - time.Second)} {
		if _, err := r.ClaimLTXSync(ctx, at); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal("当日用尽重试或次日未到点时不应继续触发", err)
		}
	}
	run, err := r.ClaimLTXSync(ctx, day.Add(24*time.Hour))
	check(err)
	run.RetryNotBefore = day.Add(25 * time.Hour)
	check(r.FailLTXSync(ctx, run, "限流"))
	var attempt int
	var retry time.Time
	check(db.QueryRow(ctx, "SELECT pending_attempt,retry_at FROM ltx_sync_settings").Scan(&attempt, &retry))
	if attempt != 1 || !retry.Equal(run.RetryNotBefore) {
		t.Fatal("未按新业务日重置或未遵守上游时间", attempt, retry)
	}
	if _, err := r.ClaimLTXSync(ctx, retry.Add(-time.Second)); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("提前重试", err)
	}
	cfg := models.LTXSyncSettings{Time: "09:00"}
	check(r.SaveLTXSyncSettings(ctx, cfg))
	if _, err := r.ClaimLTXSync(ctx, retry); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("停用后仍自动重试", err)
	}
	cfg.Enabled = true
	check(r.SaveLTXSyncSettings(ctx, cfg))

	// 并行工作进程只能认领一个重试，旧租约返回失败不得改写新计划。
	results := make(chan models.LTXSyncRun, 8)
	for i := 0; i < cap(results); i++ {
		go func() {
			got, err := r.ClaimLTXSync(ctx, retry)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				t.Error(err)
			}
			results <- got
		}()
	}
	var winner models.LTXSyncRun
	for i := 0; i < cap(results); i++ {
		if got := <-results; got.ID != 0 {
			if winner.ID != 0 {
				t.Fatal("重复认领", winner.ID, got.ID)
			}
			winner = got
		}
	}
	if winner.ID == 0 || winner.ID == run.ID {
		t.Fatal("未创建独立重试记录")
	}
	check(r.FailLTXSync(ctx, run, "旧结果"))
	if err := r.FinishLTXSync(ctx, winner, nil); err != nil {
		t.Fatal(err)
	}
	var done bool
	check(db.QueryRow(ctx, `SELECT pending_attempt=0 AND retry_at IS NULL AND status='unchanged'
 FROM ltx_sync_settings CROSS JOIN ltx_sync_runs WHERE id=$1`, winner.ID).Scan(&done))
	if !done {
		t.Fatal("版本不变未完成当天检查")
	}
}

func TestLTXSyncRetryMigration(t *testing.T) {
	db := cloudVideoTestPool(t)
	ctx := context.Background()
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	down := readMigrationForTest(t, "0092_ltx_sync_retry.down.sql")
	up := readMigrationForTest(t, "0092_ltx_sync_retry.up.sql")
	exec(down)
	exec(`UPDATE ltx_sync_settings SET last_schedule=(now() AT TIME ZONE 'Asia/Shanghai')::date,version='old';
 INSERT INTO ltx_sync_runs(trigger,status,finished_at) VALUES ('daily','failed',now())`)
	for _, recovered := range []bool{false, true} {
		if recovered {
			exec(down)
			exec("INSERT INTO ltx_sync_runs(trigger,status,finished_at) VALUES ('manual','unchanged',now())")
		}
		exec(up)
		var ok bool
		if err := db.QueryRow(ctx, `SELECT version='old' AND (pending_attempt=0)=$1 AND (retry_at IS NULL)=$1
 FROM ltx_sync_settings`, recovered).Scan(&ok); err != nil || !ok {
			t.Fatal("迁移丢失同步状态", recovered, err)
		}
	}
}

func TestLTXSyncRetryExhausted(t *testing.T) {
	ctx := context.Background()
	db := cloudVideoTestPool(t)
	r := NewVideoRepository(db)
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE cloud_guard SET config=config||'{"allow_history":true}';
 UPDATE ltx_settings SET auto_new=true,auto_history=true;
 UPDATE ltx_sync_settings SET sync_time='00:00',version='v1'`)
	for i := 0; i < 4; i++ {
		if i > 0 {
			exec("UPDATE ltx_sync_settings SET retry_at=now() WHERE retry_at IS NOT NULL")
		}
		run, err := r.ClaimLTXSync(ctx, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		run.RetryNotBefore = time.Now()
		if err = r.FailLTXSync(ctx, run, "网络异常"); err != nil {
			t.Fatal(err)
		}
	}
	logs, n, err := r.LTXSyncRuns(ctx, 1, 10)
	if err != nil || n != 4 || len(logs) != 4 || !strings.Contains(logs[0].Error, "立即同步") {
		t.Fatal("用尽重试后未说明恢复办法", logs, err)
	}
	wait := func(want bool) {
		t.Helper()
		o, err := r.LTXOverview(ctx)
		if err != nil || o.WaitingForSync != want {
			t.Fatal("历史队列等待状态异常", o.WaitingForSync, err)
		}
	}
	wait(true)
	exec("UPDATE ltx_settings SET auto_new=false")
	wait(false)
	exec("UPDATE ltx_settings SET auto_new=true")
	wait(true)
	if _, err = r.QueueLTXSync(ctx); err != nil {
		t.Fatal(err)
	}
	manual, err := r.ClaimLTXSync(ctx, time.Now())
	if err != nil || manual.Trigger != "manual" {
		t.Fatal(manual, err)
	}
	manual.Version = "v1"
	if err = r.FinishLTXSync(ctx, manual, nil); err != nil {
		t.Fatal(err)
	}
	wait(false)
}
