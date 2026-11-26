package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"video-server/internal/models"
)

func TestResolveDramaImportSourceSingleFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	videoPath := filepath.Join(dir, "07.mp4")
	if err := os.WriteFile(videoPath, []byte("fake-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(videoPath)
	if err != nil {
		t.Fatal(err)
	}

	kind, format, episodeNo, err := resolveDramaImportSource(videoPath, info, 0)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if kind != "file" || format != "" || episodeNo != 7 {
		t.Fatalf("got kind=%s format=%s episode=%d", kind, format, episodeNo)
	}

	_, _, episodeNo, err = resolveDramaImportSource(videoPath, info, 12)
	if err != nil || episodeNo != 12 {
		t.Fatalf("explicit episode = %d, err=%v", episodeNo, err)
	}

	if _, _, _, err := resolveDramaImportSource(videoPath, info, 10000); err == nil {
		t.Fatal("expected out-of-range episode error")
	}
}

func TestResolveDramaImportSourceRejectsDirectoryEpisode(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := resolveDramaImportSource(dir, info, 3); err == nil {
		t.Fatal("directory import must not accept an episode number")
	}
}

func TestResolveDramaImportSourceArchiveIgnoresEpisode(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	archivePath := filepath.Join(dir, "drama.zip")
	// zip local file header magic is enough for detectArchiveFormatByContent.
	if err := os.WriteFile(archivePath, []byte("PK\x03\x04rest"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	kind, format, episodeNo, err := resolveDramaImportSource(archivePath, info, 0)
	if err != nil || kind != "archive" || format != "zip" || episodeNo != 0 {
		t.Fatalf("archive resolve = %s/%s/%d err=%v", kind, format, episodeNo, err)
	}
	if _, _, _, err := resolveDramaImportSource(archivePath, info, 2); err == nil {
		t.Fatal("archive import must not accept an episode number")
	}
}

type fakeDramaTaskStore struct {
	markedID int64
	markedBy *uuid.UUID
}

func (f *fakeDramaTaskStore) GetByID(ctx context.Context, id int64) (models.CloudDownloadTask, error) {
	return models.CloudDownloadTask{}, nil
}

func (f *fakeDramaTaskStore) MarkLocalFileDeleted(ctx context.Context, id int64, deletedBy *uuid.UUID) error {
	f.markedID = id
	f.markedBy = deletedBy
	return nil
}

func TestDeleteImportedDramaSource(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	source := filepath.Join(dir, "drama.zip")
	if err := os.WriteFile(source, []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	taskID := int64(42)
	userID := uuid.New()
	store := &fakeDramaTaskStore{}
	svc := &DramaImportService{cloudTasks: store}

	svc.deleteImportedSource(context.Background(), models.DramaImportBatch{
		SourceKind:  "archive",
		SourcePath:  source,
		CloudTaskID: &taskID,
		CreatedBy:   &userID,
	})
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatalf("source still exists: %v", err)
	}
	if store.markedID != taskID || store.markedBy == nil || *store.markedBy != userID {
		t.Fatalf("task not marked deleted: %+v", store)
	}
}

func TestDeleteImportedDramaSourceKeepsDirectory(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	taskID := int64(7)
	store := &fakeDramaTaskStore{}
	svc := &DramaImportService{cloudTasks: store}

	svc.deleteImportedSource(context.Background(), models.DramaImportBatch{
		SourceKind:  "directory",
		SourcePath:  dir,
		CloudTaskID: &taskID,
	})
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("directory removed: %v", err)
	}
	if store.markedID != 0 {
		t.Fatal("directory source must not mark task deleted")
	}
}
