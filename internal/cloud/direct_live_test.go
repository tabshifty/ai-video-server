package cloud

import (
	"context"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestDirectLive(t *testing.T) {
	base := os.Getenv("DRIVE_TEST_CDP")
	if base == "" {
		t.Skip("仅在指定测试浏览器时读取转码视频")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	d := NewDrive(NewClient(base, ""))
	page, err := d.Browse(ctx, uuid.New(), "0", "mp4", 1)
	if err != nil {
		t.Fatal("无法浏览")
	}
	client := http.Client{Transport: &http.Transport{}, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, f := range page.Items {
		if !f.Valid() || f.Size < 100000000 {
			continue
		}
		p, err := d.Direct(ctx, f, "")
		if err != nil {
			t.Fatal("直连清单不可用")
		}
		for _, idx := range []int{0, len(p.Parts) / 2} {
			req, _ := http.NewRequestWithContext(ctx, "GET", p.Parts[idx], nil)
			req.Header.Set("User-Agent", p.Agent)
			req.Header.Set("Accept-Encoding", "identity")
			res, err := client.Do(req)
			if err != nil {
				t.Fatal("连接失败")
			}
			b, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
			res.Body.Close()
			_, bad := mismatchedAudioClock(b)
			t.Log("分片", idx, res.StatusCode, res.ContentLength, len(b), "需音频校正", bad)
			if err != nil || res.StatusCode != 200 || int64(len(b)) != res.ContentLength || len(b) < 188 || len(b)%188 != 0 || b[0] != 0x47 {
				t.Fatal("无效分片")
			}
			next, err := d.Direct(ctx, f, p.Quality)
			if err != nil || next.Text != p.Text {
				t.Fatal("刷新后清单不一致")
			}
			p = next
		}
		return
	}
	t.Fatal("缺少样片")
}
