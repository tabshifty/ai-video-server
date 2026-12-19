package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"video-server/internal/models"
)

func TestAVMediaMask(t *testing.T) {
	const link = "https://img.invalid/video.jpg?token=secret"
	p := models.AVProfile{AVContent: models.AVContent{Fields: map[string]string{"poster_url": link}}, History: []models.AVSnapshot{{Site: "javdb", Result: "成功", Fields: map[string]string{"poster_url": link, "thumb_url": link, "trailer_url": "https://cdn.invalid/movie.mp4?token=secret", "extrafanart": link + "、" + link}}}}
	view := AVMediaView(p)
	b, _ := json.Marshal(view)
	if bytes.Contains(b, []byte("secret")) || bytes.Contains(b, []byte("https://")) || p.History[0].Fields["poster_url"] != link {
		t.Fatalf("泄露地址或影响原始快照 %s", b)
	}
	if view.Fields["poster_url"] == "" || view.Fields["poster_url"] != view.History[0].Fields["thumb_url"] {
		t.Fatal("相同资源没有相同标识")
	}
	if v, ok := AVPosterValue(p, view.Fields["poster_url"]); !ok || v != link {
		t.Fatal("海报没有正确回填")
	}
	if _, ok := AVPosterValue(p, view.History[0].Fields["trailer_url"]); ok {
		t.Fatal("预告片不能用作海报")
	}
}

func TestAVMediaCache(t *testing.T) {
	poster := testJPEGLandscapeBytes(t)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/image.jpg":
			w.Write(poster)
		case "/trailer.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			w.Write([]byte("<html>login</html>"))
		case "/oversize.mp4":
			w.Header().Set("Content-Length", "500000000")
			w.WriteHeader(200)
		case "/redirect.mp4":
			http.Redirect(w, r, "http://127.0.0.1/movie.mp4", 302)
		default:
			t.Errorf("不应下载 %s", r.URL)
		}
	}))
	defer proxy.Close()
	s := NewScraperService(nil, "", "", t.TempDir(), "", time.Second)
	s.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{Network: models.AVNetwork{Enabled: true, Proxy: proxy.URL}}}
	fields := map[string]string{"thumb_url": "http://img.invalid/image.jpg", "extrafanart": "http://img.invalid/image.jpg"}
	p := models.AVProfile{History: []models.AVSnapshot{{Site: "jav321", Result: "成功", Fields: fields}}}
	if _, e := s.AVCacheMedia(context.Background(), p, "jav321", "thumb_url", 0, false, "过期标识"); e == nil {
		t.Fatal("快照已更新时不能按旧索引缓存")
	}
	cover, e := s.AVImage(context.Background(), p, "jav321", "thumb_url", 0, false)
	if e != nil || cover.Kind != "cover" || cover.Width <= cover.Height {
		t.Fatal("横版封面识别错误", e, cover)
	}
	p.Artwork = append(p.Artwork, cover)
	dup, e := s.AVImage(context.Background(), p, "jav321", "extrafanart", 0, false)
	if e != nil || dup.ID != cover.ID {
		t.Fatal("封面不应重复成为剧照", e)
	}
	for _, path := range []string{"trailer.mp4", "oversize.mp4", "redirect.mp4", "playlist.m3u8"} {
		fields["trailer_url"] = "http://img.invalid/" + path
		if _, err := s.AVImage(context.Background(), p, "jav321", "trailer_url", 0, false); err == nil {
			t.Error("应拒绝", path)
		}
	}
	files, _ := os.ReadDir(filepath.Dir(s.AVImagePath(cover.ID)))
	if len(files) != 1 {
		t.Fatal("失败后不应残留其他资源", files)
	}
}

func TestAVMediaPortraitKeepsRightEdge(t *testing.T) {
	poster := testJPEGWideAnchorBytes(t)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(poster)
	}))
	defer proxy.Close()
	s := NewScraperService(nil, "", "", t.TempDir(), "", time.Second)
	s.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{Network: models.AVNetwork{Enabled: true, Proxy: proxy.URL}}}
	p := models.AVProfile{History: []models.AVSnapshot{{
		Site: "javdb", Result: "成功", Fields: map[string]string{"poster_url": "http://img.invalid/poster.jpg"},
	}}}
	art, err := s.AVImage(context.Background(), p, "javdb", "poster_url", 0, true)
	if err != nil {
		t.Fatal(err)
	}
	img := decodeJPEGFile(t, s.AVImagePath(art.ID))
	if img.Bounds().Dx() != 600 || img.Bounds().Dy() != 900 {
		t.Fatalf("竖版海报尺寸错误：%v", img.Bounds())
	}
	// 原图从左到右为红、绿、蓝三等份，靠右裁剪应只保留绿色和蓝色。
	assertNamedEdgeColor(t, img, 10, 450, "green")
	assertNamedEdgeColor(t, img, 590, 450, "blue")
}

func TestAVMediaTrailer(t *testing.T) {
	if _, e := exec.LookPath("ffprobe"); e != nil {
		t.Skip("需要 ffprobe")
	}
	if _, e := exec.LookPath("ffmpeg"); e != nil {
		t.Skip("需要 ffmpeg")
	}
	source := filepath.Join(t.TempDir(), "clip.mp4")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=s=64x48:r=2:d=1", "-c:v", "mpeg4", source).CombinedOutput(); err != nil {
		t.Fatalf("测试视频生成失败 %s %v", out, err)
	}
	data, _ := os.ReadFile(source)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host != "cdn.invalid" {
			t.Error("请求未走代理")
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		w.Write(data)
	}))
	defer proxy.Close()
	s := NewScraperService(nil, "", "", t.TempDir(), "", time.Second)
	s.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{Network: models.AVNetwork{Enabled: true, Proxy: proxy.URL}}}
	p := models.AVProfile{History: []models.AVSnapshot{{Site: "javdb", Result: "成功", Fields: map[string]string{"trailer_url": "http://cdn.invalid/trailer.mp4?token=secret"}}}}
	clip, e := s.AVImage(context.Background(), p, "javdb", "trailer_url", 0, false)
	if e != nil || clip.Kind != "trailer" || clip.Width != 64 || clip.Height != 48 {
		t.Fatal(clip, e)
	}
	proxy.Close()
	path := s.AVMediaPath(clip.ID, clip.Kind)
	saved, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, saved) || !strings.HasSuffix(path, ".mp4") {
		t.Fatal("离线缓存不可读", err)
	}
}
