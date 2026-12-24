package repository

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"video-server/internal/cloud"
)

// TestTVSeriesJourney 用真实数据库贯通批次、剧库、观看进度和追更。云端结果为受控样本，不代表真机验收。
func TestTVSeriesJourney(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	repo := NewVideoRepository(pool)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	user, other, first, second := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	_, err := pool.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'user1','user1@test','x'),($2,'user2','user2@test','x')", user, other)
	must(err)
	b, err := repo.CreateTVBatch(ctx, user, uuid.Nil, 0)
	must(err)
	read := func() TVBatch { t.Helper(); batch, e := repo.TVBatch(ctx, user, b); must(e); return batch }
	control := func(id uuid.UUID, action string) {
		t.Helper()
		must(repo.ControlTVScan(ctx, user, b, id, read().Revision, action))
	}
	claim := func() TVScan { t.Helper(); j, e := repo.ClaimTVScan(ctx); must(e); return j }
	inspect := func(ctx context.Context, f *cloud.DriveFile) error {
		if !f.Valid() || f.Account != "115" || f.Pick == "" {
			return errors.New("样本无效")
		}
		return nil
	}
	sample := func(id int, name string) TVFile {
		return TVFile{File: cloud.DriveFile{ID: fmt.Sprint(id), Parent: "5", Account: "115", Pick: "test", Name: name, SeenAt: time.Now(), Duration: 2400}}
	}
	folder := func(id, name string) cloud.DriveFile {
		return cloud.DriveFile{ID: id, Account: "115", Name: name, Folder: true}
	}
	root, err := repo.AddTVGroup(ctx, user, b, TVFolder{Key: "root:5", Name: "剧库", Account: "115", Directory: "5", Source: "drive", Root: true})
	must(err)
	control(root, "scan")
	must(repo.FinishTVScan(ctx, claim(), []cloud.DriveFile{folder("6", "甲剧"), folder("7", "乙剧 (2025)")}, nil, inspect))
	var g2 uuid.UUID
	for range 2 {
		j := claim()
		files := []TVFile{}
		if j.Directory == "6" {
			for n := 1; n <= 40; n++ {
				files = append(files, sample(100+n, fmt.Sprintf("甲剧.S01E%02d.mkv", n)))
			}
			files = append(files, sample(199, "甲剧.花絮.mkv"))
		} else {
			g2 = j.Group
			for n := 1; n <= 8; n++ {
				files = append(files, sample(200+n, fmt.Sprintf("乙剧.S02E%02d.mp4", n)))
			}
		}
		must(repo.FinishTVScan(ctx, j, nil, files, inspect))
	}
	for _, source := range []string{"share", "magnet"} {
		g, e := repo.AddTVGroup(ctx, user, b, TVFolder{Key: source, Name: source, Account: "115", Source: source})
		must(e)
		if source == "share" {
			must(repo.AddTVFiles(ctx, user, b, g, []TVFile{sample(209, "乙剧.第二季第九集.mkv")}))
		} else {
			must(repo.AddTVFiles(ctx, user, b, g, []TVFile{sample(210, "乙剧.S02E10.mkv"), sample(308, "乙剧.S02E08.4k.mkv")}))
		}
	}
	if items, e := repo.ViewerCatalog(ctx, user); e != nil || len(items) != 0 {
		t.Fatal("候选不得发布")
	}
	must(repo.CreateSeries(ctx, SeriesInfo{ID: first, Title: "甲剧"}))
	must(repo.CreateSeries(ctx, SeriesInfo{ID: second, Title: "乙剧", Year: 2025}))
	batch := read()
	edits := TVEdits{Revision: batch.Revision}
	for _, g := range batch.Groups {
		if g.Root {
			continue
		}
		g.SeriesID = &second
		if g.Name == "甲剧" {
			g.SeriesID = &first
		}
		edits.Groups = append(edits.Groups, g)
	}
	must(repo.EditTVBatch(ctx, user, b, edits))
	batch = read()
	conflicts, ignored := 0, 0
	var choice TVDecision
	for _, row := range batch.Rows {
		if row.Ignored {
			ignored++
		}
		if row.Conflict != "" {
			conflicts++
		}
		if row.File.ID == "308" {
			choice = row.TVDecision
			choice.Selected = false
		}
	}
	if conflicts != 2 || ignored != 1 {
		t.Fatalf("冲突候选应为 2、忽略应为 1，得到 %d、%d", conflicts, ignored)
	}
	must(repo.EditTVBatch(ctx, user, b, TVEdits{Revision: batch.Revision, Rows: []TVDecision{choice}}))
	rev := read().Revision
	n, err := repo.PublishTVBatch(ctx, user, b, rev, nil, inspect)
	must(err)
	if n != 50 {
		t.Fatalf("应发布 50 集，得到 %d", n)
	}
	if _, err = repo.PublishTVBatch(ctx, user, b, rev, nil, inspect); !errors.Is(err, ErrSeriesConflict) {
		t.Fatal("原页面重复提交未被拒绝")
	}
	n, err = repo.PublishTVBatch(ctx, user, b, read().Revision, nil, inspect)
	must(err)
	if n != 0 {
		t.Fatal("再次确认重复写入")
	}
	control(g2, "watch")
	must(repo.FinishTVScan(ctx, claim(), nil, nil, inspect))
	list, err := repo.ViewerCatalog(ctx, user)
	must(err)
	a, err := repo.ViewerDetail(ctx, user, first)
	must(err)
	show, err := repo.ViewerDetail(ctx, user, second)
	must(err)
	if len(list) != 2 || len(a.Episodes) != 40 || len(show.Episodes) != 10 {
		t.Fatal("剧集数量不符")
	}
	start := func(n int) uuid.UUID {
		t.Helper()
		p := show.Episodes[n-1]
		sid, e := repo.ViewerStart(ctx, user, second, p.ID, *p.VideoID)
		must(e)
		return sid
	}
	report := func(sid uuid.UUID, n, pos int, done bool) {
		t.Helper()
		must(repo.ViewerProgress(ctx, user, second, ViewerReport{Session: sid, Sequence: n, Seconds: pos, Duration: 2400, Completed: done}))
	}
	resume := func(uid uuid.UUID, n, pos int) {
		t.Helper()
		view, e := NewVideoRepository(pool).ViewerCatalog(ctx, uid)
		must(e)
		found := 0
		for _, v := range view {
			if v.ID == second {
				found++
				if v.ResumeNumber != n || v.ResumeSeconds != pos || n != 0 && v.ResumeSeason != 2 {
					t.Fatalf("续播目标错误 第 %d 季第 %d 集 %d 秒", v.ResumeSeason, v.ResumeNumber, v.ResumeSeconds)
				}
			}
		}
		if found != 1 {
			t.Fatal("应按剧聚合")
		}
	}
	eight := start(8)
	report(eight, 1, 60, false)
	nine := start(9)
	report(nine, 1, 754, false)
	report(eight, 2, 61, false)
	resume(user, 9, 754)
	resume(other, 0, 0)
	report(start(9), 1, 2400, true)
	resume(user, 10, 0)
	report(start(10), 1, 2400, true)
	resume(user, 0, 0)
	old := show.Episodes[7]
	_, err = pool.Exec(ctx, "UPDATE tv_batch_groups SET last_scan=now()-interval '31 minutes' WHERE id=$1", g2)
	must(err)
	file := sample(211, "乙剧.S02E11.mkv")
	must(repo.FinishTVScan(ctx, claim(), nil, []TVFile{file}, inspect))
	resume(user, 11, 0)
	control(g2, "scan")
	must(repo.FinishTVScan(ctx, claim(), nil, []TVFile{file}, inspect))
	show, err = repo.ViewerDetail(ctx, user, second)
	must(err)
	if len(show.Episodes) != 11 || *show.Episodes[7].VideoID != *old.VideoID || show.Episodes[7].Seconds != 61 {
		t.Fatal("重复扫描破坏原有分集")
	}
	detail, err := repo.SeriesDetail(ctx, second)
	must(err)
	nineRow := detail.Episodes[8]
	replacement := sample(999, "新版.S02E09.mp4")
	must(repo.RepairEpisode(ctx, second, nineRow.ID, EpisodeRepair{Revision: nineRow.Revision, Action: "replace"}, &replacement.File))
	show, err = repo.ViewerDetail(ctx, user, second)
	must(err)
	if !show.Episodes[8].Completed || show.Episodes[8].ID != nineRow.ID {
		t.Fatal("换绑丢失历史")
	}
	must(repo.RepairEpisode(ctx, second, nineRow.ID, EpisodeRepair{Revision: nineRow.Revision + 1, Action: "unbind"}, nil))
	control(g2, "scan")
	must(repo.FinishTVScan(ctx, claim(), nil, []TVFile{replacement}, inspect))
	show, err = repo.ViewerDetail(ctx, user, second)
	must(err)
	if show.Episodes[8].Playable || !show.Episodes[8].Completed {
		t.Fatal("重新绑定已解绑文件或丢失完成状态")
	}
	control(g2, "remove")
	resume(user, 11, 0)
}
