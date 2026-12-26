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
	_, err := pool.Exec(ctx, `UPDATE ltx_settings SET auto_history=true,auto_new=true,concurrency=8,owner_id=gen_random_uuid(), target='{"id":"13","account":"9","path":"云盘链接/daily-ltx"}';
 INSERT INTO ltx_resources(code,historical) SELECT 'ABC-'||i, i<>50 FROM generate_series(11,43)i UNION ALL SELECT 'ABC-50',false;
 INSERT INTO ltx_links(resource_id,protocol,info_hash,raw_url,file_name) SELECT id,'ed2k',md5(code),'ed2k://|file|'||code||'.mp4|1234567890|'||md5(code)||'|/',code||'.mp4' FROM ltx_resources`)
	if err != nil {
		t.Fatal(err)
	}
	normalize := func(s string) string { return strings.TrimSuffix(s, ".mp4") }
	if err = r.CheckLTXLibrary(ctx, normalize); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 31; i++ {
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
	if err != nil || o.Stats["history_used"] != 30 || o.Stats["history_pending"] != 3 {
		t.Fatal(o, err)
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
	exec(`UPDATE ltx_settings SET auto_history=true,concurrency=1,owner_id=gen_random_uuid(),target='{"id":"13","account":"9","path":"云盘链接/daily-ltx"}';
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
