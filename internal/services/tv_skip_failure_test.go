package services

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"

	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
)

// 模拟真实网盘标签的登录探针和清单请求，覆盖浏览器响应观察、分析和数据库结算。
func skipFailureClient(t *testing.T, status int, body string) *cloud.Client {
	t.Helper()
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	mux.HandleFunc("/json/version", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) })
	mux.HandleFunc("/json/list", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]cloud.Target{{ID: "test", Type: "page", URL: cloud.PanPageURL, WebSocketDebuggerURL: "ws" + strings.TrimPrefix(server.URL, "http") + "/cdp"}})
	})
	mux.HandleFunc("/cdp", func(w http.ResponseWriter, r *http.Request) {
		c, e := websocket.Accept(w, r, nil)
		if e != nil {
			return
		}
		defer c.CloseNow()
		ctx := r.Context()
		var req struct {
			ID     int
			Params struct{ Expression string }
		}
		for wsjson.Read(ctx, c, &req) == nil {
			expr := req.Params.Expression
			code := 0
			var v any
			switch {
			case strings.Contains(expr, "ac=nav"):
				v = map[string]any{"url": cloud.PanPageURL, "userId": "123", "loggedIn": true, "lixianKey": true, "download": true}
			case strings.Contains(expr, ".m3u8"), strings.Contains(expr, "downurl"):
				code = status
				v = map[string]any{"status": status, "data": []byte(body), "error": "https://example.invalid/?token=PRIVATE"}
			default:
				v = true
			}
			if strings.Contains(expr, "globalThis.fetch") {
				v = map[string]any{"value": v, "status": code}
			}
			if wsjson.Write(ctx, c, map[string]any{"id": req.ID, "result": map[string]any{"result": map[string]any{"value": v}}}) != nil {
				return
			}
		}
	})
	return cloud.NewClient(server.URL, "")
}

func TestTVSkipFailureIsolation(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("未安装 ffmpeg")
	}
	db := avTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	repo := repository.NewVideoRepository(db)
	series, user := uuid.New(), uuid.New()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'test','skip@x','')", user)
	check(err)
	check(repo.CreateSeries(ctx, repository.SeriesInfo{ID: series, Title: "测试雨天"}))
	// 即使后台连续异常阈值为一次，单集媒体错误也不能使下载进入全局冷却。
	_, err = db.Exec(ctx, `UPDATE cloud_guard SET config=jsonb_set(config,'{failures}','1')`)
	check(err)
	statuses := []int{401, 403, 503, 429}
	for i := 1; i <= len(statuses); i++ {
		check(repo.SaveEpisode(ctx, user, series, repository.EpisodeInput{Season: 1, Number: i}, &cloud.DriveFile{Account: "123", ID: strconv.Itoa(300 + i), Name: "PRIVATE.mp4", Pick: "PRIVATE"}))
	}
	check(repo.ChangeTVSkip(ctx, series, repository.TVSkipChange{Season: 1, Action: "enable"}))
	for i, status := range statuses {
		_, err = db.Exec(ctx, "UPDATE tv_skip_guard SET last_end=NULL")
		check(err)
		client := skipFailureClient(t, status, "PRIVATE")
		client.Guard = repo.CloudGuard()
		err = processTVSkip(ctx, repo, cloud.NewDrive(client), "")
		if err == nil {
			t.Fatal("缺少分析失败记录", status)
		}
		state, e := client.Guard.State(ctx)
		check(e)
		guard, e := repo.TVSkipGuard(ctx)
		check(e)
		season, e := repo.TVSkipStatus(ctx, series, 1)
		check(e)
		ep := season.Items[i]
		if state.Reserved != 0 || guard.Reserved != 0 || len(state.Active) != 0 {
			t.Fatal("未释放租约", state, guard)
		}
		var buf bytes.Buffer
		logTVSkipError(slog.New(slog.NewJSONHandler(&buf, nil)), err)
		var record map[string]any
		if json.Unmarshal(buf.Bytes(), &record) != nil || record["series"] != "测试雨天" || record["season"] != float64(1) ||
			record["episode"] != float64(i+1) || record["http_status"] != float64(status) || record["stage"] != "读取 115 转码清单" ||
			record["time"] == nil || record["reason"] == nil || strings.Contains(buf.String(), "PRIVATE") || strings.Contains(buf.String(), "https://") {
			t.Fatal("分析日志未脱敏或缺少诊断字段", buf.String())
		}
		if status == 429 {
			if record["pause_scope"] != "115 后台" || !strings.Contains(state.Risk, "429") || !strings.Contains(guard.Risk, "429") || ep.Status != "queued" {
				t.Fatal("限流未正确触发保护", state, guard, ep)
			}
			// 同一个拒绝码附带明确的安全验证时仍需阻止后台访问。
			check(client.Guard.Resume(ctx, state.RiskID))
			check(repo.ResumeTVSkip(ctx, guard.RiskID))
			_, e = db.Exec(ctx, "UPDATE tv_skip_guard SET last_end=NULL")
			check(e)
			warning := skipFailureClient(t, 403, "请完成安全验证 PRIVATE")
			warning.Guard = repo.CloudGuard()
			failure := processTVSkip(ctx, repo, cloud.NewDrive(warning), "")
			current, e := warning.Guard.State(ctx)
			check(e)
			if failure == nil || !strings.Contains(current.Risk, "验证") || strings.Contains(failure.Error(), "PRIVATE") {
				t.Fatal("遗漏安全验证", current.Risk, failure)
			}
			continue
		}
		if record["pause_scope"] != "单集" || state.Failures != 0 || state.Risk != "" || guard.Risk != "" || ep.Status != "failed" || !client.Guard.Allowed(ctx) {
			t.Fatal("单集失败影响后台", status, state.Risk, guard.Risk, ep)
		}
		if !strings.Contains(ep.Error, strconv.Itoa(status)) || strings.Contains(ep.Error, "PRIVATE") {
			t.Fatal("单集诊断有误", ep.Error)
		}
		l, e := client.Guard.Acquire(ctx, "原文件读取", 1)
		check(e)
		check(l.End(0))
	}
}

func TestGuardedDownloadFailureLog(t *testing.T) {
	db := avTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := skipFailureClient(t, 403, "PRIVATE")
	client.Guard = repository.NewVideoRepository(db).CloudGuard()
	var buf bytes.Buffer
	repo := &fakeCloudRepo{}
	svc := &CloudDownloadService{client: client, repo: repo, downloadDir: t.TempDir(), logger: slog.New(slog.NewJSONHandler(&buf, nil))}
	task := models.CloudDownloadTask{ID: 3293, CloudUserID: "123", CloudFileID: "456", RetryCount: 1}
	size := int64(2000)
	err := svc.guardedDownload(ctx, task, "PRIVATE", localDownloadTarget{name: "PRIVATE.mp4", size: &size}, uuid.New())
	if err != nil || len(repo.statuses) == 0 || repo.statuses[len(repo.statuses)-1] != "blocked" {
		t.Fatal(err, repo.statuses)
	}
	var record map[string]any
	if json.Unmarshal(buf.Bytes(), &record) != nil || record["task_id"] != float64(3293) || record["http_status"] != float64(403) ||
		record["stage"] != "获取原文件地址" || record["pause_scope"] != "115 后台" || record["reason"] == nil ||
		record["time"] == nil || strings.Contains(buf.String(), "PRIVATE") || strings.Contains(buf.String(), "https://") {
		t.Fatal("缺少脱敏下载诊断或字段不完整", buf.String())
	}
}

func TestTVSkipTimeoutDoesNotPause(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("未安装 ffmpeg")
	}
	src := &guardedSkipSource{onPlaylist: func(context.Context) error { return context.DeadlineExceeded }}
	result := analyzeTVSkip(context.Background(), src, repository.TVSkipJob{}, "")
	if result.Risk != "" || result.HTTPStatus != 0 || !strings.Contains(result.Failure, "超时") {
		t.Fatal(result.Failure, result.Risk)
	}
}
