package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"video-server/internal/cloud"
)

func TestTVRescanUnmatchedRows(t *testing.T) {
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
	must(r.CreateSeries(ctx, SeriesInfo{ID: s, Title: "甲剧"}))
	b, err := r.CreateTVBatch(ctx, u, s, 1)
	must(err)
	g, err := r.AddTVGroup(ctx, u, b, TVFolder{Account: "115", Key: "dir:81", Name: "甲剧", Directory: "81", Source: "drive"})
	must(err)
	read := func() TVBatch { t.Helper(); batch, e := r.TVBatch(ctx, u, b); must(e); return batch }
	files := make([]TVFile, 7)
	for i := range files {
		files[i] = TVFile{Path: "甲剧 / Season 1", File: cloud.DriveFile{
			ID: fmt.Sprint(101 + i), Parent: "81", Account: "115", Pick: "private", SeenAt: time.Now(),
			Name: fmt.Sprintf("甲剧.S01E%02d.第%d集.mkv", i+1, i+1),
		}}
	}
	must(r.AddTVFiles(ctx, u, b, g, files[:6]))
	// 还原旧版本留下的未识别行、人工取消、忽略、已发布和已改号记录。
	_, err = pool.Exec(ctx, `UPDATE tv_batch_rows SET season=0,number=0,selected=false,reason='可能含多集，请手动确认',
 manual=file_id='102',ignored=file_id='103',published=file_id='104' WHERE batch_id=$1 AND file_id<>'106'`, b)
	must(err)
	_, err = pool.Exec(ctx, "UPDATE tv_batch_rows SET season=1,number=16,manual=true WHERE batch_id=$1 AND file_id='106'", b)
	must(err)
	before := read()
	must(r.EditTVBatch(ctx, u, b, TVEdits{Revision: before.Revision, Groups: before.Groups}))
	must(r.ControlTVScan(ctx, u, b, g, read().Revision, "watch"))
	files[0].SubtitleNames = []string{"01.srt"}
	files[4].File.Size++ // 同编号但文件资料已变，不能沿用识别结果。
	for range 2 {
		job, e := r.ClaimTVScan(ctx)
		must(e)
		if !job.Auto {
			t.Fatal("未触发追更")
		}
		must(r.FinishTVScan(ctx, job, nil, files, func(_ context.Context, f *cloud.DriveFile) error {
			if f.ID != "107" {
				t.Fatalf("仅新增文件可自动发布，实际为 %s", f.ID)
			}
			return nil
		}))
		rows := read().Rows
		if len(rows) != 7 || rows[0].ID != before.Rows[0].ID || rows[0].Season != 1 || rows[0].Number != 1 ||
			!rows[0].Selected || rows[0].Published || rows[0].Conflict != "" || rows[0].Reason == before.Rows[0].Reason ||
			len(rows[0].SubtitleNames) != 1 || !rows[6].Published {
			t.Fatalf("旧行应原位补识别且等待确认，新文件应发布：%+v", rows)
		}
		for i := 1; i <= 5; i++ {
			if rows[i].TVDecision != before.Rows[i].TVDecision || rows[i].Published != before.Rows[i].Published {
				t.Fatalf("重扫覆盖第 %d 行", i+1)
			}
		}
		_, err = pool.Exec(ctx, "UPDATE tv_batch_groups SET last_scan=now()-interval '2 days' WHERE id=$1", g)
		must(err)
	}
}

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
			updated := file(9)
			updated.SubtitleNames = []string{"09.chs.sup"}
			must(r.FinishTVScan(ctx, j, nil, []TVFile{updated, file(10)}, inspect))
			var names []string
			must(pool.QueryRow(ctx, "SELECT subtitle_names FROM tv_batch_rows WHERE batch_id=$1 AND file_id='109' AND published", b).Scan(&names))
			if len(names) != 1 || names[0] != "09.chs.sup" {
				t.Fatal("追更未刷新已发布集的候选字幕")
			}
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
	// 父目录和子目录同时追更，移除父目录后独立监控仍然有效。
	action(root, "watch")
	must(r.FinishTVScan(ctx, next(), folders, nil, inspect))
	action(root, "remove")
	overlap := next()
	if overlap.Group != g.ID || !overlap.Auto {
		t.Fatal("父目录移除误伤独立监控")
	}
	must(r.FinishTVScan(ctx, overlap, nil, []TVFile{file(11), file(12)}, inspect))
	action(g.ID, "scan")
	must(r.FinishTVScan(ctx, next(), nil, []TVFile{file(12)}, inspect))
	detail, e = r.SeriesDetail(ctx, s)
	must(e)
	if len(detail.Episodes) != 4 || len(get().Groups) != 3 || len(get().Rows) != 5 {
		t.Fatal("重叠扫描不能重复创建剧和集")
	}
}

func TestTVFiftyGroupsAndRecovery(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	u := uuid.New()
	_, err := pool.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'test','t@t','x')", u)
	must(err)
	b, err := r.CreateTVBatch(ctx, u, uuid.Nil, 0)
	must(err)
	root, err := r.AddTVGroup(ctx, u, b, TVFolder{Account: "115", Key: "root:8", Source: "drive", Name: "总目录", Root: true, Directory: "8"})
	must(err)
	must(r.QueueTVFolder(ctx, u, b, root))
	next := func() TVScan { t.Helper(); job, e := r.ClaimTVScan(ctx); must(e); return job }
	var groups []cloud.DriveFile
	for i := 1; i <= 50; i++ {
		groups = append(groups, cloud.DriveFile{ID: fmt.Sprint(i + 100), Account: "115", Name: fmt.Sprintf("系列 %02d", i), Folder: true})
	}
	first := next()
	_, err = pool.Exec(ctx, "UPDATE tv_batch_groups SET lease_end=now()-interval '1 second' WHERE id=$1", root)
	must(err)
	resumed := next()
	if resumed.Lease == first.Lease || r.FinishTVScan(ctx, first, groups, nil, nil) == nil {
		t.Fatal("重启后旧租约写回")
	}
	must(r.FinishTVScan(ctx, resumed, groups, nil, nil))
	var broken uuid.UUID
	complete := func(job TVScan) {
		files := []TVFile{}
		for n := 1; n <= 2; n++ {
			files = append(files, TVFile{Path: fmt.Sprintf("Season %d", n), File: cloud.DriveFile{ID: fmt.Sprintf("%s%d", job.Directory, n), Name: "EP01.mkv", Parent: job.Directory, Account: "115", Pick: "private", SeenAt: time.Now()}})
		}
		must(r.FinishTVScan(ctx, job, nil, files, nil))
	}
	for i := 0; i < 50; i++ {
		j := next()
		if i == 11 {
			must(r.FailTVScan(ctx, j, "无权读取目录"))
			broken = j.Group
			continue
		}
		complete(j)
	}
	state, err := r.TVBatch(ctx, u, b)
	must(err)
	if len(state.Groups) != 51 || len(state.Rows) != 98 {
		t.Fatal("单个组读取失败不应影响其它组")
	}
	must(r.ControlTVScan(ctx, u, b, broken, state.Revision, "scan"))
	complete(next())
	state, err = r.TVBatch(ctx, u, b)
	must(err)
	if len(state.Rows) != 100 {
		t.Fatal("单个分组恢复失败")
	}
	for _, g := range state.Groups {
		if !g.Complete || g.Problem != "" {
			t.Fatal("分组状态未恢复")
		}
	}
}

func TestTVWatchOffsetAndMismatches(t *testing.T) {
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
	_, e := pool.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'test','t@t','x')", u)
	must(e)
	must(r.CreateSeries(ctx, SeriesInfo{ID: s, Title: "甲剧"}))
	b, e := r.CreateTVBatch(ctx, u, s, 2)
	must(e)
	g, e := r.AddTVGroup(ctx, u, b, TVFolder{Account: "115", Key: "dir:33", Name: "甲剧", Directory: "33", Source: "drive"})
	must(e)
	read := func() TVBatch { t.Helper(); v, e := r.TVBatch(ctx, u, b); must(e); return v }
	batch := read()
	rule := batch.Groups[0]
	rule.Offset = -24
	must(r.EditTVBatch(ctx, u, b, TVEdits{Revision: batch.Revision, Groups: []TVGroup{rule}}))
	must(r.ControlTVScan(ctx, u, b, g, read().Revision, "watch"))
	job, e := r.ClaimTVScan(ctx)
	must(e)
	sample := func(id int, name string) TVFile {
		return TVFile{Path: "甲剧", File: cloud.DriveFile{ID: fmt.Sprint(id), Parent: "33", Account: "115", Name: name, Pick: "pc", SeenAt: time.Now()}}
	}
	files := []TVFile{sample(10, "25.mkv"), sample(11, "26.mkv"), sample(12, "甲剧.S03E27.mkv"), sample(13, "乙剧.S02E28.mp4"), sample(14, "23.mkv"), sample(15, "29.mkv"), sample(16, "EP29.mp4")}
	must(r.FinishTVScan(ctx, job, nil, files, func(context.Context, *cloud.DriveFile) error { return nil }))
	show, e := r.SeriesDetail(ctx, s)
	must(e)
	if len(show.Episodes) != 2 || show.Episodes[0].Number != 1 || show.Episodes[1].Number != 2 || show.Episodes[1].Season != 2 {
		t.Fatalf("偏移只能应用于已确认的剧和季，实际为 %+v", show.Episodes)
	}
	if len(read().Rows) != 7 {
		t.Fatal("未保留存在歧义的候选")
	}
}
