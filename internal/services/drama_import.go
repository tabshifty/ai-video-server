package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/uuid"

	"video-server/internal/hashutil"
	"video-server/internal/models"
	"video-server/internal/repository"
)

var (
	ErrDramaImportTaskInvalid = errors.New("cloud task is not importable as a drama")
	ErrDramaImportUnsupported = errors.New("source is neither an archive nor a directory")
)

type dramaImportEnqueuer interface {
	EnqueueTranscode(videoID, inputPath, outputDir, targetFormat string, force bool) error
	EnqueueDramaImport(batchID uuid.UUID, password string) error
}

type dramaImportTaskSource interface {
	GetByID(ctx context.Context, id int64) (models.CloudDownloadTask, error)
	MarkLocalFileDeleted(ctx context.Context, id int64, deletedBy *uuid.UUID) error
}

// DramaImportService imports a downloaded archive/directory into one drama.
type DramaImportService struct {
	repo       *repository.VideoRepository
	uploadSvc  *UploadService
	extractor  *ArchiveImportService
	cloudTasks dramaImportTaskSource
	enqueuer   dramaImportEnqueuer
	storage    string
	logger     *slog.Logger
}

// SetTaskStore attaches the 115 task repository used to mark the downloaded
// file as deleted after a fully successful import.
func (s *DramaImportService) SetTaskStore(store dramaImportTaskSource) {
	s.cloudTasks = store
}

func NewDramaImportService(
	repo *repository.VideoRepository,
	uploadSvc *UploadService,
	extractor *ArchiveImportService,
	cloudTasks dramaImportTaskSource,
	enqueuer dramaImportEnqueuer,
	storageRoot string,
	logger *slog.Logger,
) *DramaImportService {
	return &DramaImportService{
		repo:       repo,
		uploadSvc:  uploadSvc,
		extractor:  extractor,
		cloudTasks: cloudTasks,
		enqueuer:   enqueuer,
		storage:    storageRoot,
		logger:     logger,
	}
}

// Preview reports whether the task source is an archive, a directory or a
// single video, so the dialog can ask for an episode number only when needed.
func (s *DramaImportService) Preview(ctx context.Context, taskID int64) (models.DramaImportPreview, error) {
	if s.cloudTasks == nil {
		return models.DramaImportPreview{}, fmt.Errorf("115 短剧导入未启用")
	}
	task, err := s.cloudTasks.GetByID(ctx, taskID)
	if err != nil {
		return models.DramaImportPreview{}, fmt.Errorf("读取 115 任务失败: %w", err)
	}
	if task.Protocol == models.CloudProtocolDrive {
		return models.DramaImportPreview{}, fmt.Errorf("%w: 网盘本地入库只支持短视频", ErrDramaImportTaskInvalid)
	}
	sourcePath := strings.TrimSpace(task.LocalPath)
	if sourcePath == "" {
		return models.DramaImportPreview{}, fmt.Errorf("%w: 本地文件路径为空", ErrDramaImportTaskInvalid)
	}
	info, err := os.Stat(sourcePath)
	if err != nil {
		return models.DramaImportPreview{}, fmt.Errorf("%w: 本地文件不存在", ErrDramaImportTaskInvalid)
	}
	preview := models.DramaImportPreview{FileName: filepath.Base(sourcePath)}
	if info.IsDir() {
		preview.SourceKind = "directory"
		if files, scanErr := collectDramaImportFiles(sourcePath); scanErr == nil {
			preview.FileCount = len(files)
		}
		return preview, nil
	}
	if format, formatErr := detectArchiveFormatByContent(sourcePath); formatErr == nil {
		preview.SourceKind = "archive"
		preview.ArchiveFormat = format
		return preview, nil
	}
	if !dramaImportVideoExts[strings.ToLower(filepath.Ext(sourcePath))] {
		return models.DramaImportPreview{}, fmt.Errorf("%w: 请选择压缩包、视频文件或存放剧集的目录", ErrDramaImportUnsupported)
	}
	preview.SourceKind = "file"
	preview.EpisodeNo = ParseDramaEpisodeNo(preview.FileName)
	return preview, nil
}

func resolveDramaImportSource(sourcePath string, info os.FileInfo, requestedEpisode int) (kind, archiveFormat string, episodeNo int, err error) {
	if info.IsDir() {
		if requestedEpisode > 0 {
			return "", "", 0, fmt.Errorf("%w: 目录导入不需要指定集号", ErrDramaImportTaskInvalid)
		}
		return "directory", "", 0, nil
	}
	if !info.Mode().IsRegular() {
		return "", "", 0, fmt.Errorf("%w: 源不是普通文件或目录", ErrDramaImportUnsupported)
	}
	if format, formatErr := detectArchiveFormatByContent(sourcePath); formatErr == nil {
		if requestedEpisode > 0 {
			return "", "", 0, fmt.Errorf("%w: 压缩包导入不需要指定集号", ErrDramaImportTaskInvalid)
		}
		return "archive", format, 0, nil
	}
	if !dramaImportVideoExts[strings.ToLower(filepath.Ext(sourcePath))] {
		return "", "", 0, fmt.Errorf("%w: 请选择压缩包、视频文件或存放剧集的目录", ErrDramaImportUnsupported)
	}
	if requestedEpisode <= 0 {
		requestedEpisode = ParseDramaEpisodeNo(filepath.Base(sourcePath))
	}
	if requestedEpisode <= 0 || requestedEpisode > 9999 {
		return "", "", 0, fmt.Errorf("%w: 单文件导入需要填写 1 到 9999 的集号", ErrDramaImportTaskInvalid)
	}
	return "file", "", requestedEpisode, nil
}

func (s *DramaImportService) extractDir(batchID uuid.UUID) string {
	return filepath.Join(s.storage, "drama-imports", batchID.String(), "extract")
}

// Create validates the 115 task and queues one import batch. A second request
// for the same task returns the existing batch instead of starting a new one.
func (s *DramaImportService) Create(ctx context.Context, taskID int64, in models.DramaImportCreateInput, createdBy *uuid.UUID) (models.DramaImportBatch, bool, error) {
	if createdBy == nil {
		return models.DramaImportBatch{}, false, fmt.Errorf("缺少操作者")
	}
	if existing, found, err := s.repo.GetDramaImportBatchByTask(ctx, taskID); err != nil {
		return models.DramaImportBatch{}, false, err
	} else if found {
		if existing.Status != "failed" && existing.Status != "partial" {
			return existing, true, nil
		}
		if err := s.repo.ResetDramaImportBatch(ctx, existing.ID); err != nil {
			return models.DramaImportBatch{}, false, err
		}
		if err := s.enqueuer.EnqueueDramaImport(existing.ID, strings.TrimSpace(in.Password)); err != nil {
			_ = s.repo.FinishDramaImportBatch(ctx, existing.ID, "failed", "投递导入任务失败: "+err.Error(), 0, 0, 0)
			return models.DramaImportBatch{}, false, err
		}
		existing.Status = "queued"
		existing.Error = ""
		existing.TotalFiles = 0
		existing.ImportedFiles = 0
		existing.SkippedFiles = 0
		existing.FailedFiles = 0
		return existing, false, nil
	}
	if s.cloudTasks == nil || s.enqueuer == nil {
		return models.DramaImportBatch{}, false, fmt.Errorf("115 短剧导入未启用")
	}
	task, err := s.cloudTasks.GetByID(ctx, taskID)
	if err != nil {
		return models.DramaImportBatch{}, false, fmt.Errorf("读取 115 任务失败: %w", err)
	}
	if task.Protocol == models.CloudProtocolDrive {
		return models.DramaImportBatch{}, false, fmt.Errorf("%w: 网盘本地入库只支持短视频", ErrDramaImportTaskInvalid)
	}
	if strings.ToLower(strings.TrimSpace(task.Status)) != models.CloudDownloadCompleted {
		return models.DramaImportBatch{}, false, fmt.Errorf("%w: 任务尚未完成", ErrDramaImportTaskInvalid)
	}
	sourcePath := strings.TrimSpace(task.LocalPath)
	if sourcePath == "" {
		return models.DramaImportBatch{}, false, fmt.Errorf("%w: 本地文件路径为空", ErrDramaImportTaskInvalid)
	}
	info, err := os.Stat(sourcePath)
	if err != nil {
		return models.DramaImportBatch{}, false, fmt.Errorf("%w: 本地文件不存在", ErrDramaImportTaskInvalid)
	}
	if _, err := s.repo.GetDrama(ctx, in.DramaID); err != nil {
		if errors.Is(err, repository.ErrDramaNotFound) {
			return models.DramaImportBatch{}, false, fmt.Errorf("短剧不存在")
		}
		return models.DramaImportBatch{}, false, err
	}

	sourceKind, archiveFormat, episodeNo, kindErr := resolveDramaImportSource(sourcePath, info, in.EpisodeNo)
	if kindErr != nil {
		return models.DramaImportBatch{}, false, kindErr
	}

	batch := models.DramaImportBatch{
		CloudTaskID:     &taskID,
		DramaID:         in.DramaID,
		SourcePath:      sourcePath,
		SourceKind:      sourceKind,
		ArchiveFormat:   archiveFormat,
		EpisodeNo:       episodeNo,
		Status:          "queued",
		ReplaceExisting: in.ReplaceExisting,
		CreatedBy:       createdBy,
	}
	if err := s.repo.CreateDramaImportBatch(ctx, &batch); err != nil {
		return models.DramaImportBatch{}, false, err
	}
	if err := s.enqueuer.EnqueueDramaImport(batch.ID, strings.TrimSpace(in.Password)); err != nil {
		_ = s.repo.FinishDramaImportBatch(ctx, batch.ID, "failed", "投递导入任务失败: "+err.Error(), 0, 0, 0)
		return models.DramaImportBatch{}, false, err
	}
	return batch, false, nil
}

// Process runs one queued batch: extract when needed, then import every video.
func (s *DramaImportService) Process(ctx context.Context, batchID uuid.UUID, password string) error {
	batch, err := s.repo.GetDramaImportBatch(ctx, batchID)
	if err != nil {
		return err
	}
	if batch.Status == "completed" || batch.Status == "partial" || batch.Status == "failed" {
		return nil
	}
	if batch.CreatedBy == nil {
		return s.failBatch(ctx, batchID, "批次缺少操作者")
	}

	if err := s.repo.SetDramaImportBatchStatus(ctx, batchID, "extracting", ""); err != nil {
		return err
	}

	sourceDir := batch.SourcePath
	if batch.SourceKind == "archive" {
		sourceDir = s.extractDir(batchID)
		if s.extractor == nil {
			return s.failBatch(ctx, batchID, "解压服务不可用")
		}
		if err := s.extractor.ExtractArchiveTo(ctx, batch.ArchiveFormat, batch.SourcePath, sourceDir, strings.TrimSpace(password)); err != nil {
			return s.failBatch(ctx, batchID, "解压失败: "+err.Error())
		}
		defer func() {
			if cleanupErr := os.RemoveAll(filepath.Join(s.storage, "drama-imports", batchID.String())); cleanupErr != nil && s.logger != nil {
				s.logger.Warn("cleanup drama import extract dir failed", "batch_id", batchID, "error", cleanupErr)
			}
		}()
	}

	var files []string
	if batch.SourceKind == "file" {
		files = []string{batch.SourcePath}
	} else {
		var collectErr error
		files, collectErr = collectDramaImportFiles(sourceDir)
		if collectErr != nil {
			return s.failBatch(ctx, batchID, collectErr.Error())
		}
	}
	if len(files) == 0 {
		return s.failBatch(ctx, batchID, "压缩包或目录中没有可导入的视频文件")
	}
	if err := s.repo.SetDramaImportBatchTotal(ctx, batchID, len(files)); err != nil {
		return err
	}
	if err := s.repo.SetDramaImportBatchStatus(ctx, batchID, "importing", ""); err != nil {
		return err
	}

	imported, skipped, failed := 0, 0, 0
	seenEpisode := make(map[int]struct{}, len(files))
	var lastErr string

	for _, path := range files {
		relative, relErr := filepath.Rel(sourceDir, path)
		if relErr != nil {
			relative = filepath.Base(path)
		}
		episodeNo := ParseDramaEpisodeNo(path)
		if batch.EpisodeNo > 0 {
			episodeNo = batch.EpisodeNo
		}
		result := models.DramaImportFile{RelativePath: relative, EpisodeNo: episodeNo}

		switch {
		case episodeNo <= 0:
			result.Status = "skipped"
			result.Reason = "无法从文件名解析集号"
		case episodeTaken(seenEpisode, episodeNo):
			result.Status = "skipped"
			result.Reason = fmt.Sprintf("同一批次中第%d集重复", episodeNo)
		default:
			videoID, importStatus, reason := s.importOne(ctx, batch, path, episodeNo)
			result.Status = importStatus
			result.Reason = reason
			result.VideoID = videoID
			seenEpisode[episodeNo] = struct{}{}
		}

		switch result.Status {
		case "imported":
			imported++
		case "skipped":
			skipped++
		default:
			failed++
			lastErr = result.Reason
		}
		if err := s.repo.AddDramaImportFile(ctx, batchID, result); err != nil {
			return s.failBatch(ctx, batchID, "记录导入结果失败: "+err.Error())
		}
		if err := s.repo.UpdateDramaImportBatchProgress(ctx, batchID, imported, skipped, failed); err != nil {
			return s.failBatch(ctx, batchID, "更新导入进度失败: "+err.Error())
		}
	}

	status := "completed"
	switch {
	case failed > 0 && imported == 0:
		status = "failed"
	case failed > 0 || skipped > 0:
		status = "partial"
	}
	if err := s.repo.FinishDramaImportBatch(ctx, batchID, status, lastErr, imported, skipped, failed); err != nil {
		return err
	}
	if status == "completed" {
		// 全部成功才删除 115 下载源；部分完成或失败保留原文件供重试。
		s.deleteImportedSource(ctx, batch)
	}
	if s.logger != nil {
		s.logger.Info("drama import finished", "batch_id", batchID, "status", status, "imported", imported, "skipped", skipped, "failed", failed)
	}
	return nil
}

func (s *DramaImportService) importOne(ctx context.Context, batch models.DramaImportBatch, path string, episodeNo int) (*uuid.UUID, string, string) {
	if !batch.ReplaceExisting {
		if _, found, err := s.repo.FindDramaEpisodeVideoID(ctx, batch.DramaID, episodeNo); err != nil {
			return nil, "failed", err.Error()
		} else if found {
			return nil, "skipped", fmt.Sprintf("第%d集已存在", episodeNo)
		}
	}

	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, "failed", "文件不可读或为空"
	}
	videoID := uuid.New()
	destDir := filepath.Join(s.storage, "videos", videoID.String())
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return nil, "failed", "创建视频目录失败: " + err.Error()
	}
	destPath := filepath.Join(destDir, "source-original"+strings.ToLower(filepath.Ext(path)))
	cleanup := func() {
		if err := os.RemoveAll(destDir); err != nil && s.logger != nil {
			s.logger.Warn("cleanup drama import video dir failed", "video_id", videoID, "error", err)
		}
		_ = s.repo.DeleteVideoByID(context.WithoutCancel(ctx), videoID)
	}
	if err := copyCloudImportFile(destPath, path); err != nil {
		cleanup()
		return nil, "failed", "复制文件失败: " + err.Error()
	}

	contentHash, hashErr := hashutil.SHA256(destPath)
	if hashErr != nil {
		cleanup()
		return nil, "failed", "计算文件哈希失败: " + hashErr.Error()
	}
	result, err := s.uploadSvc.SaveUploadedFile(ctx, LocalUploadInput{
		UserID:       *batch.CreatedBy,
		FilePath:     destPath,
		Filename:     filepath.Base(path),
		FileSize:     info.Size(),
		Title:        fmt.Sprintf("第%d集", episodeNo),
		Type:         "drama",
		Hash:         contentHash,
		HashVerified: true,
		DramaID:      batch.DramaID,
		EpisodeNo:    episodeNo,
		VideoID:      videoID,
	}, 0)
	if err != nil {
		cleanup()
		switch {
		case errors.Is(err, ErrDramaFileExists):
			return nil, "skipped", "文件已在视频库中"
		case errors.Is(err, ErrHashTypeConflict):
			return nil, "skipped", "文件已作为其他类型视频存在"
		default:
			return nil, "failed", "创建视频失败: " + err.Error()
		}
	}

	if err := s.enqueuer.EnqueueTranscode(result.VideoID.String(), destPath, filepath.Join(s.storage, "videos"), "mp4", false); err != nil {
		cleanup()
		return nil, "failed", "投递转码失败: " + err.Error()
	}
	oldVideoID, err := s.repo.ReplaceDramaEpisode(ctx, batch.DramaID, episodeNo, result.VideoID, fmt.Sprintf("第%d集", episodeNo))
	if err != nil {
		cleanup()
		return nil, "failed", "绑定短剧集失败: " + err.Error()
	}
	if oldVideoID != uuid.Nil {
		removeDramaEpisodeFiles(s.storage, oldVideoID)
	}
	return &result.VideoID, "imported", ""
}

// deleteImportedSource removes a fully imported file source and records the
// deletion on the 115 task. Directory sources are never removed automatically.
func (s *DramaImportService) deleteImportedSource(ctx context.Context, batch models.DramaImportBatch) {
	if batch.SourceKind == "directory" {
		return
	}
	sourcePath := strings.TrimSpace(batch.SourcePath)
	if sourcePath == "" {
		return
	}
	if err := os.Remove(sourcePath); err != nil && !os.IsNotExist(err) {
		if s.logger != nil {
			s.logger.Warn("delete imported drama source failed", "batch_id", batch.ID, "path", sourcePath, "error", err)
		}
		return
	}
	if batch.CloudTaskID == nil || s.cloudTasks == nil {
		return
	}
	if err := s.cloudTasks.MarkLocalFileDeleted(context.WithoutCancel(ctx), *batch.CloudTaskID, batch.CreatedBy); err != nil && s.logger != nil {
		s.logger.Warn("mark drama source deleted failed", "batch_id", batch.ID, "task_id", *batch.CloudTaskID, "error", err)
	}
}

func (s *DramaImportService) failBatch(ctx context.Context, batchID uuid.UUID, message string) error {
	if err := s.repo.FinishDramaImportBatch(ctx, batchID, "failed", message, 0, 0, 0); err != nil {
		return err
	}
	if s.logger != nil {
		s.logger.Error("drama import failed", "batch_id", batchID, "error", message)
	}
	return fmt.Errorf("%s", message)
}

func episodeTaken(seen map[int]struct{}, episodeNo int) bool {
	_, ok := seen[episodeNo]
	return ok
}

var dramaImportVideoExts = map[string]bool{
	".mp4": true, ".mkv": true, ".avi": true, ".ts": true, ".mov": true,
	".wmv": true, ".flv": true, ".webm": true, ".m4v": true, ".rmvb": true,
	".rm": true, ".3gp": true, ".mpg": true, ".mpeg": true, ".m2ts": true,
	".mts": true, ".ogv": true, ".asf": true, ".f4v": true, ".vob": true,
}

func collectDramaImportFiles(root string) ([]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("读取导入目录失败: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("导入目录不存在")
	}
	files := make([]string, 0, 64)
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			name := entry.Name()
			if name == "__MACOSX" {
				return filepath.SkipDir
			}
			return nil
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "._") {
			return nil
		}
		if !dramaImportVideoExts[strings.ToLower(filepath.Ext(name))] {
			return nil
		}
		info, infoErr := entry.Info()
		if infoErr != nil || info.Size() == 0 {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("扫描导入目录失败: %w", err)
	}
	sort.Strings(files)
	return files, nil
}

func removeDramaEpisodeFiles(storageRoot string, videoID uuid.UUID) {
	for _, dir := range []string{
		filepath.Join(storageRoot, "videos", videoID.String()),
		filepath.Join(storageRoot, "subtitles", videoID.String()),
	} {
		_ = os.RemoveAll(dir)
	}
}
