package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/services"
	ffmpegpkg "video-server/pkg/ffmpeg"
)

const (
	// TypeVideoTranscode is the task type for transcoding uploads.
	TypeVideoTranscode = "video:transcode"
	TypeScrapeMovie    = "video:scrape:movie"
	TypeScrapeAV       = "video:scrape:av"
	TypeScrapeRetag    = "video:scrape:retag"
	TypeOrphanFileScan = "system:orphan-files:scan"
	TypeArchiveExtract = "archive:extract"
	TypeCloudDownload  = "cloud:download"
	TypeCloudIngest    = "cloud:ingest"
)

// TranscodePayload carries identifiers for worker-side processing.
type TranscodePayload struct {
	OptimizeRevision string `json:"optimize_revision,omitempty"`
	RotationJobID    string `json:"rotation_job_id,omitempty"`
	VideoID          string `json:"video_id"`
	InputPath        string `json:"input_path"`
	OutputDir        string `json:"output_dir"`
	TargetFormat     string `json:"target_format"`
	Force            bool   `json:"force,omitempty"`
}

// Enqueuer wraps asynq client operations.
type Enqueuer struct {
	client               *asynq.Client
	archiveQueue         string
	redisOpt             asynq.RedisClientOpt
	queue                string
	cloudQueue           string
	cloudIngestQueue     string
	transcodeTaskTimeout time.Duration
}

func NewEnqueuer(redisAddr, redisPassword, queue, cloudQueue, cloudIngestQueue string, transcodeTaskTimeout time.Duration) *Enqueuer {
	if transcodeTaskTimeout <= 0 {
		transcodeTaskTimeout = 6 * time.Hour
	}
	cloudQueue = strings.TrimSpace(cloudQueue)
	if cloudQueue == "" {
		cloudQueue = "cloud"
	}
	cloudIngestQueue = strings.TrimSpace(cloudIngestQueue)
	if cloudIngestQueue == "" {
		cloudIngestQueue = "cloud-ingest"
	}
	return &Enqueuer{
		archiveQueue:         archiveExtractQueue,
		redisOpt:             asynq.RedisClientOpt{Addr: redisAddr, Password: redisPassword},
		client:               asynq.NewClient(asynq.RedisClientOpt{Addr: redisAddr, Password: redisPassword}),
		queue:                queue,
		cloudQueue:           cloudQueue,
		cloudIngestQueue:     cloudIngestQueue,
		transcodeTaskTimeout: transcodeTaskTimeout,
	}
}

func (e *Enqueuer) Close() error {
	return e.client.Close()
}

func (e *Enqueuer) EnqueueTranscode(payloadIn TranscodePayload) error {
	payload, err := json.Marshal(payloadIn)
	if err != nil {
		return fmt.Errorf("marshal transcode payload: %w", err)
	}
	options := buildTranscodeTaskOptions(e.queue, e.transcodeTaskTimeout)
	if payloadIn.OptimizeRevision != "" {
		options = append(options, asynq.Unique(e.transcodeTaskTimeout))
	}
	if payloadIn.RotationJobID != "" {
		options = append(options, asynq.Unique(30*time.Second))
	}
	_, err = e.client.Enqueue(asynq.NewTask(TypeVideoTranscode, payload), options...)
	if payloadIn.RotationJobID != "" && (errors.Is(err, asynq.ErrTaskIDConflict) || errors.Is(err, asynq.ErrDuplicateTask)) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("enqueue transcode task: %w", err)
	}
	return nil
}

func buildTranscodeTaskOptions(queue string, timeout time.Duration) []asynq.Option {
	if timeout <= 0 {
		timeout = 6 * time.Hour
	}
	return []asynq.Option{
		asynq.MaxRetry(3),
		asynq.ProcessIn(2 * time.Second),
		asynq.Queue(queue),
		asynq.Timeout(timeout),
	}
}

// Processor handles task registration and processing logic.
type Processor struct {
	repo          *repository.VideoRepository
	trans         *services.TranscodeService
	scrape        *services.ScraperService
	subtitle      *services.SubtitleService
	enqueuer      *Enqueuer
	logger        *slog.Logger
	storageRoot   string
	UploadTempDir string
	archiveImport ArchiveExtractService
	cloudDownload CloudDownload
	cloudImport   CloudDownloadImport
	dramaImport   DramaImportProcessor
}

type ArchiveExtractService interface {
	ProcessExtractTask(ctx context.Context, batchID uuid.UUID, password string, attempt uuid.UUID) error
}

func NewProcessor(repo *repository.VideoRepository, trans *services.TranscodeService, scrape *services.ScraperService, subtitle *services.SubtitleService, enqueuer *Enqueuer, logger *slog.Logger, storageRoot string) *Processor {
	return &Processor{repo: repo, trans: trans, scrape: scrape, subtitle: subtitle, enqueuer: enqueuer, logger: logger, storageRoot: storageRoot}
}

func (p *Processor) SetArchiveExtractService(svc ArchiveExtractService) {
	p.archiveImport = svc
}

func (p *Processor) Register(mux *asynq.ServeMux) {
	mux.HandleFunc(TypeVideoTranscode, p.HandleTranscode)
	mux.HandleFunc(TypeScrapeMovie, p.HandleScrapeMovie)
	mux.HandleFunc(TypeScrapeAV, p.HandleScrapeAV)
	mux.HandleFunc(TypeScrapeRetag, p.HandleScrapeRetag)
	mux.HandleFunc(TypeOrphanFileScan, p.HandleOrphanFileScan)
	mux.HandleFunc(TypeArchiveExtract, p.HandleArchiveExtract)
	mux.HandleFunc(TypeArchiveWorkspace, p.HandleArchiveWorkspace)
	if p.cloudDownload != nil {
		mux.HandleFunc(TypeCloudDownload, p.HandleCloudDownload)
	}
	if p.cloudImport != nil {
		mux.HandleFunc(TypeCloudIngest, p.HandleCloudIngest)
	}
	if p.dramaImport != nil {
		mux.HandleFunc(TypeDramaImport, p.HandleDramaImport)
	}
}

// 仅在自动重试得到相同的成片校验结果时提前结束。手工重转从零次开始。
func repeatedPlaybackFailure(v models.Video, input string, retries int, cause error) bool {
	if retries < 1 || v.Status != "failed" || sourceDamage(cause) || !services.IsSameFilePath(input, v.OriginalPath) {
		return false
	}
	var mismatch services.PlaybackValidationError
	if !errors.As(cause, &mismatch) && !errors.Is(cause, ffmpegpkg.ErrInvalidMediaData) &&
		!errors.Is(cause, ffmpegpkg.ErrNoVideoFrames) && !errors.Is(cause, ffmpegpkg.ErrNoAudioFrames) {
		return false
	}
	if decodeMetadataMap(v.Metadata)["error"] != cause.Error() {
		return false
	}
	info, err := os.Stat(input)
	return err == nil && info.Mode().IsRegular() && !info.ModTime().After(v.UpdatedAt)
}

func (p *Processor) HandleTranscode(ctx context.Context, task *asynq.Task) error {
	var payload TranscodePayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		return fmt.Errorf("unmarshal payload: %w", err)
	}
	if payload.RotationJobID != "" {
		jobID, err := uuid.Parse(payload.RotationJobID)
		if err != nil {
			return fmt.Errorf("invalid rotation job: %w", err)
		}
		return services.NewVideoRotationService(p.repo, p.storageRoot).Process(ctx, jobID)
	}
	videoID, err := uuid.Parse(payload.VideoID)
	if err != nil {
		return fmt.Errorf("invalid video id: %w", err)
	}

	unlock, err := p.repo.LockVideoFiles(ctx, videoID)
	if err != nil {
		return err
	}
	defer unlock()
	rotation, err := p.repo.LatestRotation(ctx, videoID)
	if err != nil {
		return err
	}
	if rotation != nil && (rotation.Status == "queued" || rotation.Status == "running" || rotation.Status == "cleanup") {
		return repository.ErrVideoMutationBusy
	}
	video, err := p.repo.GetVideoByID(ctx, videoID)
	if err != nil {
		return err
	}
	optimizing := payload.OptimizeRevision != ""
	var estimate services.StorageEstimate
	if optimizing {
		if video.Status != "ready" {
			return nil
		}
		if err = p.resumeCleanup(ctx, video); err != nil {
			return err
		}
		estimate, err = p.trans.PreviewStorage(ctx, video)
		if err != nil || estimate.Revision != payload.OptimizeRevision {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			p.logger.Info("跳过过期或不再适合优化的文件", "video_id", videoID, "error", err)
			return nil
		}
		payload.InputPath = video.TranscodedPath
	} else if video.Status == "ready" {
		return p.resumeCleanup(ctx, video)
	}
	if video.Status == "pending_delete" {
		return nil
	}
	inputPath := payload.InputPath
	if inputPath == "" {
		inputPath = video.OriginalPath
	}
	if inputPath == "" {
		return fmt.Errorf("empty input path for video %s", videoID)
	}

	started := time.Now()
	retries, _ := asynq.GetRetryCount(ctx)
	jobID, err := p.repo.InsertTranscodingJob(ctx, videoID, video.UserID, "running", retries)
	if err != nil {
		return err
	}
	if !optimizing {
		if err = p.repo.UpdateVideoStatus(ctx, videoID, "processing"); err != nil {
			p.failPrepared(ctx, video, jobID, err)
			return err
		}
	}
	var (
		lastProgressUpdated time.Time
		backoff             progressBackoff
		lastProcessed       = -1
	)
	progressHandler := func(progress services.TranscodeProgress) {
		now := time.Now()
		if backoff.blocked(now) {
			return
		}
		if progress.ProcessedSeconds < 0 {
			progress.ProcessedSeconds = 0
		}
		if progress.SourceDurationSeconds > 0 && progress.ProcessedSeconds > progress.SourceDurationSeconds {
			progress.ProcessedSeconds = progress.SourceDurationSeconds
		}
		if progress.RemainingSeconds < 0 {
			progress.RemainingSeconds = 0
		}
		shouldPersist := lastProcessed < 0 ||
			progress.ProcessedSeconds-lastProcessed >= 1 ||
			now.Sub(lastProgressUpdated) >= time.Second ||
			progress.RemainingSeconds == 0 ||
			progress.ProgressPercent >= 100
		if !shouldPersist {
			return
		}

		progressPercent := roundTo2(progress.ProgressPercent)
		sourceDuration := intPtrIfPositive(progress.SourceDurationSeconds)
		processed := intPtr(progress.ProcessedSeconds)
		remaining := intPtr(progress.RemainingSeconds)
		writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err := p.repo.UpdateTranscodingJobProgress(writeCtx, jobID, sourceDuration, processed, remaining, &progressPercent)
		cancel()
		if err != nil {
			backoff.failed(time.Now())
			p.logger.Warn("update transcode progress failed", "video_id", videoID, "job_id", jobID, "error", err, "backoff", backoff.delay)
			return
		}
		backoff = progressBackoff{}
		lastProcessed = progress.ProcessedSeconds
		lastProgressUpdated = now
	}

	if optimizing {
		return p.optimizeStorage(ctx, video, estimate, jobID, started, progressHandler)
	}
	// 只有剧集需要预判杜比视界直拷。普通转码在 Prepare 中已探测并保存兼容信息。
	var sourcePlaybackProbe ffmpegpkg.PlaybackCompatibilityProbe
	var sourcePlaybackProbeErr error
	if strings.EqualFold(strings.TrimSpace(video.Type), "episode") {
		sourcePlaybackProbe, sourcePlaybackProbeErr = services.ProbePlaybackCompatibility(ctx, inputPath)
		if sourcePlaybackProbeErr != nil {
			p.logger.Warn("source playback compatibility probe failed", "video_id", videoID, "error", sourcePlaybackProbeErr)
		}
	}
	if shouldPreserveEpisodeDolbyVisionSource(video.Type, sourcePlaybackProbe, sourcePlaybackProbeErr) {
		result, directCopyErr := p.processEpisodeDolbyVisionDirectCopy(ctx, video, inputPath, sourcePlaybackProbe)
		if directCopyErr != nil {
			p.finalizeTranscodeFailure(ctx, videoID, jobID, directCopyErr)
			p.logger.Error("dv direct copy failed", "video_id", videoID, "error", directCopyErr)
			return directCopyErr
		}
		transcodedFileSize, sizeErr := services.RequiredRegularFileSize(result.TranscodedPath)
		if sizeErr != nil {
			p.finalizeTranscodeFailure(ctx, videoID, jobID, sizeErr)
			return sizeErr
		}
		if err := p.repo.UpdateTranscodeResult(ctx, videoID, result.TranscodedPath, result.ThumbnailPath, transcodedFileSize, result.Duration, result.Width, result.Height, result.Metadata); err != nil {
			p.finalizeTranscodeFailure(ctx, videoID, jobID, err)
			return err
		}
		if p.subtitle != nil {
			if _, err := p.subtitle.SyncEmbeddedSubtitles(ctx, videoID, result.TranscodedPath); err != nil {
				p.logger.Warn("sync embedded subtitles failed", "video_id", videoID, "input_path", result.TranscodedPath, "error", err)
			}
		}
		if result.Duration > 0 {
			sourceDuration := intPtr(result.Duration)
			processed := intPtr(result.Duration)
			remaining := intPtr(0)
			progressPercent := 100.0
			if err := p.repo.UpdateTranscodingJobProgress(ctx, jobID, sourceDuration, processed, remaining, &progressPercent); err != nil {
				p.logger.Warn("update dv direct copy progress failed", "video_id", videoID, "job_id", jobID, "error", err)
			}
		}
		if err := p.repo.FinishTranscodingJob(ctx, jobID, "success", "", ""); err != nil {
			return err
		}
		if shouldDeleteSourceAfterTranscode(video) {
			// The preserved source-dv file is the playable output, so this only
			// removes a still-existing imported source-original copy.
			p.removeImportedSourceAfterTranscode(video, result.TranscodedPath)
		}
		p.logger.Info("dv direct copy completed", "video_id", videoID, "output", result.TranscodedPath)
		return nil
	}

	before, _ := os.Stat(inputPath)
	result, transcodeErr := p.trans.Prepare(ctx, video.ID, inputPath, video.Type, services.IsSameFilePath(inputPath, video.TranscodedPath), progressHandler)
	if transcodeErr != nil {
		recorded := p.failPrepared(ctx, video, jobID, transcodeErr)
		if recorded && ctx.Err() == nil && (stableSourceDamage(transcodeErr, inputPath, before) ||
			repeatedPlaybackFailure(video, inputPath, retries, transcodeErr)) {
			return fmt.Errorf("%w: %w", asynq.SkipRetry, transcodeErr)
		}
		return transcodeErr
	}
	thumbPath, metadata := resolveTranscodePersistence(video, result)
	old := decodeMetadataMap(video.Metadata)
	// 只沿用仍有效且独立于旧主文件的历史兼容资产。
	compat, _ := old["compat_transcoded_path"].(string)
	if compat == "" {
		profiles, _ := old["playback_profiles"].(map[string]any)
		legacy, _ := profiles["compat"].(map[string]any)
		compat, _ = legacy["path"].(string)
	}
	delete(metadata, "compat_transcoded_path")
	delete(metadata, "playback_profiles")
	delete(metadata, "error")
	if compat != "" && !services.IsSameFilePath(compat, video.TranscodedPath) && !services.IsSameFilePath(compat, inputPath) {
		if _, e := services.RequiredRegularFileSize(compat); e == nil {
			metadata["compat_transcoded_path"] = compat
		}
	}
	if old["thumbnail_source"] == "manual" && video.ThumbnailPath != "" {
		thumbPath = video.ThumbnailPath
		metadata["thumbnail_source"] = "manual"
	}
	if thumbPath != result.ThumbnailPath {
		_ = os.Remove(result.ThumbnailPath)
	}
	// 旧播放文件通常已移除内嵌字幕，重转码必须保留既有外置资产。
	if p.subtitle != nil && video.TranscodedPath == "" {
		if _, e := p.subtitle.SyncEmbeddedSubtitles(ctx, videoID, inputPath); e != nil {
			_ = os.Remove(result.TranscodedPath)
			_ = os.Remove(result.ThumbnailPath)
			cause := fmt.Errorf("无法读取内嵌字幕，已保留输入: %w", e)
			p.failPrepared(ctx, video, jobID, cause)
			return cause
		}
	}
	cleanup := p.retiredFiles(video, result.TranscodedPath, thumbPath)
	delete(metadata, "transcode_cleanup")
	if len(cleanup) > 0 {
		metadata["transcode_cleanup"] = cleanup
	}
	if summary, ok := metadata["compression"].(map[string]any); ok {
		summary["job_id"] = jobID
		summary["elapsed_ms"] = time.Since(started).Milliseconds()
	}
	size, publishErr := services.RequiredRegularFileSize(result.TranscodedPath)
	if publishErr == nil {
		publishErr = p.repo.PublishTranscode(ctx, videoID, jobID, result.TranscodedPath, thumbPath, size, result.Duration, result.Width, result.Height, metadata)
	}
	if publishErr != nil {
		// 连接中断时提交结果可能未知，先回读，不能误删刚生效的文件。
		recovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		current, e := p.repo.GetVideoByID(recovery, videoID)
		if e != nil {
			return publishErr
		}
		if current.TranscodedPath != result.TranscodedPath {
			_ = os.Remove(result.TranscodedPath)
			_ = os.Remove(result.ThumbnailPath)
			p.failPrepared(recovery, video, jobID, publishErr)
			return publishErr
		}
	}
	if len(cleanup) > 0 {
		if e := p.cleanupRetired(ctx, videoID, result.TranscodedPath, cleanup, started); e != nil {
			return e
		}
	}
	p.logger.Info("transcode completed", "video_id", videoID, "output", result.TranscodedPath)
	return nil
}

func (p *Processor) processEpisodeDolbyVisionDirectCopy(
	ctx context.Context,
	video models.Video,
	inputPath string,
	sourceProbe ffmpegpkg.PlaybackCompatibilityProbe,
) (services.TranscodeResult, error) {
	sourcePath, err := p.preserveEpisodeDolbyVisionSource(video, inputPath, sourceProbe, nil)
	if err != nil {
		return services.TranscodeResult{}, err
	}
	if strings.TrimSpace(sourcePath) == "" {
		return services.TranscodeResult{}, fmt.Errorf("dv direct copy: source path not preserved")
	}
	return buildDolbyVisionDirectCopyResult(ctx, sourcePath, sourceProbe, ffmpegpkg.Probe, ffmpegpkg.Thumbnail)
}

type videoProbeFunc func(context.Context, string) (ffmpegpkg.VideoProbe, error)
type thumbnailFunc func(context.Context, string, string) error

func buildDolbyVisionDirectCopyResult(
	ctx context.Context,
	sourcePath string,
	sourceProbe ffmpegpkg.PlaybackCompatibilityProbe,
	probe videoProbeFunc,
	thumbnail thumbnailFunc,
) (services.TranscodeResult, error) {
	sourcePath = strings.TrimSpace(sourcePath)
	if sourcePath == "" {
		return services.TranscodeResult{}, fmt.Errorf("dv direct copy: empty source path")
	}
	thumbPath := filepath.Join(filepath.Dir(sourcePath), "thumb.jpg")
	if err := thumbnail(ctx, sourcePath, thumbPath); err != nil {
		return services.TranscodeResult{}, fmt.Errorf("create dv direct copy thumbnail: %w", err)
	}

	videoProbe, probeErr := probe(ctx, sourcePath)
	duration := 0
	width := 0
	height := 0
	metadata := map[string]any{
		"codec":             firstNonEmptyString(strings.TrimSpace(videoProbe.Codec), strings.TrimSpace(sourceProbe.Codec), "unknown"),
		"transcode_mode":    "direct_copy",
		"transcode_profile": "dv_source_copy",
		"playback_path":     sourcePath,
		"playback_codec":    firstNonEmptyString(strings.TrimSpace(sourceProbe.Codec), strings.TrimSpace(videoProbe.Codec), "source"),
	}
	if probeErr != nil {
		metadata["probe_error"] = probeErr.Error()
	} else {
		if videoProbe.Duration > 0 {
			duration = int(math.Round(videoProbe.Duration))
		}
		if videoProbe.Width > 0 {
			width = videoProbe.Width
		}
		if videoProbe.Height > 0 {
			height = videoProbe.Height
		}
	}
	metadata[services.PlaybackCompatibilityMetadataKey] = services.BuildPlaybackCompatibilityMetadata(
		sourceProbe,
		nil,
		sourceProbe,
		nil,
	)
	metadata = services.MergePlaybackCompatibilityMetadata(metadata, map[string]any{
		"source_playback_path": sourcePath,
	})

	return services.TranscodeResult{
		TranscodedPath: sourcePath,
		ThumbnailPath:  thumbPath,
		Duration:       duration,
		Width:          width,
		Height:         height,
		Metadata:       metadata,
	}, nil
}

func (p *Processor) preserveEpisodeDolbyVisionSource(
	video models.Video,
	inputPath string,
	sourceProbe ffmpegpkg.PlaybackCompatibilityProbe,
	sourceProbeErr error,
) (string, error) {
	if !shouldPreserveEpisodeDolbyVisionSource(video.Type, sourceProbe, sourceProbeErr) {
		return "", nil
	}
	inputPath = strings.TrimSpace(inputPath)
	if inputPath == "" {
		return "", fmt.Errorf("preserve dv source: empty input path")
	}
	targetPath, err := p.episodeDolbyVisionSourceTargetPath(video, inputPath)
	if err != nil {
		return "", err
	}
	if services.IsSameFilePath(inputPath, targetPath) {
		return targetPath, nil
	}
	if _, err := os.Stat(inputPath); err != nil && os.IsNotExist(err) {
		info, targetErr := os.Stat(targetPath)
		if targetErr == nil && !info.IsDir() {
			return targetPath, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return "", fmt.Errorf("preserve dv source: create target dir: %w", err)
	}
	if err := moveFilePreservingSource(inputPath, targetPath); err != nil {
		return "", fmt.Errorf("preserve dv source: move source file: %w", err)
	}
	return targetPath, nil
}

func (p *Processor) episodeDolbyVisionSourceTargetPath(video models.Video, inputPath string) (string, error) {
	inputPath = strings.TrimSpace(inputPath)
	if inputPath == "" {
		return "", fmt.Errorf("preserve dv source: empty input path")
	}
	ext := strings.TrimSpace(filepath.Ext(inputPath))
	if ext == "" {
		return "", fmt.Errorf("preserve dv source: source extension missing")
	}
	return filepath.Join(p.storageRoot, "videos", video.ID.String(), "source-dv"+ext), nil
}

func intPtr(v int) *int {
	return &v
}

func intPtrIfPositive(v int) *int {
	if v <= 0 {
		return nil
	}
	return &v
}

func roundTo2(v float64) float64 {
	return math.Round(v*100) / 100
}

func resolveTranscodePersistence(video models.Video, result services.TranscodeResult) (string, map[string]any) {
	if video.Type != "av" {
		return result.ThumbnailPath, cloneMetadata(result.Metadata)
	}

	existingMetadata := decodeMetadataMap(video.Metadata)
	metadata := mergeMetadata(existingMetadata, result.Metadata)
	if !hasAVScrapedPosterMetadata(existingMetadata) {
		return result.ThumbnailPath, metadata
	}

	for key, value := range existingMetadata {
		if isAVPosterMetadataKey(key) {
			metadata[key] = value
		}
	}
	return chooseAVPosterThumbnailPath(existingMetadata, video.ThumbnailPath), metadata
}

func decodeMetadataMap(raw []byte) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var metadata map[string]any
	if err := json.Unmarshal(raw, &metadata); err != nil || metadata == nil {
		return map[string]any{}
	}
	return metadata
}

func mergeMetadata(base, patch map[string]any) map[string]any {
	merged := cloneMetadata(base)
	for key, value := range patch {
		merged[key] = value
	}
	return merged
}

func cloneMetadata(metadata map[string]any) map[string]any {
	if metadata == nil {
		return map[string]any{}
	}
	clone := make(map[string]any, len(metadata))
	for key, value := range metadata {
		clone[key] = value
	}
	return clone
}

func hasAVScrapedPosterMetadata(metadata map[string]any) bool {
	for _, key := range []string{
		"poster_original_file_path",
		"poster_cropped_file_path",
		"poster_thumb_file_path",
		"poster_original_path",
		"poster_cropped_path",
		"poster_thumb_path",
	} {
		if strings.TrimSpace(stringFromAny(metadata[key])) != "" {
			return true
		}
	}
	return false
}

func isAVPosterMetadataKey(key string) bool {
	key = strings.TrimSpace(key)
	return strings.HasPrefix(key, "poster_") || key == "poster" || key == "thumb" || key == "thumb_url"
}

func chooseAVPosterThumbnailPath(metadata map[string]any, fallback string) string {
	fallback = strings.TrimSpace(fallback)
	if fallback != "" {
		return fallback
	}

	originalFilePath := strings.TrimSpace(stringFromAny(metadata["poster_original_file_path"]))
	thumbFilePath := strings.TrimSpace(stringFromAny(metadata["poster_thumb_file_path"]))
	croppedFilePath := strings.TrimSpace(stringFromAny(metadata["poster_cropped_file_path"]))
	switch strings.ToLower(strings.TrimSpace(stringFromAny(metadata["poster_variant"]))) {
	case "thumb":
		return firstNonEmptyString(thumbFilePath, croppedFilePath, originalFilePath)
	case "original":
		return firstNonEmptyString(originalFilePath, thumbFilePath, croppedFilePath)
	default:
		return firstNonEmptyString(croppedFilePath, thumbFilePath, originalFilePath)
	}
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func stringFromAny(value any) string {
	switch v := value.(type) {
	case string:
		return v
	default:
		return ""
	}
}

func shouldPreserveEpisodeDolbyVisionSource(videoType string, sourceProbe ffmpegpkg.PlaybackCompatibilityProbe, sourceProbeErr error) bool {
	return strings.EqualFold(strings.TrimSpace(videoType), "episode") && sourceProbeErr == nil && sourceProbe.VideoStreamFound && sourceProbe.DolbyVision
}

// shouldDeleteSourceAfterTranscode reports whether an importer explicitly
// asked for the original source file to be removed after a successful
// transcode. Cloud downloads set this; regular uploads keep their status quo.
func shouldDeleteSourceAfterTranscode(video models.Video) bool {
	value, ok := decodeMetadataMap(video.Metadata)["delete_source_after_transcode"].(bool)
	return ok && value
}

func (p *Processor) removeImportedSourceAfterTranscode(video models.Video, playbackPath string) {
	sourcePath := strings.TrimSpace(video.OriginalPath)
	if sourcePath == "" {
		return
	}
	if strings.TrimSpace(playbackPath) != "" && services.IsSameFilePath(sourcePath, playbackPath) {
		// Never delete the playable source-dv output.
		return
	}
	if err := os.Remove(sourcePath); err != nil && !os.IsNotExist(err) {
		p.logger.Warn("remove imported source after transcode failed", "video_id", video.ID, "path", sourcePath, "error", err)
	}
}

func moveFilePreservingSource(srcPath, dstPath string) error {
	if err := os.Rename(srcPath, dstPath); err == nil {
		return nil
	}
	if err := ffmpegpkg.CopyFile(dstPath, srcPath); err != nil {
		return err
	}
	if err := os.Remove(srcPath); err != nil {
		_ = os.Remove(dstPath)
		return err
	}
	return nil
}

func (p *Processor) finalizeTranscodeFailure(ctx context.Context, videoID uuid.UUID, jobID int64, cause error) bool {
	reason := cause.Error()
	finalizeCtx := ctx
	cancel := func() {}
	if ctx == nil || ctx.Err() != nil {
		finalizeCtx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	}
	defer cancel()

	videoErr := p.repo.MarkVideoFailed(finalizeCtx, videoID, reason)
	if videoErr != nil {
		p.logger.Error("mark video failed state failed", "video_id", videoID, "job_id", jobID, "error", videoErr)
	}
	jobErr := p.repo.FinishTranscodingJob(finalizeCtx, jobID, "failed", reason, transcodeFailureKind(cause))
	if jobErr != nil {
		p.logger.Error("finish transcoding job failed state failed", "video_id", videoID, "job_id", jobID, "error", jobErr)
	}
	return videoErr == nil && jobErr == nil
}
