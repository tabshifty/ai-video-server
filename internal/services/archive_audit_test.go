package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestArchiveSourceAudit(t *testing.T) {
	pool := localMigratedTestDB(t, "ARCHIVE_WORKSPACE_TEST_DSN", "archive_audit_")
	ctx := context.Background()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	file := func() (string, string) {
		t.Helper()
		id := uuid.NewString()
		dir := filepath.Join(root, "videos", id)
		path := filepath.Join(dir, "source-original.mp4")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("demo"), 0600); err != nil {
			t.Fatal(err)
		}
		return id, path
	}
	future := time.Now().Add(time.Hour)
	owner, _ := file()
	_, cross := file()
	candidate, path := file()
	_, hard := file()
	if err := os.Link(hard, filepath.Join(root, "hard")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, filepath.Join(filepath.Dir(path), "source-original.mov")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(path), filepath.Join(root, "videos", uuid.NewString())); err != nil {
		t.Fatal(err)
	}
	if _, err := auditArchiveSources(ctx, pool, root, future); err == nil {
		t.Fatal("空引用结果不能用于巡检")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO videos(id,type,status,original_path) VALUES($1,'short','ready',$2)`, owner, cross); err != nil {
		t.Fatal(err)
	}
	rows, err := AuditArchiveSources(ctx, pool, root)
	if err != nil || len(rows) != 0 {
		t.Fatalf("近期文件被计入 %v %v", rows, err)
	}
	rows, err = auditArchiveSources(ctx, pool, root, future)
	if err != nil || len(rows) != 1 || rows[0].Owner != candidate || rows[0].Size != 4 {
		t.Fatalf("候选有误 %v %v", rows, err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "demo" {
		t.Fatal("巡检改动了原文件")
	}
	if _, err := pool.Exec(ctx, `UPDATE videos SET thumbnail_path=$2 WHERE id=$1`, owner, path); err != nil {
		t.Fatal(err)
	}
	rows, err = auditArchiveSources(ctx, pool, root, future)
	if err != nil || len(rows) != 0 {
		t.Fatalf("未识别路径引用 %v %v", rows, err)
	}
}
