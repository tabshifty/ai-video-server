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
)

func newWaitFileTestService(dir string) *CloudDownloadService {
	return &CloudDownloadService{
		downloadDir:      dir,
		logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
		filePollInterval: 5 * time.Millisecond,
		fileStartTimeout: 20 * time.Millisecond,
		fileWaitTimeout:  500 * time.Millisecond,
	}
}

func TestWaitForFileFailsFastWhenDownloadNeverStarts(t *testing.T) {
	t.Parallel()

	svc := newWaitFileTestService(t.TempDir())
	_, err := svc.waitForFile(context.Background(), "www.98T.la@mack721.rar", nil)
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
	_, err := svc.waitForFile(context.Background(), "www.98T.la@mack721.rar", nil)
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
	path, err := svc.waitForFile(context.Background(), name, nil)
	if err != nil {
		t.Fatalf("waitForFile: %v", err)
	}
	if filepath.Base(path) != name {
		t.Fatalf("path = %s", path)
	}
}
