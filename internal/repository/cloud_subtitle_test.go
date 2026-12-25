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
	note, err := r.SubtitleScanNote(ctx, video)
	check(err)
	if note != "待重试" {
		t.Fatal(note)
	}
	check(r.ClearSubtitleScanNote(ctx, video, src))
	detail, err := r.GetVideoDetail(ctx, video, uid)
	check(err)
	if len(detail.SubtitleTracks) != 1 || !detail.SubtitleTracks[0].IsDefault || !detail.SubtitleTracks[0].Available {
		t.Fatal(detail.SubtitleTracks)
	}
	check(r.DeleteVideoSubtitle(ctx, sub.ID))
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
	sub.ID = uuid.New()
	if r.SaveExternalSubtitle(ctx, sub, "sample", src, true) == nil {
		t.Fatal("接受旧来源的迟到字幕")
	}
}
