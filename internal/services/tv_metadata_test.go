package services

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"video-server/internal/repository"
)

func TestTVMetadataChineseAndPartialRetry(t *testing.T) {
	var season1, season2 atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search/tv":
			if r.URL.Query().Get("query") == "无结果" {
				fmt.Fprint(w, `{"results":[]}`)
				return
			}
			if r.URL.Query().Get("first_air_date_year") != "2019" || r.URL.Query().Get("language") != "zh-CN" {
				t.Error("缺少中文或年份筛选")
			}
			fmt.Fprint(w, `{"results":[{"id":71,"name":"故事","original_name":"Story","first_air_date":"2019-06-20","poster_path":"/test.jpg"},{"id":72,"name":"故事","first_air_date":"2019-10-01"}]}`)
		case "/tv/71":
			fmt.Fprint(w, `{"id":71,"name":"Story","original_name":"Story","first_air_date":"2019-06-20","overview":"简介","genres":[{"name":"悬疑"}],"number_of_episodes":2,"vote_average":8.9,"status":"Returning Series","translations":{"translations":[{"iso_639_1":"zh","iso_3166_1":"CN","data":{"name":"中国故事"}}]},"credits":{"cast":[{"name":"演员甲","id":52},{"name":"演员甲","id":52}]},"seasons":[{"season_number":0},{"season_number":1,"episode_count":1},{"season_number":2,"episode_count":1}]}`)
		case "/tv/71/season/1":
			season1.Add(1)
			fmt.Fprint(w, `{"season_number":1,"name":"第一季","episodes":[{"episode_number":1,"air_date":"2019-06-20","name":"起点","overview":"开端","still_path":"/hello.jpg"}]}`)
		case "/tv/71/season/2":
			if season2.Add(1) == 1 {
				w.WriteHeader(502)
				return
			}
			fmt.Fprint(w, `{"season_number":2,"episodes":[{"episode_number":1,"air_date":"2999-06-20","name":"未来","overview":"后续"}]}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	s := NewScraperService(nil, "test", server.URL, t.TempDir(), "", time.Second)
	s.httpClient = server.Client()
	ctx := context.Background()
	items, err := s.SearchTVMetadata(ctx, "故事", 2019, 0)
	if err != nil || len(items) != 2 || items[0].OriginalTitle != "Story" || items[0].Year != 2019 || items[0].Poster != "/api/v1/tv/art/test.jpg" {
		t.Fatalf("候选 %+v %v", items, err)
	}
	if empty, e := s.SearchTVMetadata(ctx, "无结果", 0, 0); e != nil || len(empty) != 0 {
		t.Fatal("无结果", e)
	}
	if direct, e := s.SearchTVMetadata(ctx, "", 0, 71); e != nil || len(direct) != 1 || direct[0].Title != "中国故事" {
		t.Fatal("编号检索", e, direct)
	}
	d, err := s.FetchTVMetadata(ctx, repository.SeriesDetail{}, 71, false)
	if err != nil || d.Title != "中国故事" || len(d.Actors) != 1 || len(d.Genres) != 1 || len(d.Warnings) != 1 || len(d.Seasons) != 2 || !d.Seasons[0].Completed || d.Seasons[1].Synced || d.Completed || len(d.Episodes) != 1 || d.Episodes[0].Still != "/api/v1/tv/art/hello.jpg" {
		t.Fatalf("部分成功 %+v %v", d, err)
	}
	fixed, err := s.FetchTVMetadata(ctx, d, 71, true)
	if err != nil || len(fixed.Warnings) != 0 || season1.Load() != 1 || season2.Load() != 2 || len(fixed.Episodes) != 1 || fixed.Episodes[0].Season != 2 {
		t.Fatalf("仅补失败季 %+v %v", fixed, err)
	}
	expired, stop := context.WithDeadline(ctx, time.Now().Add(-time.Second))
	defer stop()
	if _, err = s.FetchTVMetadata(expired, d, 71, false); err != context.DeadlineExceeded {
		t.Fatalf("未正确返回超时 %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = s.FetchTVMetadata(cancelled, d, 71, false); err == nil {
		t.Fatal("错误忽略取消")
	}
}

type tvArtworkTransport func(*http.Request) (*http.Response, error)

func (f tvArtworkTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTVArtworkAllowsOnlyKnownImageAndReusesFile(t *testing.T) {
	s := NewScraperService(nil, "test", "", t.TempDir(), "", time.Second)
	requests := 0
	s.httpClient.Transport = tvArtworkTransport(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.URL.Host != "image.tmdb.org" || r.URL.Path != "/t/p/original/abc.png" {
			t.Fatal("外部下载路径异常", r.URL)
		}
		w := httptest.NewRecorder()
		_ = png.Encode(w, image.NewRGBA(image.Rect(0, 0, 5, 5)))
		return w.Result(), nil
	})
	ctx := context.Background()
	for _, path := range []string{"../abc.png", "abc.png", "https://invalid.com/a.png"} {
		if _, err := s.TVArtwork(ctx, path, nil); err == nil {
			t.Fatal("未经识别的图片")
		}
	}
	s.setPreviewCache("tv-art:abc.png", nil)
	for i := 0; i < 2; i++ {
		p, err := s.TVArtwork(ctx, "abc.png", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
	if requests != 1 {
		t.Fatal("缓存未命中", requests)
	}
}
