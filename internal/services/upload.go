package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"video-server/internal/hashutil"
	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/pkg/oshash"
)

var (
	ErrHashMismatch     = errors.New("hash mismatch")
	ErrFileTooLarge     = errors.New("file size exceeds limit")
	ErrInvalidType      = errors.New("invalid video type")
	ErrInvalidUpload    = errors.New("invalid upload")
	ErrHashTypeConflict = errors.New("hash already exists with different video type")
	// ErrDramaFileExists rejects reusing an existing video as a drama episode;
	// one video can only ever belong to one episode.
	ErrDramaFileExists = errors.New("drama episode file already exists in library")
)

// UploadService stores uploaded files and creates video records.
type UploadService struct {
	repo      *repository.VideoRepository
	uploadDir string
	storage   string
	logger    *slog.Logger
}

type UploadResult struct {
	VideoID       uuid.UUID
	Status        string
	AlreadyExists bool
	Enqueue       bool
	InputPath     string
	OutputDir     string
	TargetFormat  string
	OSHash        string
	// AddedCollections / AddedImageCollection 记录命中已存在视频时实际补齐的关系，
	// 供入口回报「已存在，新增 N 个合集」。
	AddedCollections     int
	AddedImageCollection bool
	// SkippedPendingDelete 表示命中视频正在等待删除，未写入任何合集关系。
	SkippedPendingDelete bool
}

type UploadPreview struct {
	VideoID       uuid.UUID
	AlreadyExists bool
	Status        string
}

type LocalUploadInput struct {
	UserID            uuid.UUID
	FilePath          string
	Filename          string
	FileSize          int64
	Title             string
	Desc              string
	Type              string
	Tags              []string
	ActorIDs          []uuid.UUID
	ActorNames        []string
	CollectionIDs     []uuid.UUID
	ImageCollectionID *uuid.UUID
	SiteCategory      string
	Hash              string
	// HashVerified means Hash was calculated by the caller from FilePath, so
	// Preview/Save must not re-read the file to hash it again.
	HashVerified bool
	// VideoID lets an importer reserve the storage directory before Save.
	// Zero means SaveUploadedFile generates a new id as usual.
	VideoID uuid.UUID
	// DramaID/EpisodeNo are required for type=drama; drama episodes only
	// enter the library through the chunked upload binding step.
	DramaID   uuid.UUID
	EpisodeNo int
	Metadata  map[string]any
}

func NewUploadService(repo *repository.VideoRepository, uploadDir, storageRoot string, logger *slog.Logger) *UploadService {
	return &UploadService{repo: repo, uploadDir: uploadDir, storage: storageRoot, logger: logger}
}

func (s *UploadService) PreviewUploadedFile(ctx context.Context, in LocalUploadInput) (UploadPreview, error) {
	if in.Type != "short" && in.Type != "movie" && in.Type != "av" && in.Type != "drama" {
		return UploadPreview{}, ErrInvalidType
	}
	if in.Type == "drama" && (in.DramaID == uuid.Nil || in.EpisodeNo <= 0) {
		return UploadPreview{}, ErrInvalidType
	}
	info, err := os.Stat(in.FilePath)
	if err != nil {
		return UploadPreview{}, fmt.Errorf("stat uploaded file: %w", err)
	}
	serverHash, err := s.resolveUploadHash(in)
	if err != nil {
		return UploadPreview{}, err
	}
	if existingID, exists, err := s.repo.FindVideoByHash(ctx, serverHash, info.Size()); err != nil {
		return UploadPreview{}, err
	} else if exists {
		existingVideo, getErr := s.repo.GetVideoByID(ctx, existingID)
		if getErr != nil {
			return UploadPreview{}, getErr
		}
		if in.Type == "drama" {
			if existingVideo.Type == "drama" {
				return UploadPreview{}, ErrDramaFileExists
			}
			return UploadPreview{}, ErrHashTypeConflict
		}
		if existingVideo.Type != in.Type {
			return UploadPreview{}, ErrHashTypeConflict
		}
		return UploadPreview{
			VideoID:       existingID,
			AlreadyExists: true,
			Status:        existingVideo.Status,
		}, nil
	}
	return UploadPreview{
		VideoID:       uuid.New(),
		AlreadyExists: false,
		Status:        predictedUploadStatus(in.Type),
	}, nil
}

func (s *UploadService) SaveUploadedFile(ctx context.Context, in LocalUploadInput, maxVideoSize int64) (UploadResult, error) {
	return s.saveLocalFile(ctx, in, maxVideoSize, true)
}

func (s *UploadService) saveLocalFile(ctx context.Context, in LocalUploadInput, maxVideoSize int64, refreshExistingOriginalPath bool) (UploadResult, error) {
	if in.Type != "short" && in.Type != "movie" && in.Type != "av" && in.Type != "drama" {
		return UploadResult{}, ErrInvalidType
	}
	if in.Type == "drama" && (in.DramaID == uuid.Nil || in.EpisodeNo <= 0) {
		return UploadResult{}, ErrInvalidType
	}
	info, err := os.Stat(in.FilePath)
	if err != nil {
		return UploadResult{}, fmt.Errorf("stat uploaded file: %w", err)
	}
	if maxVideoSize > 0 && info.Size() > maxVideoSize {
		return UploadResult{}, ErrFileTooLarge
	}
	serverHash, err := s.resolveUploadHash(in)
	if err != nil {
		return UploadResult{}, err
	}
	siteCategory := normalizeAVSiteCategory(in.SiteCategory)
	if in.Type == "av" && siteCategory == "" {
		siteCategory = avSiteCategoryJapanese
	}

	if existingID, exists, err := s.repo.FindVideoByHash(ctx, serverHash, info.Size()); err != nil {
		return UploadResult{}, err
	} else if exists {
		existingVideo, getErr := s.repo.GetVideoByID(ctx, existingID)
		if getErr != nil {
			return UploadResult{}, getErr
		}
		if in.Type == "drama" {
			if existingVideo.Type == "drama" {
				return UploadResult{}, ErrDramaFileExists
			}
			return UploadResult{}, ErrHashTypeConflict
		}
		if existingVideo.Type != in.Type {
			return UploadResult{}, ErrHashTypeConflict
		}
		attachment, attachErr := AttachExistingVideoCollections(ctx, s.repo, existingVideo, in.CollectionIDs, in.ImageCollectionID)
		if attachErr != nil {
			return UploadResult{}, attachErr
		}
		if shouldUpdateExistingVideoOriginalPath(refreshExistingOriginalPath, existingVideo.Status) && strings.TrimSpace(existingVideo.OriginalPath) != strings.TrimSpace(in.FilePath) {
			if err := s.repo.UpdateVideoOriginalPath(ctx, existingID, in.FilePath); err != nil {
				return UploadResult{}, err
			}
			existingVideo.OriginalPath = in.FilePath
		}
		return UploadResult{
			VideoID:              existingID,
			Status:               existingVideo.Status,
			AlreadyExists:        true,
			Enqueue:              false,
			OSHash:               existingVideo.OSHash,
			AddedCollections:     attachment.AddedCollections,
			AddedImageCollection: attachment.AddedImageCollection,
			SkippedPendingDelete: attachment.VideoPendingDelete,
		}, nil
	}
	rawImageCollectionIDs := make([]uuid.UUID, 0, 1)
	if in.ImageCollectionID != nil {
		rawImageCollectionIDs = append(rawImageCollectionIDs, *in.ImageCollectionID)
	}
	resolvedImageCollectionID, err := s.repo.ResolveVideoImageCollectionID(ctx, rawImageCollectionIDs)
	if err != nil {
		return UploadResult{}, err
	}

	videoID := in.VideoID
	if videoID == uuid.Nil {
		videoID = uuid.New()
	}
	osHash := ""
	if in.Type == "av" && siteCategory == avSiteCategoryWestern {
		if h, err := oshash.Compute(in.FilePath); err == nil {
			osHash = h
		} else {
			s.logger.Warn("oshash compute failed", "video_id", videoID, "error", err)
		}
	}

	meta := map[string]any{
		"original_filename": in.Filename,
		"source_hash":       serverHash,
		"source_size":       info.Size(),
	}
	for key, value := range in.Metadata {
		meta[key] = value
	}
	meta["original_filename"] = in.Filename
	meta["source_hash"] = serverHash
	meta["source_size"] = info.Size()
	if in.Type == "av" {
		meta["site_category"] = siteCategory
	}
	metaRaw, err := json.Marshal(meta)
	if err != nil {
		return UploadResult{}, fmt.Errorf("marshal upload metadata: %w", err)
	}

	finalTitle := strings.TrimSpace(in.Title)
	if finalTitle == "" {
		name := strings.TrimSpace(in.Filename)
		finalTitle = strings.TrimSuffix(name, filepath.Ext(name))
		if finalTitle == "" {
			finalTitle = "untitled"
		}
	}
	status := predictedUploadStatus(in.Type)
	enqueueTranscode := status == "uploaded"

	v := models.Video{
		ID:                videoID,
		UserID:            &in.UserID,
		Title:             finalTitle,
		Description:       in.Desc,
		Type:              in.Type,
		Status:            status,
		OriginalPath:      in.FilePath,
		OSHash:            osHash,
		Metadata:          metaRaw,
		ImageCollectionID: resolvedImageCollectionID,
	}

	if err := s.repo.CreateVideo(ctx, v); err != nil {
		return UploadResult{}, err
	}
	if err := s.repo.AddTags(ctx, videoID, in.Tags); err != nil {
		_ = s.repo.DeleteVideoByID(ctx, videoID)
		return UploadResult{}, err
	}
	if err := s.repo.ReplaceVideoActorsByInput(ctx, videoID, in.ActorIDs, in.ActorNames, "upload_manual"); err != nil {
		_ = s.repo.DeleteVideoByID(ctx, videoID)
		return UploadResult{}, err
	}
	if err := s.repo.ReplaceVideoCollectionsByIDs(ctx, videoID, in.Type, in.CollectionIDs); err != nil {
		_ = s.repo.DeleteVideoByID(ctx, videoID)
		return UploadResult{}, err
	}
	if err := s.repo.InsertFileHash(ctx, serverHash, videoID, info.Size()); err != nil {
		if repository.IsUniqueViolation(err) {
			_ = s.repo.DeleteVideoByID(ctx, videoID)
			existingID, getErr := s.repo.GetVideoIDByHash(ctx, serverHash)
			if getErr != nil {
				return UploadResult{}, getErr
			}
			existingVideo, getVideoErr := s.repo.GetVideoByID(ctx, existingID)
			if getVideoErr != nil {
				return UploadResult{}, getVideoErr
			}
			if in.Type == "drama" {
				if existingVideo.Type == "drama" {
					return UploadResult{}, ErrDramaFileExists
				}
				return UploadResult{}, ErrHashTypeConflict
			}
			if existingVideo.Type != in.Type {
				return UploadResult{}, ErrHashTypeConflict
			}
			attachment, attachErr := AttachExistingVideoCollections(ctx, s.repo, existingVideo, in.CollectionIDs, in.ImageCollectionID)
			if attachErr != nil {
				return UploadResult{}, attachErr
			}
			if shouldUpdateExistingVideoOriginalPath(refreshExistingOriginalPath, existingVideo.Status) && strings.TrimSpace(existingVideo.OriginalPath) != strings.TrimSpace(in.FilePath) {
				if err := s.repo.UpdateVideoOriginalPath(ctx, existingID, in.FilePath); err != nil {
					return UploadResult{}, err
				}
			}
			return UploadResult{
				VideoID:              existingID,
				Status:               existingVideo.Status,
				AlreadyExists:        true,
				Enqueue:              false,
				OSHash:               existingVideo.OSHash,
				AddedCollections:     attachment.AddedCollections,
				AddedImageCollection: attachment.AddedImageCollection,
				SkippedPendingDelete: attachment.VideoPendingDelete,
			}, nil
		}
		_ = s.repo.DeleteVideoByID(ctx, videoID)
		return UploadResult{}, err
	}

	return UploadResult{
		VideoID:       videoID,
		Status:        status,
		AlreadyExists: false,
		Enqueue:       enqueueTranscode,
		InputPath:     in.FilePath,
		OutputDir:     filepath.Join(s.storage, "videos"),
		TargetFormat:  "mp4",
		OSHash:        osHash,
	}, nil
}

func (s *UploadService) resolveUploadHash(in LocalUploadInput) (string, error) {
	if in.HashVerified {
		serverHash := strings.ToLower(strings.TrimSpace(in.Hash))
		if serverHash == "" {
			return "", ErrInvalidUpload
		}
		return serverHash, nil
	}
	serverHash, err := hashutil.SHA256(in.FilePath)
	if err != nil {
		return "", fmt.Errorf("calculate file hash: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(in.Hash), serverHash) {
		return "", ErrHashMismatch
	}
	return serverHash, nil
}

func (s *UploadService) SaveUpload(ctx context.Context, userID uuid.UUID, fileHeader *multipart.FileHeader, title, desc, typ string, tags []string, actorIDs []uuid.UUID, actorNames []string, collectionIDs []uuid.UUID, imageCollectionID *uuid.UUID, siteCategory, clientHash string, maxVideoSize int64) (UploadResult, error) {
	if fileHeader == nil {
		return UploadResult{}, ErrInvalidUpload
	}
	if typ != "short" && typ != "movie" && typ != "av" {
		return UploadResult{}, ErrInvalidType
	}
	if maxVideoSize > 0 && fileHeader.Size > maxVideoSize {
		return UploadResult{}, ErrFileTooLarge
	}
	if err := os.MkdirAll(s.uploadDir, 0o755); err != nil {
		return UploadResult{}, fmt.Errorf("create upload dir: %w", err)
	}

	tempID := uuid.New()
	originalPath := filepath.Join(s.uploadDir, tempID.String()+".tmp")

	src, err := fileHeader.Open()
	if err != nil {
		return UploadResult{}, fmt.Errorf("open uploaded file: %w", err)
	}
	defer src.Close()

	dst, err := os.Create(originalPath)
	if err != nil {
		return UploadResult{}, fmt.Errorf("create local file: %w", err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		_ = os.Remove(originalPath)
		return UploadResult{}, fmt.Errorf("save upload file: %w", err)
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(originalPath)
		return UploadResult{}, fmt.Errorf("close upload file: %w", err)
	}

	info, err := os.Stat(originalPath)
	if err != nil {
		_ = os.Remove(originalPath)
		return UploadResult{}, fmt.Errorf("stat uploaded file: %w", err)
	}
	if maxVideoSize > 0 && info.Size() > maxVideoSize {
		_ = os.Remove(originalPath)
		return UploadResult{}, ErrFileTooLarge
	}

	result, err := s.SaveUploadedFile(ctx, LocalUploadInput{
		UserID:            userID,
		FilePath:          originalPath,
		Filename:          fileHeader.Filename,
		FileSize:          info.Size(),
		Title:             title,
		Desc:              desc,
		Type:              typ,
		Tags:              tags,
		ActorIDs:          actorIDs,
		ActorNames:        actorNames,
		CollectionIDs:     collectionIDs,
		ImageCollectionID: imageCollectionID,
		SiteCategory:      siteCategory,
		Hash:              clientHash,
	}, maxVideoSize)
	if err != nil {
		_ = os.Remove(originalPath)
		return UploadResult{}, err
	}
	if result.AlreadyExists {
		_ = os.Remove(originalPath)
	}
	s.logger.Info("upload saved", "video_id", result.VideoID, "path", originalPath)
	return result, nil
}

func predictedUploadStatus(videoType string) string {
	switch strings.TrimSpace(videoType) {
	case "movie", "av":
		return "scraping"
	default:
		return "uploaded"
	}
}

func shouldRefreshExistingVideoOriginalPath(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "uploaded", "scraping", "tv_pending", "av_scrape_pending", "failed":
		return true
	default:
		return false
	}
}

func shouldUpdateExistingVideoOriginalPath(refresh bool, status string) bool {
	return refresh && shouldRefreshExistingVideoOriginalPath(status)
}
