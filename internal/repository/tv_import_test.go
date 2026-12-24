package repository

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"strings"
	"testing"
	"video-server/internal/cloud"
	"video-server/internal/models"
)

func TestTVImportJobs(t *testing.T) {
	ctx := context.Background()
	db := cloudVideoTestPool(t)
	repo := NewVideoRepository(db)
	owner, batch := uuid.New(), uuid.New()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	exec := func(q string, args ...any) { t.Helper(); _, err := db.Exec(ctx, q, args...); must(err) }
	exec("INSERT INTO users(id,username,email,password_hash) VALUES($1,'u','u@u','p')", owner)
	exec("INSERT INTO tv_batches(id,owner_id) VALUES ($1,$2)", batch, owner)
	target := models.CloudTarget{ID: "7", Account: "17", Path: "我的云盘 / 追剧"}
	link, err := cloud.ParseLink("magnet:?xt=urn:btih:" + strings.Repeat("b", 40))
	must(err)
	if _, _, err = repo.AddTVMagnet(ctx, uuid.New(), batch, target, link); err == nil {
		t.Fatal("可以追加到他人批次")
	}
	task, newTask, err := repo.AddTVMagnet(ctx, owner, batch, target, link)
	must(err)
	if !newTask || !task.DriveMagnet() || task.Target != target {
		t.Fatal("未创建独立的云下载任务")
	}
	target.ID = "8"
	same, created, err := repo.AddTVMagnet(ctx, owner, batch, target, link)
	must(err)
	if created || task.ID != same.ID || same.Target.ID != "7" {
		t.Fatal("重复任务改变目标")
	}
	idle := func() {
		t.Helper()
		if _, e := repo.ClaimTVImport(ctx); !errors.Is(e, pgx.ErrNoRows) {
			t.Fatalf("提前或重复扫描 %v", e)
		}
	}
	idle()
	exec("UPDATE cloud_download_tasks SET status='failed' WHERE id=$1", task.ID)
	items, err := repo.TVImports(ctx, owner, batch)
	must(err)
	if len(items) != 1 || items[0].State != "download_failed" || items[0].Reused {
		t.Fatal(items)
	}
	retryID, err := repo.RetryTVImport(ctx, owner, batch, items[0].ID)
	must(err)
	if retryID != task.ID {
		t.Fatal("重试了其他任务")
	}
	exec("UPDATE cloud_download_tasks SET status='completed',cloud_user_id='17' WHERE id=$1", task.ID)
	job, err := repo.ClaimTVImport(ctx)
	must(err)
	if job.TaskID != task.ID || job.Owner != owner || job.Batch != batch {
		t.Fatal("认领错误")
	}
	idle()
	exec("UPDATE tv_import_jobs SET next_check=now()-interval '1 minute' WHERE id=$1", job.ID)
	recovered, err := repo.ClaimTVImport(ctx)
	must(err)
	if err := repo.FinishTVImport(ctx, job, "", false); err == nil {
		t.Fatal("过期扫描覆盖新任务")
	}
	must(repo.FinishTVImport(ctx, recovered, "请手动补选", false))
	retryID, err = repo.RetryTVImport(ctx, owner, batch, job.ID)
	must(err)
	if retryID != 0 {
		t.Fatal("扫描失败重新下载")
	}
	job, err = repo.ClaimTVImport(ctx)
	must(err)
	must(repo.FinishTVImport(ctx, job, "", false))
	idle()
	if _, e := repo.RetryTVImport(ctx, owner, batch, job.ID); e == nil {
		t.Fatal("成功任务仍可重试")
	}
	entry := cloud.ShareEntry{Name: "03.mkv", SHA: strings.Repeat("a", 40), Size: 200}
	id := uuid.New()
	key := strings.Repeat("b", 64)
	must(repo.BeginTVShare(ctx, owner, batch, id, target, key, entry, "digest"))
	if err := repo.BeginTVShare(ctx, owner, batch, uuid.New(), target, key, entry, "digest"); err == nil {
		t.Fatal("重复写入")
	}
	must(repo.SetTVShareDirectory(ctx, id, "98"))
	if err := repo.SetTVShareDirectory(ctx, id, "99"); err == nil {
		t.Fatal("转存目录已变更")
	}
	idle()
	must(repo.CheckTVShareLater(ctx, id, "网络中断"))
	exec("UPDATE tv_import_jobs SET next_check=now() WHERE id=$1", id)
	job, err = repo.ClaimTVImport(ctx)
	must(err)
	if job.Entry.Name != entry.Name || job.Entry.SHA != entry.SHA || job.Directory != "98" || job.Digest != "digest" || job.Note != "网络中断" || job.Account != "17" {
		t.Fatal("丢失结果核对所需信息")
	}
	must(repo.FinishTVImport(ctx, job, "待核对", true))
	idle()
	exec("UPDATE tv_import_jobs SET next_check=now() WHERE id=$1", id)
	job, err = repo.ClaimTVImport(ctx)
	must(err)
	must(repo.FinishTVImport(ctx, job, "", false))
	idle()
	items, err = repo.TVImports(ctx, owner, batch)
	must(err)
	if len(items) != 2 || items[0].State != "ready" || items[1].State != "ready" {
		t.Fatal(items)
	}
	items, err = repo.TVImports(ctx, uuid.New(), batch)
	must(err)
	if len(items) > 0 {
		t.Fatal("读取他人批次任务")
	}
}
