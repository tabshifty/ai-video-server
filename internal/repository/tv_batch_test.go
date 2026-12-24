package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"video-server/internal/cloud"
)

func TestTVBatchDecisions(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	u, s := uuid.New(), uuid.New()
	_, err := pool.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'aa','aa@test','test')", u)
	must(err)
	must(r.CreateSeries(ctx, SeriesInfo{ID: s, Title: "甲剧"}))
	id, err := r.CreateTVBatch(ctx, u, s, 2)
	must(err)
	g, err := r.AddTVGroup(ctx, u, id, TVFolder{Account: "115", Key: "files", Name: "网盘", Source: "drive"})
	must(err)
	file := func(fid, name string) cloud.DriveFile {
		return cloud.DriveFile{Account: "115", ID: fid, Parent: "33", Pick: "private", Name: name, SeenAt: time.Now()}
	}
	inputs := []TVFile{{File: file("21", "EP03.mkv")}, {File: file("22", "03.mkv")}, {File: file("23", "第四集.mkv")}}
	must(r.AddTVFiles(ctx, u, id, g, inputs))
	get := func() TVBatch { b, e := r.TVBatch(ctx, u, id); must(e); return b }
	b := get()
	if _, err = r.TVBatch(ctx, uuid.New(), id); err == nil {
		t.Fatal("跨管理员读取")
	}
	if len(b.Rows) != 3 || b.Rows[0].Conflict == "" || b.Rows[1].Conflict == "" || b.Rows[2].Conflict != "" {
		t.Fatalf("冲突计算错误 %+v", b.Rows)
	}
	change := b.Rows[1].TVDecision
	change.Ignored = true
	must(r.EditTVBatch(ctx, u, id, TVEdits{Revision: b.Revision, Rows: []TVDecision{change}}))
	if !errors.Is(r.EditTVBatch(ctx, u, id, TVEdits{Revision: b.Revision, Rows: []TVDecision{change}}), ErrSeriesConflict) {
		t.Fatal("允许覆盖过期决定")
	}
	must(r.AddTVFiles(ctx, u, id, g, inputs))
	b = get()
	if len(b.Rows) != 3 || !b.Rows[1].Ignored || b.Rows[0].Conflict != "" {
		t.Fatal("重扫覆盖人工决定")
	}
	inspect := func(ctx context.Context, f *cloud.DriveFile) error {
		if f.ID == "23" {
			return errors.New("受控失败")
		}
		return nil
	}
	_, err = r.PublishTVBatch(ctx, u, id, b.Revision, nil, inspect)
	must(err)
	b = get()
	if !b.Rows[0].Published || b.Rows[1].Published || b.Rows[2].Failure == "" {
		t.Fatalf("应保留逐项结果 %+v", b.Rows)
	}
	_, err = r.PublishTVBatch(ctx, u, id, b.Revision, []uuid.UUID{b.Rows[2].ID}, func(ctx context.Context, f *cloud.DriveFile) error {
		if f.ID != "23" {
			t.Fatal("重试了未选项")
		}
		return nil
	})
	must(err)
	detail, err := r.SeriesDetail(ctx, s)
	must(err)
	if len(detail.Episodes) != 2 || detail.Episodes[1].Number != 4 {
		t.Fatalf("补集错误 %+v", detail)
	}
}

func TestTVPreviewStaleScanAndSplit(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	u, s := uuid.New(), uuid.New()
	_, e := pool.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'one','one@example.com','x')", u)
	must(e)
	must(r.CreateSeries(ctx, SeriesInfo{ID: s, Title: "乙剧"}))
	b, e := r.CreateTVBatch(ctx, u, s, 0)
	must(e)
	g, e := r.AddTVGroup(ctx, u, b, TVFolder{Account: "115", Key: "files", Name: "网盘补选", Source: "drive"})
	must(e)
	input := TVFile{File: cloud.DriveFile{ID: "323", Account: "115", Name: "乙剧.2025.S02E09.mkv", Pick: "hidden", SeenAt: time.Now()}}
	must(r.AddTVFiles(ctx, u, b, g, []TVFile{input}))
	read := func() TVBatch { t.Helper(); batch, e := r.TVBatch(ctx, u, b); must(e); return batch }
	batch := read()
	if batch.Groups[0].Suggestion != "乙剧" || batch.Groups[0].Year != 2025 {
		t.Error("缺少文件名和年份建议")
	}
	_, e = r.PublishTVBatch(ctx, u, b, batch.Revision, nil, func(context.Context, *cloud.DriveFile) error {
		_, e := pool.Exec(ctx, "UPDATE tv_batch_groups SET complete=false WHERE id=$1", g)
		return e
	})
	if !errors.Is(e, ErrSeriesConflict) || read().Rows[0].Published {
		t.Fatal("核验期间扫描状态改变，仍然发布")
	}
	_, e = pool.Exec(ctx, "UPDATE tv_batch_groups SET complete=true WHERE id=$1", g)
	must(e)
	row := batch.Rows[0].TVDecision
	must(r.EditTVBatch(ctx, u, b, TVEdits{Revision: batch.Revision, Rows: []TVDecision{row}, Split: "新建分组"}))
	batch = read()
	if len(batch.Groups) != 2 || batch.Rows[0].GroupID == g || batch.Rows[0].Conflict != "待指定电视剧" {
		t.Fatal("拆分后应重新确认剧名")
	}
	row.GroupID = g
	must(r.EditTVBatch(ctx, u, b, TVEdits{Revision: batch.Revision, Rows: []TVDecision{row}}))
	if read().Rows[0].Conflict != "" {
		t.Fatal("合并到已有剧后不应再有冲突")
	}
}
