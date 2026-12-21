package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"video-server/internal/cloud"
)

func TestCloudPlaybackLive(t *testing.T) {
	base := os.Getenv("DRIVE_TEST_CDP")
	if base == "" {
		t.Skip("仅在指定浏览器时校验播放代理")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	d := cloud.NewDrive(cloud.NewClient(base, ""))
	a := API{drive: d}
	page, err := d.Browse(ctx, uuid.New(), "0", "mp4", 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range page.Items {
		if !f.Valid() || f.Size < 100000000 {
			continue
		}
		response := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(response)
		c.Request = httptest.NewRequest("GET", "/qualities.json", nil).WithContext(ctx)
		a.cloudQualities(c, f)
		var menu struct{ Data []cloud.Quality }
		if json.Unmarshal(response.Body.Bytes(), &menu) != nil || len(menu.Data) < 2 || menu.Data[len(menu.Data)-1].ID != "original" {
			t.Fatal("原画探测或在线档位失败")
		}
		list := menu.Data[:len(menu.Data)-1]
		request := func(method, r string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(method, "/original", nil).WithContext(ctx)
			if r != "" {
				c.Request.Header.Set("Range", r)
			}
			a.cloudOriginal(c, f)
			c.Writer.WriteHeaderNow()
			return w
		}
		if w := request("HEAD", ""); w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("Content-Length") != fmt.Sprint(f.Size) {
			t.Fatal("原画头部失败", w.Code)
		}
		if w := request("GET", "bytes=0-4095"); w.Code != 206 || w.Body.Len() != 4096 || !strings.Contains(w.Body.String(), "ftyp") {
			t.Fatal("原画头部格式失败", w.Code)
		}
		if w := request("GET", fmt.Sprintf("bytes=%d-%d", f.Size/2, f.Size/2+8388611)); w.Code != 206 || w.Body.Len() != 8388612 {
			t.Fatal("跨块读取失败", w.Code, w.Body.Len())
		}
		if w := request("GET", "bytes=-4096"); w.Code != 206 || w.Body.Len() != 4096 {
			t.Fatal("后缀范围失败")
		}
		if w := request("GET", fmt.Sprintf("bytes=%d-", f.Size)); w.Code != 416 {
			t.Fatal("越界范围失败")
		}
		p, _, err := d.ReadPlayback(ctx, f, -1, "")
		if err != nil || list[0].ID != "" && !strings.Contains(p.Text, "0.ts?quality="+list[0].ID) {
			t.Fatal("默认清单失败")
		}
		_, b, err := d.ReadPlayback(ctx, f, 0, list[0].ID)
		if err != nil || len(b) < 188 {
			t.Fatal("定档取片失败")
		}
		t.Log("原画及在线档位验证通过", len(list), list[0].Label)
		return
	}
	t.Fatal("缺少样本")
}
