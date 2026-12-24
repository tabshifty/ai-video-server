package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"video-server/internal/cloud"
)

func TestTVMetadataReconcile(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	repo := NewVideoRepository(pool)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	owner, id, second := uuid.New(), uuid.New(), uuid.New()
	_, err := pool.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'tester','tester@test','test')", owner)
	check(err)
	info := SeriesInfo{ID: id, Title: "旧剧名"}
	check(repo.CreateSeries(ctx, info))
	check(repo.CreateSeries(ctx, SeriesInfo{ID: second, Title: info.Title}))
	video := cloud.DriveFile{ID: "555", Account: "123", Name: "01.mkv", Pick: "test"}
	check(repo.SaveEpisode(ctx, owner, id, EpisodeInput{Season: 1, Number: 1, Title: "我的第一集"}, &video))
	detail := func() SeriesDetail { d, e := repo.SeriesDetail(ctx, id); check(e); return d }
	first := detail()
	metadata := SeriesDetail{SeriesInfo: SeriesInfo{ID: id, Revision: first.Revision, TMDBID: 991, Title: "刮削剧名", Actors: []string{"演员一"}, Genres: []string{"悬疑"}, Description: "新简介", Expected: 3}, Seasons: []SeriesSeason{{Season: 1, Title: "第一季", EpisodeCount: 3, Synced: true}}, Episodes: []SeriesEpisode{
		{EpisodeInput: EpisodeInput{Season: 1, Number: 1, Title: "远端标题"}, AirDate: "2020-01-01"},
		{EpisodeInput: EpisodeInput{Season: 1, Number: 2, Title: "已播出"}, AirDate: "2020-01-02"},
		{EpisodeInput: EpisodeInput{Season: 1, Number: 3, Title: "未播出"}, AirDate: "2999-01-01"},
	}}
	summaries := func() SeriesSummary {
		list, e := repo.SeriesList(ctx, false)
		check(e)
		if len(list) != 1 {
			t.Fatal(list)
		}
		return list[0]
	}
	updated := summaries().Updated
	check(repo.SaveTVMetadata(ctx, metadata))
	if err = repo.SaveTVMetadata(ctx, metadata); !errors.Is(err, ErrSeriesConflict) {
		t.Fatal("旧版本未拦截", err)
	}
	d := detail()
	if d.Title != "刮削剧名" || d.Actors[0] != "演员一" || d.Episodes[0].Title != "我的第一集" || d.Episodes[0].ID != first.Episodes[0].ID || len(d.Episodes) != 3 || summaries().Missing != 1 {
		t.Fatalf("未正确补集 %+v", d)
	}
	d.Title = "手工剧名"
	d.Poster = "https://example.org/poster.jpg"
	d.Completed = true
	check(repo.EditSeries(ctx, d.SeriesInfo))
	check(repo.SetSeasonEnd(ctx, id, detail().Revision, 1, true))
	metadata.Revision = detail().Revision
	metadata.Description = "更新简介"
	check(repo.SaveTVMetadata(ctx, metadata))
	newer := detail()
	if newer.Title != d.Title || newer.Description != "更新简介" || newer.Poster != d.Poster || !newer.Completed || !newer.Seasons[0].Completed || len(newer.Episodes) != 3 || !updated.Equal(summaries().Updated) {
		t.Fatalf("手改被覆盖 %+v", newer)
	}
	if err = repo.SaveEpisode(ctx, owner, second, EpisodeInput{Season: 1, Number: 1}, &video); !errors.Is(err, ErrSeriesConflict) || !strings.Contains(err.Error(), "手工剧名 · 第 1 季第 1 集") {
		t.Fatal("没有展示文件当前关联位置", err)
	}
	metadata.ID = second
	metadata.Revision = 1
	if err = repo.SaveTVMetadata(ctx, metadata); !errors.Is(err, ErrSeriesConflict) {
		t.Fatal("同一 TMDB 编号绑定两部剧", err)
	}
	metadata.ID = id
	metadata.Revision = newer.Revision
	metadata.TMDBID = 992
	metadata.Seasons = []SeriesSeason{{Season: 2, EpisodeCount: 1, Synced: true}}
	metadata.Episodes = []SeriesEpisode{{EpisodeInput: EpisodeInput{Season: 2, Number: 1, Title: "新第一集"}}}
	check(repo.SaveTVMetadata(ctx, metadata))
	d = detail()
	if len(d.Episodes) != 2 || d.Episodes[0].ID != first.Episodes[0].ID || !d.Episodes[0].Playable || len(d.Warnings) == 0 {
		t.Fatalf("匹配纠正丢失绑定或未提示冲突 %+v", d)
	}
}
