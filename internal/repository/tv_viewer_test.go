package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"video-server/internal/cloud"
)

func TestTVViewerProgress(t *testing.T) {
	ctx := context.Background()
	db := cloudVideoTestPool(t)
	r := NewVideoRepository(db)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	uid, other, id := uuid.New(), uuid.New(), uuid.New()
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'a','a@x',''),($2,'b','b@x','')", uid, other)
	must(err)
	must(r.CreateSeries(ctx, SeriesInfo{ID: id, Title: "示例剧"}))
	catalog := func(u uuid.UUID) []ViewerSeries { t.Helper(); s, e := r.ViewerCatalog(ctx, u); must(e); return s }
	if len(catalog(uid)) != 0 {
		t.Fatal("空剧不应发布")
	}
	add := func(n int, file string) {
		t.Helper()
		must(r.SaveEpisode(ctx, uid, id, EpisodeInput{Season: 2, Number: n}, &cloud.DriveFile{Account: "115", ID: file, Parent: "10", Pick: "pick", Name: "视频.mkv", SeenAt: time.Now(), Duration: 2000}))
	}
	add(8, "108")
	add(9, "109")
	must(r.SaveEpisode(ctx, uid, id, EpisodeInput{Season: 2, Number: 10}, nil))
	add(11, "111")
	must(r.ViewerFavorite(ctx, uid, id, true))
	if !catalog(uid)[0].Favorite || catalog(other)[0].Favorite {
		t.Fatal("收藏串号")
	}
	read := func(u uuid.UUID) ViewerSeries { t.Helper(); d, e := r.ViewerDetail(ctx, u, id); must(e); return d }
	d := read(uid)
	if len(d.Episodes) != 4 || d.Episodes[2].Playable || d.Episodes[2].VideoID != nil {
		t.Fatal("空位错误")
	}
	start := func(idx int) uuid.UUID {
		t.Helper()
		ep := d.Episodes[idx]
		session, e := r.ViewerStart(ctx, uid, id, ep.ID, *ep.VideoID)
		must(e)
		return session
	}
	record := func(s uuid.UUID, seq, sec int, completed bool) {
		t.Helper()
		must(r.ViewerProgress(ctx, uid, id, ViewerReport{Session: s, Sequence: seq, Seconds: sec, Duration: 2000, Completed: completed}))
	}
	target := func(n, sec int) {
		t.Helper()
		list := catalog(uid)
		if len(list) != 1 || list[0].ResumeNumber != n || list[0].ResumeSeconds != sec {
			t.Fatalf("期望第 %d 集 %d 秒，得到 %+v", n, sec, list)
		}
	}
	s8 := start(0)
	record(s8, 1, 29, false)
	target(0, 0)
	record(s8, 2, 30, false)
	target(8, 30)
	s9 := start(1)
	target(8, 30)
	record(s9, 2, 754, false)
	record(s9, 1, 400, false)
	record(s8, 3, 60, false)
	target(9, 754)
	if d := read(uid); d.Episodes[0].Seconds != 60 || d.Episodes[1].Seconds != 754 {
		t.Fatal("进度应分别保存")
	}
	if read(other).Episodes[1].Seconds != 0 || catalog(other)[0].ResumeNumber != 0 {
		t.Fatal("历史串号")
	}
	previous := s9
	s9 = start(1)
	record(previous, 4, 1000, false)
	target(9, 754)
	record(s9, 3, 2000, true)
	target(0, 0)
	add(10, "110")
	target(10, 0)
	d = read(uid)
	s10 := start(2)
	record(s10, 1, 2000, true)
	target(11, 0)
	s11 := start(3)
	record(s11, 1, 2000, true)
	target(0, 0)
	must(r.SaveEpisode(ctx, uid, id, EpisodeInput{Season: 3, Number: 1}, &cloud.DriveFile{Account: "115", ID: "301", Parent: "10", Pick: "pick", Name: "01.mkv", SeenAt: time.Now(), Duration: 2000}))
	target(0, 0)
	_, err = db.Exec(ctx, "UPDATE tv_seasons SET completed=true, episode_count=11 WHERE series_id=$1 AND season=2", id)
	must(err)
	target(1, 0)

	// 与追更一样，人工补集不产生第二个入口。此前看过的季、集互不挤占。
	if len(catalog(uid)) != 1 || !read(uid).Episodes[3].SeasonEnd {
		t.Fatal("季末与首页目标不一致")
	}
}
