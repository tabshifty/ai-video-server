package repository

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"video-server/internal/cloud"
	"video-server/internal/models"
)

func TestTVSeriesCloudLifecycle(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	uid, id := uuid.New(), uuid.New()
	_, err := pool.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'test','test@test','test')", uid)
	must(err)
	item := SeriesInfo{ID: id, Title: "示例剧", Year: 2026}
	must(r.CreateSeries(ctx, item))
	must(r.CreateSeries(ctx, item))
	item.ID = uuid.New()
	must(r.CreateSeries(ctx, item))
	input := EpisodeInput{Season: 2, Number: 3, Title: "重逢"}
	f := cloud.DriveFile{Account: "115", ID: "556", Parent: "20", Pick: "private", Name: "03.mkv", SHA: strings.Repeat("a", 40), SeenAt: time.Now(), Duration: 2500}
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { results <- r.SaveEpisode(ctx, uid, id, input, &f) }()
	}
	must(<-results)
	must(<-results)
	if !errors.Is(r.SaveEpisode(ctx, uid, id, input, nil), ErrSeriesConflict) {
		t.Fatal("已绑定的集不能再当作空位提交")
	}
	spare := EpisodeInput{Season: 2, Number: 4}
	must(r.SaveEpisode(ctx, uid, id, spare, nil))
	detail, err := r.SeriesDetail(ctx, id)
	must(err)
	if len(detail.Episodes) != 2 || !detail.Episodes[0].Playable || detail.Episodes[1].Playable {
		t.Fatalf("分集状态不符 %+v", detail)
	}
	ep := detail.Episodes[0]
	if r.AdminBatchUpdateVideo(ctx, *ep.VideoID, models.AdminBatchVideoPatch{UpdateTitle: true, Title: "误改"}) == nil {
		t.Fatal("通用批改可改动分集")
	}
	if r.DeleteVideoByID(ctx, *ep.VideoID) == nil {
		t.Fatal("通用删除可绕过剧库解绑")
	}
	source, err := r.CloudSource(ctx, *ep.VideoID)
	must(err)
	if source.ID != f.ID || source.Pick != f.Pick {
		t.Fatal("取源错误")
	}
	if !errors.Is(r.ClaimDriveRecycle(ctx, uid, f), ErrDriveRecycleBlocked) {
		t.Fatal("已关联仍允许回收")
	}
	if r.SaveEpisode(ctx, uid, id, spare, &f) == nil {
		t.Fatal("跨集重复使用")
	}
	other := f
	other.ID = "557"
	if r.SaveEpisode(ctx, uid, id, spare, &other) == nil {
		t.Fatal("相同内容未拦截")
	}
	other.SHA = ""
	if r.SaveEpisode(ctx, uid, id, input, &other) == nil {
		t.Fatal("自动覆盖旧文件")
	}
	must(r.ClaimDriveRecycle(ctx, uid, other))
	if r.SaveEpisode(ctx, uid, id, spare, &other) == nil {
		t.Fatal("回收中仍可关联")
	}
	must(r.UpsertViewHistory(ctx, uid, *ep.VideoID, 120, false))
	_, count, err := r.ContinueWatching(ctx, uid, 10, 0)
	must(err)
	if count != 0 {
		t.Fatal("进入通用续播")
	}
	_, count, err = r.SearchVideos(ctx, "示例", "all", nil, 10, 0)
	must(err)
	if count != 0 {
		t.Fatal("进入通用搜索")
	}
	list, err := r.SeriesList(ctx, false)
	must(err)
	if len(list) != 1 || list[0].Ready != 1 {
		t.Fatalf("观众列表 %+v", list)
	}
	list, err = r.SeriesList(ctx, true)
	must(err)
	if len(list) != 2 {
		t.Fatalf("管理员列表 %+v", list)
	}
	down, err := os.ReadFile("../../migrations/0071_tv_series.down.sql")
	must(err)
	if _, err = pool.Exec(ctx, string(down)); err == nil {
		t.Fatal("带关联的剧库不允许丢失")
	}
	_, err = r.CloudSource(ctx, *ep.VideoID)
	must(err)
}
