package services

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/gabriel-vasile/mimetype"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"

	"video-server/internal/hashutil"
	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/pkg/ffmpeg"
)

var (
	ErrArchiveUnsupportedFormat = errors.New("unsupported archive format")
	ErrArchiveUnsupportedMethod = errors.New("archive compression method is not supported")
	ErrArchiveHeaders           = errors.New("压缩包头部解析失败（Headers Error）")
	ErrArchivePasswordRequired  = errors.New("archive password required")
	ErrArchiveNestedArchive     = errors.New("nested archive is not allowed")
	ErrArchiveBatchBusy         = errors.New("archive batch is processing")
	ErrArchiveEncodingRequired  = errors.New("archive entry encoding requires manual selection")
	ErrArchiveEntryNameConflict = errors.New("archive entry names conflict after decoding")
)

const (
	archiveEncodingAuto             = "auto"
	archiveEncodingUTF8             = "utf8"
	archiveEncodingGBK              = "gbk"
	archiveNestedExtractMaxDepth    = 3
	archiveNestedExtractMaxArchives = 64
)

type archiveExtractState struct {
	nestedArchives int
}

type ArchiveImportService struct {
	db          archiveImportDB
	uploadSvc   archiveImportUploadService
	imageSvc    *ImageService
	repo        *repository.VideoRepository
	enqueuer    archiveImportEnqueuer
	storageRoot string
	uploadTemp  string
	logger      *slog.Logger
}

type archiveImportDB interface {
	Begin(context.Context) (pgx.Tx, error)
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type archiveImportUploadService interface {
	PreviewUploadedFile(context.Context, LocalUploadInput) (UploadPreview, error)
	SaveUploadedFile(context.Context, LocalUploadInput, int64) (UploadResult, error)
}

type ArchiveImportUploadInput struct {
	UserID                    uuid.UUID
	Title                     string
	DefaultDescription        string
	DefaultTags               []string
	DefaultVideoCollectionIDs []uuid.UUID
	DefaultImageCollectionIDs []uuid.UUID
	HasPassword               bool
	Password                  string
}

type ArchiveImportFileUpdateInput struct {
	Title              string
	Description        string
	Tags               []string
	VideoType          string
	VideoCollectionIDs []uuid.UUID
	ImageCollectionIDs []uuid.UUID
}

type archiveImportEnqueuer interface {
	EnqueueTranscode(videoID, inputPath, outputDir, targetFormat string, force bool) error
	EnqueueScrapeMovie(videoID, filePath, filename string) error
	EnqueueScrapeAV(videoID, filePath, filename string) error
	EnqueueArchiveExtract(batchID uuid.UUID, password string) error
}

func (s *ArchiveImportService) ProcessExtractTask(ctx context.Context, batchID uuid.UUID, password string) error {
	batch, err := s.GetBatch(ctx, batchID)
	if err != nil {
		return err
	}
	if batch.OriginalPath == "" || batch.ExtractedDir == "" {
		return fmt.Errorf("batch paths missing")
	}
	if batch.Status == "processing" {
		return nil
	}
	requestedMode := batch.EncodingRequestedMode
	if requestedMode == "" {
		requestedMode = archiveEncodingAuto
	}
	actualEncodingMode, err := s.extractArchive(ctx, batch.ArchiveFormat, batch.OriginalPath, batch.ExtractedDir, strings.TrimSpace(password), requestedMode)
	if err != nil {
		status := archiveBatchFailureStatus(batch, requestedMode, err)
		if updateErr := s.updateArchiveBatchExtractFailure(ctx, batchID, status, err.Error(), requestedMode); updateErr != nil {
			return updateErr
		}
		return err
	}
	if updateErr := s.updateArchiveBatchExtractSuccess(ctx, batchID, requestedMode, actualEncodingMode); updateErr != nil {
		return updateErr
	}
	if err := s.recordArchiveEntries(ctx, batchID, batch); err != nil {
		_ = s.updateArchiveBatchExtractFailure(ctx, batchID, "failed", err.Error(), requestedMode)
		return err
	}
	if err := s.refreshArchiveBatchStats(ctx, batchID); err != nil {
		_ = s.updateArchiveBatchExtractFailure(ctx, batchID, "failed", err.Error(), requestedMode)
		return err
	}
	return nil
}

func (s *ArchiveImportService) enqueueArchiveExtract(ctx context.Context, batchID uuid.UUID, batch models.ArchiveImportBatch, password, requestedMode string) error {
	if s.enqueuer == nil {
		return fmt.Errorf("archive extract queue unavailable")
	}
	if strings.TrimSpace(requestedMode) == "" {
		requestedMode = batch.EncodingRequestedMode
	}
	if err := s.updateArchiveBatchExtractFailure(ctx, batchID, "extracting", "", requestedMode); err != nil {
		return err
	}
	return s.enqueuer.EnqueueArchiveExtract(batchID, password)
}

type archiveImportFileMeta struct {
	RelativePath       string
	FilePath           string
	EntryType          string
	MediaKind          string
	VideoType          string
	FileSize           int64
	MIMEType           string
	Status             string
	Reason             string
	Title              string
	Description        string
	Tags               []string
	VideoCollectionIDs []uuid.UUID
	ImageCollectionIDs []uuid.UUID
	Metadata           map[string]any
}

type archiveImportFileRow struct {
	models.ArchiveImportFile
	TagsRaw               []byte
	VideoCollectionIDsRaw []byte
	ImageCollectionIDsRaw []byte
	MetadataRaw           []byte
}

func NewArchiveImportService(db *pgxpool.Pool, uploadSvc *UploadService, imageSvc *ImageService, repo *repository.VideoRepository, enqueuer archiveImportEnqueuer, storageRoot, uploadTemp string, logger *slog.Logger) *ArchiveImportService {
	return &ArchiveImportService{
		db:          db,
		uploadSvc:   uploadSvc,
		imageSvc:    imageSvc,
		repo:        repo,
		enqueuer:    enqueuer,
		storageRoot: storageRoot,
		uploadTemp:  uploadTemp,
		logger:      logger,
	}
}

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

func (s *ArchiveImportService) ListFiles(ctx context.Context, batchID uuid.UUID) ([]models.ArchiveImportFileListItem, error) {
	rows, err := s.db.Query(ctx, archiveImportFileSelectSQL(`
WHERE f.batch_id = $1
ORDER BY f.relative_path ASC
`), batchID)
	if err != nil {
		return nil, fmt.Errorf("list archive files: %w", err)
	}
	defer rows.Close()

	items := make([]models.ArchiveImportFileListItem, 0, 64)
	for rows.Next() {
		item, scanErr := scanArchiveImportFileRecord(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan archive file: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate archive files: %w", err)
	}
	return items, nil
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
	tempDir := s.archiveTempDir(batchID)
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
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("create archive temp dir: %w", err)
	}

	defer s.removeEmptyArchiveDir(tempDir)
	originalFilename := filepath.Base(strings.TrimSpace(fileHeader.Filename))
	if originalFilename == "." || originalFilename == string(filepath.Separator) || originalFilename == "" {
		originalFilename = batchID.String() + "." + format
	}
	tempPath := filepath.Join(tempDir, originalFilename)
	src, err := fileHeader.Open()
	if err != nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("open archive upload: %w", err)
	}
	defer src.Close()

	dst, err := os.Create(tempPath)
	if err != nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("create archive temp file: %w", err)
	}
	defer func() {
		if err := os.Remove(tempPath); err != nil && !os.IsNotExist(err) && s.logger != nil {
			s.logger.Warn("删除压缩包上传临时文件失败", "path", tempPath, "error", err)
		}
	}()
	written, err := io.Copy(dst, src)
	if err != nil {
		dst.Close()
		return models.ArchiveImportBatch{}, fmt.Errorf("write archive temp file: %w", err)
	}
	if fileHeader.Size >= 0 && written != fileHeader.Size {
		dst.Close()
		return models.ArchiveImportBatch{}, fmt.Errorf("archive upload incomplete: received %d bytes, expected %d", written, fileHeader.Size)
	}
	if err := dst.Close(); err != nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("close archive temp file: %w", err)
	}

	originalPath := filepath.Join(originalDir, originalFilename)
	if err := ffmpeg.CopyFile(originalPath, tempPath); err != nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("copy archive to storage: %w", err)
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
		_ = s.updateArchiveBatchExtractFailure(ctx, batchID, "failed", err.Error(), batch.EncodingRequestedMode)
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
	tempPath := originalPath + ".part"
	if err := ffmpeg.CopyFile(tempPath, sourcePath); err != nil {
		_ = os.Remove(tempPath)
		_ = os.RemoveAll(batchRoot)
		return models.ArchiveImportBatch{}, fmt.Errorf("copy archive to storage: %w", err)
	}
	if err := os.Rename(tempPath, originalPath); err != nil {
		_ = os.Remove(tempPath)
		_ = os.RemoveAll(batchRoot)
		return models.ArchiveImportBatch{}, fmt.Errorf("finalize archive copy: %w", err)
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
		_ = s.updateArchiveBatchExtractFailure(ctx, batchID, "failed", err.Error(), batch.EncodingRequestedMode)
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

func (s *ArchiveImportService) GetFile(ctx context.Context, fileID uuid.UUID) (models.ArchiveImportFileListItem, error) {
	return s.getArchiveFile(ctx, fileID)
}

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

func (s *ArchiveImportService) UpdateFile(ctx context.Context, fileID uuid.UUID, in ArchiveImportFileUpdateInput) (models.ArchiveImportFileListItem, error) {
	file, err := s.getArchiveFile(ctx, fileID)
	if err != nil {
		return models.ArchiveImportFileListItem{}, err
	}
	batch, err := s.GetBatch(ctx, file.BatchID)
	if err != nil {
		return models.ArchiveImportFileListItem{}, err
	}
	var group *models.ArchiveImportGroup
	if file.GroupID != nil {
		groupValue, getErr := s.GetGroup(ctx, *file.GroupID)
		if getErr != nil {
			return models.ArchiveImportFileListItem{}, getErr
		}
		group = &groupValue
	}
	defaults := resolveArchiveImportFileDefaults(file, batch, group)
	overrides := archiveImportFieldOverridesForFile(file, batch, group)

	title := strings.TrimSpace(in.Title)
	if title == "" || title == strings.TrimSpace(defaults.Title) {
		file.Title = defaults.Title
		overrides.Title = false
	} else {
		file.Title = title
		overrides.Title = true
	}

	description := strings.TrimSpace(in.Description)
	if description == strings.TrimSpace(defaults.Description) {
		file.Description = defaults.Description
		overrides.Description = false
	} else {
		file.Description = description
		overrides.Description = true
	}

	tags := normalizeArchiveTags(in.Tags)
	if sameArchiveStringSet(tags, defaults.Tags) {
		file.Tags = append([]string{}, defaults.Tags...)
		overrides.Tags = false
	} else {
		file.Tags = append([]string{}, tags...)
		overrides.Tags = true
	}

	videoType := strings.ToLower(strings.TrimSpace(in.VideoType))
	if file.MediaKind != "video" {
		videoType = strings.ToLower(strings.TrimSpace(file.VideoType))
	}
	if videoType == "" {
		videoType = "short"
	}
	if videoType != "short" && videoType != "movie" && videoType != "av" {
		return models.ArchiveImportFileListItem{}, fmt.Errorf("不支持的视频类型: %s", videoType)
	}
	if file.MediaKind == "video" && strings.EqualFold(videoType, defaults.VideoType) {
		file.VideoType = defaults.VideoType
		overrides.VideoType = false
	} else {
		file.VideoType = videoType
		overrides.VideoType = file.MediaKind == "video"
	}

	videoCollections := dedupeArchiveUUIDs(in.VideoCollectionIDs)
	if file.MediaKind != "video" {
		videoCollections = nil
	}
	if sameArchiveUUIDSet(videoCollections, defaults.VideoCollectionIDs) {
		file.VideoCollectionIDs = append([]uuid.UUID{}, defaults.VideoCollectionIDs...)
		overrides.VideoCollectionIDs = false
	} else {
		file.VideoCollectionIDs = append([]uuid.UUID{}, videoCollections...)
		overrides.VideoCollectionIDs = file.MediaKind == "video"
	}

	imageCollections := dedupeArchiveUUIDs(in.ImageCollectionIDs)
	if file.MediaKind == "video" {
		imageCollections, err = normalizeArchiveVideoImageCollectionIDs(imageCollections)
		if err != nil {
			return models.ArchiveImportFileListItem{}, err
		}
	} else if file.MediaKind != "image" {
		imageCollections = nil
	}
	if sameArchiveUUIDSet(imageCollections, defaults.ImageCollectionIDs) {
		file.ImageCollectionIDs = append([]uuid.UUID{}, defaults.ImageCollectionIDs...)
		overrides.ImageCollectionIDs = false
	} else {
		file.ImageCollectionIDs = append([]uuid.UUID{}, imageCollections...)
		overrides.ImageCollectionIDs = file.MediaKind == "video" || file.MediaKind == "image"
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return models.ArchiveImportFileListItem{}, fmt.Errorf("begin archive file update tx: %w", err)
	}
	defer tx.Rollback(ctx)
	if err := updateArchiveImportFileStateTx(ctx, tx, file, overrides); err != nil {
		return models.ArchiveImportFileListItem{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return models.ArchiveImportFileListItem{}, fmt.Errorf("commit archive file update tx: %w", err)
	}
	return s.getArchiveFile(ctx, fileID)
}

func (s *ArchiveImportService) ProcessFile(ctx context.Context, fileID uuid.UUID) (models.ArchiveImportFileListItem, error) {
	return s.processArchiveFile(ctx, fileID, nil)
}

func (s *ArchiveImportService) processArchiveFile(ctx context.Context, fileID uuid.UUID, snapshot *ArchiveWorkspaceValues) (models.ArchiveImportFileListItem, error) {
	file, err := s.getArchiveFile(ctx, fileID)
	if err != nil {
		return models.ArchiveImportFileListItem{}, err
	}
	batch, err := s.GetBatch(ctx, file.BatchID)
	if err != nil {
		return models.ArchiveImportFileListItem{}, err
	}
	if snapshot != nil && snapshot.GroupRelations && (file.LinkedVideoID != nil || file.LinkedImageID != nil) {
		applySnapshotCollections(&file, snapshot)
		return s.alignAndReloadArchiveFile(ctx, file, batch)
	}
	if file.Status == "ready" || file.Status == "existing" {
		// 已入库文件不再重建媒体；但要按当前批次/分组配置做一次幂等关系对齐，
		// 否则事后修改合集或重复点击入库永远不会补到正式记录上。
		applySnapshotCollections(&file, snapshot)
		return s.alignAndReloadArchiveFile(ctx, file, batch)
	}
	if file.Status == "skipped" {
		return file, nil
	}
	if file.EntryType != "file" || (file.MediaKind != "video" && file.MediaKind != "image") {
		return models.ArchiveImportFileListItem{}, fmt.Errorf("file is not processable")
	}
	if err := s.markArchiveFileProcessing(ctx, fileID); err != nil {
		return models.ArchiveImportFileListItem{}, err
	}
	file, err = s.getArchiveFile(ctx, fileID)
	if err != nil {
		_ = s.updateArchiveFileFailure(ctx, fileID, err.Error())
		return models.ArchiveImportFileListItem{}, err
	}

	workPath, err := s.copyArchiveWorkFile(ctx, file)
	if err != nil {
		_ = s.updateArchiveFileFailure(ctx, fileID, err.Error())
		return models.ArchiveImportFileListItem{}, err
	}
	defer s.removeArchiveWorkFile(workPath)

	if snapshot != nil {
		file.Title = snapshot.Title
		file.Description = snapshot.Description
		file.Tags = snapshot.Tags
		file.VideoType = snapshot.VideoType
		file.VideoCollectionIDs = snapshot.VideoCollectionIDs
		file.ImageCollectionIDs = snapshot.ImageCollectionIDs
		tagsRaw, e := json.Marshal(file.Tags)
		if e != nil {
			return models.ArchiveImportFileListItem{}, e
		}
		vcRaw, e := json.Marshal(file.VideoCollectionIDs)
		if e != nil {
			return models.ArchiveImportFileListItem{}, e
		}
		icRaw, e := json.Marshal(file.ImageCollectionIDs)
		if e != nil {
			return models.ArchiveImportFileListItem{}, e
		}
		if _, e = s.db.Exec(ctx, `UPDATE archive_import_files SET title=$2,description=$3,tags=$4,video_type=$5,video_collection_ids=$6,image_collection_ids=$7,updated_at=NOW() WHERE id=$1`, fileID, file.Title, file.Description, tagsRaw, archiveImportVideoTypeOrDefault(file.VideoType), vcRaw, icRaw); e != nil {
			return models.ArchiveImportFileListItem{}, e
		}
	}
	title := archiveFileTitleForProcessing(file, batch)
	if snapshot != nil {
		title = snapshot.Title
	}
	description := file.Description
	tags := append([]string{}, file.Tags...)
	if len(tags) == 0 {
		tags = []string{}
	}

	switch file.MediaKind {
	case "video":
		videoType := strings.TrimSpace(file.VideoType)
		if videoType == "" {
			videoType = "short"
		}
		archiveVideoCollections := dedupeArchiveUUIDs(file.VideoCollectionIDs)
		videoCollections := archiveVideoCollections
		if videoType != "short" {
			videoCollections = nil
		}
		imageCollectionIDs, err := archiveVideoImageCollectionsForProcessing(file, batch)
		if snapshot != nil {
			imageCollectionIDs = snapshot.ImageCollectionIDs
			err = nil
		}
		if err != nil {
			_ = s.updateArchiveFileFailure(ctx, fileID, err.Error())
			return models.ArchiveImportFileListItem{}, err
		}
		var videoImageCollectionID *uuid.UUID
		if len(imageCollectionIDs) > 0 {
			videoImageCollectionID = &imageCollectionIDs[0]
		}
		hash, err := hashutil.SHA256(workPath)
		if err != nil {
			_ = s.updateArchiveFileFailure(ctx, fileID, err.Error())
			return models.ArchiveImportFileListItem{}, fmt.Errorf("hash archive video work file: %w", err)
		}
		userID := uuid.Nil
		if batch.UserID != nil {
			userID = *batch.UserID
		}
		archiveFilename := filepath.Base(file.RelativePath)
		resultPreview, err := s.uploadSvc.PreviewUploadedFile(ctx, LocalUploadInput{
			UserID:            userID,
			FilePath:          workPath,
			Filename:          archiveFilename,
			FileSize:          file.FileSize,
			Title:             title,
			Desc:              description,
			Type:              videoType,
			Tags:              tags,
			CollectionIDs:     videoCollections,
			ImageCollectionID: videoImageCollectionID,
			Hash:              hash,
			HashVerified:      true,
		})
		if err != nil {
			_ = s.updateArchiveFileFailure(ctx, fileID, err.Error())
			return models.ArchiveImportFileListItem{}, err
		}
		sourcePath := workPath
		if !resultPreview.AlreadyExists {
			sourcePath, err = s.copyArchiveVideoSourceFile(resultPreview.VideoID, file, workPath)
		}
		if err != nil {
			_ = s.updateArchiveFileFailure(ctx, fileID, err.Error())
			return models.ArchiveImportFileListItem{}, err
		}
		saveFile := s.uploadSvc.SaveUploadedFile
		if snapshot != nil || resultPreview.AlreadyExists {
			if imported, ok := s.uploadSvc.(interface {
				SaveImportedFile(context.Context, LocalUploadInput, int64) (UploadResult, error)
			}); ok {
				saveFile = imported.SaveImportedFile
			}
		}
		result, err := saveFile(ctx, LocalUploadInput{
			UserID:            userID,
			FilePath:          sourcePath,
			Filename:          archiveFilename,
			FileSize:          file.FileSize,
			Title:             title,
			Desc:              description,
			Type:              videoType,
			Tags:              tags,
			CollectionIDs:     videoCollections,
			ImageCollectionID: videoImageCollectionID,
			Hash:              hash,
			HashVerified:      true,
			VideoID:           resultPreview.VideoID,
		}, 0)
		if err != nil {
			_ = s.updateArchiveFileFailure(ctx, fileID, err.Error())
			return models.ArchiveImportFileListItem{}, err
		}
		addedCollections := 0
		if len(archiveVideoCollections) > 0 && (videoType != "short" || snapshot != nil) && !result.SkippedPendingDelete {
			if s.repo == nil {
				_ = s.updateArchiveFileFailure(ctx, fileID, "video repository unavailable")
				return models.ArchiveImportFileListItem{}, fmt.Errorf("video repository unavailable")
			}
			added, addErr := s.repo.AddVideoCollectionsByIDsAnyTypeReturningAdded(ctx, result.VideoID, archiveVideoCollections)
			if addErr != nil {
				_ = s.updateArchiveFileFailure(ctx, fileID, addErr.Error())
				return models.ArchiveImportFileListItem{}, addErr
			}
			addedCollections = added
		}
		if s.repo != nil {
			inheritedImageCollectionIDs, inheritErr := s.repo.ListInheritedImageCollectionIDs(ctx, result.VideoID)
			if inheritErr != nil {
				_ = s.updateArchiveFileFailure(ctx, fileID, inheritErr.Error())
				return models.ArchiveImportFileListItem{}, inheritErr
			}
			allImageCollectionIDs := append([]uuid.UUID{}, inheritedImageCollectionIDs...)
			allImageCollectionIDs = append(allImageCollectionIDs, imageCollectionIDs...)
			if result.SkippedPendingDelete {
				allImageCollectionIDs = nil
			}
			if relationErr := s.repo.AddVideoImageCollections(ctx, result.VideoID, dedupeArchiveUUIDs(allImageCollectionIDs), "archive_import"); relationErr != nil {
				_ = s.updateArchiveFileFailure(ctx, fileID, relationErr.Error())
				return models.ArchiveImportFileListItem{}, relationErr
			}
		}
		reason := ""
		if result.AlreadyExists {
			if result.SkippedPendingDelete {
				reason = archiveExistingVideoPendingDeleteReason
			} else {
				reason = archiveExistingVideoReason(result.AddedCollections + addedCollections)
			}
		}
		if err := s.markArchiveVideoFileProcessed(ctx, fileID, result.VideoID, result.AlreadyExists, result.Status, reason); err != nil {
			return models.ArchiveImportFileListItem{}, err
		}
		if snapshot == nil && !result.AlreadyExists && s.enqueuer != nil {
			if videoType == "short" {
				if err := s.enqueuer.EnqueueTranscode(result.VideoID.String(), result.InputPath, result.OutputDir, result.TargetFormat, false); err != nil {
					_ = s.updateArchiveFileFailure(ctx, fileID, err.Error())
					return models.ArchiveImportFileListItem{}, err
				}
			} else {
				var enqueueErr error
				switch videoType {
				case "movie":
					enqueueErr = s.enqueuer.EnqueueScrapeMovie(result.VideoID.String(), result.InputPath, filepath.Base(file.RelativePath))
				case "av":
					enqueueErr = s.enqueuer.EnqueueScrapeAV(result.VideoID.String(), result.InputPath, filepath.Base(file.RelativePath))
				}
				if enqueueErr != nil {
					_ = s.updateArchiveFileFailure(ctx, fileID, enqueueErr.Error())
					return models.ArchiveImportFileListItem{}, enqueueErr
				}
			}
		}
	case "image":
		userID := uuid.Nil
		if batch.UserID != nil {
			userID = *batch.UserID
		}
		result, err := s.imageSvc.saveFromLocalPath(ctx, SaveImageInput{
			UserID:        userID,
			Title:         title,
			Description:   description,
			CollectionIDs: file.ImageCollectionIDs,
		}, workPath, filepath.Base(file.RelativePath), 0)
		if err != nil {
			_ = s.updateArchiveFileFailure(ctx, fileID, err.Error())
			return models.ArchiveImportFileListItem{}, err
		}
		if result.AlreadyExists && len(file.ImageCollectionIDs) > 0 && s.repo != nil {
			if err := s.repo.AddImageCollectionsByIDs(ctx, result.ImageID, file.ImageCollectionIDs); err != nil {
				_ = s.updateArchiveFileFailure(ctx, fileID, err.Error())
				return models.ArchiveImportFileListItem{}, err
			}
		}
		if err := s.markArchiveImageFileProcessed(ctx, fileID, result.ImageID, result.AlreadyExists, result.Status); err != nil {
			return models.ArchiveImportFileListItem{}, err
		}
	}
	if snapshot == nil {
		if err := s.syncArchiveVideoImageLinks(ctx, file.BatchID); err != nil {
			return models.ArchiveImportFileListItem{}, err
		}
	}
	if err := s.refreshArchiveBatchStats(ctx, file.BatchID); err != nil {
		return models.ArchiveImportFileListItem{}, err
	}
	return s.getArchiveFile(ctx, fileID)
}

func (s *ArchiveImportService) ProcessAllFiles(ctx context.Context, batchID uuid.UUID) ([]models.ArchiveImportFileListItem, error) {
	files, err := s.ListFiles(ctx, batchID)
	if err != nil {
		return nil, err
	}
	var firstErr error
	for _, item := range files {
		if shouldProcessArchiveFileInBatch(item) {
			if _, err := s.ProcessFile(ctx, item.ID); err != nil {
				if firstErr == nil {
					firstErr = err
				}
			}
		}
	}
	updated, listErr := s.ListFiles(ctx, batchID)
	if listErr != nil {
		return nil, listErr
	}
	if firstErr != nil && s.logger != nil {
		s.logger.Warn("archive batch partial processing completed", "batch_id", batchID.String(), "error", firstErr)
	}
	return updated, nil
}

func shouldProcessArchiveFileInBatch(item models.ArchiveImportFileListItem) bool {
	if item.EntryType != "file" {
		return false
	}
	if item.MediaKind != "video" && item.MediaKind != "image" {
		return false
	}
	switch item.Status {
	case "pending", "failed", "processing":
		return true
	case "existing":
		// 已存在的视频允许再次处理，但只做幂等的关系对齐，不重建媒体。
		return item.MediaKind == "video"
	default:
		return false
	}
}

func normalizeArchiveVideoImageCollectionIDs(ids []uuid.UUID) ([]uuid.UUID, error) {
	return dedupeArchiveUUIDs(ids), nil
}

func archiveVideoImageCollectionsForProcessing(file models.ArchiveImportFileListItem, batch models.ArchiveImportBatch) ([]uuid.UUID, error) {
	fileIDs := dedupeArchiveUUIDs(file.ImageCollectionIDs)
	if len(fileIDs) == 0 {
		return nil, nil
	}
	defaultIDs := dedupeArchiveUUIDs(batch.DefaultImageCollectionIDs)
	if sameArchiveUUIDSet(fileIDs, defaultIDs) {
		return nil, nil
	}
	return normalizeArchiveVideoImageCollectionIDs(fileIDs)
}

func sameArchiveUUIDSet(left, right []uuid.UUID) bool {
	if len(left) != len(right) {
		return false
	}
	seen := make(map[uuid.UUID]struct{}, len(left))
	for _, id := range left {
		seen[id] = struct{}{}
	}
	for _, id := range right {
		if _, ok := seen[id]; !ok {
			return false
		}
	}
	return true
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
	if batch.Status == "extracting" || batch.Status == "processing" {
		return models.ArchiveImportBatch{}, ErrArchiveBatchBusy
	}
	if _, err = tx.Exec(ctx, `DELETE FROM archive_import_workspaces WHERE batch_id=$1`, batchID); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM archive_import_files WHERE batch_id=$1`, batchID); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE archive_import_batches SET status='extracting',workspace_generation=TRUE,updated_at=NOW() WHERE id=$1`, batchID); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if err := os.RemoveAll(batch.ExtractedDir); err != nil && !os.IsNotExist(err) {
		_ = s.updateArchiveBatchExtractFailure(ctx, batchID, "failed", err.Error(), requestedMode)
		return models.ArchiveImportBatch{}, fmt.Errorf("clear archive extracted dir: %w", err)
	}
	if err := s.enqueueArchiveExtract(ctx, batchID, batch, strings.TrimSpace(password), requestedMode); err != nil {
		_ = s.updateArchiveBatchExtractFailure(ctx, batchID, "failed", err.Error(), requestedMode)
		return models.ArchiveImportBatch{}, err
	}
	return s.GetBatch(ctx, batchID)
}

// ExpandNestedArchives continues extracting nested archives for an existing
// batch without clearing already imported media rows.
func (s *ArchiveImportService) ExpandNestedArchives(ctx context.Context, batchID uuid.UUID, password string) (models.ArchiveImportBatch, error) {
	batch, err := s.GetBatch(ctx, batchID)
	if err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if batch.ExtractedDir == "" {
		return models.ArchiveImportBatch{}, fmt.Errorf("batch extracted directory missing")
	}
	if batch.Status == "extracting" || batch.Status == "processing" {
		return models.ArchiveImportBatch{}, ErrArchiveBatchBusy
	}
	info, err := os.Stat(batch.ExtractedDir)
	if err != nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("stat archive extracted directory: %w", err)
	}
	if info.IsDir() == false {
		return models.ArchiveImportBatch{}, fmt.Errorf("archive extracted path is not a directory")
	}
	var active bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM archive_import_workspace_jobs WHERE batch_id=$1 AND state IN ('queued','running'))`, batchID).Scan(&active); err != nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("check archive workspace jobs: %w", err)
	}
	if active {
		return models.ArchiveImportBatch{}, ErrArchiveBatchBusy
	}
	requestedMode := batch.EncodingRequestedMode
	if requestedMode == "" {
		requestedMode = archiveEncodingAuto
	}
	state := &archiveExtractState{}
	s.extractNestedArchives(ctx, batch.ExtractedDir, strings.TrimSpace(password), requestedMode, 1, state)
	if err := ctx.Err(); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	// Reconcile even when this attempt expanded nothing: a previous attempt
	// may have extracted files successfully before its database update failed.
	if err := s.reconcileArchiveEntriesAfterNestedExtract(ctx, batchID, batch); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if err := s.refreshArchiveBatchStats(ctx, batchID); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	updated, err := s.GetBatch(ctx, batchID)
	if err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if state.nestedArchives == 0 {
		return updated, fmt.Errorf("没有成功解压新的嵌套压缩包；如嵌套包已加密，请补充密码后重试")
	}
	return updated, nil
}

func (s *ArchiveImportService) reconcileArchiveEntriesAfterNestedExtract(ctx context.Context, batchID uuid.UUID, batch models.ArchiveImportBatch) error {
	entries, err := scanArchiveEntries(batch.ExtractedDir, batch)
	if err != nil {
		return err
	}
	existing := make(map[string]struct{}, len(entries))
	rows, err := s.db.Query(ctx, `SELECT relative_path FROM archive_import_files WHERE batch_id=$1`, batchID)
	if err != nil {
		return fmt.Errorf("list existing archive entries: %w", err)
	}
	for rows.Next() {
		var relativePath string
		if err := rows.Scan(&relativePath); err != nil {
			rows.Close()
			return fmt.Errorf("scan existing archive entry: %w", err)
		}
		existing[relativePath] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate existing archive entries: %w", err)
	}
	rows.Close()
	if _, err := s.db.Exec(ctx, `DELETE FROM archive_import_files WHERE batch_id=$1 AND media_kind='archive'`, batchID); err != nil {
		return fmt.Errorf("delete replaced nested archive entries: %w", err)
	}
	for _, entry := range entries {
		if _, ok := existing[entry.RelativePath]; ok && entry.MediaKind != "archive" {
			continue
		}
		if err := s.insertArchiveImportEntry(ctx, batchID, entry); err != nil {
			return err
		}
	}
	return nil
}

func (s *ArchiveImportService) insertArchiveImportEntry(ctx context.Context, batchID uuid.UUID, entry archiveImportFileMeta) error {
	tagsRaw, err := json.Marshal(entry.Tags)
	if err != nil {
		return fmt.Errorf("marshal archive file tags: %w", err)
	}
	videoCollectionsRaw, err := json.Marshal(entry.VideoCollectionIDs)
	if err != nil {
		return fmt.Errorf("marshal archive file video collections: %w", err)
	}
	imageCollectionsRaw, err := json.Marshal(entry.ImageCollectionIDs)
	if err != nil {
		return fmt.Errorf("marshal archive file image collections: %w", err)
	}
	metadataRaw, err := json.Marshal(entry.Metadata)
	if err != nil {
		return fmt.Errorf("marshal archive file metadata: %w", err)
	}
	_, err = s.db.Exec(ctx, `
INSERT INTO archive_import_files (
  id, batch_id, relative_path, file_path, entry_type, media_kind, video_type, file_size, mime_type, status,
  reason, title, description, tags, video_collection_ids, image_collection_ids, linked_video_id, linked_image_id, metadata
)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,NULL,NULL,$17)
ON CONFLICT (batch_id, relative_path) DO NOTHING
`, uuid.New(), batchID, entry.RelativePath, entry.FilePath, entry.EntryType, entry.MediaKind, archiveImportVideoTypeOrDefault(entry.VideoType), entry.FileSize, entry.MIMEType, entry.Status, entry.Reason, entry.Title, entry.Description, tagsRaw, videoCollectionsRaw, imageCollectionsRaw, metadataRaw)
	if err != nil {
		return fmt.Errorf("insert archive import entry: %w", err)
	}
	return nil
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

func (s *ArchiveImportService) updateArchiveBatchStatus(ctx context.Context, batchID uuid.UUID, status, lastError string) error {
	_, err := s.db.Exec(ctx, `
UPDATE archive_import_batches
SET status=$2, last_error=$3, updated_at=NOW()
WHERE id=$1
`, batchID, status, sanitizeArchiveText(lastError))
	if err != nil {
		return fmt.Errorf("update archive batch status: %w", err)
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

func (s *ArchiveImportService) clearArchiveBatchFiles(ctx context.Context, batchID uuid.UUID) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM archive_import_files WHERE batch_id=$1`, batchID); err != nil {
		return fmt.Errorf("clear archive files: %w", err)
	}
	return nil
}

func (s *ArchiveImportService) refreshArchiveBatchStats(ctx context.Context, batchID uuid.UUID) error {
	var total, processable, processed, skipped, failed int
	if err := s.db.QueryRow(ctx, `
SELECT
  COUNT(*)::INT AS total,
  COUNT(*) FILTER (WHERE media_kind IN ('video', 'image'))::INT AS processable,
  COUNT(*) FILTER (WHERE status IN ('ready', 'existing'))::INT AS processed,
  COUNT(*) FILTER (WHERE status = 'skipped')::INT AS skipped,
  COUNT(*) FILTER (WHERE status = 'failed')::INT AS failed
FROM archive_import_files
WHERE batch_id = $1
`, batchID).Scan(&total, &processable, &processed, &skipped, &failed); err != nil {
		return fmt.Errorf("count archive file stats: %w", err)
	}
	status := "ready"
	if failed > 0 {
		status = "partial"
	}
	if skipped > 0 && processed == 0 && failed == 0 {
		status = "ready"
	}
	if processable > 0 && processed >= processable && failed == 0 {
		status = "completed"
	}
	if processable == 0 && total > 0 {
		status = "ready"
	}
	var completedAt any
	if status == "completed" {
		completedAt = time.Now().UTC()
	}
	_, err := s.db.Exec(ctx, `
UPDATE archive_import_batches
SET
  total_entries=$2,
  processable_entries=$3,
  processed_entries=$4,
  skipped_entries=$5,
  failed_entries=$6,
  status=$7,
  completed_at=$8,
  updated_at=NOW()
WHERE id=$1
`, batchID, total, processable, processed, skipped, failed, status, completedAt)
	if err != nil {
		return fmt.Errorf("update archive batch stats: %w", err)
	}
	return nil
}

func (s *ArchiveImportService) recordArchiveEntries(ctx context.Context, batchID uuid.UUID, batch models.ArchiveImportBatch) error {
	entries, err := scanArchiveEntries(batch.ExtractedDir, batch)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return s.refreshArchiveBatchStats(ctx, batchID)
	}
	values := make([]any, 0, len(entries)*19)
	placeholders := make([]string, 0, len(entries))
	for idx, entry := range entries {
		tagsRaw, err := json.Marshal(entry.Tags)
		if err != nil {
			return fmt.Errorf("marshal archive file tags: %w", err)
		}
		videoCollectionsRaw, err := json.Marshal(entry.VideoCollectionIDs)
		if err != nil {
			return fmt.Errorf("marshal archive file video collections: %w", err)
		}
		imageCollectionsRaw, err := json.Marshal(entry.ImageCollectionIDs)
		if err != nil {
			return fmt.Errorf("marshal archive file image collections: %w", err)
		}
		metadataRaw, err := json.Marshal(entry.Metadata)
		if err != nil {
			return fmt.Errorf("marshal archive file metadata: %w", err)
		}
		base := idx*19 + 1
		placeholders = append(placeholders, fmt.Sprintf("($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)", base, base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8, base+9, base+10, base+11, base+12, base+13, base+14, base+15, base+16, base+17, base+18))
		values = append(values,
			uuid.New(),
			batchID,
			entry.RelativePath,
			entry.FilePath,
			entry.EntryType,
			entry.MediaKind,
			archiveImportVideoTypeOrDefault(entry.VideoType),
			entry.FileSize,
			entry.MIMEType,
			entry.Status,
			entry.Reason,
			entry.Title,
			entry.Description,
			tagsRaw,
			videoCollectionsRaw,
			imageCollectionsRaw,
			nil,
			nil,
			metadataRaw,
		)
	}
	sql := `
INSERT INTO archive_import_files (
  id, batch_id, relative_path, file_path, entry_type, media_kind, video_type, file_size, mime_type, status,
  reason, title, description, tags, video_collection_ids, image_collection_ids, linked_video_id, linked_image_id, metadata
)
VALUES ` + strings.Join(placeholders, ",")
	if _, err := s.db.Exec(ctx, sql, values...); err != nil {
		return fmt.Errorf("insert archive file rows: %w", err)
	}
	var workspaceGeneration bool
	if err := s.db.QueryRow(ctx, `SELECT workspace_generation FROM archive_import_batches WHERE id=$1`, batchID).Scan(&workspaceGeneration); err != nil {
		return err
	}
	if !workspaceGeneration {
		if err := s.createArchiveDirectoryGroupsAndLinks(ctx, batchID); err != nil {
			return err
		}
	}
	return s.refreshArchiveBatchStats(ctx, batchID)
}

// createArchiveDirectoryGroupsAndLinks turns the extracted path into a stable
// import tree and creates the default all-images-to-each-video links per folder.
func (s *ArchiveImportService) createArchiveDirectoryGroupsAndLinks(ctx context.Context, batchID uuid.UUID) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM archive_import_file_images WHERE video_file_id IN (SELECT id FROM archive_import_files WHERE batch_id=$1)`, batchID); err != nil {
		return fmt.Errorf("clear archive directory media links: %w", err)
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM archive_import_groups WHERE batch_id=$1`, batchID); err != nil {
		return fmt.Errorf("clear archive directory groups: %w", err)
	}
	if _, err := s.db.Exec(ctx, `
INSERT INTO archive_import_groups (id, batch_id, name, directory_path, note, media_kind)
SELECT
  gen_random_uuid(),
  f.batch_id,
  CASE WHEN directory_path = '' THEN '根目录' ELSE directory_path END,
  directory_path,
  '',
  CASE
    WHEN BOOL_OR(f.media_kind = 'video') AND BOOL_OR(f.media_kind = 'image') THEN 'mixed'
    WHEN BOOL_OR(f.media_kind = 'video') THEN 'video'
    ELSE 'image'
  END
FROM (
  SELECT
    batch_id,
    media_kind,
    CASE
      WHEN POSITION('/' IN relative_path) = 0 THEN ''
      ELSE REGEXP_REPLACE(relative_path, '/[^/]*$', '')
    END AS directory_path
  FROM archive_import_files
  WHERE batch_id=$1 AND entry_type='file' AND media_kind IN ('video','image')
) f
GROUP BY f.batch_id, f.directory_path
ON CONFLICT DO NOTHING
`, batchID); err != nil {
		return fmt.Errorf("create archive directory groups: %w", err)
	}
	if _, err := s.db.Exec(ctx, `
UPDATE archive_import_files f
SET group_id=g.id, updated_at=NOW()
FROM archive_import_groups g
WHERE g.batch_id=f.batch_id
  AND f.batch_id=$1
  AND f.entry_type='file'
  AND f.media_kind IN ('video','image')
  AND g.directory_path = CASE
    WHEN POSITION('/' IN f.relative_path) = 0 THEN ''
    ELSE REGEXP_REPLACE(f.relative_path, '/[^/]*$', '')
  END
`, batchID); err != nil {
		return fmt.Errorf("assign archive files to directory groups: %w", err)
	}
	if _, err := s.db.Exec(ctx, `
INSERT INTO archive_import_file_images (video_file_id, image_file_id, source)
SELECT v.id, i.id, 'directory'
FROM archive_import_files v
JOIN archive_import_files i ON i.batch_id=v.batch_id AND i.group_id=v.group_id
WHERE v.batch_id=$1 AND v.media_kind='video' AND i.media_kind='image'
ON CONFLICT (video_file_id, image_file_id) DO NOTHING
`, batchID); err != nil {
		return fmt.Errorf("create archive directory media links: %w", err)
	}
	return nil
}

func scanArchiveEntries(extractedDir string, batch models.ArchiveImportBatch) ([]archiveImportFileMeta, error) {
	extractedDir = strings.TrimSpace(extractedDir)
	if extractedDir == "" {
		return nil, nil
	}
	items := make([]archiveImportFileMeta, 0, 64)
	err := filepath.WalkDir(extractedDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(extractedDir, path)
		if relErr != nil {
			return relErr
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		info, infoErr := d.Info()
		if infoErr != nil {
			return infoErr
		}
		if d.IsDir() {
			items = append(items, archiveImportFileMeta{
				RelativePath: rel,
				FilePath:     path,
				EntryType:    "directory",
				MediaKind:    "directory",
				VideoType:    "short",
				Status:       "skipped",
				Reason:       "directory",
				Title:        deriveArchiveFileTitle(rel),
			})
			return nil
		}
		mediaKind, mimeType, videoType, reason := classifyArchiveFile(path)
		status := "pending"
		if mediaKind == "archive" {
			status = "skipped"
			reason = "nested_archive_extract_failed"
		} else if mediaKind == "other" {
			status = "skipped"
			if reason == "" {
				reason = "unsupported_file_type"
			}
		}
		item := archiveImportFileMeta{
			RelativePath:       rel,
			FilePath:           path,
			EntryType:          "file",
			MediaKind:          mediaKind,
			VideoType:          videoType,
			FileSize:           info.Size(),
			MIMEType:           mimeType,
			Status:             status,
			Reason:             reason,
			Title:              archiveFileTitleForScannedFile(mediaKind, rel, batch),
			Description:        batch.DefaultDescription,
			Tags:               append([]string{}, batch.DefaultTags...),
			VideoCollectionIDs: append([]uuid.UUID{}, batch.DefaultVideoCollectionIDs...),
			ImageCollectionIDs: archiveImageCollectionsForScannedFile(mediaKind, batch.DefaultImageCollectionIDs),
			Metadata: map[string]any{
				"original_filename": filepath.Base(rel),
				"relative_path":     rel,
			},
		}
		if mediaKind == "video" {
			item.MediaKind = "video"
		}
		if mediaKind == "image" {
			item.MediaKind = "image"
		}
		items = append(items, item)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan extracted archive entries: %w", err)
	}
	return items, nil
}

func archiveImageCollectionsForScannedFile(mediaKind string, defaultImageCollectionIDs []uuid.UUID) []uuid.UUID {
	if strings.TrimSpace(mediaKind) != "image" {
		return nil
	}
	return append([]uuid.UUID{}, defaultImageCollectionIDs...)
}

func archiveFileTitleForScannedFile(mediaKind, relativePath string, batch models.ArchiveImportBatch) string {
	if strings.TrimSpace(mediaKind) == "video" {
		return archiveVideoDefaultTitle(batch, relativePath)
	}
	return deriveArchiveFileTitle(relativePath)
}

func archiveFileTitleForProcessing(file models.ArchiveImportFileListItem, batch models.ArchiveImportBatch) string {
	title := strings.TrimSpace(file.Title)
	if title != "" {
		return title
	}
	if strings.TrimSpace(file.MediaKind) == "video" {
		return archiveVideoDefaultTitle(batch, file.RelativePath)
	}
	return deriveArchiveFileTitle(file.RelativePath)
}

func archiveFileTitleForUpdate(inputTitle string, file models.ArchiveImportFileListItem, batchTitle string) string {
	title := strings.TrimSpace(inputTitle)
	if title != "" {
		return title
	}
	if strings.TrimSpace(file.MediaKind) == "video" {
		if title = strings.TrimSpace(batchTitle); title != "" {
			return title
		}
		return deriveArchiveFileTitle(file.RelativePath)
	}
	return file.Title
}

func archiveVideoDefaultTitle(batch models.ArchiveImportBatch, relativePath string) string {
	if title := strings.TrimSpace(batch.DefaultTitlePrefix); title != "" {
		return title
	}
	if title := strings.TrimSpace(batch.Title); title != "" {
		return title
	}
	return deriveArchiveFileTitle(relativePath)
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
		path = strings.TrimSpace(path)
		if path == "" {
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
	if strings.EqualFold(strings.TrimSpace(batch.Status), "processing") {
		return ErrArchiveBatchBusy
	}
	return nil
}

func archiveImportVideoTypeOrDefault(videoType string) string {
	value := strings.ToLower(strings.TrimSpace(videoType))
	if value == "" {
		return "short"
	}
	return value
}

func classifyArchiveFile(path string) (mediaKind, mimeType, videoType, reason string) {
	videoType = "short"
	if strings.TrimSpace(path) == "" {
		return "other", "", videoType, "empty_path"
	}
	ext := strings.ToLower(filepath.Ext(path))
	if isAllowedArchiveVideoExt(path) {
		return "video", detectArchiveMIME(path), videoType, ""
	}
	if isAllowedArchiveImageExt(path) {
		return "image", detectArchiveImageMIME(path), videoType, ""
	}
	detected, err := mimetype.DetectFile(path)
	if err == nil {
		mimeType = strings.ToLower(strings.TrimSpace(detected.String()))
	}
	if mimeType == "" {
		mimeType = detectArchiveMIME(path)
	}
	if isAllowedImageMIME(mimeType) {
		return "image", mimeType, videoType, ""
	}
	if isArchiveExt(ext) || strings.Contains(mimeType, "zip") || strings.Contains(mimeType, "rar") || strings.Contains(mimeType, "7z") {
		return "archive", mimeType, videoType, ""
	}
	return "other", mimeType, videoType, ""
}

func isAllowedArchiveVideoExt(name string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(name)))
	switch ext {
	case ".mp4", ".mov", ".mkv", ".avi", ".wmv", ".flv", ".webm", ".m4v", ".ts", ".mts", ".m2ts", ".mpeg", ".mpg", ".vob", ".3gp", ".ogv":
		return true
	default:
		return false
	}
}

func isAllowedArchiveImageExt(name string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(name)))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".tif", ".tiff", ".heic", ".heif":
		return true
	default:
		return false
	}
}

func detectArchiveImageMIME(path string) string {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(path))) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".bmp":
		return "image/bmp"
	case ".tif", ".tiff":
		return "image/tiff"
	case ".heic":
		return "image/heic"
	case ".heif":
		return "image/heif"
	default:
		return ""
	}
}

func detectArchiveMIME(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".zip":
		return "application/zip"
	case ".rar":
		return "application/x-rar-compressed"
	case ".7z":
		return "application/x-7z-compressed"
	default:
		return ""
	}
}

func isArchiveExt(ext string) bool {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".zip", ".rar", ".7z":
		return true
	default:
		return false
	}
}

func deriveArchiveFileTitle(relativePath string) string {
	relativePath = filepath.ToSlash(strings.TrimSpace(relativePath))
	if relativePath == "" {
		return "untitled"
	}
	base := filepath.Base(relativePath)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	base = strings.Join(strings.Fields(base), " ")
	if base == "" {
		return "untitled"
	}
	return base
}

func normalizeArchiveTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	out := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		value := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(tag)), " "))
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func dedupeArchiveUUIDs(ids []uuid.UUID) []uuid.UUID {
	if len(ids) == 0 {
		return nil
	}
	out := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func passwordForInput(in ArchiveImportUploadInput) string {
	if !in.HasPassword {
		return ""
	}
	return strings.TrimSpace(in.Password)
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

func (s *ArchiveImportService) copyArchiveVideoSourceFile(videoID uuid.UUID, file models.ArchiveImportFileListItem, workPath string) (string, error) {
	sourceDir := filepath.Join(s.storageRoot, "videos", videoID.String())
	if err := os.MkdirAll(sourceDir, 0o755); err != nil {
		return "", fmt.Errorf("create archive video source dir: %w", err)
	}
	target := filepath.Join(sourceDir, archiveVideoSourceFilename(file))
	if err := ffmpeg.CopyFile(target, workPath); err != nil {
		return "", fmt.Errorf("copy archive video source file: %w", err)
	}
	return target, nil
}

func archiveVideoSourceFilename(file models.ArchiveImportFileListItem) string {
	ext := strings.TrimSpace(filepath.Ext(strings.TrimSpace(file.RelativePath)))
	if ext == "" {
		ext = strings.TrimSpace(filepath.Ext(strings.TrimSpace(file.FilePath)))
	}
	return "source-original" + ext
}

func (s *ArchiveImportService) markArchiveFileProcessing(ctx context.Context, fileID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
UPDATE archive_import_files
SET status='processing', reason='', updated_at=NOW()
WHERE id=$1
`, fileID)
	if err != nil {
		return fmt.Errorf("update archive file processing: %w", err)
	}
	return nil
}

func (s *ArchiveImportService) updateArchiveFileFailure(ctx context.Context, fileID uuid.UUID, reason string) error {
	_, err := s.db.Exec(ctx, `
UPDATE archive_import_files
SET status='failed', reason=$2, processed_at=NOW(), updated_at=NOW()
WHERE id=$1
`, fileID, sanitizeArchiveText(reason))
	if err != nil {
		return fmt.Errorf("update archive file failure: %w", err)
	}
	return s.refreshArchiveBatchStats(ctx, s.mustArchiveFileBatchID(ctx, fileID))
}

// alignAndReloadArchiveFile 只补关系、不改媒体状态：合集关系写入失败时记录原因并向上返回错误，
// 不把已经成功入库的文件重新打成 failed（那会让下一次重试退化为完整媒体导入）。
func (s *ArchiveImportService) alignAndReloadArchiveFile(ctx context.Context, file models.ArchiveImportFileListItem, batch models.ArchiveImportBatch) (models.ArchiveImportFileListItem, error) {
	if err := s.alignArchiveFileRelations(ctx, file, batch); err != nil {
		_ = s.setArchiveFileReason(ctx, file.ID, archiveRelationFailurePrefix+": "+err.Error())
		return models.ArchiveImportFileListItem{}, err
	}
	updated, err := s.getArchiveFile(ctx, file.ID)
	if err != nil {
		return models.ArchiveImportFileListItem{}, err
	}
	return updated, nil
}

func (s *ArchiveImportService) markArchiveVideoFileProcessed(ctx context.Context, fileID, videoID uuid.UUID, alreadyExists bool, status, reason string) error {
	fileStatus := "ready"
	if alreadyExists {
		fileStatus = "existing"
	}
	if strings.TrimSpace(status) == "failed" {
		fileStatus = "failed"
	}
	var linked any = videoID
	_, err := s.db.Exec(ctx, `
UPDATE archive_import_files
SET status=$2, reason=$3, linked_video_id=$4, processed_at=NOW(), updated_at=NOW()
WHERE id=$1
`, fileID, fileStatus, sanitizeArchiveText(reason), linked)
	if err != nil {
		return fmt.Errorf("update archive video file: %w", err)
	}
	return nil
}

func (s *ArchiveImportService) markArchiveImageFileProcessed(ctx context.Context, fileID, imageID uuid.UUID, alreadyExists bool, status string) error {
	fileStatus := "ready"
	if alreadyExists {
		fileStatus = "existing"
	}
	if strings.TrimSpace(status) == "failed" {
		fileStatus = "failed"
	}
	var linked any = imageID
	_, err := s.db.Exec(ctx, `
UPDATE archive_import_files
SET status=$2, reason=$3, linked_image_id=$4, processed_at=NOW(), updated_at=NOW()
WHERE id=$1
`, fileID, fileStatus, "", linked)
	if err != nil {
		return fmt.Errorf("update archive image file: %w", err)
	}
	return nil
}

func (s *ArchiveImportService) mustArchiveFileBatchID(ctx context.Context, fileID uuid.UUID) uuid.UUID {
	var batchID uuid.UUID
	_ = s.db.QueryRow(ctx, `SELECT batch_id FROM archive_import_files WHERE id=$1`, fileID).Scan(&batchID)
	return batchID
}

func (s *ArchiveImportService) getArchiveFile(ctx context.Context, fileID uuid.UUID) (models.ArchiveImportFileListItem, error) {
	rows, err := s.db.Query(ctx, archiveImportFileSelectSQL(`WHERE f.id = $1`), fileID)
	if err != nil {
		return models.ArchiveImportFileListItem{}, fmt.Errorf("query archive file: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		return models.ArchiveImportFileListItem{}, fmt.Errorf("archive file not found")
	}
	item, err := scanArchiveImportFileRecord(rows)
	if err != nil {
		return models.ArchiveImportFileListItem{}, fmt.Errorf("scan archive file: %w", err)
	}
	return item, rows.Err()
}

func isArchivePasswordRelatedError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrArchivePasswordRequired) {
		return true
	}
	msg := strings.ToLower(strings.Join(strings.Fields(err.Error()), " "))
	for _, marker := range []string{
		"bad password",
		"wrong password",
		"incorrect password",
		"invalid password",
		"password incorrect",
		"password required",
		"password is required",
		"need password",
		"unable to get password",
		"enter password",
		"bad passphrase",
		"wrong passphrase",
		"incorrect passphrase",
		"passphrase required",
		"passphrase is required",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

func isArchiveUnsupportedMethodError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrArchiveUnsupportedMethod) {
		return true
	}
	msg := strings.ToLower(strings.Join(strings.Fields(err.Error()), " "))
	for _, marker := range []string{
		"unsupported method",
		"not implemented",
		"unsupported compression method",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

// condenseArchiveUnsupportedMethodDiagnostic 把 7zz 的多行 Unsupported Method 报告
// 收敛成可读归因：7zz 对 18GB 级归档会为每个条目打印一行 ERROR，并附带完整版权横幅和
// 归档绝对路径，直接写入 last_error 会既超长又无法指明根因。
func condenseArchiveUnsupportedMethodDiagnostic(detail string) string {
	const marker = "ERROR: Unsupported Method"
	lower := strings.ToLower(detail)
	if !strings.Contains(lower, "unsupported method") {
		return detail
	}

	failingCount := 0
	for _, line := range strings.Split(detail, "\n") {
		if strings.Contains(strings.ToLower(strings.TrimSpace(line)), "unsupported method") {
			failingCount++
		}
	}

	parts := []string{
		marker,
		fmt.Sprintf("该归档使用了当前解压工具不支持的压缩算法（%d 个条目受影响）", failingCount),
		"可尝试更新解压工具，或改用 unrar / unar 进行 RAR 兼容解压",
	}
	if index := strings.Index(detail, marker); index >= 0 {
		firstLine := strings.TrimSpace(strings.SplitN(detail[index:], "\n", 2)[0])
		if firstLine != "" && !strings.EqualFold(firstLine, marker) {
			parts = append(parts, "示例条目: "+strings.TrimSpace(strings.TrimPrefix(firstLine, marker)))
		}
	}
	return strings.Join(parts, "；")
}

func archiveCommandError(operation string, runErr error, output string) error {
	detail := sanitizeArchiveText(output)
	combinedErr := runErr
	if detail != "" {
		combinedErr = fmt.Errorf("%w: %s", runErr, detail)
	}
	if isArchiveUnsupportedMethodError(combinedErr) {
		if condensed := condenseArchiveUnsupportedMethodDiagnostic(detail); condensed != "" {
			return fmt.Errorf("%w: %s", ErrArchiveUnsupportedMethod, condensed)
		}
		return ErrArchiveUnsupportedMethod
	}
	if isArchivePasswordRelatedError(combinedErr) {
		if detail != "" {
			return fmt.Errorf("%w: %s", ErrArchivePasswordRequired, detail)
		}
		return fmt.Errorf("%w: %v", ErrArchivePasswordRequired, runErr)
	}
	hasHeaderError, hasDataError := false, false
	for _, line := range strings.Split(strings.ToLower(detail), "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimSpace(strings.TrimPrefix(line, "errors:"))
		line = strings.TrimSpace(strings.TrimPrefix(line, "error:"))
		hasHeaderError = hasHeaderError || strings.HasPrefix(line, "headers error")
		hasDataError = hasDataError || strings.HasPrefix(line, "crc ") || strings.HasPrefix(line, "data error") || strings.HasPrefix(line, "checksum error")
	}
	if hasHeaderError && !hasDataError {
		return fmt.Errorf("%w：可能是格式兼容问题或文件损坏；兼容工具仍失败时请检查源文件完整性和分卷是否齐全", ErrArchiveHeaders)
	}
	return fmt.Errorf("%s: %w", operation, combinedErr)
}

func sanitizeArchiveText(value string) string {
	return strings.TrimSpace(strings.ToValidUTF8(value, "\uFFFD"))
}

func sanitizeArchiveError(err error) string {
	if err == nil {
		return ""
	}
	return sanitizeArchiveText(err.Error())
}

func normalizeArchiveEncodingRequestedModeValue(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case archiveEncodingUTF8:
		return archiveEncodingUTF8
	case archiveEncodingGBK:
		return archiveEncodingGBK
	default:
		return archiveEncodingAuto
	}
}

func normalizeArchiveEncodingModeValue(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case archiveEncodingUTF8:
		return archiveEncodingUTF8
	case archiveEncodingGBK:
		return archiveEncodingGBK
	default:
		return ""
	}
}

func archiveEncodingRequestedModeForFormat(format, requestedMode string) string {
	if strings.ToLower(strings.TrimSpace(format)) != "zip" {
		return archiveEncodingAuto
	}
	return normalizeArchiveEncodingRequestedModeValue(requestedMode)
}

func archiveBatchFailureStatus(batch models.ArchiveImportBatch, requestedMode string, err error) string {
	if isArchivePasswordRelatedError(err) || errors.Is(err, ErrArchivePasswordRequired) {
		return "needs_password"
	}
	if !errors.Is(err, ErrArchiveEncodingRequired) {
		return "failed"
	}
	current := normalizeArchiveEncodingRequestedModeValue(requestedMode)
	previous := normalizeArchiveEncodingRequestedModeValue(batch.EncodingRequestedMode)
	if current == archiveEncodingAuto {
		return "needs_encoding"
	}
	if previous != archiveEncodingAuto && previous != current {
		return "failed"
	}
	return "needs_encoding"
}

func detectArchiveFormat(filename string) (string, error) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	switch ext {
	case ".zip":
		return "zip", nil
	case ".rar":
		return "rar", nil
	case ".7z":
		return "7z", nil
	default:
		return "", ErrArchiveUnsupportedFormat
	}
}

// archiveFormatSignatures are the leading bytes of the supported archives.
// RAR has two signatures: 4.x starts "Rar!\x1a\x07\x00" and 5.x extends it
// with "\x01\x00".
var archiveFormatSignatures = []struct {
	format string
	magic  []byte
}{
	{format: "zip", magic: []byte("PK\x03\x04")},
	{format: "zip", magic: []byte("PK\x05\x06")},
	{format: "zip", magic: []byte("PK\x07\x08")},
	{format: "rar", magic: []byte("Rar!\x1a\x07\x00")},
	{format: "rar", magic: []byte("Rar!\x1a\x07\x01\x00")},
	{format: "7z", magic: []byte("7z\xbc\xaf\x27\x1c")},
}

// detectArchiveFormatByContent identifies an archive from its leading bytes.
// 115 sometimes delivers files without a name extension and an admin may fix
// the extension by hand, so the stored name cannot decide the format alone.
func detectArchiveFormatByContent(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	header := make([]byte, 8)
	read, readErr := io.ReadFull(file, header)
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		return "", readErr
	}
	header = header[:read]
	for _, signature := range archiveFormatSignatures {
		if bytes.HasPrefix(header, signature.magic) {
			return signature.format, nil
		}
	}
	return "", ErrArchiveUnsupportedFormat
}

// detectArchiveFormatForFile prefers the actual content and falls back to the
// name, so a mislabeled or extensionless archive still extracts with the right
// tool.
func detectArchiveFormatForFile(filename, path string) (string, error) {
	if strings.TrimSpace(path) != "" {
		if format, err := detectArchiveFormatByContent(path); err == nil {
			return format, nil
		}
	}
	return detectArchiveFormat(filename)
}

func (s *ArchiveImportService) extractArchive(ctx context.Context, format, archivePath, extractedDir, password, requestedMode string) (string, error) {
	return s.extractArchiveDepth(ctx, format, archivePath, extractedDir, password, requestedMode, 0, &archiveExtractState{})
}

func (s *ArchiveImportService) extractArchiveDepth(ctx context.Context, format, archivePath, extractedDir, password, requestedMode string, depth int, state *archiveExtractState) (mode string, err error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := s.clearArchiveExtractedDir(extractedDir); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			if cleanupErr := os.RemoveAll(extractedDir); cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("清理解压半成品失败: %w", cleanupErr))
			}
		}
	}()

	mode, err = s.extractArchiveOnce(ctx, format, archivePath, extractedDir, password, requestedMode)
	if err != nil {
		return "", err
	}
	if state == nil {
		state = &archiveExtractState{}
	}
	if depth < archiveNestedExtractMaxDepth {
		s.extractNestedArchives(ctx, extractedDir, password, requestedMode, depth+1, state)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return mode, nil
}

func (s *ArchiveImportService) extractArchiveOnce(ctx context.Context, format, archivePath, extractedDir, password, requestedMode string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	format = strings.ToLower(strings.TrimSpace(format))
	switch format {
	case "zip":
		if strings.TrimSpace(password) != "" {
			return s.extractZipArchiveWithPassword(ctx, archivePath, extractedDir, password, archiveEncodingRequestedModeForFormat(format, requestedMode))
		}
		return s.extractZipArchiveWithFallback(ctx, archivePath, extractedDir, archiveEncodingRequestedModeForFormat(format, requestedMode))
	case "rar", "7z":
		return "", s.extractRarLikeArchive(ctx, format, archivePath, extractedDir, password)
	default:
		return "", ErrArchiveUnsupportedFormat
	}
}

// extractNestedArchives expands archives found in an already extracted batch.
// A failed nested archive is left in place so the batch still records it as a
// skipped entry instead of discarding the successfully extracted top level.
func (s *ArchiveImportService) extractNestedArchives(ctx context.Context, extractedDir, password, requestedMode string, depth int, state *archiveExtractState) {
	if state == nil || state.nestedArchives >= archiveNestedExtractMaxArchives {
		return
	}
	candidates, err := nestedArchiveCandidates(extractedDir)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("scan nested archives failed", "dir", extractedDir, "error", err)
		}
		return
	}
	for _, archivePath := range candidates {
		if ctx.Err() != nil || state.nestedArchives >= archiveNestedExtractMaxArchives {
			return
		}
		format, err := detectArchiveFormatByContent(archivePath)
		if err != nil {
			continue
		}
		targetDir, err := nestedArchiveTargetDir(archivePath)
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("choose nested archive target failed", "path", archivePath, "error", err)
			}
			continue
		}
		if _, err := s.extractArchiveDepth(ctx, format, archivePath, targetDir, password, requestedMode, depth, state); err != nil {
			if s.logger != nil {
				s.logger.Warn("nested archive extraction failed", "path", archivePath, "error", err)
			}
			continue
		}
		state.nestedArchives++
		if err := os.Remove(archivePath); err != nil && !os.IsNotExist(err) && s.logger != nil {
			s.logger.Warn("remove extracted nested archive failed", "path", archivePath, "error", err)
		}
	}
}

func nestedArchiveCandidates(extractedDir string) ([]string, error) {
	candidates := make([]string, 0, 8)
	err := filepath.WalkDir(extractedDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || !isArchiveExt(filepath.Ext(path)) {
			return nil
		}
		if _, err := detectArchiveFormatByContent(path); err == nil {
			candidates = append(candidates, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return candidates, nil
}

func nestedArchiveTargetDir(archivePath string) (string, error) {
	base := strings.TrimSpace(filepath.Base(archivePath))
	base = strings.TrimSuffix(base, filepath.Ext(base))
	if base == "" || base == "." || base == string(filepath.Separator) {
		base = "archive"
	}
	parent := filepath.Dir(archivePath)
	for attempt := 0; attempt < 1000; attempt++ {
		name := base
		if attempt == 1 {
			name += "_extracted"
		} else if attempt > 1 {
			name += fmt.Sprintf("_extracted_%d", attempt)
		}
		candidate := filepath.Join(parent, name)
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("no available nested archive target directory for %s", archivePath)
}

// extractRarLikeArchive 优先使用 7zip，RAR 兼容性错误可尝试原生工具。
// CRC、密码与取消错误直接返回；7z 不交给仅支持 RAR 的工具。
func (s *ArchiveImportService) extractRarLikeArchive(ctx context.Context, format, archivePath, extractedDir, password string) error {
	err := s.extractWithSevenZip(ctx, archivePath, extractedDir, password)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if format == "rar" && (errors.Is(err, ErrArchiveUnsupportedMethod) || errors.Is(err, ErrArchiveHeaders) || errors.Is(err, exec.ErrNotFound)) {
		fallbackErr := s.extractRarArchiveWithAlternativeTool(ctx, archivePath, extractedDir, password)
		if fallbackErr == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !errors.Is(err, exec.ErrNotFound) || !errors.Is(fallbackErr, exec.ErrNotFound) {
			return errors.Join(err, fallbackErr)
		}
	}
	if errors.Is(err, exec.ErrNotFound) {
		return s.extractWithBsdtar(ctx, archivePath, extractedDir)
	}
	return err
}

func (s *ArchiveImportService) extractRarArchiveWithAlternativeTool(ctx context.Context, archivePath, extractedDir, password string) error {
	var failures []error
	for _, name := range []string{"unrar", "unar"} {
		if err := ctx.Err(); err != nil {
			return err
		}
		exe := findArchiveExtractorCommand(name)
		if exe == "" {
			continue
		}
		if err := s.clearArchiveExtractedDir(extractedDir); err != nil {
			return err
		}
		args := []string{"-quiet", "-force-overwrite", "-no-directory", "-output-directory", extractedDir, "-password", password, archivePath}
		if name == "unrar" {
			passwordArg := "-p-" // 无密码也禁止等待交互输入。
			if password != "" {
				passwordArg = "-p" + password
			}
			args = []string{"x", "-y", "-o+", passwordArg, "--", archivePath, filepath.Clean(extractedDir) + string(os.PathSeparator)}
		}
		err := runArchiveExtractor(ctx, exe, args, archivePath)
		if err == nil {
			return nil
		}
		failures = append(failures, fmt.Errorf("%s 兼容解压失败: %w", name, err))
		if isArchivePasswordRelatedError(err) || ctx.Err() != nil {
			break
		}
	}
	if len(failures) == 0 {
		return fmt.Errorf("未安装 RAR 兼容解压工具，请安装 unrar 或 unar 后重试: %w", exec.ErrNotFound)
	}
	return errors.Join(failures...)
}

func (s *ArchiveImportService) clearArchiveExtractedDir(extractedDir string) error {
	if err := os.RemoveAll(extractedDir); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("clear archive extraction dir: %w", err)
	}
	if err := os.MkdirAll(extractedDir, 0o755); err != nil {
		return fmt.Errorf("create archive extraction dir: %w", err)
	}
	return nil
}

func (s *ArchiveImportService) extractZipArchiveWithFallback(ctx context.Context, archivePath, extractedDir, requestedMode string) (string, error) {
	mode, err := extractZipArchive(archivePath, extractedDir, requestedMode)
	if err == nil || !errors.Is(err, zip.ErrAlgorithm) {
		return mode, err
	}

	if findArchiveExtractorCommand("7zz", "7z") == "" {
		return "", err
	}
	if clearErr := os.RemoveAll(extractedDir); clearErr != nil && !os.IsNotExist(clearErr) {
		return "", fmt.Errorf("clear zip fallback extraction dir: %w", clearErr)
	}
	if clearErr := os.MkdirAll(extractedDir, 0o755); clearErr != nil {
		return "", fmt.Errorf("create zip fallback extraction dir: %w", clearErr)
	}
	if err := s.extractWithSevenZip(ctx, archivePath, extractedDir, ""); err != nil {
		return "", err
	}
	return archiveEncodingUTF8, nil
}

type archiveZipExtractEntry struct {
	file       *zip.File
	targetPath string
	isDir      bool
}

func extractZipArchive(archivePath, extractedDir, requestedMode string) (string, error) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return "", fmt.Errorf("open zip archive: %w", err)
	}
	defer reader.Close()
	if zipArchiveHasEncryptedEntries(reader.File) {
		return "", ErrArchivePasswordRequired
	}

	entries, effectiveMode, err := planZipExtractEntries(reader.File, extractedDir, requestedMode)
	if err != nil {
		return "", err
	}

	for _, entry := range entries {
		if entry.isDir {
			if err := os.MkdirAll(entry.targetPath, 0o755); err != nil {
				return "", fmt.Errorf("create zip dir: %w", err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(entry.targetPath), 0o755); err != nil {
			return "", fmt.Errorf("create zip parent dir: %w", err)
		}
		rc, err := entry.file.Open()
		if err != nil {
			if isArchivePasswordRelatedError(err) {
				return "", ErrArchivePasswordRequired
			}
			return "", fmt.Errorf("open zip entry: %w", err)
		}
		out, err := os.Create(entry.targetPath)
		if err != nil {
			rc.Close()
			return "", fmt.Errorf("create zip entry file: %w", err)
		}
		if _, err := io.Copy(out, rc); err != nil {
			out.Close()
			rc.Close()
			return "", fmt.Errorf("extract zip entry: %w", err)
		}
		if err := out.Close(); err != nil {
			rc.Close()
			return "", fmt.Errorf("close zip entry file: %w", err)
		}
		if err := rc.Close(); err != nil {
			return "", fmt.Errorf("close zip entry: %w", err)
		}
	}
	if effectiveMode == "" {
		effectiveMode = archiveEncodingUTF8
	}
	return normalizeArchiveEncodingModeValue(effectiveMode), nil
}

func zipArchiveHasEncryptedEntries(files []*zip.File) bool {
	for _, file := range files {
		if file.Flags&0x1 != 0 {
			return true
		}
	}
	return false
}

func (s *ArchiveImportService) extractZipArchiveWithPassword(ctx context.Context, archivePath, extractedDir, password, requestedMode string) (string, error) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return "", fmt.Errorf("open zip archive: %w", err)
	}
	defer reader.Close()

	entries, effectiveMode, err := planZipExtractEntries(reader.File, extractedDir, requestedMode)
	if err != nil {
		return "", err
	}

	for _, entry := range entries {
		if entry.isDir {
			if err := os.MkdirAll(entry.targetPath, 0o755); err != nil {
				return "", fmt.Errorf("create zip dir: %w", err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(entry.targetPath), 0o755); err != nil {
			return "", fmt.Errorf("create zip parent dir: %w", err)
		}
		if err := extractZipEntryWithUnzip(ctx, archivePath, entry.file.Name, entry.targetPath, password); err != nil {
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 11 {
				return "", err
			}
			if err := extractZipEntryWithPortableName(ctx, entry.file, entry.targetPath, password); err != nil {
				return "", err
			}
		}
	}

	if effectiveMode == "" {
		effectiveMode = archiveEncodingUTF8
	}
	return normalizeArchiveEncodingModeValue(effectiveMode), nil
}

func planZipExtractEntries(files []*zip.File, extractedDir, requestedMode string) ([]archiveZipExtractEntry, string, error) {
	effectiveMode := ""
	entries := make([]archiveZipExtractEntry, 0, len(files))
	seenPaths := make(map[string]struct{}, len(files))
	for _, file := range files {
		decodedName, usedMode, err := decodeArchiveZipEntryName(file.Name, requestedMode)
		if err != nil {
			return nil, "", fmt.Errorf("decode zip entry name: %w", err)
		}
		targetPath, relativePath, err := safeArchiveTargetPath(extractedDir, decodedName)
		if err != nil {
			return nil, "", err
		}
		if _, ok := seenPaths[relativePath]; ok {
			return nil, "", fmt.Errorf("%w: %s", ErrArchiveEntryNameConflict, relativePath)
		}
		seenPaths[relativePath] = struct{}{}
		if usedMode == archiveEncodingGBK {
			effectiveMode = archiveEncodingGBK
		} else if effectiveMode == "" {
			effectiveMode = archiveEncodingUTF8
		}
		entries = append(entries, archiveZipExtractEntry{
			file:       file,
			targetPath: targetPath,
			isDir:      file.FileInfo().IsDir(),
		})
	}
	return entries, effectiveMode, nil
}

func decodeArchiveZipEntryName(rawName, requestedMode string) (string, string, error) {
	requestedMode = normalizeArchiveEncodingRequestedModeValue(requestedMode)
	rawName = strings.ReplaceAll(rawName, `\`, `/`)
	switch requestedMode {
	case archiveEncodingUTF8:
		if !utf8.ValidString(rawName) {
			return "", "", ErrArchiveEncodingRequired
		}
		return rawName, archiveEncodingUTF8, nil
	case archiveEncodingGBK:
		decoded, err := decodeArchiveGBKString([]byte(rawName))
		if err != nil {
			return "", "", ErrArchiveEncodingRequired
		}
		return decoded, archiveEncodingGBK, nil
	default:
		if utf8.ValidString(rawName) {
			return rawName, archiveEncodingUTF8, nil
		}
		decoded, err := decodeArchiveGBKString([]byte(rawName))
		if err != nil {
			return "", "", ErrArchiveEncodingRequired
		}
		return decoded, archiveEncodingGBK, nil
	}
}

func decodeArchiveGBKString(raw []byte) (string, error) {
	decoded, _, err := transform.String(simplifiedchinese.GBK.NewDecoder(), string(raw))
	if err != nil {
		return "", err
	}
	if !utf8.ValidString(decoded) {
		return "", ErrArchiveEncodingRequired
	}
	return decoded, nil
}

func safeArchiveTargetPath(baseDir, name string) (string, string, error) {
	cleaned := filepath.Clean(strings.TrimSpace(name))
	if cleaned == "." || cleaned == string(filepath.Separator) || strings.HasPrefix(cleaned, "..") {
		return "", "", ErrArchiveNestedArchive
	}
	target := filepath.Join(baseDir, cleaned)
	rel, err := filepath.Rel(baseDir, target)
	if err != nil {
		return "", "", err
	}
	if strings.HasPrefix(rel, "..") {
		return "", "", ErrArchiveNestedArchive
	}
	return target, filepath.ToSlash(rel), nil
}

func (s *ArchiveImportService) extractWithBsdtar(ctx context.Context, archivePath, extractedDir string) error {
	cmd := exec.CommandContext(ctx, "bsdtar", "-xf", archivePath, "-C", extractedDir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return archiveCommandError("extract archive with bsdtar", err, stderr.String())
	}
	return nil
}

func (s *ArchiveImportService) extractWithUnzip(ctx context.Context, archivePath, extractedDir, password string) error {
	args := []string{"-o", "-q", "-P", password, archivePath, "-d", extractedDir}
	cmd := exec.CommandContext(ctx, "unzip", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return archiveCommandError("extract archive with unzip", err, stderr.String())
	}
	return nil
}

func extractZipEntryWithUnzip(ctx context.Context, archivePath, rawName, targetPath, password string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	out, err := os.Create(targetPath)
	if err != nil {
		return fmt.Errorf("create zip entry file: %w", err)
	}

	// unzip 自行解释通配符，exec 不经过 shell 也必须按字面转义名称。
	pattern := strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`, `]`, `\]`).Replace(rawName)
	args := []string{"-p", "-qq", "-P", password, archivePath, pattern}
	cmd := exec.CommandContext(ctx, "unzip", args...)
	var stderr bytes.Buffer
	cmd.Stdout = out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		_ = out.Close()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// -qq 可能抑制错误密码诊断；82 是 unzip 明确的密码失败退出码。
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if exitErr.ExitCode() == 82 {
				return ErrArchivePasswordRequired
			}
			// CRC 诊断附带的“may instead be incorrect password”只是猜测。
			if exitErr.ExitCode() == 2 && strings.Contains(strings.ToLower(stderr.String()), "bad crc") {
				detail := strings.ReplaceAll(stderr.String(), "(may instead be incorrect password)", "")
				return fmt.Errorf("extract zip entry with unzip: %w: %s", err, sanitizeArchiveText(detail))
			}
		}
		return archiveCommandError("extract zip entry with unzip", err, stderr.String())
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("close zip entry file: %w", err)
	}
	return nil
}

// extractZipEntryWithPortableName 避开 unzip 对 Windows/GBK 名称的隐式转码。
// 仅复制当前条目的原始压缩数据，不解密、不重压缩，也不修改原归档。
func extractZipEntryWithPortableName(ctx context.Context, entry *zip.File, targetPath, password string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(targetPath), ".archive-zip-entry-*.zip")
	if err != nil {
		return fmt.Errorf("create zip entry fallback: %w", err)
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	header := entry.FileHeader
	header.Name = "entry"
	header.Comment = ""
	// 旧 Unicode 路径字段可能覆盖新名称；AES 等其它扩展字段必须保留。
	header.Extra = nil
	for extra := entry.Extra; len(extra) >= 4; {
		size := 4 + int(binary.LittleEndian.Uint16(extra[2:4]))
		if size > len(extra) {
			return fmt.Errorf("read zip entry extra: %w", zip.ErrFormat)
		}
		if binary.LittleEndian.Uint16(extra[:2]) != 0x7075 {
			header.Extra = append(header.Extra, extra[:size]...)
		}
		extra = extra[size:]
	}
	raw, err := entry.OpenRaw()
	if err != nil {
		return fmt.Errorf("read raw zip entry: %w", err)
	}
	writer := zip.NewWriter(temp)
	dest, err := writer.CreateRaw(&header)
	if err != nil {
		return fmt.Errorf("create raw zip entry: %w", err)
	}
	if _, err := io.Copy(dest, archiveContextReader{ctx: ctx, reader: raw}); err != nil {
		return fmt.Errorf("copy raw zip entry: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("finish zip entry fallback: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close zip entry fallback: %w", err)
	}
	return extractZipEntryWithUnzip(ctx, temp.Name(), header.Name, targetPath, password)
}

type archiveContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r archiveContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func (s *ArchiveImportService) extractWithSevenZip(ctx context.Context, archivePath, extractedDir, password string) error {
	exe := findArchiveExtractorCommand("7zz", "7z")
	if exe == "" {
		return exec.ErrNotFound
	}
	args := []string{"x", "-y", "-o" + extractedDir}
	if strings.TrimSpace(password) != "" {
		args = append(args, "-p"+password)
	}
	args = append(args, archivePath)
	return runArchiveExtractor(ctx, exe, args, archivePath)
}

func runArchiveExtractor(ctx context.Context, exe string, args []string, archivePath string) error {
	cmd := exec.CommandContext(ctx, exe, args...)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return archiveCommandError(fmt.Sprintf("extract %s with %s", archivePath, exe), err, output.String())
	}
	return nil
}

func findArchiveExtractorCommand(names ...string) string {
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil && strings.TrimSpace(path) != "" {
			return path
		}
	}
	return ""
}

// ExtractArchiveTo exposes the archive extractor to other import flows so they
// reuse the same 7zip/unrar/zip fallbacks instead of shelling out separately.
func (s *ArchiveImportService) ExtractArchiveTo(ctx context.Context, format, archivePath, extractedDir, password string) error {
	_, err := s.extractArchive(ctx, format, archivePath, extractedDir, password, archiveEncodingAuto)
	return err
}
