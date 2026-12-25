package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestArchiveAttemptLifecycle(t *testing.T) {
	pool := localMigratedTestDB(t, "ARCHIVE_WORKSPACE_TEST_DSN", "archive_attempt_")
	ctx := context.Background()
	root := t.TempDir()
	id := uuid.New()
	archive := filepath.Join(root, "original", "demo.zip")
	dir := filepath.Join(root, "extracted")
	if err := os.MkdirAll(filepath.Dir(archive), 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeTestZipArchive(archive, []testZipArchiveEntry{{Name: "demo.mp4", Body: "original"}}); err != nil {
		t.Fatal(err)
	}
	seed := func() {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO archive_import_batches(id,title,original_filename,archive_format,original_path,extracted_dir,status,workspace_generation) VALUES($1,'测试','demo.zip','zip',$2,$3,'extracting',TRUE)`, id, archive, dir); err != nil {
			t.Fatal(err)
		}
	}
	seed()
	svc := NewArchiveImportService(pool, nil, nil, nil, &workspaceIntegrationQueue{}, root, root, nil)
	if err := svc.ProcessExtractTask(ctx, id, "", uuid.Nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.ProcessExtractTask(ctx, id, "", uuid.Nil); err != nil {
		t.Errorf("重复消费已完成批次 %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE archive_import_batches SET status='extracting' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteBatch(ctx, id); !errors.Is(err, ErrArchiveBatchBusy) {
		t.Errorf("解压中允许直接删除 %v", err)
	}
}

type archiveRecoveryQueue struct {
	fakeArchiveEnqueuer
	alive bool
}

func (q *archiveRecoveryQueue) ArchiveTaskAlive(uuid.UUID) (bool, error) { return q.alive, nil }

func TestArchiveRecoverAndCancel(t *testing.T) {
	s, b := manifestFixture(t)
	q := &archiveRecoveryQueue{}
	s.enqueuer = q
	ctx := context.Background()
	old := uuid.New()
	stale := func(secret bool) {
		t.Helper()
		if _, err := s.db.Exec(ctx, `UPDATE archive_import_batches SET extract_attempt=$2,extract_has_password=$3,extract_progress='{"stage":"queued"}',status='extracting',updated_at=NOW()-interval '20 minutes' WHERE id=$1`, b.ID, old, secret); err != nil {
			t.Fatal(err)
		}
	}
	stale(false)
	q.alive = true
	if err := s.reconcileArchiveAttempts(ctx); err != nil || q.extractCalls != 0 {
		t.Fatalf("活跃作业被重复调度: %v", err)
	}
	q.alive = false
	if err := s.reconcileArchiveAttempts(ctx); err != nil || q.extractCalls != 1 {
		t.Fatalf("丢失任务未补投: %v", err)
	}
	p, err := s.ArchiveProgress(ctx, b.ID, 0)
	if err != nil || p.Attempt == old || p.Status != "extracting" {
		t.Fatalf("补投未更换编号: %+v %v", p, err)
	}
	if err = s.ProcessExtractTask(ctx, b.ID, "", old); err != nil {
		t.Fatal(err)
	}
	if err = s.CancelArchiveExtract(ctx, b.ID, old); err == nil {
		t.Fatal("过期取消请求干扰新尝试")
	}
	if err = s.CancelArchiveExtract(ctx, b.ID, p.Attempt); err != nil {
		t.Fatal(err)
	}
	p, err = s.ArchiveProgress(ctx, b.ID, 0)
	if err != nil || p.Status != "failed" || !strings.Contains(p.LastError, "已取消") {
		t.Fatalf("取消后状态异常: %+v %v", p, err)
	}
	stale(true)
	if err = s.reconcileArchiveAttempts(ctx); err != nil || q.extractCalls != 1 {
		t.Fatalf("不应无密码重投: %v", err)
	}
	p, err = s.ArchiveProgress(ctx, b.ID, 0)
	if err != nil || p.Status != "failed" || !strings.Contains(p.LastError, "密码") {
		t.Fatalf("密码丢失未提示: %+v %v", p, err)
	}
}

func TestArchiveCancelDuringExtract(t *testing.T) {
	s, b := manifestFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tmp := t.TempDir()
	t.Setenv("PATH", tmp)
	marker := filepath.Join(tmp, "started")
	t.Setenv("MARKER", marker)
	if err := os.WriteFile(filepath.Join(tmp, "7zz"), []byte("#!/bin/sh\n: > \"$MARKER\"\nexec /bin/sleep 12\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(ctx, `UPDATE archive_import_batches SET archive_format='7z' WHERE id=$1`, b.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.ProcessExtractTask(ctx, b.ID, "", uuid.Nil) }()
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("提前退出: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := s.CancelArchiveExtract(ctx, b.ID, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(b.ExtractedDir); !os.IsNotExist(err) {
		t.Fatal("取消后遗留解压半成品")
	}
	p, err := s.ArchiveProgress(ctx, b.ID, 0)
	if err != nil || p.Status != "failed" || !strings.Contains(p.LastError, "已取消") {
		t.Fatalf("取消后状态异常: %+v %v", p, err)
	}
}

type timeoutArchiveQueue struct {
	fakeArchiveEnqueuer
	beforeTimeout func()
}

func (q *timeoutArchiveQueue) EnqueueArchiveExtract(uuid.UUID, string, uuid.UUID) error {
	q.beforeTimeout()
	return context.DeadlineExceeded
}

func TestArchiveAttemptEnqueueTimeout(t *testing.T) {
	s, b := manifestFixture(t)
	ctx := context.Background()
	for _, state := range []string{"queued", "extracting", "ready", "retry"} {
		t.Run(state, func(t *testing.T) {
			if _, err := s.db.Exec(ctx, "UPDATE archive_import_batches SET status='failed' WHERE id=$1", b.ID); err != nil {
				t.Fatal(err)
			}
			s.enqueuer = &timeoutArchiveQueue{beforeTimeout: func() {
				change := map[string]string{
					"extracting": `extract_progress='{"stage":"extracting"}'`,
					"ready":      "status='ready'",
					"retry":      "extract_attempt=gen_random_uuid()",
				}[state]
				if change != "" {
					if _, err := s.db.Exec(ctx, "UPDATE archive_import_batches SET "+change+" WHERE id=$1", b.ID); err != nil {
						t.Fatal(err)
					}
				}
			}}
			_, err := s.RetryExtract(ctx, b.ID, "", "")
			if state == "queued" && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("投递失败未返回错误 %v", err)
			}
			p, err := s.ArchiveProgress(ctx, b.ID, 0)
			want := map[string]string{"queued": "failed", "extracting": "extracting", "ready": "ready", "retry": "extracting"}[state]
			if err != nil || p.Status != want {
				t.Fatalf("迟到投递错误覆盖批次状态，期望 %s，得到 %s，%v", want, p.Status, err)
			}
		})
	}
}
