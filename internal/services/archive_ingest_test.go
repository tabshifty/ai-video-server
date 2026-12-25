package services

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
	"video-server/internal/repository"
)

// 固定预览结果，模拟查重和创建记录之间其他批次先提交或者删除了目标。
type archiveUploadPreviewStub struct {
	*UploadService
	preview UploadPreview
}

func (stub archiveUploadPreviewStub) PreviewUploadedFile(context.Context, LocalUploadInput) (UploadPreview, error) {
	return stub.preview, nil
}

func TestArchiveVideoStableSourcePostgres(t *testing.T) {
	pool := localMigratedTestDB(t, "ARCHIVE_WORKSPACE_TEST_DSN", "archive_source_")
	ctx := context.Background()
	root := t.TempDir()
	userID := uuid.New()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(id, username,email,password_hash) VALUES ($1,'archive-source','archive-source@localhost','unused')`, userID)
	repo := repository.NewVideoRepository(pool)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	upload := NewUploadService(repo, t.TempDir(), root, logger)
	svc := NewArchiveImportService(pool, upload, nil, repo, nil, root, t.TempDir(), logger)
	const body = "video fixture"
	file := models.ArchiveImportFileListItem{
		RelativePath: "目录/视频.mp4", FilePath: filepath.Join(t.TempDir(), "视频.mp4"), FileSize: int64(len(body)),
	}
	if err := os.WriteFile(file.FilePath, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	in := LocalUploadInput{UserID: userID, Filename: "视频.mp4", Type: "short", Title: "视频"}
	videoDir := filepath.Join(root, "videos")
	assertDirs := func(n int) {
		t.Helper()
		dirs, err := os.ReadDir(videoDir)
		if err != nil || len(dirs) != n {
			t.Fatalf("视频目录数应为 %d，实际 %v %v", n, dirs, err)
		}
	}

	exec("ALTER TABLE videos ADD CONSTRAINT reject_video CHECK (false) NOT VALID")
	if _, err := svc.saveArchiveVideo(ctx, file, in); err == nil || !strings.Contains(err.Error(), "reject_video") {
		t.Fatalf("未复现保存失败: %v", err)
	}
	assertDirs(0)
	exec("ALTER TABLE videos DROP CONSTRAINT reject_video")

	first, err := svc.saveArchiveVideo(ctx, file, in)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(videoDir, first.VideoID.String(), "source-original.mp4")
	if first.AlreadyExists || first.InputPath != target {
		t.Fatalf("新建视频未使用独立源文件: %+v", first)
	}
	assertDirs(1)
	dup, err := svc.saveArchiveVideo(ctx, file, in)
	if err != nil || !dup.AlreadyExists || dup.VideoID != first.VideoID {
		t.Fatalf("未复用已存在的视频: %+v %v", dup, err)
	}
	assertDirs(1)

	svc.uploadSvc = archiveUploadPreviewStub{upload, UploadPreview{VideoID: uuid.New()}}
	dup, err = svc.saveArchiveVideo(ctx, file, in)
	if err != nil || !dup.AlreadyExists || dup.VideoID != first.VideoID {
		t.Fatalf("未处理并发重复: %+v %v", dup, err)
	}
	assertDirs(1)
	svc.uploadSvc = archiveUploadPreviewStub{upload, UploadPreview{VideoID: uuid.New(), AlreadyExists: true}}
	if _, err := svc.saveArchiveVideo(ctx, file, in); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("预览命中的记录被删除后，应提示重试: %v", err)
	}
	assertDirs(1)

	// 即使任务取消后触发补偿，仍需保护由其他记录引用的路径。
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	svc.reclaimArchiveVideoSource(cancelled, uuid.New(), target)
	video, err := repo.GetVideoByID(ctx, first.VideoID)
	if err != nil || video.OriginalPath != target {
		t.Fatalf("并发查重改变了原始路径 %q: %v", video.OriginalPath, err)
	}
	if err := os.Remove(file.FilePath); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != body {
		t.Fatalf("已登记的源文件未保留: %v", err)
	}
}

func TestArchiveCancelledCopyDoesNotPublish(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := writeArchiveCopy(ctx, filepath.Join(dir, "source.mp4"), strings.NewReader("fixture"), 7); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("已取消的复制仍有残留: %v %v", files, err)
	}
}
