package repository

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"testing"
	"time"
	"video-server/internal/cloud"
)

func TestTVWatchAndRoot(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	u, s := uuid.New(), uuid.New()
	_, err := pool.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'aa','aa@test','test')", u)
	must(err)
	must(r.CreateSeries(ctx, SeriesInfo{ID: s, Title: "乙剧"}))
	b, err := r.CreateTVBatch(ctx, u, uuid.Nil, 0)
	must(err)
	root, err := r.AddTVGroup(ctx, u, b, TVFolder{Account: "115", Name: "总目录", Directory: "80", Source: "drive", Root: true, Key: "root:80"})
	must(err)
	action := func(id uuid.UUID, act string) {
		t.Helper()
		batch, e := r.TVBatch(ctx, u, b)
		must(e)
		must(r.ControlTVScan(ctx, u, b, id, batch.Revision, act))
	}
	inspect := func(context.Context, *cloud.DriveFile) error { return nil }
	next := func() TVScan { t.Helper(); j, e := r.ClaimTVScan(ctx); must(e); return j }
	action(root, "scan")
	top := next()
	folders := []cloud.DriveFile{{ID: "81", Name: "乙剧 (2025)", Account: "115", Folder: true}}
	must(r.FinishTVScan(ctx, top, folders, nil, inspect))
	child := next()
	file := func(n int) TVFile {
		return TVFile{Path: "乙剧 (2025) / 第二季", File: cloud.DriveFile{ID: fmt.Sprint(100 + n), Name: fmt.Sprintf("%02d.mkv", n), Pick: "private", Parent: "81", Account: "115", SeenAt: time.Now()}}
	}
	must(r.FinishTVScan(ctx, child, nil, []TVFile{file(9)}, inspect))
	get := func() TVBatch { batch, e := r.TVBatch(ctx, u, b); must(e); return batch }
	batch := get()
	g := batch.Groups[1]
	g.SeriesID = &s
	must(r.EditTVBatch(ctx, u, b, TVEdits{Revision: batch.Revision, Groups: []TVGroup{g}}))
	count, e := r.PublishTVBatch(ctx, u, b, get().Revision, nil, inspect)
	must(e)
	if count != 1 {
		t.Fatal("首轮确认失败")
	}
	action(root, "watch")
	folders = append(folders, cloud.DriveFile{ID: "82", Name: "乙剧 (1990)", Account: "115", Folder: true})
	must(r.FinishTVScan(ctx, next(), folders, nil, inspect))
	for range 2 {
		j := next()
		if j.Group == g.ID {
			must(r.FinishTVScan(ctx, j, nil, []TVFile{file(9), file(10)}, inspect))
		} else {
			must(r.FinishTVScan(ctx, j, nil, []TVFile{file(1)}, inspect))
		}
	}
	detail, e := r.SeriesDetail(ctx, s)
	must(e)
	if len(detail.Episodes) != 2 || detail.Episodes[1].Number != 10 || len(get().Groups) != 3 {
		t.Fatalf("错配新剧或未补集 %+v", get())
	}
	action(g.ID, "scan")
	active := next()
	action(root, "pause")
	if r.FinishTVScan(ctx, active, nil, []TVFile{file(11)}, inspect) == nil {
		t.Fatal("暂停未废弃旧结果")
	}
	action(g.ID, "watch")
	must(r.FinishTVScan(ctx, next(), nil, []TVFile{file(11)}, inspect))
	_, err = pool.Exec(ctx, "UPDATE tv_batch_groups SET last_scan=now()-interval '2 hours' WHERE id=$1", g.ID)
	must(err)
	must(r.FinishTVScan(ctx, next(), nil, []TVFile{file(11)}, inspect))
	detail, e = r.SeriesDetail(ctx, s)
	must(e)
	if len(detail.Episodes) != 3 || len(get().Rows) != 4 {
		t.Fatal("定时与手动重复入库")
	}
}
