package services

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
)

// 仅在回环地址模拟 115 浏览器的 CDP，真实服务不能参与测试。
func ltxTestCDP(t *testing.T, evaluate func(string) any) *cloud.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/json/version":
			_ = json.NewEncoder(w).Encode(map[string]string{"Browser": "115Browser"})
		case "/json/list":
			_ = json.NewEncoder(w).Encode([]cloud.Target{{Type: "page", URL: cloud.PanPageURL, WebSocketDebuggerURL: "ws://" + r.Host + "/page"}})
		case "/page":
			c, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer c.Close(websocket.StatusNormalClosure, "")
			ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
			defer cancel()
			for {
				var request struct {
					ID     int
					Method string
					Params struct{ Expression string }
				}
				if wsjson.Read(ctx, c, &request) != nil {
					return
				}
				if request.Method != "Runtime.evaluate" {
					t.Error(request.Method)
					return
				}
				v := evaluate(request.Params.Expression)
				if wsjson.Write(ctx, c, map[string]any{"id": request.ID, "result": map[string]any{"result": map[string]any{"value": v}}}) != nil {
					return
				}
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return cloud.NewClient(srv.URL, "")
}

type ltxDriveRun struct {
	ctx       context.Context
	db        *pgxpool.Pool
	r         *repository.VideoRepository
	svc       *CloudDownloadService
	drive     *cloud.Drive
	owner     uuid.UUID
	submitted *atomic.Int32
	media     *atomic.Pointer[[]byte]
}

func newLTXDrive(t *testing.T, protocol string, review bool, filename string) (*ltxDriveRun, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db := avTestDB(t)
	r := repository.NewVideoRepository(db)
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	hash := strings.Repeat("a", 32)
	raw := "ed2k://|file|" + filename + "|8589934592|" + hash + "|/"
	remote := cloud.Task{InfoHash: hash, Name: filename, Size: 8 << 30, Status: "finished", WPPathID: "43", DeleteFileID: "300", FileCategory: 1, PickCode: "key"}
	type item map[string]any
	objects := map[string]item{
		"42":  {"id": "42", "name": "云盘链接", "parent": "0", "folder": true},
		"43":  {"id": "43", "name": "daily-ltx", "parent": "42", "folder": true},
		"300": {"id": "300", "name": remote.Name, "size": remote.Size, "pick": "key", "parent": "43", "duration": 600},
	}
	if protocol == "magnet" {
		hash = strings.Repeat("b", 40)
		raw = "magnet:?xt=urn:btih:" + hash
		remote.InfoHash = hash
		remote.DeleteFileID = "210"
		remote.FileCategory = 0
		remote.PickCode = ""
		remote.Name = "ABC-001"
		objects["210"] = item{"id": "210", "name": remote.Name, "parent": "43", "folder": true}
		objects["220"] = item{"id": "220", "name": "影片", "parent": "210", "folder": true}
		objects["300"]["parent"] = "220"
		objects["301"] = item{"id": "301", "name": "sample.mp4", "parent": "210", "size": 1 << 30, "pick": "sample"}
		objects["302"] = item{"id": "302", "name": "广告.mp4", "parent": "220", "size": 1 << 30, "pick": "ad"}
		objects["304"] = item{"id": "304", "name": "ABC-001.srt", "parent": "220", "size": 500, "pick": "sub"}
		objects["303"] = item{"id": "303", "name": "cover.jpg", "parent": "220", "size": 1000, "pick": "cover"}
	}
	if review {
		objects["310"] = item{"id": "310", "name": "ABC-001-1080p.mkv", "parent": "220", "size": 7 << 30, "pick": "second"}
	}
	var submitted atomic.Int32
	var media atomic.Pointer[[]byte]
	client := ltxTestCDP(t, func(expr string) any {
		switch {
		case strings.Contains(expr, "lixianKey"):
			return item{"url": cloud.PanPageURL, "lixianKey": true, "loggedIn": true, "userId": "99", "download": true}
		case strings.Contains(expr, "get_quota_package_info"):
			return item{"surplus": 100}
		case strings.Contains(expr, "files/index_info"):
			return item{"remain": "100000000000"}
		case strings.Contains(expr, "115.com/api/video/m3u8/key.m3u8"):
			if media.Load() == nil {
				return item{"status": 404}
			}
			return item{"data": []byte("#EXTM3U\n#EXT-X-STREAM-INF:RESOLUTION=640x360,BANDWIDTH=500000\nhttps://115cdn.net/low.m3u8?secret=master\n")}
		case strings.Contains(expr, "115cdn.net/low.m3u8?secret=master"):
			return item{"data": []byte("#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXTINF:0.2,\nclip.ts?secret=private\n#EXT-X-ENDLIST\n")}
		case strings.Contains(expr, "115cdn.net/clip.ts?secret=private"):
			return item{"data": *media.Load()}
		case strings.Contains(expr, "files/get_info?file_id="):
			id := strings.Split(strings.SplitN(expr, "?file_id=", 2)[1], "\"")[0]
			return objects[id]
		case strings.Contains(expr, "webapi.115.com/files?"):
			entries := []item{}
			for _, obj := range objects {
				if strings.Contains(expr, "cid="+obj["parent"].(string)+"\\u0026") {
					entries = append(entries, obj)
				}
			}
			return item{"items": entries, "total": len(entries)}
		case strings.Contains(expr, "ac=task_lists"):
			if submitted.Load() > 0 {
				return []cloud.Task{remote}
			}
			return []cloud.Task{}
		case strings.Contains(expr, "ac=add_task_urls"):
			if !strings.Contains(expr, "'wp_path_id', \"43\"") || !strings.Contains(expr, hash) {
				t.Error("提交目录或链接错误")
			}
			submitted.Add(1)
			return cloud.SubmitResult{State: true}
		default:
			t.Error("未预期的 115 请求", expr)
			return nil
		}
	})
	drive := cloud.NewDrive(client)
	svc := NewCloudDownloadService(repository.NewCloudDownloadRepository(db), client, t.TempDir(), nil, nil)
	owner := uuid.New()
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash,role) VALUES($1,'ltx-test','ltx@test.local','unused','admin')", owner)
	check(err)
	return &ltxDriveRun{ctx, db, r, svc, drive, owner, &submitted, &media}, raw
}

func setupLTXDrive(t *testing.T, protocol string, review bool) *ltxDriveRun {
	t.Helper()
	return setupLTXNamedDrive(t, protocol, review, "ABC-001.mp4")
}

func setupLTXNamedDrive(t *testing.T, protocol string, review bool, filename string) *ltxDriveRun {
	t.Helper()
	run, raw := newLTXDrive(t, protocol, review, filename)
	ctx, r, drive, owner := run.ctx, run.r, run.drive, run.owner
	check := func(err error) { t.Helper(); run.check(t, err) }
	syncLTXFixture(t, r, sampleHeader+"ABC-001,原题,中文,甲乙,2025-01-01,片商,,,4.1,2,"+raw+",,,导演\n")
	target, err := ResolveLTXTarget(ctx, drive, "", false)
	check(err)
	if target.ID != "43" || target.Account != "99" {
		t.Fatal(target)
	}
	check(CheckLTXTarget(ctx, drive, target))
	check(r.SaveLTXTarget(ctx, models.CloudTarget{}, target))
	check(r.CheckLTXLibrary(ctx, RecognizeAVCode))
	check(r.LTXAction(ctx, 1, owner, models.LTXAction{Action: "ingest", Revision: 1}, RecognizeAVCode))

	return run
}

func (run *ltxDriveRun) check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (run *ltxDriveRun) claim(t *testing.T) *repository.LTXWork {
	t.Helper()
	w, e := run.r.ClaimLTX(run.ctx, RecognizeAVCode)
	run.check(t, e)
	if w == nil || w.ID != 1 {
		t.Fatal(w)
	}
	return w
}

func (run *ltxDriveRun) poll(t *testing.T, w *repository.LTXWork, state string) LTXDriveResult {
	t.Helper()
	res, err := run.svc.PollLTX(run.ctx, run.r, run.drive, w.Task, w.Code, 1<<30, w.Lease)
	run.check(t, err)
	if res.State != state || run.submitted.Load() != 1 {
		t.Fatal(res, run.submitted.Load())
	}
	return res
}

func (run *ltxDriveRun) submit(t *testing.T) {
	t.Helper()
	w := run.claim(t)
	res := run.poll(t, w, "downloading")
	run.check(t, run.r.FinishLTX(run.ctx, w, res.State, res.Message))
	_, err := run.db.Exec(run.ctx, "UPDATE ltx_entries SET due=now()")
	run.check(t, err)
}

func (run *ltxDriveRun) entry(t *testing.T) *models.LTXWorkflow {
	t.Helper()
	entries, err := run.r.LTXWorkflows(run.ctx, []int64{1})
	run.check(t, err)
	if entries[1] == nil {
		t.Fatal("资源工作流丢失")
	}
	return entries[1]
}

func (run *ltxDriveRun) checkPublication(t *testing.T, state, fileID string) {
	t.Helper()
	e := run.entry(t)
	if e.State != state || e.VideoID == nil {
		t.Fatal(e)
	}
	actual, err := run.r.CloudSource(run.ctx, *e.VideoID)
	run.check(t, err)
	if actual.ID != fileID || actual.Account != "99" || actual.Pick == "" {
		t.Fatal(actual)
	}
	var videos int
	run.check(t, run.db.QueryRow(run.ctx, "SELECT count(*) FROM videos").Scan(&videos))
	if videos != 1 {
		t.Fatalf("实际生成了 %d 个视频", videos)
	}
}

func TestLTXDrivePublication(t *testing.T) {
	for _, protocol := range []string{"ed2k", "magnet"} {
		t.Run(protocol, func(t *testing.T) {
			run := setupLTXDrive(t, protocol, false)
			run.submit(t)
			w := run.claim(t)
			res := run.poll(t, w, "ready")
			files, err := run.r.LTXDriveFiles(run.ctx, w.Task.ID)
			run.check(t, err)
			if protocol == "ed2k" && len(files) != 1 || protocol == "magnet" && (len(files) != 3 || files[0].Path != "影片/ABC-001.mp4" || files[1].Reason == "" || files[2].Reason == "") {
				t.Fatal(files)
			}
			f, err := VerifyLTXFile(run.ctx, run.r, run.drive, w.Task.ID, res.CandidateID)
			run.check(t, err)
			run.check(t, run.r.PublishLTX(run.ctx, w.ID, w.Lease, uuid.Nil, models.LTXAction{CandidateID: res.CandidateID}, f, RecognizeAVCode))
			run.checkPublication(t, "linked", "300")
		})
	}
}

func TestLTXOriginalDriveName(t *testing.T) {
	for _, protocol := range []string{"ed2k", "magnet"} {
		t.Run(protocol, func(t *testing.T) {
			const filename = "【ABC-001】【JA0.13.0-LTX/D】【6.5G】.mp4"
			run := setupLTXNamedDrive(t, protocol, false, filename)
			run.submit(t)
			w := run.claim(t)
			res := run.poll(t, w, "ready")
			verify := func() cloud.DriveFile {
				t.Helper()
				f, err := VerifyLTXFile(run.ctx, run.r, run.drive, w.Task.ID, res.CandidateID)
				run.check(t, err)
				if f.Name != filename {
					t.Fatalf("原名被改写为 %q", f.Name)
				}
				return f
			}
			f := verify()
			// 即使两个名字的识别结果相同，版本变化也必须拒绝关联。
			_, err := run.db.Exec(run.ctx, "UPDATE cloud_magnet_files SET ltx_file_name=replace(ltx_file_name,'0.13.0','0.14.0') WHERE id=$1", res.CandidateID)
			run.check(t, err)
			if _, err = VerifyLTXFile(run.ctx, run.r, run.drive, w.Task.ID, res.CandidateID); err == nil {
				t.Fatal("仍允许关联原名不同的文件")
			}
			_, err = run.db.Exec(run.ctx, "UPDATE cloud_magnet_files SET ltx_file_name=$1 WHERE id=$2", filename, res.CandidateID)
			run.check(t, err)
			if protocol == "ed2k" {
				// 旧快照只有相对路径，单文件本身就是任务根。
				_, err = run.db.Exec(run.ctx, "UPDATE cloud_magnet_files SET ltx_file_name='' WHERE id=$1", res.CandidateID)
				run.check(t, err)
				f = verify()
			}
			run.check(t, run.r.PublishLTX(run.ctx, w.ID, w.Lease, uuid.Nil, models.LTXAction{CandidateID: res.CandidateID}, f, RecognizeAVCode))
			run.checkPublication(t, "linked", "300")
		})
	}
}

func TestLTXBackgroundCompletion(t *testing.T) {
	for _, protocol := range []string{"ed2k", "magnet"} {
		t.Run(protocol, func(t *testing.T) {
			run := setupLTXDrive(t, protocol, false)
			run.submit(t)
			before := run.entry(t)
			_, err := run.db.Exec(run.ctx, `UPDATE cloud_download_tasks SET started_at=now()-interval '25 minutes',progress_percent=99;
 UPDATE ltx_settings SET concurrency=1,next_submit=now();
 INSERT INTO ltx_resources(code) VALUES('XYZ-002');
 INSERT INTO ltx_links(resource_id,protocol,info_hash,raw_url,file_name)
 SELECT id,'ed2k',md5(code),'ed2k://|file|'||code||'.mp4|1234567890|'||md5(code)||'|/',code||'.mp4'
 FROM ltx_resources WHERE code='XYZ-002'`)
			run.check(t, err)
			run.r = repository.NewVideoRepository(run.db)
			run.check(t, run.r.CheckLTXLibrary(run.ctx, RecognizeAVCode))
			run.check(t, run.r.LTXAction(run.ctx, 2, run.owner, models.LTXAction{Action: "ingest", Revision: 1}, RecognizeAVCode))
			next, err := run.r.ClaimLTX(run.ctx, RecognizeAVCode)
			run.check(t, err)
			if next == nil || next.Code != "XYZ-002" || !run.entry(t).BackgroundWait {
				t.Fatal("手动任务等待过久没有让位")
			}
			// 新任务仍占用唯一的前台名额时，旧任务可以独立完成选片和发布。
			late := run.claim(t)
			if late.Task.ID != *before.TaskID || !late.BackgroundWait {
				t.Fatal("后台查询未复用原云下载任务")
			}
			run.check(t, run.svc.handleLTXWork(run.ctx, run.r, run.drive, late))
			run.checkPublication(t, "linked", "300")
			if after := run.entry(t); after.BackgroundWait || len(after.Attempts) != 1 || run.submitted.Load() != 1 {
				t.Fatal("迟到完成后仍显示后台等待或重复提交")
			}
		})
	}
}

func TestLTXDriveManualReview(t *testing.T) {
	run := setupLTXDrive(t, "magnet", true)
	ctx, r := run.ctx, run.r
	run.submit(t)
	review := func() (*models.LTXWorkflow, uuid.UUID) {
		t.Helper()
		w := run.claim(t)
		res := run.poll(t, w, "review")
		if res.CandidateID != uuid.Nil {
			t.Fatal("大小接近的两个版本不应自动选片")
		}
		run.check(t, r.FinishLTX(ctx, w, res.State, res.Message))
		entry := run.entry(t)
		files, err := r.LTXDriveFiles(ctx, w.Task.ID)
		run.check(t, err)
		if entry.State != "review" || len(files) != 4 || files[1].Size != 7<<30 {
			t.Fatal(entry, files)
		}
		return entry, files[1].ID
	}
	entry, prior := review()
	run.check(t, r.LTXAction(ctx, 1, run.owner, models.LTXAction{Action: "rescan", Revision: entry.Revision}, RecognizeAVCode))
	current, id := review()
	if _, err := r.LTXPreviewTask(ctx, 1, current.Revision, prior); err == nil {
		t.Fatal("重扫后原候选仍可用")
	}
	if _, err := r.LTXPreviewTask(ctx, 1, entry.Revision, id); err == nil {
		t.Fatal("旧版本仍可用")
	}
	if _, err := r.LTXPreviewTask(ctx, 2, current.Revision, id); err == nil {
		t.Fatal("候选可跨资源使用")
	}
	task, err := r.LTXPreviewTask(ctx, 1, current.Revision, id)
	run.check(t, err)
	f, err := VerifyLTXFile(ctx, r, run.drive, task, id)
	run.check(t, err)
	token := run.drive.PreviewToken(run.owner, f)
	if _, ok := run.drive.PreviewFile(run.owner, token); !ok {
		t.Fatal("无法预览")
	}
	action := models.LTXAction{Action: "bind", CandidateID: id, Revision: current.Revision}
	run.check(t, r.PublishLTX(ctx, 1, uuid.Nil, run.owner, action, f, RecognizeAVCode))
	if r.PublishLTX(ctx, 1, uuid.Nil, run.owner, action, f, RecognizeAVCode) == nil {
		t.Fatal("二次过期提交应拒绝")
	}
	run.checkPublication(t, "linked", "310")
}

func TestLTXDriveConcurrentPublication(t *testing.T) {
	run := setupLTXDrive(t, "ed2k", false)
	ctx, r := run.ctx, run.r
	run.submit(t)
	// 轮询期间，其他入口发布了同号、不同文件的云端视频。
	other := cloud.DriveFile{Account: "99", ID: "900", Pick: "other", Name: "ABC-001.mkv", Size: 4 << 30, SeenAt: time.Now()}
	original, _, err := r.AddCloudVideo(ctx, &run.owner, other, repository.CloudVideoInput{Type: "av", Title: "ABC-001"}, 0)
	run.check(t, err)
	_, err = r.LinkAVOriginal(ctx, original, RecognizeAVCode("ABC-001"), uuid.Nil, false, "ABC-001")
	run.check(t, err)
	w := run.claim(t)
	res := run.poll(t, w, "ready")
	f, err := VerifyLTXFile(ctx, r, run.drive, w.Task.ID, res.CandidateID)
	run.check(t, err)
	run.check(t, r.PublishLTX(ctx, w.ID, w.Lease, uuid.Nil, models.LTXAction{CandidateID: res.CandidateID}, f, RecognizeAVCode))
	run.checkPublication(t, "matched", "900")
}

func TestLTXDriveSubmissionGuard(t *testing.T) {
	run := setupLTXDrive(t, "ed2k", false)
	ctx, r := run.ctx, run.r
	w := run.claim(t)
	if _, err := run.svc.PollLTX(ctx, r, run.drive, w.Task, w.Code, 0, uuid.New()); err == nil || run.submitted.Load() != 0 {
		t.Fatal("过期执行者发起了下载")
	}
	for _, sql := range []string{
		"UPDATE ltx_entries SET origin='new'",
		"UPDATE ltx_entries SET origin='history'",
		"UPDATE ltx_entries SET origin='manual'; UPDATE ltx_resources SET active=false",
		"UPDATE ltx_resources SET active=true; UPDATE ltx_links SET active=false",
		"UPDATE ltx_links SET active=true,raw_url='changed'",
	} {
		_, err := run.db.Exec(ctx, sql)
		run.check(t, err)
		res, err := run.svc.PollLTX(ctx, r, run.drive, w.Task, w.Code, 0, w.Lease)
		run.check(t, err)
		if res.State != "waiting" && res.State != "review" || run.submitted.Load() != 0 {
			t.Fatalf("%s 提交未拦截，结果 %+v", sql, res)
		}
	}
}

// LTXTestRequest 由外部测试包提供真实的 HTTP 路由和鉴权，避免服务层反向依赖处理器。
type LTXTestRequest func(role, method, path, body string, want int) []byte

// CheckLTXDrivePlayback 从管理端同步到观众播放，外部服务使用回环响应。
func CheckLTXDrivePlayback(t *testing.T, register func(*pgxpool.Pool, *CloudDownloadService, *cloud.Drive, uuid.UUID) LTXTestRequest) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("未安装 FFmpeg，无法生成测试分片")
	}
	run, raw := newLTXDrive(t, "magnet", false, "ABC-001.mp4")
	ctx := run.ctx
	call := register(run.db, run.svc, run.drive, run.owner)
	const base = "/api/v1/admin/ltx/"
	call("user", "POST", base+"sync", "{}", 403)
	call("admin", "POST", base+"sync", "{}", 0)
	syncRun, err := run.r.ClaimLTXSync(ctx, time.Now())
	run.check(t, err)
	if syncRun.Trigger != "manual" {
		t.Fatal("应认领管理员提交的同步任务")
	}
	body := sampleHeader + "ABC-001,原题,中文,甲乙,2025-01-01,片商,,,4.1,2," + raw + ",,,导演\n"
	if reason := syncLTXVersion(ctx, run.r, &syncRun, ltxTestClient(t, body), ""); reason != "" {
		t.Fatal(reason)
	}
	run.check(t, run.r.CheckLTXLibrary(ctx, RecognizeAVCode))
	var row models.LTXResourceRow
	run.check(t, json.Unmarshal(call("admin", "GET", base+"resources/1", "", 0), &row))
	if row.Code != "ABC-001" || row.Workflow == nil || row.Workflow.State != "available" {
		t.Fatal(row)
	}
	call("admin", "POST", base+"target/check", "{}", 0)
	call("admin", "POST", base+"target/save", `{"account":"99","id":"43"}`, 0)
	call("admin", "POST", base+"resources/1/action", `{"action":"ingest","revision":1}`, 0)
	run.submit(t)
	run.check(t, run.svc.handleLTXWork(ctx, run.r, run.drive, run.claim(t)))
	run.checkPublication(t, "linked", "300")
	id := *run.entry(t).VideoID
	video := "/api/v1/videos/" + id.String()
	call("user", "POST", "/api/v1/history", `{"video_id":"`+id.String()+`","watch_seconds":20}`, 0)
	call("user", "POST", video+"/favorite", "{}", 0)
	t.Setenv("JAVSTASH_API_KEY", "mock-stash")
	run.check(t, run.r.UpsertAVScraperConfig(ctx, models.AVScraperSiteConfig{EnabledSites: []string{"javdb", "javstash"}}))
	svc := NewScraperService(run.r, "", "", t.TempDir(), "", time.Second)
	jacket := testJPEGLandscapeBytes(t)
	images := 0
	svc.avHTTPClient.Transport = ltxRoute(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == "https://javstash.org/images/jacket.jpg" {
			images++
			if req.Header.Get("ApiKey") != "" {
				t.Error("图片请求不应携带站点密钥")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(jacket))}, nil
		}
		if req.Body == nil {
			t.Fatalf("资料齐全时不应访问候补站 %s", req.URL.Host)
		}
		body, _ := io.ReadAll(req.Body)
		if req.URL.String() != "https://javstash.org/graphql" || req.Header.Get("ApiKey") != "mock-stash" || !strings.Contains(string(body), "ABC-001") || strings.Contains(string(body), "magnet:") {
			t.Error("站点、检索番号或请求范围错误")
		}
		const raw = `{"data":{"searchScene":[{"id":"0a1cd032-1760-4131-a8f3-d9bf9f6befc3","code":"ABC-001","title":"ABC-001 こんにちは","details":"二人の旅です","performers":[{"performer":{"name":"演员甲"}}],"images":[{"url":"https://javstash.org/images/jacket.jpg"}]}]}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})
	translator := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		if req.Header.Get("Authorization") != "Bearer mock-translate" || strings.Contains(string(body), "mock-stash") || strings.Contains(string(body), "magnet:") {
			t.Error("翻译请求凭据或正文边界异常")
		}
		_ = json.NewEncoder(w).Encode(openAIChatCompletionResponse{Choices: []openAIChatCompletionChoice{{Message: openAIChatMessage{Content: `{"title_zh":"ABC-001 你好","description_zh":"两个人的旅程"}`}}}})
	}))
	defer translator.Close()
	svc.ConfigureContentTranslation(TranslationConfig{APIURL: translator.URL + "/v1", APIKey: "mock-translate", Model: "generic", Timeout: time.Second})
	j, err := run.r.ClaimAV(ctx)
	run.check(t, err)
	state, note := svc.processAV(ctx, run.r, j)
	if !strings.Contains(state, "成功") {
		t.Fatal(state, note)
	}
	run.check(t, run.r.FinishAV(ctx, j, state, note))
	run.check(t, svc.translateLTX(ctx, run.r))
	p, err := run.r.AVProfile(ctx, id)
	run.check(t, err)
	if images != 1 || len(p.History) != 1 || len(p.Artwork) != 2 || p.Artwork[1].OriginalID != p.Artwork[0].ID.String() || p.Fields["cover"] != p.Artwork[1].ID.String() {
		t.Fatal("主站横图应一次下载并配对，资料齐全无需再查候补站", images, p.Artwork, note)
	}
	call("admin", "POST", base+"settings", `{"auto_new":false,"auto_history":false,"auto_translate":false,"concurrency":2,"interval_seconds":30}`, 0)
	var detail models.VideoDetail
	run.check(t, json.Unmarshal(call("user", "GET", video, "", 0), &detail))
	if !detail.UserState.IsFavorited || detail.PlayURL != video+"/cloud/index.m3u8" || !detail.CloudOnly || detail.AV["title"] != "ABC-001 你好" || detail.AV["actors"] != "演员甲" || detail.AV["code"] != "ABC-001" || detail.Description != "两个人的旅程" || detail.UserState.WatchSeconds != 20 {
		t.Fatal(detail)
	}
	f, err := run.r.CloudSource(ctx, *run.entry(t).VideoID)
	run.check(t, err)
	if _, _, err = run.drive.ReadPlayback(ctx, f, -1, ""); err == nil || !strings.Contains(cloud.PlaybackFailureReason(err), "404") {
		t.Fatal("播放版本未就绪时应提示稍后再试", err)
	}
	segment, err := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-f", "lavfi", "-i", "smptebars=size=640x360:rate=25", "-an", "-t", "0.2", "-c:v", "mpeg2video", "-f", "mpegts", "pipe:1").Output()
	run.check(t, err)
	run.media.Store(&segment)
	qualities, err := run.drive.Qualities(ctx, f)
	run.check(t, err)
	if len(qualities) != 1 || qualities[0].Label != "360P" || qualities[0].ID == "" {
		t.Fatal(qualities)
	}
	quality := qualities[0].ID
	call("", "GET", detail.PlayURL, "", 401)
	text := string(call("user", "GET", detail.PlayURL+"?quality="+quality, "", 0))
	if !strings.Contains(text, "0.ts?quality="+quality) || strings.Contains(text, "115cdn.net") || strings.Contains(text, "secret") || strings.Contains(text, "clip.ts") {
		t.Fatal("清单泄露来源或未返回可播放分片")
	}
	part := video + "/cloud/0.ts?quality=" + quality
	call("", "GET", part, "", 401)
	ts := call("user", "GET", part, "", 0)
	if len(ts) < 188 || len(ts)%188 != 0 || ts[0] != 0x47 || run.submitted.Load() != 1 {
		t.Fatal("播放恢复时首分片损坏或重复提交")
	}
	decode := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-xerror", "-protocol_whitelist", "pipe", "-f", "mpegts", "-i", "pipe:0", "-frames:v", "1", "-pix_fmt", "rgb24", "-f", "rawvideo", "pipe:1")
	decode.Stdin = bytes.NewReader(ts)
	pixels, err := decode.Output()
	run.check(t, err)
	if len(pixels) != 640*360*3 || bytes.Equal(pixels[:3], pixels[960:963]) {
		t.Fatal("未解出完整的彩条帧")
	}
}
