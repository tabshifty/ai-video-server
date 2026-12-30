package repository

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
)

func TestTVWatchIntervalMigration(t *testing.T) {
	ctx := context.Background()
	db := cloudVideoTestPool(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	down := readMigrationForTest(t, "0093_tv_watch_interval.down.sql")
	up := readMigrationForTest(t, "0093_tv_watch_interval.up.sql")
	exec(down)
	u, b := uuid.New(), uuid.New()
	exec("INSERT INTO users(id,username,email,password_hash) VALUES($1,'test','t@t','x')", u)
	exec("INSERT INTO tv_batches(id,owner_id) VALUES($1,$2)", b, u)
	exec("INSERT INTO tv_series(id,title,completed) VALUES(gen_random_uuid(),'连载',false),(gen_random_uuid(),'完结',true)")
	exec(`INSERT INTO tv_batch_groups(batch_id,account_id,source_key,source,directory,name,series_id,confirmed,watching,queued)
 SELECT $1,'115',title,'drive','42',title,id,true,true,true FROM tv_series`, b)
	exec(up)
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM tv_batch_groups g JOIN tv_series s ON g.series_id=s.id
 WHERE s.watch_interval_minutes=30 AND g.watching<>s.completed AND g.queued=g.watching AND g.watch_paused=s.completed`).Scan(&count); err != nil || count != 2 {
		t.Fatal("迁移应保留连载追更，停用已完结的剧", count, err)
	}
	for _, minutes := range []int{29, 10081} {
		if _, err := db.Exec(ctx, "UPDATE tv_series SET watch_interval_minutes=$1", minutes); err == nil {
			t.Fatal("数据库接受了越界间隔", minutes)
		}
	}
	exec(down)
	exec(up)
}

func TestTVWatchPerSeriesSchedule(t *testing.T) {
	ctx := context.Background()
	db := cloudVideoTestPool(t)
	r := NewVideoRepository(db)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	u, a, b := uuid.New(), uuid.New(), uuid.New()
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'aa','aa@test','test')", u)
	check(err)
	check(r.CreateSeries(ctx, SeriesInfo{ID: a, Title: "甲剧"}))
	check(r.CreateSeries(ctx, SeriesInfo{ID: b, Title: "乙剧"}))
	for _, v := range []int{0, 29, 10081} {
		if err := r.SetTVWatchInterval(ctx, a, 1, v); !errors.Is(err, ErrSeriesConflict) {
			t.Fatal("不应保存越界间隔", v, err)
		}
	}
	check(r.SetTVWatchInterval(ctx, a, 1, 10080))
	if err := r.SetTVWatchInterval(ctx, a, 1, 30); !errors.Is(err, ErrSeriesConflict) {
		t.Fatal("旧页面覆盖了间隔", err)
	}
	check(r.SetTVWatchInterval(ctx, b, 1, 45))
	batch, err := r.CreateTVBatch(ctx, u, uuid.Nil, 0)
	check(err)
	root, err := r.AddTVGroup(ctx, u, batch, TVFolder{Key: "root:1", Directory: "1", Name: "总目录", Account: "115", Source: "drive", Root: true})
	check(err)
	read := func() TVBatch { t.Helper(); state, e := r.TVBatch(ctx, u, batch); check(e); return state }
	control := func(g uuid.UUID, action string) {
		t.Helper()
		check(r.ControlTVScan(ctx, u, batch, g, read().Revision, action))
	}
	claim := func() TVScan { t.Helper(); j, e := r.ClaimTVScan(ctx); check(e); return j }
	idle := func() {
		t.Helper()
		if j, e := r.ClaimTVScan(ctx); !errors.Is(e, pgx.ErrNoRows) {
			t.Fatal("不应有到期任务", j, e)
		}
	}
	age := func(id uuid.UUID, minutes int) {
		t.Helper()
		_, e := db.Exec(ctx, "UPDATE tv_batch_groups SET last_scan=now()-make_interval(mins=>$2) WHERE id=$1", id, minutes)
		check(e)
	}
	dirs := []cloud.DriveFile{}
	for i, name := range []string{"甲剧 第一季", "甲剧 第二季", "乙剧"} {
		dirs = append(dirs, cloud.DriveFile{ID: fmt.Sprint(i + 2), Account: "115", Name: name, Folder: true})
	}
	control(root, "watch")
	check(r.FinishTVScan(ctx, claim(), dirs, nil, nil))
	groups := []TVGroup{}
	for range dirs {
		j := claim()
		check(r.FinishTVScan(ctx, j, nil, nil, nil))
		g := TVGroup{ID: j.Group, SeriesID: &a, Season: 1}
		if j.Directory == "3" {
			g.Season = 2
		}
		if j.Directory == "4" {
			g.SeriesID = &b
		}
		groups = append(groups, g)
	}
	check(r.EditTVBatch(ctx, u, batch, TVEdits{Revision: read().Revision, Groups: groups}))
	var first, second, other uuid.UUID
	for _, g := range read().Groups {
		if g.Root {
			continue
		}
		if !g.InheritedWatch {
			t.Fatal("未显示继承总目录的追更", g)
		}
		switch {
		case *g.SeriesID == b:
			other = g.ID
		case g.Season == 1:
			first = g.ID
		default:
			second = g.ID
		}
	}
	control(second, "watch")
	check(r.FinishTVScan(ctx, claim(), nil, nil, nil))
	for _, g := range []uuid.UUID{first, second, other} {
		age(g, 44)
	}
	age(root, 60)
	j := claim()
	if !j.Root {
		t.Fatal("只有总目录到期", j)
	}
	check(r.FinishTVScan(ctx, j, dirs, nil, nil))
	idle()
	age(other, 45)
	j = claim()
	if !j.Auto || j.Group != other {
		t.Fatal("未按 45 分钟独立追更", j)
	}
	check(r.FinishTVScan(ctx, j, nil, nil, nil))
	// 总目录不再列出这个子目录后，不得按旧编号越过监控范围。
	age(root, 31)
	check(r.FinishTVScan(ctx, claim(), dirs[:2], nil, nil))
	age(other, 46)
	idle()
	age(root, 31)
	check(r.FinishTVScan(ctx, claim(), dirs, nil, nil))
	j = claim()
	if j.Group != other || !j.Auto {
		t.Fatal("总目录重新包含旧分组时，未按原间隔继续追更", j)
	}
	check(r.FinishTVScan(ctx, j, nil, nil, nil))
	age(first, 10079)
	age(second, 10079)
	idle()
	age(second, 10080)
	j = claim()
	if j.Group != second || !j.Auto {
		t.Fatal("直接监控的第二季未按 7 天到期", j)
	}
	check(r.FinishTVScan(ctx, j, nil, nil, nil))
	// 缩短同剧间隔，第一季应立即到期，第二季仍从自己的扫描时间起算。
	check(r.SetTVWatchInterval(ctx, a, 2, 30))
	j = claim()
	if j.Group != first || !j.Auto {
		t.Fatal("未按剧修改间隔", j)
	}
	check(r.FinishTVScan(ctx, j, nil, nil, nil))
	idle()
	show, err := r.SeriesDetail(ctx, a)
	check(err)
	show.Completed = true
	check(r.EditSeries(ctx, show.SeriesInfo))
	age(root, 31)
	check(r.FinishTVScan(ctx, claim(), dirs, nil, nil))
	age(first, 10081)
	age(second, 10081)
	idle()
	show, err = r.SeriesDetail(ctx, a)
	check(err)
	show.Completed = false
	check(r.EditSeries(ctx, show.SeriesInfo))
	idle()
	for _, g := range read().Groups {
		if g.SeriesID != nil && *g.SeriesID == a && (g.Watching || g.InheritedWatch) {
			t.Fatal("撤销完结不能自动恢复追更", g)
		}
	}
	control(first, "watch")
	j = claim()
	if j.Group != first || !j.Auto {
		t.Fatal("手动恢复失败", j)
	}
	check(r.FinishTVScan(ctx, j, nil, nil, nil))
	control(first, "pause")
	control(root, "pause")
	// 乙剧完结时没有开启追更。完结期间总目录再开启，仍不能在撤销完结时悄悄恢复。
	show, err = r.SeriesDetail(ctx, b)
	check(err)
	show.Completed = true
	check(r.EditSeries(ctx, show.SeriesInfo))
	control(root, "watch")
	check(r.FinishTVScan(ctx, claim(), dirs, nil, nil))
	age(other, 46)
	idle()
	show, err = r.SeriesDetail(ctx, b)
	check(err)
	show.Completed = false
	check(r.EditSeries(ctx, show.SeriesInfo))
	age(root, 31)
	check(r.FinishTVScan(ctx, claim(), dirs, nil, nil))
	idle()
}

func TestTVWatchStopsOnCompletion(t *testing.T) {
	for _, source := range []string{"手工", "刮削", "核验时完结"} {
		t.Run(source, func(t *testing.T) {
			ctx := context.Background()
			db := cloudVideoTestPool(t)
			r := NewVideoRepository(db)
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			u, s := uuid.New(), uuid.New()
			_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'aa','aa@test','test')", u)
			check(err)
			check(r.CreateSeries(ctx, SeriesInfo{ID: s, Title: "剧集"}))
			check(r.SaveEpisode(ctx, u, s, EpisodeInput{Season: 1, Number: 1}, nil))
			detail := func() SeriesDetail { t.Helper(); d, e := r.SeriesDetail(ctx, s); check(e); return d }
			check(r.SetTVWatchInterval(ctx, s, detail().Revision, 180))
			b, err := r.CreateTVBatch(ctx, u, s, 1)
			check(err)
			g, err := r.AddTVGroup(ctx, u, b, TVFolder{Key: "dir:2", Name: "剧集", Account: "115", Directory: "2", Source: "drive"})
			check(err)
			read := func() TVBatch { t.Helper(); v, e := r.TVBatch(ctx, u, b); check(e); return v }
			check(r.EditTVBatch(ctx, u, b, TVEdits{Revision: read().Revision, Groups: read().Groups}))
			control := func(action string) error { return r.ControlTVScan(ctx, u, b, g, read().Revision, action) }
			check(control("watch"))
			check(r.SetSeasonEnd(ctx, s, detail().Revision, 1, true))
			j, err := r.ClaimTVScan(ctx)
			check(err)
			if !j.Auto {
				t.Fatal("季终不能停止整剧追更")
			}
			end := func() {
				d := detail()
				d.Completed = true
				if source == "刮削" {
					d.TMDBID = 101
					check(r.SaveTVMetadata(ctx, d))
				} else {
					check(r.EditSeries(ctx, d.SeriesInfo))
				}
			}
			files := []TVFile{{File: cloud.DriveFile{ID: "12", Account: "115", Name: "02.mkv", Pick: "pc", Parent: "2", SeenAt: time.Now()}}}
			if source == "核验时完结" {
				called := false
				check(r.FinishTVScan(ctx, j, nil, files, func(context.Context, *cloud.DriveFile) error { called = true; end(); return nil }))
				if !called {
					t.Fatal("未进入核验")
				}
			} else {
				end()
				if err = r.FinishTVScan(ctx, j, nil, files, nil); !errors.Is(err, ErrSeriesConflict) {
					t.Fatal("旧任务未取消", err)
				}
			}
			state := read().Groups[0]
			if state.Busy || state.Watching || state.InheritedWatch || len(detail().Episodes) != 1 {
				t.Fatal("完结未停止追更", state)
			}
			if !errors.Is(control("watch"), ErrSeriesConflict) {
				t.Fatal("已完结仍能开启")
			}
			check(control("scan"))
			j, err = r.ClaimTVScan(ctx)
			check(err)
			if j.Auto {
				t.Fatal("已完结手动重扫不得自动发布")
			}
			check(r.FinishTVScan(ctx, j, nil, files, nil))
			if len(read().Rows) != 1 || read().Rows[0].Published {
				t.Fatal("手动重扫应保留候选")
			}
			d := detail()
			d.Completed = false
			check(r.EditSeries(ctx, d.SeriesInfo))
			if detail().WatchIntervalMinutes != 180 || read().Groups[0].Watching {
				t.Fatal("撤销完结应保留间隔且保持关闭")
			}
			d = detail()
			d.TMDBID = 101
			d.Completed = true
			check(control("watch"))
			check(r.SaveTVMetadata(ctx, d))
			if detail().Completed || !read().Groups[0].Watching {
				t.Fatal("手工锁定的连载状态不能被刮削覆盖或停更")
			}
		})
	}
}
