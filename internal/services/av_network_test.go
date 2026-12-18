package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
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
	if result := s.CheckAVSite(context.Background(), "javdb"); result.Message != "需要验证" || hits.Load() != 2 {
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
