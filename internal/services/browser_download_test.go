package services

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/cloudguard"
	"video-server/internal/models"
	"video-server/internal/repository"
)

// 经过真实的领取、提交、轮询、浏览器调用与落盘路径，只在本地模拟 115。
func TestBrowserDownloadWithGuard(t *testing.T) {
	db := avTestDB(t)
	repo := repository.NewCloudDownloadRepository(db)
	guard := cloudguard.New(db)
	for _, tc := range []struct {
		name, setup string
		blocked     bool
	}{
		{"保护开启", "", false},
		{"关闭流量限制", "config=jsonb_set(config,'{enabled}','false')", false},
		{"播放中且流量用尽", "playback_until=now()+interval '1 hour', used_bytes=20000000000", false},
		{"手动暂停", "paused=true", true},
		{"账号告警", "risk_id=gen_random_uuid(), risk='需要验证'", true},
		{"冷却中", "retry_at=now()+interval '10 minutes'", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			dir := t.TempDir()
			hash := strings.ReplaceAll(uuid.NewString(), "-", "")
			remote := cloud.Task{InfoHash: hash, Name: "样本.zip", PickCode: "key", Status: "finished", Size: 5, FileCategory: 1}
			var id int64
			err := db.QueryRow(ctx, `INSERT INTO cloud_download_tasks(source,protocol,info_hash,source_url,status)
				VALUES ('toolbox','ed2k',$1,'ed2k://test','pending') RETURNING id`, hash).Scan(&id)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = db.Exec(ctx, `UPDATE cloud_guard SET usage_day=(now() AT TIME ZONE 'Asia/Shanghai')::date,
				config=jsonb_set(config,'{enabled}','true'),paused=false,risk='',risk_id=NULL,retry_at=NULL,playback_until=NULL,used_bytes=0`); err != nil {
				t.Fatal(err)
			}
			if tc.setup != "" {
				if _, err = db.Exec(ctx, "UPDATE cloud_guard SET "+tc.setup); err != nil {
					t.Fatal(err)
				}
			}
			if tc.setup == "" {
				// 唯一的后台名额已被占用，原生任务仍应提交。
				lease, err := guard.Acquire(ctx, "字幕", 128)
				if err != nil {
					t.Fatal(err)
				}
				defer lease.End(0)
			}
			before, err := guard.State(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var submissions, triggers atomic.Int32
			client := ltxTestCDP(t, func(expr string) any {
				var result any
				switch {
				case strings.Contains(expr, "lixianKey"):
					result = map[string]any{"url": cloud.PanPageURL, "loggedIn": true, "lixianKey": true, "download": true, "userId": "99"}
				case strings.Contains(expr, "get_quota_package_info"):
					result = cloud.Quota{Surplus: 10}
				case strings.Contains(expr, "ac=get_id"):
					result = map[string]any{"state": true, "cid": "1"}
				case strings.Contains(expr, "ac=add_task_urls"):
					submissions.Add(1)
					result = cloud.SubmitResult{State: true}
				case strings.Contains(expr, "ac=task_lists"):
					result = []cloud.Task{remote}
				case strings.Contains(expr, "browserInterface.CreateDownloadTask("):
					triggers.Add(1)
					if !strings.Contains(expr, remote.Name) || !strings.Contains(expr, `"key"`) {
						t.Error("浏览器收到错误的文件名或提取码")
					}
					if err := os.WriteFile(filepath.Join(dir, remote.Name), []byte("12345"), 0600); err != nil {
						t.Error(err)
					}
					return true
				default:
					t.Error("出现非预期的 115 请求")
				}
				return map[string]any{"value": result}
			})
			client.Guard = guard
			svc := NewCloudDownloadService(repo, client, dir, nil, nil)
			svc.filePollInterval = 5 * time.Millisecond
			if err = svc.Process(ctx, id); err != nil {
				t.Fatal(err)
			}
			row, err := repo.GetByID(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if tc.blocked {
				if row.Status != "pending" || triggers.Load() != 0 || submissions.Load() != 0 {
					t.Fatal("暂停期间创建了任务")
				}
				return
			}
			if row.Status != "completed" || row.LocalPath != filepath.Join(dir, remote.Name) || submissions.Load() != 1 || triggers.Load() != 1 {
				t.Fatalf("状态 %s，提交 %d 次，原生下载 %d 次", row.Status, submissions.Load(), triggers.Load())
			}
			after, err := guard.State(ctx)
			if err != nil || before.Used != after.Used || after.Reserved != before.Reserved || len(after.Active) != len(before.Active) || before.Playing != after.Playing {
				t.Fatal("浏览器下载影响后台用量或播放状态", err)
			}
		})
	}
}

// 顺序使用同一个执行槽提交三条，模拟浏览器排队和依次写入。
func TestBrowserDownloadReleasesWorker(t *testing.T) {
	db := avTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	repo := repository.NewCloudDownloadRepository(db)
	client := &cloud.Client{Guard: cloudguard.New(db)}
	dir := t.TempDir()
	queue := &fakeCloudEnqueuer{}
	svc := NewCloudDownloadService(repo, client, dir, queue, nil)
	svc.filePollInterval = 5 * time.Millisecond
	svc.fileStartTimeout = 100 * time.Millisecond
	svc.fileWaitTimeout = 3 * time.Second
	stop := svc.StartBrowserFileWatch(ctx)
	defer stop()
	var jobs []models.CloudDownloadTask
	session := &fakeCloudSession{}
	svc.ensureSession = func(context.Context) (cloudSession, cloud.State, error) {
		return session, cloud.State{LoggedIn: true, UserID: "99"}, nil
	}
	for i := 0; i < 3; i++ {
		name := fmt.Sprintf("文件%d.zip", i)
		task, _, err := repo.CreateOrGet(ctx, models.CloudDownloadTask{
			Protocol: "ed2k", Source: "toolbox", InfoHash: uuid.NewString(), SourceURL: "ed2k://test",
			Status: "queued", DeclaredName: name, DeclaredSize: int64Ptr(5),
		})
		if err != nil {
			t.Fatal(err)
		}
		jobs = append(jobs, task)
		session.waitTask = &cloud.Task{Name: name, Status: "finished", PickCode: "key", Size: 5}
		jobCtx, done := context.WithTimeout(ctx, time.Second)
		err = svc.Process(jobCtx, task.ID)
		done()
		if err != nil {
			t.Fatal(err)
		}
		row, err := repo.GetByID(ctx, task.ID)
		if err != nil || row.Status != "downloading" || row.DownloadTriggeredAt == nil || row.GuardTransfer != nil {
			t.Fatal("原生传输未独立等待", row.Status, err)
		}
		if i == 0 {
			writeDownloadFile(t, dir, name, 2)
		}
	}
	if err := svc.Process(ctx, jobs[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if len(queue.ids) != 0 || session.triggered != 3 {
		t.Fatal("重复提交正在等待落盘的任务", queue.ids, session.triggered)
	}
	// 第一条尚未完成时，后面的文件可能因浏览器并发限制而迟迟没有创建。
	time.Sleep(2 * svc.fileStartTimeout)
	for _, task := range jobs {
		writeDownloadFile(t, dir, task.DeclaredName, 5)
	}
	for _, task := range jobs {
		awaitBrowserFile(t, ctx, repo, task, dir)
	}
}

func TestBrowserDownloadPreservesLegacyTransfer(t *testing.T) {
	ctx := context.Background()
	db := avTestDB(t)
	repo := repository.NewCloudDownloadRepository(db)
	dir := t.TempDir()
	// 旧任务已写完最后一段，进程在发布前退出。重投必须使用相同的文件。
	ticket := uuid.New()
	var id int64
	err := db.QueryRow(ctx, `INSERT INTO cloud_download_tasks(source,protocol,info_hash,source_url,status,guard_transfer,download_triggered_at)
		VALUES ('toolbox','ed2k','legacy','ed2k://legacy','downloading',$1,now()-interval '1 hour') RETURNING id`, ticket).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	key := sha256.Sum256([]byte(fmt.Sprintf("%s/99/24/key/5", ticket)))
	tmp := filepath.Join(dir, fmt.Sprintf(".guard-%x.part", key[:16]))
	writeDownloadFile(t, dir, filepath.Base(tmp), 5)
	original, err := os.Stat(tmp)
	if err != nil {
		t.Fatal(err)
	}
	session := &fakeCloudSession{waitTask: &cloud.Task{Status: "finished", Name: "续传.zip", Size: 5, PickCode: "key", DeleteFileID: "24"}}
	client := &cloud.Client{Guard: cloudguard.New(db)}
	svc := NewCloudDownloadService(repo, client, dir, nil, nil)
	svc.ensureSession = func(context.Context) (cloudSession, cloud.State, error) {
		return session, cloud.State{LoggedIn: true, UserID: "99"}, nil
	}
	svc.fileStartTimeout = 20 * time.Millisecond
	svc.filePollInterval = 5 * time.Millisecond
	if _, err = db.Exec(ctx, "UPDATE cloud_guard SET playback_until=now()+interval '1 hour'"); err != nil {
		t.Fatal(err)
	}
	if err = svc.Process(ctx, id); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(tmp); err != nil || !os.SameFile(original, info) || session.triggered != 0 {
		t.Fatal("播放时旧下载没有保留原文件", err)
	}
	if _, err = db.Exec(ctx, "UPDATE cloud_guard SET playback_until=NULL"); err != nil {
		t.Fatal(err)
	}
	if err = svc.Process(ctx, id); err != nil {
		t.Fatal(err)
	}
	row, err := repo.GetByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	published, err := os.Stat(row.LocalPath)
	if err != nil || row.Status != "completed" || !os.SameFile(original, published) || session.triggered != 0 || session.submitted != 0 {
		t.Fatal("旧下载未复用原文件或创建了额外的浏览器下载", err)
	}
}

func TestBrowserDownloadRestartWhilePaused(t *testing.T) {
	db := avTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dir := t.TempDir()
	repo := repository.NewCloudDownloadRepository(db)
	job, _, err := repo.CreateOrGet(ctx, models.CloudDownloadTask{
		Protocol: "ed2k", Source: "toolbox", InfoHash: uuid.NewString(), SourceURL: "ed2k://test",
		Status: "queued", DeclaredName: "原件.zip", DeclaredSize: int64Ptr(5),
	})
	if err != nil {
		t.Fatal(err)
	}
	session := &fakeCloudSession{waitTask: &cloud.Task{Status: "finished", Name: job.DeclaredName, Size: 5, PickCode: "key"}}
	tmp := filepath.Join(dir, job.DeclaredName+".115chrome_101_0")
	session.triggerHook = func() { writeDownloadFile(t, dir, filepath.Base(tmp), 2) }
	service := func() *CloudDownloadService {
		svc := NewCloudDownloadService(repo, &cloud.Client{Guard: cloudguard.New(db)}, dir, nil, nil)
		svc.filePollInterval = 5 * time.Millisecond
		svc.ensureSession = func(context.Context) (cloudSession, cloud.State, error) {
			return session, cloud.State{LoggedIn: true, UserID: "99"}, nil
		}
		return svc
	}
	first := service()
	stop := first.StartBrowserFileWatch(ctx)
	err = first.Process(ctx, job.ID)
	stop()
	if err != nil {
		t.Fatal(err)
	}
	row, err := repo.GetByID(ctx, job.ID)
	if err != nil || row.Status != "downloading" || row.DownloadTriggeredAt == nil {
		t.Fatal("退出后丢失浏览器下载", err, row.Status)
	}
	// 浏览器暂停已超过触发超时，重启后不能重复提交。
	if _, err = db.Exec(ctx, "UPDATE cloud_download_tasks SET download_triggered_at=now()-interval '1 hour' WHERE id=$1", job.ID); err != nil {
		t.Fatal(err)
	}
	paused := time.Now().Add(-30 * time.Minute)
	if err = os.Chtimes(tmp, paused, paused); err != nil {
		t.Fatal(err)
	}
	next := service()
	stopNext := next.StartBrowserFileWatch(ctx)
	defer stopNext()
	if err = next.Process(ctx, job.ID); err != nil {
		t.Fatal(err)
	}
	if session.triggered != 1 {
		t.Fatal("重复触发暂停的下载", session.triggered)
	}
	writeDownloadFile(t, dir, filepath.Base(tmp), 5)
	awaitBrowserFile(t, ctx, repo, job, dir)
}

func awaitBrowserFile(t *testing.T, ctx context.Context, repo *repository.CloudDownloadRepository, job models.CloudDownloadTask, dir string) {
	t.Helper()
	for {
		row, err := repo.GetByID(ctx, job.ID)
		if err != nil {
			t.Fatal(err)
		}
		if row.Status == "completed" && row.LocalPath == filepath.Join(dir, job.DeclaredName) {
			break
		}
		if row.Status != "downloading" {
			t.Fatal(job.ID, row.Status, row.ErrorMessage)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
