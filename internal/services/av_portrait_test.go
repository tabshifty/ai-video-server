package services

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"video-server/internal/models"
)

func TestAVPortraitRect(t *testing.T) {
	for _, tc := range []struct {
		name             string
		w, h, edge, want int
	}{
		{"标准封套", 800, 538, 421, 421},
		{"宽封套", 800, 438, 419, 419},
		{"高清封套", 2184, 1466, 1148, 1148},
		{"偏移书脊", 800, 538, 432, 432},
		{"标准封套无明显边缘", 800, 538, 0, 420},
		{"普通宽图", 800, 450, 0, 500},
		{"方图", 900, 900, 0, 300},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := image.NewRGBA(image.Rect(0, 0, tc.w, tc.h))
			if tc.edge != 0 {
				draw.Draw(img, image.Rect(tc.edge, 0, tc.w, tc.h), image.NewUniform(color.RGBA{190, 90, 90, 255}), image.Point{}, draw.Src)
				// 局部装饰线不能盖过贯穿全高的书脊。
				draw.Draw(img, image.Rect(tc.edge+6, 0, tc.edge+9, tc.h/3), image.White, image.Point{}, draw.Src)
			}
			if got := avPortraitRect(img); got != image.Rect(tc.want, 0, tc.w, tc.h) {
				t.Fatal(got)
			}
		})
	}
}

func TestAVProfileMediaPair(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 800, 538))
	draw.Draw(img, image.Rect(421, 0, 800, 538), image.White, image.Point{}, draw.Src)
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Write(encoded.Bytes())
	}))
	defer proxy.Close()
	s := NewScraperService(nil, "", "", t.TempDir(), "", time.Second)
	s.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{Network: models.AVNetwork{Enabled: true, Proxy: proxy.URL}}}
	p := models.AVProfile{History: []models.AVSnapshot{{Site: "javdb", Result: "成功", Fields: map[string]string{"poster_url": "http://img.invalid/jacket.jpg"}}}}
	cache := func() []models.AVArtwork {
		arts, err := s.AVProfileMedia(context.Background(), p, "javdb", "poster_url", 0, true, "")
		if err != nil {
			t.Fatal(err)
		}
		return arts
	}
	arts := cache()
	if len(arts) != 2 || requests.Load() != 1 || arts[0].Kind != "cover" || arts[1].Kind != "poster" || arts[1].OriginalID != arts[0].ID.String() {
		t.Fatal("同一次请求应缓存配套横竖两版", arts)
	}
	for i, size := range []image.Point{{800, 538}, {379, 538}} {
		if got := decodeJPEGFile(t, s.AVImagePath(arts[i].ID)).Bounds().Size(); got != size {
			t.Fatal(got)
		}
	}
	p.Artwork = arts[:1]
	if extra := cache(); len(extra) != 1 || extra[0].OriginalID != arts[0].ID.String() {
		t.Fatal("已有横图只应补竖图", extra)
	}
	p.Artwork = arts
	if extra := cache(); len(extra) != 0 {
		t.Fatal("完整配对不应重复保存", extra)
	}
	// 自动刮削或历史资料只有本地横版时，首次读取派生竖图，无需回源。
	proxy.Close()
	var group sync.WaitGroup
	var paths [4]string
	for i := range paths {
		group.Add(1)
		go func() {
			defer group.Done()
			path, err := s.AVPortraitPath(context.Background(), arts[0].ID)
			if err != nil {
				t.Error(err)
				return
			}
			paths[i] = path
		}()
	}
	group.Wait()
	for _, path := range paths {
		if path == "" || path != paths[0] {
			t.Fatal("并发请求未命中相同缓存", paths)
		}
	}
	if got := decodeJPEGFile(t, paths[0]).Bounds().Size(); got != image.Pt(379, 538) {
		t.Fatal(got)
	}
	if got := decodeJPEGFile(t, s.AVImagePath(arts[0].ID)).Bounds().Size(); got != image.Pt(800, 538) {
		t.Fatal("横图被覆盖", got)
	}
}
