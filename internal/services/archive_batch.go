package services

import (
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"video-server/internal/models"
)

func (s *ArchiveImportService) ListBatches(ctx context.Context, page, pageSize int) ([]models.ArchiveImportBatchListItem, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	var total int
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM archive_import_batches`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count archive batches: %w", err)
	}

	rows, err := s.db.Query(ctx, `
SELECT id, title, original_filename, archive_format, status, COALESCE(last_error, ''), COALESCE(encoding_mode, ''), COALESCE(encoding_requested_mode, 'auto'), total_entries, processable_entries, processed_entries, skipped_entries, failed_entries, created_at, updated_at, completed_at
FROM archive_import_batches
ORDER BY created_at DESC
LIMIT $1 OFFSET $2
`, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list archive batches: %w", err)
	}
	defer rows.Close()

	items := make([]models.ArchiveImportBatchListItem, 0, pageSize)
	for rows.Next() {
		var item models.ArchiveImportBatchListItem
		if err := rows.Scan(&item.ID, &item.Title, &item.OriginalFilename, &item.ArchiveFormat, &item.Status, &item.LastError, &item.EncodingMode, &item.EncodingRequestedMode, &item.TotalEntries, &item.ProcessableEntries, &item.ProcessedEntries, &item.SkippedEntries, &item.FailedEntries, &item.CreatedAt, &item.UpdatedAt, &item.CompletedAt); err != nil {
			return nil, 0, fmt.Errorf("scan archive batch: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate archive batch: %w", err)
	}
	return items, total, nil
}

func (s *ArchiveImportService) GetBatch(ctx context.Context, batchID uuid.UUID) (models.ArchiveImportBatch, error) {
	var batch models.ArchiveImportBatch
	var defaultTagsRaw, defaultVideoCollectionsRaw, defaultImageCollectionsRaw []byte
	if err := s.db.QueryRow(ctx, `
SELECT
  id,
  user_id,
  COALESCE(title, ''),
  COALESCE(original_filename, ''),
  COALESCE(archive_format, ''),
  COALESCE(original_path, ''),
  COALESCE(extracted_dir, ''),
  COALESCE(status, ''),
  COALESCE(last_error, ''),
  COALESCE(encoding_mode, ''),
  COALESCE(encoding_requested_mode, 'auto'),
  COALESCE(total_entries, 0),
  COALESCE(processable_entries, 0),
  COALESCE(processed_entries, 0),
  COALESCE(skipped_entries, 0),
  COALESCE(failed_entries, 0),
  COALESCE(default_title_prefix, ''),
  COALESCE(default_description, ''),
  COALESCE(default_tags, '[]'::jsonb),
  COALESCE(default_video_collection_ids, '[]'::jsonb),
  COALESCE(default_image_collection_ids, '[]'::jsonb),
  created_at,
  updated_at,
  completed_at
FROM archive_import_batches
WHERE id = $1
`, batchID).Scan(
		&batch.ID,
		&batch.UserID,
		&batch.Title,
		&batch.OriginalFilename,
		&batch.ArchiveFormat,
		&batch.OriginalPath,
		&batch.ExtractedDir,
		&batch.Status,
		&batch.LastError,
		&batch.EncodingMode,
		&batch.EncodingRequestedMode,
		&batch.TotalEntries,
		&batch.ProcessableEntries,
		&batch.ProcessedEntries,
		&batch.SkippedEntries,
		&batch.FailedEntries,
		&batch.DefaultTitlePrefix,
		&batch.DefaultDescription,
		&defaultTagsRaw,
		&defaultVideoCollectionsRaw,
		&defaultImageCollectionsRaw,
		&batch.CreatedAt,
		&batch.UpdatedAt,
		&batch.CompletedAt,
	); err != nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("get archive batch: %w", err)
	}
	if err := json.Unmarshal(defaultTagsRaw, &batch.DefaultTags); err != nil {
		batch.DefaultTags = nil
	}
	if err := json.Unmarshal(defaultVideoCollectionsRaw, &batch.DefaultVideoCollectionIDs); err != nil {
		batch.DefaultVideoCollectionIDs = nil
	}
	if err := json.Unmarshal(defaultImageCollectionsRaw, &batch.DefaultImageCollectionIDs); err != nil {
		batch.DefaultImageCollectionIDs = nil
	}
	return batch, nil
}

func (s *ArchiveImportService) UploadArchive(ctx context.Context, in ArchiveImportUploadInput, fileHeader *multipart.FileHeader) (models.ArchiveImportBatch, error) {
	if fileHeader == nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("archive file is required")
	}
	format, err := detectArchiveFormat(fileHeader.Filename)
	if err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if in.HasPassword && strings.TrimSpace(in.Password) == "" {
		return models.ArchiveImportBatch{}, fmt.Errorf("archive password is required")
	}

	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = strings.TrimSuffix(strings.TrimSpace(fileHeader.Filename), filepath.Ext(fileHeader.Filename))
		if title == "" {
			title = "untitled"
		}
	}
	batchID := uuid.New()
	batchRoot := filepath.Join(s.storageRoot, "archive-imports", batchID.String())
	originalDir := filepath.Join(batchRoot, "original")
	extractedDir := filepath.Join(batchRoot, "extracted")
	if err := os.MkdirAll(originalDir, 0o755); err != nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("create archive original dir: %w", err)
	}
	registered := false
	defer func() {
		if !registered {
			// 入库登记前产生的原包和未写完的副本只属于本次新建批次。
			s.removeArchiveTempTree(batchRoot)
		}
	}()
	originalFilename := filepath.Base(strings.TrimSpace(fileHeader.Filename))
	if originalFilename == "." || originalFilename == string(filepath.Separator) || originalFilename == "" {
		originalFilename = batchID.String() + "." + format
	}
	src, err := fileHeader.Open()
	if err != nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("open archive upload: %w", err)
	}
	defer src.Close()

	originalPath := filepath.Join(originalDir, originalFilename)
	if err := writeArchiveCopy(ctx, originalPath, src, fileHeader.Size); err != nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("保存上传压缩包失败: %w", err)
	}
	if detected, err := detectArchiveFormatByContent(originalPath); err == nil {
		format = detected
	}

	batch := models.ArchiveImportBatch{
		ID:                        batchID,
		UserID:                    &in.UserID,
		Title:                     title,
		OriginalFilename:          fileHeader.Filename,
		ArchiveFormat:             format,
		OriginalPath:              originalPath,
		ExtractedDir:              extractedDir,
		Status:                    "uploaded",
		LastError:                 "",
		EncodingMode:              "",
		EncodingRequestedMode:     archiveEncodingAuto,
		DefaultTitlePrefix:        title,
		DefaultDescription:        strings.TrimSpace(in.DefaultDescription),
		DefaultTags:               normalizeArchiveTags(in.DefaultTags),
		DefaultVideoCollectionIDs: dedupeArchiveUUIDs(in.DefaultVideoCollectionIDs),
		DefaultImageCollectionIDs: dedupeArchiveUUIDs(in.DefaultImageCollectionIDs),
	}
	if err := s.insertArchiveBatch(ctx, batch); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	registered = true

	if err := s.enqueueArchiveExtract(ctx, batchID, batch, passwordForInput(in), batch.EncodingRequestedMode); err != nil {
		return models.ArchiveImportBatch{}, err
	}

	refreshed, err := s.GetBatch(ctx, batchID)
	if err != nil {
		return models.ArchiveImportBatch{}, err
	}
	return refreshed, nil
}

// ImportLocalArchive creates a batch from a local file that was not uploaded
// through multipart, such as a completed cloud download. The source is copied
// into the batch original directory, so the batch never references or deletes
// the download directory.
func (s *ArchiveImportService) ImportLocalArchive(ctx context.Context, in ArchiveImportUploadInput, sourcePath string) (models.ArchiveImportBatch, error) {
	sourcePath = strings.TrimSpace(sourcePath)
	if sourcePath == "" {
		return models.ArchiveImportBatch{}, fmt.Errorf("archive source path is required")
	}
	info, err := os.Stat(sourcePath)
	if err != nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("stat archive source: %w", err)
	}
	if !info.Mode().IsRegular() {
		return models.ArchiveImportBatch{}, fmt.Errorf("archive source is not a regular file")
	}
	filename := filepath.Base(sourcePath)
	format, err := detectArchiveFormatForFile(filename, sourcePath)
	if err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if in.HasPassword && strings.TrimSpace(in.Password) == "" {
		return models.ArchiveImportBatch{}, fmt.Errorf("archive password is required")
	}

	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = strings.TrimSuffix(filename, filepath.Ext(filename))
		if title == "" {
			title = "untitled"
		}
	}
	batchID := uuid.New()
	batchRoot := filepath.Join(s.storageRoot, "archive-imports", batchID.String())
	originalDir := filepath.Join(batchRoot, "original")
	extractedDir := filepath.Join(batchRoot, "extracted")
	if err := os.MkdirAll(originalDir, 0o755); err != nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("create archive original dir: %w", err)
	}

	originalFilename := filename
	if originalFilename == "." || originalFilename == string(filepath.Separator) || originalFilename == "" {
		originalFilename = batchID.String() + "." + format
	}
	originalPath := filepath.Join(originalDir, originalFilename)
	source, err := os.Open(sourcePath)
	if err != nil {
		s.removeArchiveTempTree(batchRoot)
		return models.ArchiveImportBatch{}, fmt.Errorf("打开本地压缩包失败: %w", err)
	}
	defer source.Close()
	if err := writeArchiveCopy(ctx, originalPath, source, info.Size()); err != nil {
		s.removeArchiveTempTree(batchRoot)
		return models.ArchiveImportBatch{}, fmt.Errorf("复制压缩包失败: %w", err)
	}

	batch := models.ArchiveImportBatch{
		ID:                        batchID,
		UserID:                    &in.UserID,
		Title:                     title,
		OriginalFilename:          filename,
		ArchiveFormat:             format,
		OriginalPath:              originalPath,
		ExtractedDir:              extractedDir,
		Status:                    "uploaded",
		LastError:                 "",
		EncodingMode:              "",
		EncodingRequestedMode:     archiveEncodingAuto,
		DefaultTitlePrefix:        title,
		DefaultDescription:        strings.TrimSpace(in.DefaultDescription),
		DefaultTags:               normalizeArchiveTags(in.DefaultTags),
		DefaultVideoCollectionIDs: dedupeArchiveUUIDs(in.DefaultVideoCollectionIDs),
		DefaultImageCollectionIDs: dedupeArchiveUUIDs(in.DefaultImageCollectionIDs),
	}
	if err := s.insertArchiveBatch(ctx, batch); err != nil {
		_ = os.RemoveAll(batchRoot)
		return models.ArchiveImportBatch{}, err
	}

	if err := s.enqueueArchiveExtract(ctx, batchID, batch, passwordForInput(in), batch.EncodingRequestedMode); err != nil {
		if refreshed, getErr := s.GetBatch(ctx, batchID); getErr == nil {
			return refreshed, err
		}
		return batch, err
	}

	refreshed, err := s.GetBatch(ctx, batchID)
	if err != nil {
		return models.ArchiveImportBatch{}, err
	}
	return refreshed, nil
}

func (s *ArchiveImportService) GetBatchWithFiles(ctx context.Context, batchID uuid.UUID) (models.ArchiveImportBatch, []models.ArchiveImportFileListItem, error) {
	batch, err := s.GetBatch(ctx, batchID)
	if err != nil {
		return models.ArchiveImportBatch{}, nil, err
	}
	files, err := s.ListFiles(ctx, batchID)
	if err != nil {
		return models.ArchiveImportBatch{}, nil, err
	}
	return batch, files, nil
}

func (s *ArchiveImportService) RetryExtract(ctx context.Context, batchID uuid.UUID, password, requestedMode string) (models.ArchiveImportBatch, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return models.ArchiveImportBatch{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,47))`, batchID.String()); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	var locked uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT id FROM archive_import_batches WHERE id=$1`, batchID).Scan(&locked); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	var protected bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM archive_import_workspace_jobs WHERE batch_id=$1 AND state IN ('queued','running')) OR EXISTS(SELECT 1 FROM archive_import_files WHERE batch_id=$1 AND (status IN ('ready','existing','processing') OR linked_video_id IS NOT NULL OR linked_image_id IS NOT NULL))`, batchID).Scan(&protected); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if protected {
		return models.ArchiveImportBatch{}, fmt.Errorf("存在已入库或处理中文件，不能重新解压")
	}
	batch, err := s.GetBatch(ctx, batchID)
	if err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if batch.OriginalPath == "" || batch.ExtractedDir == "" {
		return models.ArchiveImportBatch{}, fmt.Errorf("batch paths missing")
	}
	requestedMode = archiveEncodingRequestedModeForFormat(batch.ArchiveFormat, requestedMode)
	if batch.Status == "uploaded" || batch.Status == "extracting" || batch.Status == "processing" {
		return models.ArchiveImportBatch{}, ErrArchiveBatchBusy
	}
	if _, err = tx.Exec(ctx, `DELETE FROM archive_import_workspaces WHERE batch_id=$1`, batchID); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM archive_import_files WHERE batch_id=$1`, batchID); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE archive_import_batches SET status='extracting',workspace_generation=TRUE,extract_attempt=gen_random_uuid(), extract_progress='{"stage":"preparing"}',total_entries=0,processable_entries=0,processed_entries=0,failed_entries=0,skipped_entries=0,completed_at=NULL,updated_at=NOW() WHERE id=$1`, batchID); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if err := s.enqueueArchiveExtract(ctx, batchID, batch, strings.TrimSpace(password), requestedMode); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	return s.GetBatch(ctx, batchID)
}

func (s *ArchiveImportService) insertArchiveBatch(ctx context.Context, batch models.ArchiveImportBatch) error {
	defaultTagsRaw, err := json.Marshal(batch.DefaultTags)
	if err != nil {
		return fmt.Errorf("marshal default tags: %w", err)
	}
	defaultVideoCollectionsRaw, err := json.Marshal(batch.DefaultVideoCollectionIDs)
	if err != nil {
		return fmt.Errorf("marshal default video collections: %w", err)
	}
	defaultImageCollectionsRaw, err := json.Marshal(batch.DefaultImageCollectionIDs)
	if err != nil {
		return fmt.Errorf("marshal default image collections: %w", err)
	}
	_, err = s.db.Exec(ctx, `
INSERT INTO archive_import_batches (
  id, user_id, title, original_filename, archive_format, original_path, extracted_dir, status, last_error,
  encoding_mode, encoding_requested_mode, default_title_prefix, default_description, default_tags,
  default_video_collection_ids, default_image_collection_ids, workspace_generation
)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,TRUE)
`, batch.ID, batch.UserID, batch.Title, batch.OriginalFilename, batch.ArchiveFormat, batch.OriginalPath, batch.ExtractedDir, batch.Status, batch.LastError, batch.EncodingMode, batch.EncodingRequestedMode, batch.DefaultTitlePrefix, batch.DefaultDescription, defaultTagsRaw, defaultVideoCollectionsRaw, defaultImageCollectionsRaw)
	if err != nil {
		return fmt.Errorf("insert archive batch: %w", err)
	}
	return nil
}

func (s *ArchiveImportService) updateArchiveBatchExtractSuccess(ctx context.Context, batchID uuid.UUID, requestedMode, encodingMode string) error {
	_, err := s.db.Exec(ctx, `
UPDATE archive_import_batches
SET encoding_mode=$2, encoding_requested_mode=$3, last_error='', updated_at=NOW()
WHERE id=$1
`, batchID, normalizeArchiveEncodingModeValue(encodingMode), normalizeArchiveEncodingRequestedModeValue(requestedMode))
	if err != nil {
		return fmt.Errorf("update archive batch extract success: %w", err)
	}
	return nil
}

func (s *ArchiveImportService) updateArchiveBatchExtractFailure(ctx context.Context, batchID uuid.UUID, status, lastError, requestedMode string) error {
	_, err := s.db.Exec(ctx, `
UPDATE archive_import_batches
SET status=$2, last_error=$3, encoding_requested_mode=$4, updated_at=NOW()
WHERE id=$1
`, batchID, status, sanitizeArchiveText(lastError), normalizeArchiveEncodingRequestedModeValue(requestedMode))
	if err != nil {
		return fmt.Errorf("update archive batch extract failure: %w", err)
	}
	return nil
}

func passwordForInput(in ArchiveImportUploadInput) string {
	if !in.HasPassword {
		return ""
	}
	return strings.TrimSpace(in.Password)
}
