package repository

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"video-server/internal/cloudguard"
)

func TestCloudGuardShared(t *testing.T) {
	db := cloudVideoTestPool(t)
	ctx := context.Background()
	a, b := cloudguard.New(db), cloudguard.New(db)
	g, err := a.State(ctx)
	if err != nil || !g.Config.Valid() || g.Config.DailyGB != 20 || !g.Config.PausePlaying {
		t.Fatalf("default %+v %v", g, err)
	}
	x, err := a.Acquire(ctx, "本地下载", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Acquire(ctx, "转本地", 1); !errors.Is(err, cloudguard.ErrWait) {
		t.Fatal(err)
	}
	if err = x.End(600); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Acquire(ctx, "本地下载", 20e9); !errors.Is(err, cloudguard.ErrBudget) {
		t.Fatal(err)
	}
	g, err = b.State(ctx)
	if err != nil || g.Used != 600 || g.Reserved != 0 {
		t.Fatal(g, err)
	}
	if err = NewVideoRepository(db).TouchTVPlayback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = b.Acquire(ctx, "转本地", 1); !errors.Is(err, cloudguard.ErrWait) {
		t.Fatal(err)
	}
	if err = a.Report(ctx, cloudguard.RateLimited); err != nil {
		t.Fatal(err)
	}
	g, err = b.State(ctx)
	if err != nil || g.RiskID == uuid.Nil || !g.Playing {
		t.Fatal(g, err)
	}
	if err = b.Resume(ctx, uuid.New()); err == nil {
		t.Fatal("过期凭证生效")
	}
	g.Config.Enabled = false
	if err = a.Configure(ctx, g.Config, "", "", false, nil); err != nil {
		t.Fatal(err)
	}
	if b.Allowed(ctx) {
		t.Fatal("关闭限额不能绕过风险锁")
	}
	if err = b.Resume(ctx, g.RiskID); err != nil {
		t.Fatal(err)
	}
	if !a.Allowed(ctx) {
		t.Fatal("关闭限额后仍受播放状态限制")
	}
}

func TestCloudGuardRaceAndRecovery(t *testing.T) {
	db := cloudVideoTestPool(t)
	ctx := context.Background()
	g := cloudguard.New(db)
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	first, err := g.Acquire(ctx, "任务", 20)
	if err != nil {
		t.Fatal(err)
	}
	exec("UPDATE cloud_guard_leases SET expires=now()-interval '1 minute'")
	done := make(chan *cloudguard.Lease, 12)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l, err := cloudguard.New(db).Acquire(ctx, "下载", 100)
			if err == nil {
				done <- l
			} else if !errors.Is(err, cloudguard.ErrWait) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	close(done)
	if len(done) != 1 {
		t.Fatal(len(done))
	}
	if !errors.Is(first.End(0), cloudguard.ErrChanged) {
		t.Fatal("旧凭证不能退款")
	}
	winner := <-done
	exec("UPDATE cloud_guard SET paused=true")
	if winner.Active(ctx) {
		t.Fatal("手动暂停未生效")
	}
	if err = winner.End(10); err != nil {
		t.Fatal(err)
	}
	s, err := g.State(ctx)
	if err != nil || s.Used != 30 || !s.Paused {
		t.Fatal(s, err)
	}
	exec("UPDATE cloud_guard SET usage_day=usage_day-1,paused=false")
	s, err = g.State(ctx)
	if err != nil || s.Used != 0 {
		t.Fatal(s, err)
	}
	for i := 0; i < s.Config.Failures; i++ {
		if err = g.Report(ctx, cloudguard.Transient); err != nil {
			t.Fatal(err)
		}
	}
	s, err = g.State(ctx)
	if err != nil || s.WaitSeconds < 1 || g.Allowed(ctx) || s.Risk != "" {
		t.Fatal(s, err)
	}
	exec("UPDATE cloud_guard SET retry_at=now()-interval '1 second'")
	if !g.Allowed(ctx) {
		t.Fatal("冷却到期未恢复")
	}
	exec(`INSERT INTO cloud_download_tasks(source,protocol,info_hash,source_url,status,guard_transfer,download_triggered_at)
	      VALUES ('toolbox','ed2k','local','ed2k://local','ready',gen_random_uuid(),now())`)
	var id int64
	if err = db.QueryRow(ctx, "SELECT id FROM cloud_download_tasks LIMIT 1").Scan(&id); err != nil {
		t.Fatal(err)
	}
	repo := NewCloudDownloadRepository(db)
	task, err := repo.GetByID(ctx, id)
	if err != nil || task.GuardTransfer == nil || task.DownloadTriggeredAt == nil {
		t.Fatal(err)
	}
	if won, err := repo.ClaimDownloadTrigger(ctx, id, task.DownloadTriggeredAt); err != nil || won {
		t.Fatal("不能为受管续传额外创建原生下载", err)
	}
	exec("UPDATE cloud_download_tasks SET status='blocked'")
	if won, err := repo.BumpRetry(ctx, id); err != nil || !won {
		t.Fatal("重试旧任务失败", err)
	}
	retry, err := repo.GetByID(ctx, id)
	if err != nil || retry.GuardTransfer == nil || *retry.GuardTransfer != *task.GuardTransfer ||
		retry.DownloadTriggeredAt == nil || !retry.DownloadTriggeredAt.Equal(*task.DownloadTriggeredAt) {
		t.Fatal("重试丢失续传凭据或原触发时间", err)
	}
	exec(readMigrationForTest(t, "0088_cloud_guard.down.sql"))
	exec(readMigrationForTest(t, "0088_cloud_guard.up.sql"))
	if !g.Allowed(ctx) {
		t.Fatal("重建失败")
	}
}

func TestCloudGuardPlaybackDuringTransfer(t *testing.T) {
	db := cloudVideoTestPool(t)
	ctx := context.Background()
	g := cloudguard.New(db)
	l, err := g.Acquire(ctx, "下载", 20)
	if err != nil {
		t.Fatal(err)
	}
	r := l.Reader(ctx, io.NopCloser(bytes.NewReader([]byte("123456789"))))
	buf := make([]byte, 4)
	if n, err := r.Read(buf); err != nil || n != 4 {
		t.Fatal(n, err)
	}
	if err = g.Playback(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1050 * time.Millisecond)
	if n, err := r.Read(buf); n != 0 || !errors.Is(err, cloudguard.ErrWait) {
		t.Fatal(n, err)
	}
	if err = r.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := g.State(ctx)
	if err != nil || s.Used != 4 || s.Reserved != 0 || !s.Playing {
		t.Fatal(s, err)
	}
}
