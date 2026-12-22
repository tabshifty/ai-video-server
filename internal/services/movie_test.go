package services

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"video-server/internal/models"
	"video-server/internal/utils"
)

func TestMovieRecognize(t *testing.T) {
	for _, tt := range []struct {
		file, zh, en string
		year         int
	}{
		{"[电影天堂]流浪地球2.The.Wandering.Earth.II.2023.2160p.WEB-DL.H265.DDP5.1.国语中字.mkv", "流浪地球2", "The Wandering Earth II", 2023},
		{"無間道（2002）.mp4", "无间道", "", 2002},
		{"霸王别姬 (1993) 1080p.mkv", "霸王别姬", "", 1993},
		{"1917 (2019).mkv", "1917", "", 2019},
		{"长安三万里.2023.mkv", "长安三万里", "", 2023},
		{"影/大话西游 (1995)/01.mp4", "大话西游", "", 1995},
		{"哪吒之魔童闹海.Ne Zha 2 (2025).mkv", "哪吒之魔童闹海", "Ne Zha 2", 2025},
		{"明日战记.粤语中字.1080p.mp4", "明日战记", "", 0},
	} {
		t.Run(tt.file, func(t *testing.T) {
			m := parseMovie(tt.file)
			if m.Title != tt.zh || m.Other != tt.en || m.Year != tt.year {
				t.Fatalf("%+v", m)
			}
		})
	}
}

func TestMovieRankAndReview(t *testing.T) {
	for _, ambiguous := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/search/movie":
				if r.URL.Query().Get("query") != "英雄" || r.URL.Query().Get("year") != "2002" {
					t.Error(r.URL)
				}
				first := "英雄2"
				if ambiguous {
					first = "英雄"
				}
				fmt.Fprintf(w, `{"results":[{"id":1,"title":%q,"release_date":"2002-02-01"},{"id":2,"title":"英雄","release_date":"2002-01-01"}]}`, first)
			case "/movie/2":
				fmt.Fprint(w, `{"id":2,"title":"英雄","overview":"中文简介","release_date":"2002-01-01","genres":[{"name":"动作"}]}`)
			default:
				http.NotFound(w, r)
			}
		}))
		repo := &fakeScraperRepo{}
		s := NewScraperService(repo, "test", server.URL, t.TempDir(), "", time.Second)
		got, err := s.ScrapeMovieUpload(context.Background(), uuid.New(), "", "英雄.2002.1080p.mkv")
		server.Close()
		if ambiguous {
			if err == nil || repo.lastUpdate.tmdbID != nil {
				t.Fatal("歧义不应写库")
			}
		} else if err != nil || got.TMDBID != 2 {
			t.Fatal(got, err)
		}
	}
}

func TestMovieLocalPreference(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"id":3,"title":"Infernal Affairs","original_title":"無間道","overview":"Story","translations":{"translations":[{"iso_639_1":"zh","iso_3166_1":"HK","data":{"title":"無間道","overview":"臥底警員"}}]},"images":{"posters":[{"iso_639_1":"en","file_path":"/en.jpg"},{"iso_639_1":"zh","file_path":"/cn.jpg"}],"backdrops":[{"iso_639_1":"en","file_path":"/en.jpg"},{"iso_639_1":null,"file_path":"/clean.jpg"}]}}`)
	}))
	defer server.Close()
	s := NewScraperService(nil, "test", server.URL, t.TempDir(), "", time.Second)
	d, err := s.movieDetail(context.Background(), 3)
	if err != nil || d["title"] != "无间道" || d["overview"] != "卧底警员" || d["poster_path"] != "/cn.jpg" || d["backdrop_path"] != "/clean.jpg" {
		t.Fatal(d, err)
	}
}

type movieProxyRepo struct {
	fakeScraperRepo
	policy  models.AVSitePolicy
	network models.AVNetwork
}

func (r *movieProxyRepo) TMDBPolicy(context.Context) (models.AVSitePolicy, error) {
	return r.policy, nil
}

func (r *movieProxyRepo) GetAVScraperConfig(context.Context) (models.AVScraperSiteConfig, error) {
	return models.AVScraperSiteConfig{Network: r.network}, nil
}

func TestMovieNetworkPolicy(t *testing.T) {
	var direct, proxied, cdn atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		direct.Add(1)
		fmt.Fprint(w, "{}")
	}))
	defer target.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect && r.Host == "image.tmdb.org:443" {
			cdn.Add(1)
			w.WriteHeader(502)
			return
		}
		proxied.Add(1)
		fmt.Fprint(w, "{}")
	}))
	defer proxy.Close()
	repo := &movieProxyRepo{network: models.AVNetwork{Enabled: true, Proxy: proxy.URL}}
	s := NewScraperService(repo, "private-key", target.URL, t.TempDir(), "", 2*time.Second)
	ctx := context.Background()
	if _, err := s.CheckTMDB(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.MoviePreviewImage(ctx, "/cn.jpg"); err == nil {
		t.Fatal("无效图片")
	}
	if _, _, err := s.MoviePreviewImage(ctx, "https://example.com/1.jpg"); err == nil {
		t.Fatal("禁止外部地址")
	}
	if _, err := s.movieArtwork(ctx, models.MovieJob{VideoID: uuid.New(), Input: "/poster.jpg"}); err == nil {
		t.Fatal("代理失败")
	}
	if _, err := s.downloadActorAvatar(ctx, uuid.New(), "https://image.tmdb.org/t/p/w500/1.jpg"); err == nil {
		t.Fatal("头像代理失败")
	}
	repo.policy = models.AVSitePolicy{Mode: "direct", Proxy: proxy.URL}
	if _, err := s.CheckTMDB(ctx); err != nil {
		t.Fatal(err)
	}
	repo.policy = models.AVSitePolicy{Mode: "proxy", Proxy: proxy.URL}
	repo.network = models.AVNetwork{}
	if _, err := s.CheckTMDB(ctx); err != nil {
		t.Fatal(err)
	}
	proxy.Close()
	if _, err := s.CheckTMDB(ctx); err == nil || strings.Contains(err.Error(), "private-key") {
		t.Fatal(err)
	}
	if direct.Load() != 1 || proxied.Load() != 2 || cdn.Load() != 3 {
		t.Fatal(direct.Load(), proxied.Load(), cdn.Load())
	}
}

func TestMovieManualAndChineseNames(t *testing.T) {
	name, aliases := utils.MovieActorName("Andy Lau", []string{"劉德華"})
	if name != "刘德华" || !slices.Contains(aliases, "Andy Lau") {
		t.Fatal(name, aliases)
	}
	tr := &fakeContentTranslator{result: TranslationResult{Title: "错误改名", Description: "翻译简介"}}
	svc := &ScraperService{textTranslator: tr}
	d := map[string]any{"title": "无间道", "original_title": "無間道", "overview": "A story"}
	f := svc.movieFields(context.Background(), d, ConfirmScrapeInput{})
	if f.titleZH != "无间道" || f.descriptionZH != "翻译简介" || f.titleOriginal != "無間道" {
		t.Fatal(f)
	}
	f = svc.movieFields(context.Background(), d, ConfirmScrapeInput{Title: "自定片名", Overview: "人工简介"})
	if f.titleZH != "自定片名" || f.descriptionZH != "人工简介" || tr.calls != 1 {
		t.Fatal(f, tr.calls)
	}
}

func TestMovieIDAndYearGuard(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/find/tt1234567":
			fmt.Fprint(w, `{"movie_results":[{"id":99}]}`)
		case "/movie/99":
			fmt.Fprint(w, `{"id":99,"imdb_id":"tt1234567","title":"影片","release_dates":{"results":[{"iso_3166_1":"CN","release_dates":[{"type":3,"release_date":"2013-01-01T00:00:00"}]}]}}`)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer server.Close()
	svc := NewScraperService(nil, "test", server.URL, t.TempDir(), "", time.Second)
	for _, input := range []string{"[tmdb-99]影片.mkv", "tt1234567.mkv"} {
		rows, e := svc.movieCandidates(context.Background(), parseMovie(input), 0)
		if e != nil || len(rows) != 1 || rows[0]["match_score"] != 100 || rows[0]["cn_release_date"] != "2013-01-01" {
			t.Fatal(rows, e)
		}
	}
	if _, err := svc.movieCandidates(context.Background(), parseMovie("tmdb-99.tt1111111.mkv"), 0); err == nil {
		t.Fatal("编号冲突")
	}
	for _, file := range []string{"英雄.mkv", "英雄.2010.mkv"} {
		rows := []map[string]any{{"title": "英雄", "release_date": "2002-02-01"}}
		rankMovies(parseMovie(file), rows, 0)
		if _, err := chooseMovie(rows); err == nil {
			t.Fatal(file)
		}
	}
}

func TestMovieReleaseHints(t *testing.T) {
	m := parseMovie("[香港]無間道.2002.2160p.WEB-DL.H265.国语中字.mkv")
	if m.Title != "无间道" || m.Year != 2002 || m.Region != "HK" || m.Resolution != "2160p" || m.Source != "WEB-DL" || m.Codec != "H265" {
		t.Fatal(m)
	}
	d := map[string]any{"title": "无间道", "release_date": "2002-12-12", "runtime": 100}
	if movieScore(m, d, 3600) >= 85 {
		t.Fatal("时长差异较大应等待确认")
	}
}
