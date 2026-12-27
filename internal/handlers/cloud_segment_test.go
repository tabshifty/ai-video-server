package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"

	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
)

// 用本地浏览器协议桩覆盖取片、刷新、错误记录和客户端看到的响应。
func TestCloudSegmentFailure(t *testing.T) {
	for _, tc := range []struct {
		name           string
		result         gin.H
		attempts       int32
		marker, reason string
	}{
		{"明确超限", gin.H{"oversize": 40000000}, 1, "segment_too_large", "40000000 字节"},
		{"流式超限", gin.H{"oversize": 33554433, "atLeast": true}, 1, "segment_too_large", "至少 33554433 字节"},
		{"上游暂不可用", gin.H{"status": 503}, 2, "", "上游返回 HTTP 503"},
		{"非媒体响应", gin.H{"data": []byte("token=secret")}, 2, "", "12 字节"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reads, masters atomic.Int32
			var recovered atomic.Bool
			videoID, user := uuid.New(), uuid.New()
			var repo *repository.VideoRepository
			if tc.result["status"] == 503 && os.Getenv("CLOUD_VIDEO_TEST_DATABASE_URL") != "" {
				db := adminMediaTestDB(t)
				if _, err := db.Exec(context.Background(), "INSERT INTO videos(id,title,type,status) VALUES($1,'取流恢复样本','movie','ready')", videoID); err != nil {
					t.Fatal(err)
				}
				repo = repository.NewVideoRepository(db)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			mux := http.NewServeMux()
			server := httptest.NewServer(mux)
			defer server.Close()
			mux.HandleFunc("/json/version", func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"Browser":"115Browser"}`))
			})
			mux.HandleFunc("/json/list", func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode([]cloud.Target{{Type: "page", URL: cloud.PanPageURL, WebSocketDebuggerURL: "ws" + strings.TrimPrefix(server.URL, "http") + "/page"}})
			})
			mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
				conn, err := websocket.Accept(w, r, nil)
				if err != nil {
					return
				}
				defer conn.CloseNow()
				var req struct {
					ID     int
					Params struct{ Expression string }
				}
				for wsjson.Read(ctx, conn, &req) == nil {
					var value gin.H
					switch expr := req.Params.Expression; {
					case strings.Contains(expr, "secret.m3u8"):
						masters.Add(1)
						value = gin.H{"data": []byte("#EXTM3U\n#EXT-X-STREAM-INF:RESOLUTION=3840x1608\nhigh.m3u8")}
					case strings.Contains(expr, "high.m3u8"):
						value = gin.H{"data": []byte("#EXTM3U\n" + strings.Repeat("clip.ts?token=secret\n", 16))}
					case strings.Contains(expr, "clip.ts"):
						reads.Add(1)
						value = tc.result
						if recovered.Load() {
							value = gin.H{"data": bytes.Repeat([]byte{0x47}, 188)}
						}
					default:
						value = gin.H{"url": cloud.PanPageURL, "userId": "123", "loggedIn": true, "lixianKey": true, "download": true}
					}
					if wsjson.Write(ctx, conn, gin.H{"id": req.ID, "result": gin.H{"result": gin.H{"value": value}}}) != nil {
						return
					}
				}
			})
			var log bytes.Buffer
			api := &API{repo: repo, drive: cloud.NewDrive(cloud.NewClient(server.URL, "")), logger: slog.New(slog.NewJSONHandler(&log, nil))}
			read := func() *httptest.ResponseRecorder {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest("GET", "/cloud/15.ts?token=secret", nil).WithContext(ctx)
				c.Params = gin.Params{{Key: "id", Value: videoID.String()}, {Key: "part", Value: "15.ts"}}
				c.Set("auth_user_id", user)
				api.drivePart(c, cloud.DriveFile{ID: "7", Account: "123", Pick: "secret", Name: "movie.mp4"})
				c.Writer.WriteHeaderNow()
				return rec
			}
			rec := read()
			if rec.Code != 502 || rec.Header().Get("X-Cloud-Error") != tc.marker || reads.Load() != tc.attempts || masters.Load() != tc.attempts {
				t.Errorf("状态 %d，标记 %q，取片 %d，清单 %d", rec.Code, rec.Header().Get("X-Cloud-Error"), reads.Load(), masters.Load())
			}
			for _, want := range []string{"CLOUD_SEGMENT", "15.ts", "1608P", tc.reason} {
				if !strings.Contains(log.String(), want) || strings.Contains(log.String(), "secret") {
					t.Fatalf("诊断缺少 %q 或含敏感参数，%s", want, log.String())
				}
			}
			if tc.result["status"] == 503 {
				recovered.Store(true)
				if res := read(); res.Code != 200 || res.Body.Len() != 188 || res.Header().Get("X-Cloud-Error") != "" {
					t.Fatal("恢复后同片同分片应可返回媒体数据")
				}
				if repo != nil {
					rows, err := repo.PlaybackErrors(ctx, models.PlaybackErrorFilter{Video: videoID.String(), Entry: "cloud"}, 10)
					if err != nil || len(rows) != 1 || rows[0].HTTPStatus != 502 || rows[0].Code != "CLOUD_SEGMENT" || !strings.Contains(rows[0].Cause, tc.reason) || strings.Contains(rows[0].Cause, "secret") {
						t.Fatalf("同片取流故障应仅保留一条脱敏历史记录，条数 %d，错误 %v", len(rows), err)
					}
				}
			}
		})
	}
}
