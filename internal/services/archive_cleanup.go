package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/google/uuid"

	"video-server/internal/models"
	"video-server/pkg/ffmpeg"
)

func (s *ArchiveImportService) DeleteBatch(ctx context.Context, batchID uuid.UUID) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,47))`, batchID.String()); err != nil {
		return err
	}
	var locked uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT id FROM archive_import_batches WHERE id=$1`, batchID).Scan(&locked); err != nil {
		return err
	}
	var active bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM archive_import_workspace_jobs WHERE batch_id=$1 AND state IN ('queued','running'))`, batchID).Scan(&active); err != nil {
		return err
	}
	if active {
		return ErrArchiveBatchBusy
	}
	batch, err := s.GetBatch(ctx, batchID)
	if err != nil {
		return err
	}
	if err := validateArchiveBatchDeletion(batch); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM archive_import_batches WHERE id=$1`, batchID); err != nil {
		return fmt.Errorf("delete archive batch: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return err
	}
	storageErr := removeArchiveBatchFiles(s.storageRoot, batch)
	if strings.TrimSpace(s.uploadTemp) == "" {
		return storageErr
	}
	// 此时已确认没有活跃任务，连同旧版 work 目录和中断的副本一起回收。
	if err := os.RemoveAll(s.archiveTempDir(batchID)); err != nil {
		return errors.Join(storageErr, fmt.Errorf("remove archive batch temp: %w", err))
	}
	return storageErr
}

// removeArchiveBatchFiles deletes the batch's original/extracted paths and, for
// the managed layout, the per-batch directory that contained them. Leaving that
// directory behind produced one empty (or .DS_Store-only) folder per deleted
// batch.
func removeArchiveBatchFiles(storageRoot string, batch models.ArchiveImportBatch) error {
	for _, path := range archiveBatchCleanupPaths(batch) {
		if path == "" {
			continue
		}
		if err := os.RemoveAll(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove archive batch path %s: %w", path, err)
		}
	}
	batchRoot := archiveBatchRootPath(storageRoot, batch)
	if batchRoot == "" {
		return nil
	}
	if err := os.RemoveAll(batchRoot); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove archive batch root %s: %w", batchRoot, err)
	}
	return nil
}

// archiveBatchRootPath returns the managed <storageRoot>/archive-imports/<batchID>
// directory for a batch whose stored paths still follow that layout. A custom or
// legacy path returns "" so deletion never removes an unrelated parent.
func archiveBatchRootPath(storageRoot string, batch models.ArchiveImportBatch) string {
	storage := strings.TrimSpace(storageRoot)
	if storage == "" {
		return ""
	}
	managed := filepath.Join(storage, "archive-imports")
	candidates := make([]string, 0, 2)
	if original := strings.TrimSpace(batch.OriginalPath); original != "" {
		candidates = append(candidates, filepath.Dir(filepath.Dir(original)))
	}
	if extracted := strings.TrimSpace(batch.ExtractedDir); extracted != "" {
		candidates = append(candidates, filepath.Dir(extracted))
	}
	for _, candidate := range candidates {
		rel, err := filepath.Rel(managed, candidate)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || strings.ContainsRune(rel, filepath.Separator) {
			continue
		}
		return candidate
	}
	return ""
}

func archiveBatchCleanupPaths(batch models.ArchiveImportBatch) []string {
	seen := map[string]struct{}{}
	paths := make([]string, 0, 4)
	appendPath := func(path string) {
		path = filepath.Clean(strings.TrimSpace(path))
		if path == "." || path == ".." || filepath.Dir(path) == path {
			return
		}
		if _, ok := seen[path]; ok {
			return
		}
		seen[path] = struct{}{}
		paths = append(paths, path)
	}

	appendPath(filepath.Dir(strings.TrimSpace(batch.OriginalPath)))
	appendPath(strings.TrimSpace(batch.ExtractedDir))
	return paths
}

func validateArchiveBatchDeletion(batch models.ArchiveImportBatch) error {
	switch strings.ToLower(strings.TrimSpace(batch.Status)) {
	case "uploaded", "extracting", "processing":
		return ErrArchiveBatchBusy
	}
	return nil
}

func (s *ArchiveImportService) archiveTempDir(batchID uuid.UUID) string {
	return filepath.Join(s.uploadTemp, "archive-imports", batchID.String())
}

func (s *ArchiveImportService) removeEmptyArchiveDir(dir string) {
	// 同批次的其他文件可能正在处理。仅原子删除空目录，不递归删除共享目录。
	if err := os.Remove(dir); err != nil && !os.IsNotExist(err) && !errors.Is(err, syscall.ENOTEMPTY) && !errors.Is(err, syscall.EEXIST) && s.logger != nil {
		s.logger.Warn("回收压缩包空目录失败", "path", dir, "error", err)
	}
}

func (s *ArchiveImportService) removeArchiveTempTree(dir string) {
	if err := os.RemoveAll(dir); err != nil && s.logger != nil {
		s.logger.Warn("回收压缩包临时目录失败", "path", dir, "error", err)
	}
}

func (s *ArchiveImportService) removeArchiveWorkFile(path string) {
	workDir := filepath.Dir(path)
	s.removeArchiveTempTree(workDir)
	s.removeEmptyArchiveDir(filepath.Dir(workDir))
}

func (s *ArchiveImportService) copyArchiveWorkFile(ctx context.Context, file models.ArchiveImportFileListItem) (string, error) {
	batchDir := s.archiveTempDir(file.BatchID)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if err := os.MkdirAll(batchDir, 0o755); err != nil {
			return "", fmt.Errorf("create archive temp dir: %w", err)
		}
		// 每次复制独占目录，避免同名文件、重试和并发回收互相影响。
		workDir, err := os.MkdirTemp(batchDir, "work-")
		if os.IsNotExist(err) {
			// 另一任务在创建工作目录前刚回收了空批次目录。
			continue
		}
		if err != nil {
			s.removeEmptyArchiveDir(batchDir)
			return "", fmt.Errorf("create archive work dir: %w", err)
		}
		target := filepath.Join(workDir, "source"+filepath.Ext(file.RelativePath))
		if err := ffmpeg.CopyFile(target, file.FilePath); err != nil {
			s.removeArchiveWorkFile(target)
			return "", fmt.Errorf("copy archive work file: %w", err)
		}
		return target, nil
	}
}
