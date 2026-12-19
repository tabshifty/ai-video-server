package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"video-server/internal/models"
)

func TestFC2UploadKeepsText(t *testing.T) {
	jpeg := testJPEGPortraitBytes(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/alt.jpg" {
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write(jpeg)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	for _, alt := range []string{"", "/alt.jpg"} {
		id := uuid.New()
		repo := &fakeScraperRepo{videoByID: map[uuid.UUID]models.Video{id: {Type: "av", ThumbnailPath: "old.jpg"}}}
		svc := NewScraperService(repo, "", "", t.TempDir(), "", time.Second)
		hit := avScrapeCandidate{Source: "fc2", Code: "FC2-PPV-123456", Title: "官方片名", ExternalID: "123456", PosterURL: server.URL + "/bad.jpg", Raw: map[string]any{"poster_source": "video_cover"}}
		other := avScrapeCandidate{Source: "javdb", Code: "FC2-PPV-123456", Title: "官方片名", ExternalID: "xyz", Raw: map[string]any{}}
		if alt != "" {
			other.PosterURL = server.URL + alt
			other.Raw["poster_source"] = "main_thumb"
		}
		svc.avProvider = &staticAVCrawlerProvider{crawlers: []avCrawler{&fakeAVCrawlerForExecution{name: "fc2", searchResult: []avScrapeCandidate{hit}}, &fakeAVCrawlerForExecution{name: "javdb", searchResult: []avScrapeCandidate{other}}}}
		svc.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{EnabledSites: []string{"fc2", "javdb"}, CategorySiteOrder: map[string][]string{"fc2": {"fc2", "javdb"}}}}
		got, err := svc.ScrapeAVUpload(context.Background(), id, "", "FC2-PPV-123456.mp4")
		if err != nil || got.Title != "官方片名" || repo.lastUpdate.status != "uploaded" || got.ThumbnailPath == "" || (alt == "") != (got.ThumbnailPath == "old.jpg") {
			t.Fatalf("备图 %q 标题 %s 缩略图 %s 错误 %v", alt, got.Title, got.ThumbnailPath, err)
		}
	}
}

func TestFC2MergeSources(t *testing.T) {
	a := avScrapeCandidate{Code: "FC2-123456", Source: "fc2", Title: "原片名", Raw: map[string]any{"studio": "制作商", "tags": []string{"甲", "乙"}}}
	b := avScrapeCandidate{Code: "FC2-PPV-123456", Source: "javdb", Title: "原片名", Actors: []string{"演员甲"}, Raw: map[string]any{"tags": []string{"乙", "丙"}, "runtime": "60"}}
	c, ok := mergeAVCandidatesByField([]avScrapeCandidate{a, b}, a.Code, a.Code)
	f := avFields(c)
	if !ok || f["studio"] != "制作商" || f["actors"] != "演员甲" || f["runtime"] != "60" || f["tags"] != "甲、乙、丙" || avFieldSite("", c.Raw, "runtime") != "javdb" {
		t.Fatal(f)
	}
}

func TestFC2FillMissing(t *testing.T) {
	p := models.AVProfile{Code: "FC2-123456", AVContent: models.AVContent{Fields: map[string]string{"title": "保留", "poster_url": "https://example.org/a.jpg", "overview": "已有的原始简介", "release_date": "2020-01-01", "cover": "本地图", "studio": "商家", "runtime": "20", "tags": "甲"}}}
	sites := []string{"fc2", "javdb"}
	p.History = []models.AVSnapshot{{Site: "javdb", Result: "成功", At: time.Now()}}
	if got := AVPending(p, sites, "fc2_missing", ""); !slices.Equal(got, []string{"javdb"}) {
		t.Fatal(got)
	}
	p.Locks = map[string]bool{"actors": true}
	if got := AVPending(p, sites, "fc2_missing", ""); len(got) > 0 {
		t.Fatal(got)
	}
	p.Code = "ABC-123"
	p.Locks = nil
	if got := AVPending(p, sites, "fc2_missing", ""); len(got) > 0 {
		t.Fatal(got)
	}
}

func TestFC2PreviewUsesVerifiedSource(t *testing.T) {
	svc := NewScraperService(nil, "", "", "", "", time.Second)
	svc.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{EnabledSites: []string{"jav321"}}}
	if _, err := svc.resolveAVSearchPlan(context.Background(), "FC2-PPV-123456", AVPreviewOptions{}); err == nil {
		t.Fatal("不应回退到与分类无关的站点")
	}
	svc.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{EnabledSites: []string{"fc2", "fc2cmadb"}}}
	missing := &fakeAVCrawlerForExecution{name: "fc2cmadb", searchErr: errAVNotFound}
	official := &fakeAVCrawlerForExecution{name: "fc2", searchResult: []avScrapeCandidate{{Source: "fc2", Code: "FC2-123456", ExternalID: "123456", Title: "商品原名"}}}
	svc.avProvider = &staticAVCrawlerProvider{crawlers: []avCrawler{missing, official}}
	got, err := svc.PreviewAVSearch(context.Background(), "FC2-PPV-123456", AVPreviewOptions{})
	if err != nil || got.UsedSource != "fc2" || got.RecommendedSource != "fc2cmadb" || len(got.Candidates) != 1 || got.Candidates[0]["original_title"] != "商品原名" {
		t.Fatal(got, err)
	}
}

func TestFC2PosterFallbackSource(t *testing.T) {
	jpeg := testJPEGPortraitBytes(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/alt.jpg" {
			http.NotFound(w, r)
			return
		}
		w.Write(jpeg)
	}))
	defer srv.Close()
	svc := NewScraperService(nil, "", "", t.TempDir(), "", time.Second)
	c := avScrapeCandidate{Source: "fc2", Code: "FC2-123456", PosterURL: srv.URL + "/bad.jpg", ThumbURL: srv.URL + "/alt.jpg", Raw: map[string]any{"field_sources": map[string]string{"thumb_url": "fc2cmadb"}}}
	assets, decision, err := svc.fc2UploadPoster(context.Background(), uuid.New(), "", &c, defaultAVScraperSiteConfig())
	if err != nil || decision != "alternate_selected" || assets.SelectedPath == "" || c.PosterURL != c.ThumbURL || avFieldSite("", c.Raw, "poster_url") != "fc2cmadb" {
		t.Fatal(decision, err, c.Raw)
	}
}
