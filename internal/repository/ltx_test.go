package repository

import (
	"context"
	"github.com/google/uuid"
	"strings"
	"testing"
	"video-server/internal/models"
)

func TestLTXIsolation(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	v := NewVideoRepository(pool)
	settings, err := v.LTXOverview(ctx)
	if err != nil || settings.Settings.AutoHistory || settings.Settings.AutoNew || !settings.Settings.AutoTranslate || settings.Settings.Interval != 30 {
		t.Fatal(settings, err)
	}
	repo := NewCloudDownloadRepository(pool)
	task, ok, err := repo.CreateOrGet(ctx, models.CloudDownloadTask{Source: models.CloudDownloadSourceLTX, CloudOnly: true, Protocol: "magnet", SourceURL: "magnet:?x", InfoHash: "abc", Status: "pending"})
	if err != nil || !ok || task.DriveMagnet() {
		t.Fatal(task, err)
	}
	if _, err = pool.Exec(ctx, readMigrationForTest(t, "0080_ltx_workflow.down.sql")); err == nil {
		t.Fatal("有 115 任务时不得直接回滚")
	}
	if n, err := repo.SetArchived(ctx, []int64{task.ID}, true); err != nil || n != 0 {
		t.Fatal("通用任务不能改写 LTX", n, err)
	}
	if cloudVideoSHA(strings.Repeat("g", 40)) != "" || cloudVideoSHA(strings.Repeat("A", 40)) != strings.Repeat("a", 40) {
		t.Fatal("无效或大写校验值处理错误")
	}
	tasks, err := repo.ListUnfinished(ctx, 5)
	if err != nil || len(tasks) != 0 {
		t.Fatal(tasks, err)
	}
	if err = repo.SetStatus(ctx, task.ID, "blocked", "needs_attention", ""); err != nil {
		t.Fatal(err)
	}
	if retried, err := repo.BumpRetry(ctx, task.ID); err != nil || retried {
		t.Fatal(retried, err)
	}
}

func TestLTXCoverage(t *testing.T) {
	pool := cloudVideoTestPool(t)
	ctx := context.Background()
	v := NewVideoRepository(pool)
	_, err := pool.Exec(ctx, `INSERT INTO ltx_resources(code) SELECT 'ABC-'||i FROM generate_series(11,45) i;
 INSERT INTO videos(id,title,type,status,original_path,transcoded_path,thumbnail_path) SELECT gen_random_uuid(),'ABC-'||i,'av','ready','','','' FROM generate_series(11,13)i;
 INSERT INTO av_profiles(id,code) SELECT gen_random_uuid(),title FROM videos WHERE title<>'ABC-13';
 INSERT INTO av_bindings(video_id,profile_id) SELECT v.id,p.id FROM videos v JOIN av_profiles p ON p.code=v.title`)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.CheckLTXLibrary(ctx, func(s string) string { return s }); err != nil {
		t.Fatal(err)
	}
	o, err := v.LTXOverview(ctx)
	if err != nil || o.Stats["matched"] != 2 || o.Stats["review"] != 1 || o.Stats["available"] != 32 {
		t.Fatal(o, err)
	}
}

func TestLTXBackfill(t *testing.T) {
	pool := cloudVideoTestPool(t)
	ctx := context.Background()
	r := NewVideoRepository(pool)
	_, err := pool.Exec(ctx, `UPDATE ltx_sync_settings SET enabled=false;
 UPDATE cloud_guard SET config=config||'{"ltx_daily":30,"allow_history":true}';
 UPDATE ltx_settings SET daily_limit=30,quota_total=2000,quota_remaining=2000,quota_checked_at=now(),
 auto_history=true,auto_new=true,concurrency=8,owner_id=gen_random_uuid(), target='{"id":"13","account":"9","path":"云盘链接/daily-ltx"}';
 INSERT INTO ltx_resources(code,historical) SELECT 'ABC-'||i, i<>50 FROM generate_series(11,43)i UNION ALL SELECT 'ABC-50',false;
 INSERT INTO ltx_links(resource_id,protocol,info_hash,raw_url,file_name) SELECT id,'ed2k',md5(code),'ed2k://|file|'||code||'.mp4|1234567890|'||md5(code)||'|/',code||'.mp4' FROM ltx_resources`)
	if err != nil {
		t.Fatal(err)
	}
	normalize := func(s string) string { return strings.TrimSuffix(s, ".mp4") }
	if err = r.CheckLTXLibrary(ctx, normalize); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		w, err := r.ClaimLTX(ctx, normalize)
		if err != nil || w == nil {
			t.Fatal(i, w, err)
		}
		if (i == 0) != (w.Code == "ABC-50") {
			t.Fatal(w)
		}
		if err = r.FinishLTX(ctx, w, "failed", "无来源"); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, "UPDATE ltx_settings SET next_submit=now()"); err != nil {
			t.Fatal(err)
		}
	}
	if w, err := r.ClaimLTX(ctx, normalize); w != nil || err != nil {
		t.Fatal(w, err)
	}
	o, err := r.LTXOverview(ctx)
	if err != nil || o.Stats["daily_used"] != 30 || o.Stats["daily_left"] != 0 ||
		o.Stats["new_used"] != 1 || o.Stats["history_used"] != 29 || o.Stats["history_pending"] != 4 {
		t.Fatal(o, err)
	}
	for scope, want := range map[string]int{"daily_today": 30, "new_today": 1, "history_today": 29} {
		_, total, _, err := r.LTXCatalogue(ctx, models.LTXCatalogueFilter{Page: 1, PageSize: 10, Scope: scope})
		if err != nil || total != want {
			t.Fatal(scope, total, err)
		}
	}
}

func TestLTXWaitMinutesMigration(t *testing.T) {
	db := cloudVideoTestPool(t)
	ctx := context.Background()
	for _, sql := range []string{
		readMigrationForTest(t, "0081_ltx_wait_minutes.down.sql"),
		"UPDATE ltx_settings SET auto_history=true,concurrency=3,interval_seconds=45",
		readMigrationForTest(t, "0081_ltx_wait_minutes.up.sql"),
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	var ok bool
	if err := db.QueryRow(ctx, `SELECT wait_minutes=15 AND auto_history AND concurrency=3 AND interval_seconds=45 FROM ltx_settings`).Scan(&ok); err != nil || !ok {
		t.Fatal("升级应保留已有调度参数并默认等待 15 分钟", err)
	}
}

func TestLTXLongWait(t *testing.T) {
	for _, status := range []string{models.CloudDownloadQueued, models.CloudDownloadSubmitting} {
		t.Run(status, func(t *testing.T) {
			db := cloudVideoTestPool(t)
			ctx := context.Background()
			r := NewVideoRepository(db)
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			exec := func(sql string) { t.Helper(); _, err := db.Exec(ctx, sql); check(err) }
			norm := func(s string) string { return strings.TrimSuffix(s, ".mp4") }
			claim := func(code string) *LTXWork {
				t.Helper()
				w, err := r.ClaimLTX(ctx, norm)
				check(err)
				var got string
				if w != nil {
					got = w.Code
				}
				if got != code {
					t.Fatalf("期望认领 %q，得到 %q", code, got)
				}
				return w
			}
			exec(`UPDATE cloud_guard SET config=config||'{"allow_history":true}'; UPDATE ltx_settings SET auto_history=true,concurrency=1,owner_id=gen_random_uuid(),
 quota_total=2000,quota_remaining=2000,quota_checked_at=now(),
 target='{"id":"13","account":"9","path":"云盘链接/daily-ltx"}';
 INSERT INTO ltx_resources(code,historical) VALUES('ABC-11',true),('ABC-12',true),('ABC-13',false);
 INSERT INTO ltx_links(resource_id,protocol,info_hash,raw_url,file_name)
 SELECT id,'ed2k',md5(code),'ed2k://|file|'||code||'.mp4|1234567890|'||md5(code)||'|/',code||'.mp4' FROM ltx_resources`)
			check(r.CheckLTXLibrary(ctx, norm))
			first := claim("ABC-11")
			next := first.Task
			next.Status = status
			check(r.UpdateLTXTask(ctx, first.Task, &next, nil, first.Lease))
			check(r.FinishLTX(ctx, first, "downloading", "等待 115"))
			exec(`UPDATE ltx_settings SET auto_new=true,next_submit=now();
 UPDATE cloud_download_tasks SET created_at=now()-interval '2 hours',started_at=now()-interval '14 minutes';
 UPDATE ltx_entries SET due=now()+interval '1 hour' WHERE state='downloading'`)
			claim("")
			rows, err := r.LTXWorkflows(ctx, []int64{first.ID})
			check(err)
			if rows[first.ID].BackgroundWait {
				t.Fatal("尚未满 15 分钟就释放了名额")
			}
			// 缩短或延长上限都按原提交时间重算，不能重提或提前消耗名额。
			exec("UPDATE ltx_settings SET wait_minutes=10")
			overview, err := r.LTXOverview(ctx)
			check(err)
			if overview.Stats["background_wait"] != 1 {
				t.Fatal("缩短等待上限后，在途任务应转为后台等待")
			}
			exec(`UPDATE ltx_settings SET wait_minutes=20;
 UPDATE cloud_download_tasks SET started_at=now()-interval '18 minutes'`)
			claim("")
			// 进度刚有更新仍按首次提交计时。超时任务和新任务同时到期，先为新增资源放行。
			exec(`UPDATE cloud_download_tasks SET started_at=now()-interval '20 minutes',progress_percent=97,progress_updated_at=now();
 UPDATE ltx_entries SET due=now() WHERE state='downloading';
 UPDATE ltx_settings SET next_submit=now()+interval '1 hour'`)
			r = NewVideoRepository(db)
			old := claim("ABC-11")
			if old.Task.ID != first.Task.ID || old.Task.Status != status || !old.BackgroundWait {
				t.Fatal("限速期间应仅查询原任务")
			}
			check(r.FinishLTX(ctx, old, "downloading", "等待 115"))
			rows, err = r.LTXWorkflows(ctx, []int64{first.ID})
			check(err)
			row := rows[first.ID]
			if !row.BackgroundWait || row.State != "downloading" || row.Progress == nil || *row.Progress != 97 ||
				len(row.Attempts) != 1 || row.Attempts[0].State != "后台等待" || row.CanChangeSource {
				t.Fatal("后台等待仍需保留进度、来源与唯一的原任务", row)
			}
			var slowPoll bool
			check(db.QueryRow(ctx, "SELECT due>now()+interval '45 seconds' FROM ltx_entries WHERE resource_id=$1", first.ID).Scan(&slowPoll))
			if !slowPoll {
				t.Fatal("长时间等待时应降低查询频率")
			}
			exec("UPDATE ltx_entries SET due=now(); UPDATE ltx_settings SET next_submit=now()")
			fresh := claim("ABC-13")
			if fresh.Task.ID == first.Task.ID {
				t.Fatal("顺延没有创建独立的新任务")
			}
			// 等待中的旧任务可以继续查询，新任务仍要遵守并发限制。
			exec("UPDATE ltx_settings SET next_submit=now()")
			old = claim("ABC-11")
			check(r.FinishLTX(ctx, old, "downloading", "等待 115"))
			claim("")
			exec("UPDATE ltx_entries SET due=now()")
			exec("UPDATE ltx_settings SET auto_history=false,auto_new=false")
			old = claim("ABC-11")
			if old.Task.ID != first.Task.ID || old.Lease == first.Lease {
				t.Fatal("暂停时仍应继续核对原提交")
			}
			claim("")
			o, err := r.LTXOverview(ctx)
			check(err)
			if o.Stats["history_used"] != 1 || o.Stats["task_count"] != 2 || o.Stats["downloading"] != 2 || o.Stats["background_wait"] != 1 {
				t.Fatal("顺延改变了名额或重复提交", o.Stats)
			}
			waiting, total, _, err := r.LTXCatalogue(ctx, models.LTXCatalogueFilter{Page: 1, PageSize: 10, Scope: "background_wait"})
			check(err)
			if total != 1 || len(waiting) != 1 || waiting[0].ID != first.ID {
				t.Fatal("筛选后台等待时未找到原任务")
			}
		})
	}
}

func TestLTXRecoveryAndSourceGuard(t *testing.T) {
	db := cloudVideoTestPool(t)
	ctx := context.Background()
	r := NewVideoRepository(db)
	exec := func(s string) {
		t.Helper()
		if _, err := db.Exec(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE cloud_guard SET config=config||'{"allow_history":true}'; UPDATE ltx_settings SET auto_history=true,concurrency=1,owner_id=gen_random_uuid(),target='{"id":"13","account":"9","path":"云盘链接/daily-ltx"}',
 quota_total=2000,quota_remaining=2000,quota_checked_at=now();
 INSERT INTO ltx_resources(code) VALUES('ABC-11');
 INSERT INTO ltx_links(resource_id,protocol,info_hash,raw_url,file_name)
 SELECT 1,'ed2k',md5(i::text),'ed2k://|file|ABC-11.mp4|'||(i*1000000000)||'|'||md5(i::text)||'|/','ABC-11.mp4' FROM generate_series(1,2)i`)
	norm := func(s string) string { return strings.TrimSuffix(s, ".mp4") }
	if err := r.CheckLTXLibrary(ctx, norm); err != nil {
		t.Fatal(err)
	}
	claim := func(expected bool) *LTXWork {
		t.Helper()
		w, err := r.ClaimLTX(ctx, norm)
		if err != nil || (w != nil) != expected {
			t.Fatal(w, err)
		}
		return w
	}
	w := claim(true)
	if *w.Task.DeclaredSize != 2000000000 {
		t.Fatal("未选择较大视频")
	}
	exec(`UPDATE ltx_entries SET lease_end=now()-interval '1 second'; UPDATE ltx_settings SET auto_history=false,next_submit=now()`)
	claim(false)
	if err := r.FinishLTX(ctx, w, "failed", "旧回执"); err == nil {
		t.Fatal("过期执行者仍能改写")
	}
	exec("UPDATE ltx_settings SET auto_history=true,next_submit=now()+interval '10 seconds'")
	claim(false)
	exec("UPDATE ltx_settings SET next_submit=now()")
	next := claim(true)
	if w.Task.ID != next.Task.ID || w.Lease == next.Lease {
		t.Fatal("没有复用原任务")
	}
	exec("UPDATE cloud_download_tasks SET status='submitting'")
	if err := r.FinishLTX(ctx, next, "review", "归属不明"); err != nil {
		t.Fatal(err)
	}
	act := func() error {
		rows, _ := r.LTXWorkflows(ctx, []int64{1})
		return r.LTXAction(ctx, 1, uuid.New(), models.LTXAction{Action: "retry", LinkID: 1, Revision: rows[1].Revision}, norm)
	}
	if err := act(); err == nil {
		t.Fatal("不能对提交结果未知的任务换源")
	}
	exec("UPDATE cloud_download_tasks SET status='failed'; UPDATE ltx_settings SET auto_history=false,next_submit=now()")
	if err := act(); err != nil {
		t.Fatal(err)
	}
	retry := claim(true)
	if retry.Task.ID == w.Task.ID || *retry.Task.DeclaredSize != 1000000000 {
		t.Fatal(retry)
	}
	o, err := r.LTXOverview(ctx)
	if err != nil || o.Stats["history_used"] != 1 {
		t.Fatal(o, err)
	}
}
