package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"

	"video-server/internal/cloud"
	"video-server/internal/cloudguard"
	"video-server/internal/middleware"
	"video-server/internal/repository"
	"video-server/internal/services"
)

type guardTransport func(*http.Request) (*http.Response, error)

func (f guardTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCloudGuardAdmin(t *testing.T) {
	db := tvHTTPTestPool(t)
	cipher, err := services.NewPasswordVaultCipher("测试密钥")
	if err != nil {
		t.Fatal(err)
	}
	a := &API{repo: repository.NewVideoRepository(db), passwordVaultCipher: cipher}
	client := cloud.NewClient("", "")
	client.Guard = a.repo.CloudGuard()
	a.drive = cloud.NewDrive(client)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("auth_role", c.GetHeader("Role")) }, middleware.AdminRequired())
	r.GET("/guard", a.cloudGuard)
	r.POST("/guard", a.setCloudGuard)
	r.POST("/batch", func(c *gin.Context) {
		if a.confirmLocalBatch(c, nil, []cloud.DriveFile{{Size: 4e9}, {Size: 2e9}}) {
			ok(c, gin.H{})
		}
	})
	token := "123456:abcdefghijklmnopqrstuvwxyz"
	call := func(path, role string, body any, header string, want int) json.RawMessage {
		t.Helper()
		method := "GET"
		if body != nil {
			method = "POST"
		}
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		req.Header.Set("Role", role)
		req.Header.Set("X-Cloud-Batch-Confirm", header)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var out struct {
			Code int
			Data json.RawMessage
		}
		if json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Code != want || strings.Contains(rec.Body.String(), token) {
			t.Fatal(path, want, rec.Body.String())
		}
		if path == "/batch" && want == 409 && (!strings.Contains(rec.Body.String(), "115 浏览器") || strings.Contains(rec.Body.String(), "仍受后台流量预算限制")) {
			t.Fatal("批量下载提示未说明浏览器接管", rec.Body.String())
		}
		return out.Data
	}
	call("/guard", "viewer", nil, "", 403)
	var st cloudguard.State
	if err = json.Unmarshal(call("/guard", "admin", nil, "", 0), &st); err != nil {
		t.Fatal(err)
	}
	call("/guard", "admin", gin.H{"action": "save", "config": gin.H{"enabled": false}}, "", 1)
	st.Config.Telegram = true
	call("/guard", "admin", gin.H{"action": "save", "config": st.Config, "bot_token": token, "chat_id": "-1001"}, "", 0)
	var p struct {
		Ticket string `json:"cloud_batch_confirmation"`
	}
	if err = json.Unmarshal(call("/batch", "admin", true, "", 409), &p); err != nil || p.Ticket == "" {
		t.Fatal(err)
	}
	call("/batch", "admin", true, p.Ticket, 0)
	ctx := context.Background()
	if err = client.Guard.Report(ctx, cloudguard.RateLimited); err != nil {
		t.Fatal(err)
	}
	sent := 0
	mock := &http.Client{Transport: guardTransport(func(r *http.Request) (*http.Response, error) {
		sent++
		if r.URL.Host != "api.telegram.org" || r.PostFormValue("chat_id") != "-1001" || r.PostFormValue("text") == "" {
			t.Fatal("通知载荷错误")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})}
	for i := 0; i < 2; i++ {
		if err = client.Guard.Notify(ctx, cipher, mock); err != nil {
			t.Fatal(err)
		}
	}
	if sent != 1 {
		t.Fatal(sent)
	}
	if err = json.Unmarshal(call("/guard", "admin", nil, "", 0), &st); err != nil || !st.HasBot || st.Delivery != "已发送" {
		t.Fatal(err, st)
	}
	call("/guard", "admin", gin.H{"action": "resume", "risk_id": st.RiskID}, "", 0)
	call("/guard", "admin", gin.H{"action": "resume", "risk_id": st.RiskID}, "", 409)
}

// 模拟浏览器与分片，不允许触及真实账号。风险、人工暂停和额度用尽叠加时仍能播放。
func TestCloudGuardPlaybackBypass(t *testing.T) {
	db := tvHTTPTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := db.Exec(ctx, "UPDATE cloud_guard SET paused=true,used_bytes=20000000000,risk_id=gen_random_uuid(),risk='安全验证'"); err != nil {
		t.Fatal(err)
	}
	var probes, identity atomic.Int32
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()
	mux.HandleFunc("/json/version", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) })
	mux.HandleFunc("/json/list", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]cloud.Target{{ID: "tab", Type: "page", URL: cloud.PanPageURL, WebSocketDebuggerURL: "ws" + strings.TrimPrefix(server.URL, "http") + "/cdp"}})
	})
	mux.HandleFunc("/cdp", func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		var req struct {
			ID     int
			Method string
			Params struct{ Expression string }
		}
		for wsjson.Read(ctx, conn, &req) == nil {
			var value any
			expr := req.Params.Expression
			switch {
			case req.Method == "Network.getCookies":
				if wsjson.Write(ctx, conn, gin.H{"id": req.ID, "result": gin.H{"cookies": []int{int(identity.Load())}}}) != nil {
					return
				}
				continue
			case strings.Contains(expr, "ac=nav"):
				probes.Add(1)
				value = gin.H{"url": cloud.PanPageURL, "userId": "123", "loggedIn": true, "lixianKey": true, "download": true}
			case strings.Contains(expr, "USER_ID"):
				value = "123"
			case strings.Contains(expr, "secret.m3u8"):
				value = gin.H{"data": []byte("#EXTM3U\n#EXT-X-STREAM-INF:RESOLUTION=1280x720\nhigh.m3u8")}
			case strings.Contains(expr, "high.m3u8"):
				value = gin.H{"data": []byte("#EXTM3U\nclip.ts\n#EXT-X-ENDLIST")}
			case strings.Contains(expr, "clip.ts"):
				value = gin.H{"data": bytes.Repeat([]byte{0x47}, 188)}
			}
			if strings.Contains(expr, "globalThis.fetch") {
				value = gin.H{"value": value, "status": 0}
			}
			if wsjson.Write(ctx, conn, gin.H{"id": req.ID, "result": gin.H{"result": gin.H{"value": value}}}) != nil {
				return
			}
		}
	})
	client := cloud.NewClient(server.URL, "")
	client.Guard = cloudguard.New(db)
	d := cloud.NewDrive(client)
	for i := 0; i < 3; i++ {
		if i == 2 {
			identity.Add(1)
		}
		_, data, err := d.ReadPlayback(ctx, cloud.DriveFile{Account: "123", ID: "9", Pick: "secret", Name: "movie.mp4"}, 0, "")
		if err != nil || len(data) != 188 {
			t.Fatal(i, err, len(data))
		}
	}
	st, err := client.Guard.State(ctx)
	if err != nil || st.Used != 20e9 || st.Reserved != 0 || probes.Load() != 2 || client.Guard.Allowed(ctx) {
		t.Fatal(st, err, probes.Load())
	}
}
