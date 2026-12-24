package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"video-server/internal/cloud"
)

func TestTVRepairKeepsIdentityAndHistory(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	uid, id := uuid.New(), uuid.New()
	_, err := pool.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'test','test@test','test')", uid)
	check(err)
	check(r.CreateSeries(ctx, SeriesInfo{ID: id, Title: "首播"}))
	file := func(n string) cloud.DriveFile {
		return cloud.DriveFile{ID: n, Account: "112", Name: n + ".mkv", Pick: "private", Duration: 3000, SeenAt: time.Now(), Parent: "101"}
	}
	f, other, blocked := file("118"), file("119"), file("120")
	check(r.SaveEpisode(ctx, uid, id, EpisodeInput{Season: 1, Number: 1, Title: "手填"}, &f))
	check(r.SaveEpisode(ctx, uid, id, EpisodeInput{Season: 1, Number: 2}, &other))
	detail := func() SeriesDetail { t.Helper(); d, e := r.SeriesDetail(ctx, id); check(e); return d }
	old := detail().Episodes[0]
	video := *old.VideoID
	check(r.UpsertViewHistory(ctx, uid, video, 754, false))
	session, err := r.ViewerStart(ctx, uid, id, old.ID, video)
	check(err)
	check(r.ViewerProgress(ctx, uid, id, ViewerReport{Session: session, Sequence: 1, Seconds: 754, Duration: 3000}))
	change := func(rev int, action string, next *cloud.DriveFile) error {
		return r.RepairEpisode(ctx, id, old.ID, EpisodeRepair{Action: action, Revision: rev}, next)
	}
	check(r.ClaimDriveRecycle(ctx, uid, blocked))
	occupied := file("141")
	_, _, err = r.AddCloudVideo(ctx, &uid, occupied, CloudVideoInput{Type: "movie", SkipMovieScrape: true}, 0)
	check(err)
	for _, sample := range []cloud.DriveFile{other, blocked, occupied} {
		if change(old.Revision, "replace", &sample) == nil {
			t.Fatal("允许已占用或回收中的文件换绑")
		}
		if detail().Episodes[0].File != f.Name {
			t.Fatal("失败意外丢失旧绑定")
		}
	}
	if r.RepairEpisode(ctx, id, old.ID, EpisodeRepair{Action: "edit", Revision: old.Revision, EpisodeInput: EpisodeInput{Season: 1, Number: 2}}, nil) == nil {
		t.Fatal("移动到已占用位置")
	}
	results := make(chan error, 2)
	for _, fresh := range []cloud.DriveFile{file("121"), file("122")} {
		go func() { results <- change(old.Revision, "replace", &fresh) }()
	}
	a, b := <-results, <-results
	if (a == nil) == (b == nil) || !(errors.Is(a, ErrSeriesConflict) || errors.Is(b, ErrSeriesConflict)) {
		t.Fatalf("并发换绑结果 %v %v", a, b)
	}
	row := detail().Episodes[0]
	if row.ID != old.ID || row.Title != "手填" || *row.VideoID != video || row.File == f.Name {
		t.Fatalf("换绑后信息异常 %+v", row)
	}
	check(r.ViewerProgress(ctx, uid, id, ViewerReport{Session: session, Sequence: 2, Seconds: 1300, Duration: 3000}))
	view, err := r.ViewerDetail(ctx, uid, id)
	check(err)
	if view.ResumeSeconds != 754 {
		t.Fatal("旧文件迟到进度覆盖换绑前的记录", view.ResumeSeconds)
	}
	check(change(row.Revision, "invalid", nil))
	list, err := r.SeriesList(ctx, true)
	check(err)
	if list[0].Repair != 1 || list[0].Ready != 1 || list[0].Bound != 2 || list[0].Missing != 0 {
		t.Fatal(list)
	}
	if _, err = r.CloudSource(ctx, video); err == nil {
		t.Fatal("已确认失效的来源仍可获取")
	}
	check(change(detail().Episodes[0].Revision, "unbind", nil))
	row = detail().Episodes[0]
	if row.File != "" || row.Playable || row.Invalid {
		t.Fatal("解绑后仍有文件")
	}
	var count int
	check(pool.QueryRow(ctx, "SELECT count(*) FROM tv_episode_exclusions WHERE series_id=$1", id).Scan(&count))
	if count != 2 {
		t.Fatal("未记录人工换绑和解绑排除")
	}
	next := file("123")
	next.Duration = 600
	check(r.SaveEpisode(ctx, uid, id, EpisodeInput{Season: 1, Number: 1}, &next))
	row = detail().Episodes[0]
	if !row.Playable || *row.VideoID != video {
		t.Fatal("解绑后补集丢失身份")
	}
	view, err = r.ViewerDetail(ctx, uid, id)
	check(err)
	if view.ResumeSeconds != 0 || view.Episodes[0].Seconds != 754 {
		t.Fatal("新文件更短时未保留原进度并允许从头播放", view)
	}
	race := file("124")
	go func() { results <- change(row.Revision, "replace", &race) }()
	go func() { results <- r.ClaimDriveRecycle(ctx, uid, race) }()
	a, b = <-results, <-results
	if (a == nil) == (b == nil) {
		t.Fatalf("换绑和回收必须且只能有一方成功 %v %v", a, b)
	}
	row = detail().Episodes[0]
	if !row.Playable || (row.File != race.Name && row.File != next.Name) {
		t.Fatal("换绑和回收竞争丢失了原关联")
	}
	check(r.RepairEpisode(ctx, id, old.ID, EpisodeRepair{Action: "edit", Revision: row.Revision, EpisodeInput: EpisodeInput{Season: 2, Number: 7, Title: "重排"}}, nil))
	if detail().Episodes[1].ID != old.ID {
		t.Fatal("改号未保留身份")
	}
	check(pool.QueryRow(ctx, "SELECT watch_seconds FROM user_video_actions WHERE user_id=$1 AND video_id=$2 AND action_type='view'", uid, video).Scan(&count))
	if count != 754 {
		t.Fatal("未保留历史")
	}
	if r.DeleteSeries(ctx, id, 1) == nil {
		t.Fatal("过期版本删除成功")
	}
	check(r.DeleteSeries(ctx, id, detail().Revision))
	check(pool.QueryRow(ctx, "SELECT count(*) FROM videos WHERE type='episode'").Scan(&count))
	if count != 0 {
		t.Fatal("遗留视频")
	}
}
