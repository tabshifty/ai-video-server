package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"nhooyr.io/websocket"

	"video-server/internal/cloud"
	"video-server/internal/middleware"
	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/services"
)

// 仅模拟浏览器返回值，复用 115 账号校验、分享确认、下载任务和配集的实际调用链。
func tvImportBrowser(t *testing.T, writes *atomic.Int32) *cloud.Drive {
	const account = "17"
	sha := strings.Repeat("b", 40)
	shared := gin.H{"id": "91", "parent": "90", "name": "S02E09.mkv", "size": 300, "pick": "pc91", "sha": sha}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/json/version":
			_ = json.NewEncoder(w).Encode(gin.H{"Browser": "115Browser"})
		case "/json/list":
			_ = json.NewEncoder(w).Encode([]cloud.Target{{Type: "page", URL: cloud.PanPageURL, WebSocketDebuggerURL: "ws://" + r.Host + "/page"}})
		case "/page":
			socket, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer socket.Close(websocket.StatusNormalClosure, "")
			ctx, cancel := context.WithTimeout(r.Context(), time.Second*6)
			defer cancel()
			for {
				_, data, err := socket.Read(ctx)
				if err != nil {
					return
				}
				var req struct {
					ID     int
					Params struct{ Expression string }
				}
				if json.Unmarshal(data, &req) != nil {
					return
				}
				has := func(s string) bool { return strings.Contains(req.Params.Expression, s) }
				var out any
				page := func(items ...gin.H) gin.H { return gin.H{"items": items, "total": len(items)} }
				switch {
				case has("USER_ID"):
					out = gin.H{"userId": account, "loggedIn": true, "lixianKey": true, "download": true}
				case has("share/snap"):
					out = page(gin.H{"id": "41", "name": "S02E09.mkv", "size": 300, "sha": sha})
				case has("files/add") && has("pid=47"):
					out = gin.H{"id": "90", "name": "独立目录", "folder": true}
				case has("share/receive") && has("file_id=41") && has("cid=90"):
					writes.Add(1)
					// 上游完成转存后客户端收到超时。
					return
				case has("category/get"):
					for _, key := range []string{"80", "81", "91", "100"} {
						if has("cid=" + key) {
							content := map[string]string{"80": "a", "81": "c", "91": "b", "100": "d"}
							out = gin.H{"ok": true, "id": key, "pick": "pc" + key, "sha": strings.Repeat(content[key], 40)}
						}
					}
				case has("video/m3u8/pc80.m3u8"), has("video/m3u8/pc91.m3u8"):
					size := "1920x1080"
					if has("pc91") {
						size = "3840x2160"
					}
					out = gin.H{"data": []byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=4000000,RESOLUTION=" + size + "\nmedia.m3u8\n")}
				case has("cid=47") && has("nf=1"):
					out = page()
				case has("cid=90"):
					out = page()
					if writes.Load() > 0 {
						out = page(shared)
					}
				case has("cid=52"):
					out = page(gin.H{"id": "53", "folder": true, "name": "第二季"})
				case has("cid=53"):
					out = page(gin.H{"id": "81", "parent": "53", "name": "S02E08.mkv", "size": 500, "pick": "pc81"})
				default:
					t.Error("请求了目标以外的目录或未知操作")
					return
				}
				payload, _ := json.Marshal(gin.H{"id": req.ID, "result": gin.H{"result": gin.H{"value": out}}})
				if socket.Write(ctx, websocket.MessageText, payload) != nil {
					return
				}
			}
		}
	}))
	t.Cleanup(server.Close)
	return cloud.NewDrive(cloud.NewClient(server.URL, ""))
}

type tvImportQueue struct {
	fakeBatchCloudDownloadService
	queued []models.CloudDownloadTask
}

func (q *tvImportQueue) EnqueueCommittedTask(task models.CloudDownloadTask) error {
	q.queued = append(q.queued, task)
	return nil
}

func TestTVImportFlow(t *testing.T) {
	db := tvHTTPTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string, args ...any) { t.Helper(); _, err := db.Exec(ctx, q, args...); must(err) }
	owner, series := uuid.New(), uuid.New()
	exec("INSERT INTO users(id,username,email,password_hash) VALUES($1,'admin','tv@tv','secret')", owner)
	var writes atomic.Int32
	queue := &tvImportQueue{}
	api := &API{repo: repository.NewVideoRepository(db), drive: tvImportBrowser(t, &writes), driveTasks: repository.NewCloudDownloadRepository(db), cloudDownload: queue}
	must(api.repo.CreateSeries(ctx, repository.SeriesInfo{ID: series, Title: "乙剧"}))
	batch, err := api.repo.CreateTVBatch(ctx, owner, series, 2)
	must(err)
	original := cloud.DriveFile{ID: "80", Parent: "201", Account: "17", Name: "S02E08.mkv", Pick: "pc80", SeenAt: time.Now()}
	_, err = api.appendTVFiles(ctx, owner, batch, "drive", []repository.TVFile{{File: original}})
	must(err)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("auth_user_id", owner); c.Set("auth_role", c.GetHeader("Role")) })
	admin := router.Group("/admin", middleware.AdminRequired())
	api.registerTVBatches(admin)
	api.registerTVImports(admin)
	call := func(role, path string, in gin.H, want int) {
		t.Helper()
		data, _ := json.Marshal(in)
		req := httptest.NewRequest(http.MethodPost, "/admin/tv/batches/"+batch.String()+"/imports/"+path, bytes.NewReader(data))
		req.Header.Set("Role", role)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var result struct {
			Code int
			Msg  string
		}
		must(json.Unmarshal(rec.Body.Bytes(), &result))
		if result.Code != want || strings.Contains(rec.Body.String(), "abc123") || strings.Contains(rec.Body.String(), "4321") {
			t.Fatalf("响应不符，状态 %d，%s", result.Code, result.Msg)
		}
	}
	target := models.CloudTarget{ID: "47", Account: "17", Path: "示例目录"}
	share := gin.H{"link": "https://115.com/s/abc123", "password": "4321", "target": target, "dir": "0", "page": 1, "item": gin.H{"id": "41", "name": "S02E09.mkv", "size": 300}}
	call("user", "share/list", share, 403)
	share["target"] = models.CloudTarget{ID: "47", Account: "18", Path: "错误账号"}
	call("admin", "share/list", share, 400)
	share["target"] = target
	call("admin", "share/list", share, 0)
	call("admin", "share/receive", share, 1)
	if writes.Load() != 0 {
		t.Fatal("未确认即转存")
	}
	share["confirm"] = true
	share["item"].(gin.H)["size"] = 800
	call("admin", "share/receive", share, 409)
	share["item"].(gin.H)["size"] = 300
	call("admin", "share/receive", share, 0)
	call("admin", "share/receive", share, 409)
	if writes.Load() != 1 {
		t.Fatal("超时后重复写入")
	}
	one := "magnet:?xt=urn:btih:" + strings.Repeat("a", 40)
	two := "magnet:?xt=urn:btih:" + strings.Repeat("b", 40)
	magnets := gin.H{"target": target, "links": []string{one, two, one}, "confirm": true}
	call("admin", "magnets", magnets, 0)
	call("admin", "magnets", magnets, 0)
	jobs, err := api.repo.TVImports(ctx, owner, batch)
	must(err)
	if len(jobs) != 3 || len(queue.queued) != 2 || !queue.queued[0].DriveMagnet() || !queue.queued[1].DriveMagnet() {
		t.Fatalf("重复任务或队列类型不符，任务 %d 条，下载 %d 次", len(jobs), len(queue.queued))
	}
	if jobs[0].State != "waiting" || jobs[0].Note == "" {
		t.Fatal("写入超时未保留核对提示")
	}
	summary, err := json.Marshal(jobs)
	must(err)
	if bytes.Contains(summary, []byte("abc123")) || bytes.Contains(summary, []byte("4321")) || bytes.Contains(summary, []byte(strings.Repeat("b", 40))) {
		t.Fatal("状态泄露分享凭据或取源信息")
	}
	must(api.driveTasks.CompleteMagnet(ctx, jobs[1].TaskID, models.CloudDownloadTask{DeclaredName: "S02E10.mkv", CloudUserID: "17", CloudFileCategory: 1, CloudFileID: "100", CloudParentID: "47", PickCode: "pc100"}))
	must(api.driveTasks.CompleteMagnet(ctx, jobs[2].TaskID, models.CloudDownloadTask{DeclaredName: "乙剧", CloudUserID: "17", CloudFileID: "52", CloudParentID: "47"}))
	exec("UPDATE tv_import_jobs SET next_check=now() WHERE batch_id=$1", batch)
	for range jobs {
		job, e := api.repo.ClaimTVImport(ctx)
		must(e)
		note, again := api.checkTVImport(ctx, job)
		if note != "" || again {
			t.Fatalf("核对失败 %s", note)
		}
		must(api.repo.FinishTVImport(ctx, job, note, again))
	}
	scan, err := api.repo.ClaimTVScan(ctx)
	must(err)
	if scan.Directory != "52" || scan.Auto {
		t.Fatal("扫描目录错误或进入自动发布")
	}
	dirs, files, err := services.ReadTVDirectory(ctx, api.drive, scan, func(int) error { return nil })
	must(err)
	must(api.repo.FinishTVScan(ctx, scan, dirs, files, api.drive.InspectVideo))
	draft, err := api.repo.TVBatch(ctx, owner, batch)
	must(err)
	if len(draft.Rows) != 4 {
		t.Fatal("三种来源未合并")
	}
	detail, err := api.repo.SeriesDetail(ctx, series)
	must(err)
	if len(detail.Episodes) != 0 {
		t.Fatal("未确认先发布")
	}
	var loser repository.TVDecision
	for _, row := range draft.Rows {
		if row.Season != 2 || (row.Conflict != "") != (row.Number == 8) {
			t.Fatal("季或冲突不符")
		}
		if row.Source == "magnet" && row.Number == 8 {
			loser = row.TVDecision
		}
	}
	loser.Ignored = true
	must(api.repo.EditTVBatch(ctx, owner, batch, repository.TVEdits{Revision: draft.Revision, Rows: []repository.TVDecision{loser}}))
	draft, err = api.repo.TVBatch(ctx, owner, batch)
	must(err)
	n, err := api.repo.PublishTVBatch(ctx, owner, batch, draft.Revision, nil, api.drive.InspectVideo)
	must(err)
	if n != 3 || writes.Load() != 1 {
		t.Fatalf("实际发布 %d 集，转存 %d 次", n, writes.Load())
	}
}
