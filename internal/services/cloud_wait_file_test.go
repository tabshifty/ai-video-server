package services

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"video-server/internal/models"
)

func newWaitFileTestService(dir string) *CloudDownloadService {
	return &CloudDownloadService{
		downloadDir:           dir,
		logger:                slog.New(slog.NewTextHandler(io.Discard, nil)),
		filePollInterval:      5 * time.Millisecond,
		fileStartTimeout:      20 * time.Millisecond,
		fileWaitTimeout:       500 * time.Millisecond,
		fileSizeMismatchGrace: 10 * time.Millisecond,
	}
}

func TestWaitForFileFailsFastWhenDownloadNeverStarts(t *testing.T) {
	t.Parallel()

	svc := newWaitFileTestService(t.TempDir())
	_, err := svc.waitForFile(context.Background(), localDownloadTarget{name: "www.98T.la@mack721.rar"})
	if !errors.Is(err, ErrDownloadNotStarted) {
		t.Fatalf("err = %v, want ErrDownloadNotStarted", err)
	}
}

func TestWaitForFileDetectsPartialDownloadAsStarted(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	svc := newWaitFileTestService(dir)
	partial := filepath.Join(dir, "www.98T.la@mack721.rar.115chrome_338_0")
	if err := os.WriteFile(partial, []byte("partial"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := svc.waitForFile(context.Background(), localDownloadTarget{name: "www.98T.la@mack721.rar"})
	if errors.Is(err, ErrDownloadNotStarted) {
		t.Fatalf("partial file must count as started, got %v", err)
	}
}

func TestWaitForFileReturnsStableFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	name := "drama.zip"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("done"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := newWaitFileTestService(dir)
	path, err := svc.waitForFile(context.Background(), localDownloadTarget{name: name})
	if err != nil {
		t.Fatalf("waitForFile: %v", err)
	}
	if filepath.Base(path) != name {
		t.Fatalf("path = %s", path)
	}
}

func TestWaitForFileAcceptsStableFileWhenDeclaredSizeIsWrong(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	name := "old-post.mp4"
	if err := os.WriteFile(filepath.Join(dir, name), make([]byte, 128), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := newWaitFileTestService(dir)
	wantSize := int64(86)
	path, err := svc.waitForFile(context.Background(), localDownloadTarget{name: name, size: &wantSize})
	if err != nil {
		t.Fatalf("waitForFile: %v", err)
	}
	if filepath.Base(path) != name {
		t.Fatalf("path = %q, want %q", path, name)
	}
}

func TestReconcileRecoversStaleOwnedTaskWithFreshRetryGeneration(t *testing.T) {
	t.Parallel()

	stale := time.Now().Add(-time.Hour)
	repo := &fakeCloudRepo{
		unfinished: []models.CloudDownloadTask{{
			ID:         41,
			Status:     models.CloudDownloadDownloading,
			RetryCount: 2,
			UpdatedAt:  stale,
		}},
		requeueStaleOK:    true,
		requeueStaleRetry: 3,
	}
	enq := &fakeCloudEnqueuer{}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())

	if err := svc.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile returned error: %v", err)
	}
	if repo.requeueStaleCalls != 1 {
		t.Fatalf("RequeueStale calls = %d, want 1", repo.requeueStaleCalls)
	}
	if len(enq.ids) != 1 || enq.ids[0] != 41 || enq.retrys[0] != 3 {
		t.Fatalf("enqueue = ids %v retries %v, want id 41 retry 3", enq.ids, enq.retrys)
	}
}

func TestReconcileDoesNotRecoverFreshOwnedTask(t *testing.T) {
	t.Parallel()

	repo := &fakeCloudRepo{
		unfinished: []models.CloudDownloadTask{{
			ID:         42,
			Status:     models.CloudDownloadDownloading,
			RetryCount: 1,
			UpdatedAt:  time.Now(),
		}},
	}
	enq := &fakeCloudEnqueuer{}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())

	if err := svc.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile returned error: %v", err)
	}
	if repo.requeueStaleCalls != 0 {
		t.Fatalf("RequeueStale calls = %d, want 0", repo.requeueStaleCalls)
	}
	if len(enq.ids) != 1 || enq.ids[0] != 42 || enq.retrys[0] != 1 {
		t.Fatalf("enqueue = ids %v retries %v, want id 42 retry 1", enq.ids, enq.retrys)
	}
}
