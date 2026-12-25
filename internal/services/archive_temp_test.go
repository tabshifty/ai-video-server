package services

import (
	"bytes"
	"context"
	"mime/multipart"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/google/uuid"
	"video-server/internal/models"
)

func TestArchiveUploadTempCleanup(t *testing.T) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", "示例.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("fixture")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	form, err := multipart.NewReader(&body, w.Boundary()).ReadForm(1024)
	if err != nil {
		t.Fatal(err)
	}
	defer form.RemoveAll()
	svc := &ArchiveImportService{db: &fakeArchiveImportDB{}, enqueuer: &fakeArchiveEnqueuer{}, storageRoot: t.TempDir(), uploadTemp: t.TempDir()}
	header := form.File["file"][0]
	if _, err := svc.UploadArchive(context.Background(), ArchiveImportUploadInput{}, header); err != nil {
		t.Fatal(err)
	}
	header.Size++
	if _, err := svc.UploadArchive(context.Background(), ArchiveImportUploadInput{}, header); err == nil {
		t.Fatal("未拒绝不完整上传")
	}
	if _, err := os.Stat(filepath.Join(svc.uploadTemp, "archive-imports")); !os.IsNotExist(err) {
		t.Errorf("上传不应再依赖工作副本目录: %v", err)
	}
	root := filepath.Join(svc.storageRoot, "archive-imports")
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 {
		t.Fatalf("仅应保留成功上传的原包目录 %v: %v", entries, err)
	}
	original := filepath.Join(root, entries[0].Name(), "original")
	files, err := os.ReadDir(original)
	if err != nil || len(files) != 1 || files[0].Name() != header.Filename {
		t.Fatalf("原包目录存在残留或文件名异常 %v: %v", files, err)
	}
	bodyBytes, err := os.ReadFile(filepath.Join(original, header.Filename))
	if err != nil || string(bodyBytes) != "fixture" {
		t.Errorf("上传内容与原包不符: %v", err)
	}
}

func TestArchiveWorkCopyFailureCleanup(t *testing.T) {
	svc := &ArchiveImportService{uploadTemp: t.TempDir()}
	file := models.ArchiveImportFileListItem{BatchID: uuid.New(), RelativePath: "父/子/视频.mp4", FilePath: filepath.Join(t.TempDir(), "missing.mp4")}
	if _, err := svc.copyArchiveWorkFile(context.Background(), file); err == nil {
		t.Fatal("复制不存在的源文件应失败")
	}
	if _, err := os.Stat(filepath.Join(svc.uploadTemp, "archive-imports", file.BatchID.String())); !os.IsNotExist(err) {
		t.Fatalf("复制失败后仍有暂存目录: %v", err)
	}
}

func TestArchiveConcurrentWorkCleanup(t *testing.T) {
	svc := &ArchiveImportService{uploadTemp: t.TempDir()}
	file := models.ArchiveImportFileListItem{BatchID: uuid.New(), RelativePath: "父/子/视频.mp4", FilePath: filepath.Join(t.TempDir(), "source.mp4")}
	if err := os.WriteFile(file.FilePath, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	batchDir := svc.archiveTempDir(file.BatchID)
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			path, err := svc.copyArchiveWorkFile(context.Background(), file)
			if err != nil {
				t.Error(err)
				return
			}
			defer svc.removeArchiveWorkFile(path)
			if body, err := os.ReadFile(path); err != nil || string(body) != "fixture" || filepath.Ext(path) != ".mp4" {
				t.Errorf("并发副本异常 %q: %v", path, err)
			}
		}()
	}
	wg.Wait()
	if _, err := os.Stat(batchDir); !os.IsNotExist(err) {
		t.Fatalf("并发处理后仍有暂存目录: %v", err)
	}
}
