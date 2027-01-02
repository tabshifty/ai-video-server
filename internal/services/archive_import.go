package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"video-server/internal/models"
	"video-server/internal/repository"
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
	nestedAttempts int
	usage          archiveUsage
}

type ArchiveImportService struct {
	organizer   *archiveOrganizer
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
	SaveImportedFile(context.Context, LocalUploadInput, int64) (UploadResult, error)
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
	EnqueueArchiveExtract(batchID uuid.UUID, password string, attempt uuid.UUID) error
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

func (s *ArchiveImportService) GetFile(ctx context.Context, fileID uuid.UUID) (models.ArchiveImportFileListItem, error) {
	return s.getArchiveFile(ctx, fileID)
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
	// 工作台由外层作业事务统一写失败状态和统计，旧同步入口在此直接处理。
	fail := func(cause error) (models.ArchiveImportFileListItem, error) {
		if snapshot == nil {
			if e := s.markArchiveFileFailed(ctx, fileID, cause.Error()); e == nil {
				_ = s.refreshArchiveBatchStats(ctx, batch.ID)
			}
		}
		return models.ArchiveImportFileListItem{}, cause
	}
	file, err = s.getArchiveFile(ctx, fileID)
	if err != nil {
		return fail(err)
	}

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
			return fail(err)
		}
		var videoImageCollectionID *uuid.UUID
		if len(imageCollectionIDs) > 0 {
			videoImageCollectionID = &imageCollectionIDs[0]
		}
		userID := uuid.Nil
		if batch.UserID != nil {
			userID = *batch.UserID
		}
		result, err := s.saveArchiveVideo(ctx, file, LocalUploadInput{
			UserID:            userID,
			Filename:          filepath.Base(file.RelativePath),
			Title:             title,
			Desc:              description,
			Type:              videoType,
			Tags:              tags,
			CollectionIDs:     videoCollections,
			ImageCollectionID: videoImageCollectionID,
		})
		if err != nil {
			return fail(err)
		}
		addedCollections := 0
		if len(archiveVideoCollections) > 0 && (videoType != "short" || snapshot != nil) && !result.SkippedPendingDelete {
			if s.repo == nil {
				return fail(fmt.Errorf("video repository unavailable"))
			}
			added, addErr := s.repo.AddVideoCollectionsByIDsAnyTypeReturningAdded(ctx, result.VideoID, archiveVideoCollections)
			if addErr != nil {
				return fail(addErr)
			}
			addedCollections = added
		}
		if s.repo != nil {
			// 批量编辑入库已有明确的公共和目录图集，避免从公共视频合集继承其他目录的历史图集。
			var allImageCollectionIDs []uuid.UUID
			if snapshot == nil || snapshot.FolderID == "" {
				inherited, inheritErr := s.repo.ListInheritedImageCollectionIDs(ctx, result.VideoID)
				if inheritErr != nil {
					return fail(inheritErr)
				}
				allImageCollectionIDs = inherited
			}
			allImageCollectionIDs = append(allImageCollectionIDs, imageCollectionIDs...)
			if result.SkippedPendingDelete {
				allImageCollectionIDs = nil
			}
			if relationErr := s.repo.AddVideoImageCollections(ctx, result.VideoID, dedupeArchiveUUIDs(allImageCollectionIDs), "archive_import"); relationErr != nil {
				return fail(relationErr)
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
					return fail(err)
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
					return fail(enqueueErr)
				}
			}
		}
	case "image":
		// 图片入库会移动或删除输入文件，保留独占副本供转换处理。
		workPath, err := s.copyArchiveWorkFile(ctx, file)
		if err != nil {
			return fail(err)
		}
		defer s.removeArchiveWorkFile(workPath)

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
			return fail(err)
		}
		if result.AlreadyExists && len(file.ImageCollectionIDs) > 0 && s.repo != nil {
			if err := s.repo.AddImageCollectionsByIDs(ctx, result.ImageID, file.ImageCollectionIDs); err != nil {
				return fail(err)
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
		if err := s.refreshArchiveBatchStats(ctx, file.BatchID); err != nil {
			return models.ArchiveImportFileListItem{}, err
		}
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

func archiveImportVideoTypeOrDefault(videoType string) string {
	value := strings.ToLower(strings.TrimSpace(videoType))
	if value == "" {
		return "short"
	}
	return value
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

func (s *ArchiveImportService) markArchiveFileFailed(ctx context.Context, fileID uuid.UUID, reason string) error {
	_, err := s.db.Exec(ctx, `
UPDATE archive_import_files
SET status='failed', reason=$2, processed_at=NOW(), updated_at=NOW()
WHERE id=$1
`, fileID, sanitizeArchiveText(reason))
	if err != nil {
		return fmt.Errorf("update archive file failure: %w", err)
	}
	return nil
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
