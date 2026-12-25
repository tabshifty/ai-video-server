package repository

import (
	"context"
	"github.com/google/uuid"
	"testing"
	"time"
	"video-server/internal/cloud"
	"video-server/internal/models"
)

func TestCloudSubtitleLifecycle(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	uid, id := uuid.New(), uuid.New()
	_, err := pool.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'test','test@test','test')", uid)
	check(err)
	check(r.CreateSeries(ctx, SeriesInfo{ID: id, Title: "字幕测试"}))
	f := cloud.DriveFile{ID: "100", Account: "112", Name: "剧集.mkv", Pick: "private", Duration: 1000, SeenAt: time.Now(), Parent: "101"}
	check(r.SaveEpisode(ctx, uid, id, EpisodeInput{Season: 1, Number: 1}, &f))
	video, lease, err := r.ClaimSubtitleScan(ctx)
	check(err)
	src, err := r.CloudSource(ctx, video)
	check(err)
	if src.Parent != f.Parent {
		t.Fatal("父目录丢失")
	}
	record, err := r.GetVideoByID(ctx, video)
	check(err)
	if record.Type != "episode" {
		t.Fatal("分集类型不符")
	}
	sub := models.VideoSubtitle{ID: uuid.New(), VideoID: video, SourceType: "uploaded", Format: "sup", MIMEType: "application/pgs", StoredPath: "test.sup", Status: "ready", Metadata: []byte(`{"sidecar_key":"sample"}`)}
	check(r.SaveExternalSubtitle(ctx, sub, "sample", src, false))
	check(r.FinishSubtitleScan(ctx, video, lease, "待重试"))
	status, note, err := r.AdminSubtitleStatus(ctx, video)
	check(err)
	if !status.Failed || status.Cloud != 1 || note != "待重试" {
		t.Fatal(note)
	}
	check(r.SetSubtitleScanNote(ctx, video, src, ""))
	detail, err := r.GetVideoDetail(ctx, video, uid)
	check(err)
	if len(detail.SubtitleTracks) != 1 || !detail.SubtitleTracks[0].IsDefault || !detail.SubtitleTracks[0].Available {
		t.Fatal(detail.SubtitleTracks)
	}
	show, err := r.SeriesDetail(ctx, id)
	check(err)
	if got := show.Episodes[0].Subtitles; got.Cloud != 1 || !got.SUP || got.Local != 0 {
		t.Fatal(got)
	}
	check(r.DeleteVideoSubtitle(ctx, sub.ID))
	shows, err := r.SeriesList(ctx, true)
	check(err)
	if shows[0].Covered != 0 {
		t.Fatal("已移除仍计入覆盖")
	}
	check(r.RecordSubtitleProbe(ctx, video, src, 3))
	shows, err = r.SeriesList(ctx, true)
	check(err)
	if shows[0].Covered != 1 {
		t.Fatal("原画内嵌未计入覆盖")
	}
	skip, err := r.SkipSidecar(ctx, video, "sample", false)
	check(err)
	if !skip || r.SaveExternalSubtitle(ctx, sub, "sample", src, false) == nil {
		t.Fatal("自动恢复已移除字幕")
	}
	check(r.SaveExternalSubtitle(ctx, sub, "sample", src, true))
	local := sub
	local.ID = uuid.New()
	local.Metadata = []byte("{}")
	local.IsDefault = true
	check(r.SaveExternalSubtitle(ctx, local, "", cloud.DriveFile{}, false))
	list, err := r.ListVideoSubtitles(ctx, video)
	check(err)
	if len(list) != 2 || list[0].ID != local.ID || list[1].IsDefault {
		t.Fatal(list)
	}
	series, err := r.SeriesDetail(ctx, id)
	check(err)
	ep := series.Episodes[0]
	next := src
	next.ID = "102"
	next.SeenAt = time.Now()
	check(r.RepairEpisode(ctx, id, ep.ID, EpisodeRepair{Action: "replace", Revision: ep.Revision}, &next))
	list, err = r.ListVideoSubtitles(ctx, video)
	check(err)
	if len(list) != 1 || list[0].ID != local.ID {
		t.Fatal("换绑未隔离旧字幕")
	}
	show, err = r.SeriesDetail(ctx, id)
	check(err)
	if got := show.Episodes[0].Subtitles; got.Local != 1 || got.Cloud != 0 || got.Probed != nil || !got.Scanning {
		t.Fatal(got)
	}
	if r.RecordSubtitleProbe(ctx, video, src, 4) == nil {
		t.Fatal("换绑后接受旧探测")
	}
	movie := src
	movie.ID = "103"
	movie.Name = "电影.mkv"
	mid, _, err := r.AddCloudVideo(ctx, &uid, movie, CloudVideoInput{Type: "movie", SkipMovieScrape: true}, 0)
	check(err)
	check(r.RecordSubtitleProbe(ctx, mid, movie, 2))
	items, _, err := r.AdminListVideos(ctx, models.AdminVideoFilter{Page: 1, PageSize: 10, Type: "movie"})
	check(err)
	if len(items) != 1 || items[0].Subtitles.Probed == nil || *items[0].Subtitles.Probed != 2 {
		t.Fatal(items)
	}
	sub.ID = uuid.New()
	if r.SaveExternalSubtitle(ctx, sub, "sample", src, true) == nil {
		t.Fatal("接受旧来源的迟到字幕")
	}
}
