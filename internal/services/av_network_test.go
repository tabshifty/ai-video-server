package services

import (
	"context"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"video-server/internal/models"
)

func TestAVNetworkIsolation(t *testing.T) {
	var direct, proxied atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { direct.Add(1) }))
	defer target.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied.Add(1)
		if r.URL.Path == "/start" {
			http.Redirect(w, r, target.URL+"/end", 302)
		}
	}))
	defer proxy.Close()
	s := NewScraperService(nil, "", "", "", "", 0)
	cfg := AVScraperSiteConfig{Network: models.AVNetwork{Enabled: true, Proxy: proxy.URL}}
	s.avConfigStore = fakeAVConfigStore{config: cfg}
	for _, client := range []*http.Client{s.avHTTPClient, s.httpClient} {
		resp, err := client.Get(target.URL + "/start")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	proxy.Close()
	if _, err := s.avHTTPClient.Get(target.URL); err == nil || direct.Load() != 1 || proxied.Load() != 2 {
		t.Fatal(err, direct.Load(), proxied.Load())
	}
	cfg.Network.Proxy = "http://user:pass@localhost:9"
	if ValidateAVNetwork(cfg.Network) == nil {
		t.Fatal("不能保存含凭据的地址")
	}
}

func TestAVSitePolicy(t *testing.T) {
	var hits atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		w.Write([]byte("captcha"))
	}))
	defer site.Close()
	s := NewScraperService(nil, "", "", "", "", 0)
	s.avBaseURL = site.URL
	s.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{Network: models.AVNetwork{Enabled: true, Proxy: "http://127.0.0.1:1", Sites: map[string]models.AVSitePolicy{"javdb": {Mode: "direct", Retries: 1}}}}}
	if result := s.CheckAVSite(context.Background(), "javdb"); result.Message != "需要人机验证" || hits.Load() != 2 {
		t.Fatal(result)
	}
}

func TestRecognizeAVCode(t *testing.T) {
	for in, want := range map[string]string{"abc_123-C.mp4": "ABC-123", "ABC-123-CD1.mp4": "ABC-123", "ABC-123-4K.mkv": "ABC-123", "FC2-PPV-1234567.mp4": "FC2-1234567", "abc-001.mp4": "ABC-1", "abc-123 xyz-234": "", "2024-03-10.1080p": "", "movie 2024.mp4": ""} {
		if got := RecognizeAVCode(in); got != want {
			t.Errorf("%s: %q want %q", in, got, want)
		}
	}
}

func TestAVProxyMediaAndHTTPS(t *testing.T) {
	var tunnels, images atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "CONNECT" {
			tunnels.Add(1)
			w.WriteHeader(502)
			return
		}
		images.Add(1)
		if r.URL.Path == "/bad" {
			w.Write([]byte("html"))
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		jpeg.Encode(w, image.NewRGBA(image.Rect(0, 0, 24, 18)), nil)
	}))
	defer proxy.Close()
	s := NewScraperService(nil, "", "", t.TempDir(), "", time.Second)
	s.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{Network: models.AVNetwork{Enabled: true, Proxy: proxy.URL}}}
	ctx := avSiteContext(context.Background(), "javdb")
	if _, e := s.avHTTPClient.Get("https://test.invalid"); e == nil || tunnels.Load() != 1 {
		t.Fatal("HTTPS 未经过代理")
	}
	p := models.AVProfile{History: []models.AVSnapshot{{Site: "javdb", Result: "成功", Fields: map[string]string{"poster_url": "http://img.invalid/poster", "thumb_url": "http://img.invalid/bad"}}}}
	art, e := s.AVImage(ctx, p, "javdb", "poster_url", 0, true)
	if e != nil || art.Width != 12 || art.Height != 18 {
		t.Fatal(art, e)
	}
	p.Artwork = []models.AVArtwork{art}
	again, e := s.AVImage(ctx, p, "javdb", "poster_url", 0, true)
	if e != nil || again.ID != art.ID {
		t.Fatal("重复写入", e)
	}
	if _, e = s.AVImage(ctx, p, "javdb", "thumb_url", 0, false); e == nil {
		t.Fatal("损坏图片误报成功")
	}
	if _, e = os.Stat(s.AVImagePath(art.ID)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.downloadActorAvatar(ctx, uuid.New(), "http://img.invalid/actor"); e != nil || images.Load() != 4 {
		t.Fatal(e, images.Load())
	}
}

func TestAVConcurrencyAndCancellation(t *testing.T) {
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); w.Write([]byte("ok")) }))
	defer target.Close()
	s := NewScraperService(nil, "", "", "", "", time.Second)
	s.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{Network: models.AVNetwork{Sites: map[string]models.AVSitePolicy{"javdb": {Concurrent: 1, Rate: 10}}}}}
	get := func(ctx context.Context, name string) (*http.Response, error) {
		req, _ := http.NewRequestWithContext(avSiteContext(ctx, name), "GET", target.URL, nil)
		return s.avHTTPClient.Do(req)
	}
	start := time.Now()
	first, e := get(context.Background(), "javdb")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := get(ctx, "javdb"); err == nil || hits.Load() != 1 {
		t.Fatal("超过并发限制")
	}
	other, e := get(context.Background(), "javbus")
	if e != nil {
		t.Fatal(e)
	}
	other.Body.Close()
	first.Body.Close()
	again, e := get(context.Background(), "javdb")
	if e != nil {
		t.Fatal(e)
	}
	again.Body.Close()
	if time.Since(start) < 90*time.Millisecond || hits.Load() != 3 {
		t.Fatal("限速或取消失败")
	}
}

func TestAVCheckRestrictedPages(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`<title>Age Verification JavBus - JavBus</title>`, "需要年龄验证"},
		{`<nav class="auth-page"><form class="auth-view"><input type="password"></form></nav>`, "需要登录"},
		{`<main>影片列表</main><div class="modal"><form class="auth-view"><input type="password"><div class="captcha"></div></form></div>`, "可访问"},
	} {
		site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(tc.body)) }))
		svc := NewScraperService(nil, "", "", "", "", time.Second)
		svc.avBaseURL = site.URL
		result := svc.CheckAVSite(context.Background(), "javdb")
		site.Close()
		if result.Message != tc.want {
			t.Errorf("检测结果 %s，预期 %s", result.Message, tc.want)
		}
	}
}
