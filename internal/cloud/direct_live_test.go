package cloud

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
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
		if len(p.Parts) == 0 {
			if !strings.Contains(p.Text, "#EXT-X-MEDIA:TYPE=AUDIO") {
				t.Fatal("主清单缺少独立音轨")
			}
			for _, track := range []string{"video", "a1"} {
				leaf, err := d.DirectTrack(ctx, f, p.Quality, track)
				if err != nil || len(leaf.Parts) == 0 {
					t.Fatal("直连子清单不可用", track)
				}
				checkLiveParts(t, ctx, d, f, &client, leaf, track)
			}
		} else {
			checkLiveParts(t, ctx, d, f, &client, p, "")
		}
		return
	}
	t.Fatal("缺少样片")
}

func checkLiveParts(t *testing.T, ctx context.Context, d *Drive, f DriveFile, client *http.Client, p DirectPlaylist, track string) {
	t.Helper()
	for _, idx := range []int{0, len(p.Parts) / 2} {
		req, _ := http.NewRequestWithContext(ctx, "GET", p.Parts[idx], nil)
		req.Header.Set("User-Agent", p.Agent)
		req.Header.Set("Accept-Encoding", "identity")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal("连接失败")
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, maxSegmentBytes+1))
		res.Body.Close()
		_, bad := mismatchedAudioClock(b)
		t.Log("分片", idx, res.StatusCode, res.ContentLength, len(b), "需音频校正", bad)
		if err != nil || res.StatusCode != 200 || int64(len(b)) != res.ContentLength || len(b) > maxSegmentBytes || len(b) < 188 || len(b)%188 != 0 || b[0] != 0x47 {
			t.Fatal("无效分片")
		}
		next, err := d.DirectTrack(ctx, f, p.Quality, track)
		if err != nil || next.Text != p.Text || len(next.Parts) != len(p.Parts) {
			t.Fatal("刷新后清单不一致")
		}
		p = next
	}
}
