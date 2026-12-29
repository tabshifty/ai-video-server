package services

import (
	"context"
	"fmt"
	"log/slog"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"video-server/internal/models"
	"video-server/internal/repository"
)

type tvAPKRepository interface {
	AdminListTVAppReleases(context.Context, models.AdminTvAppReleaseFilter) ([]models.AdminTvAppReleaseListItem, int, error)
	GetAdminTVAppReleaseDetail(context.Context, int64) (models.AdminTvAppReleaseDetail, error)
	CreateOrUpdateTVAppDraftReleaseWithABI(context.Context, models.TVAppAPKParsedMetadata, string, *uuid.UUID, string, bool) (models.TVAppReleaseRecord, models.TVAppReleaseABIInfo, error)
	UpdateTVAppReleaseNotes(context.Context, int64, string, string) (models.TVAppReleaseRecord, error)
	PublishTVAppRelease(context.Context, int64, string, string) (models.TVAppReleaseRecord, error)
	OfflineTVAppRelease(context.Context, int64) (models.TVAppReleaseRecord, error)
	RestoreTVAppRelease(context.Context, int64) (models.TVAppReleaseRecord, error)
	DeleteTVAppDraftRelease(context.Context, int64) (string, error)
	PendingAppAPKFiles(context.Context, string) ([]models.AppAPKCleanupFile, error)
	FinishAppAPKCleanup(context.Context, string, []string) error
	ListTVAppFamilyReleases(context.Context, string, int) ([]models.TVAppFamilyRelease, error)
	GetTVAppReleaseAPKByABI(context.Context, int64, string) (models.TVAppReleaseABIInfo, error)
}

type TVAPKService struct {
	repo      tvAPKRepository
	uploadDir string
	storage   string
}

func NewTVAPKService(repo *repository.VideoRepository, uploadDir, storageRoot string) *TVAPKService {
	return &TVAPKService{
		repo:      repo,
		uploadDir: uploadDir,
		storage:   storageRoot,
	}
}

func (s *TVAPKService) AdminList(ctx context.Context, filter models.AdminTvAppReleaseFilter) ([]models.AdminTvAppReleaseListItem, int, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}
	if filter.PageSize > 100 {
		filter.PageSize = 100
	}
	return s.repo.AdminListTVAppReleases(ctx, filter)
}

func (s *TVAPKService) AdminDetail(ctx context.Context, releaseID int64) (models.AdminTvAppReleaseDetail, error) {
	return s.repo.GetAdminTVAppReleaseDetail(ctx, releaseID)
}

func (s *TVAPKService) AdminDetailForRecord(ctx context.Context, release models.TVAppReleaseRecord) (models.AdminTvAppReleaseDetail, error) {
	return s.repo.GetAdminTVAppReleaseDetail(ctx, release.ID)
}

func (s *TVAPKService) UploadAPK(
	ctx context.Context,
	fileHeader *multipart.FileHeader,
	clientType string,
	userID *uuid.UUID,
	username string,
	replaceExisting bool,
) (models.TVAppReleaseRecord, models.TVAppReleaseABIInfo, error) {
	if fileHeader == nil {
		return models.TVAppReleaseRecord{}, models.TVAppReleaseABIInfo{}, fmt.Errorf("apk file is required")
	}
	if strings.TrimSpace(fileHeader.Filename) == "" {
		return models.TVAppReleaseRecord{}, models.TVAppReleaseABIInfo{}, fmt.Errorf("apk file name is required")
	}
	if err := os.MkdirAll(s.uploadDir, 0o755); err != nil {
		return models.TVAppReleaseRecord{}, models.TVAppReleaseABIInfo{}, fmt.Errorf("create tv apk upload dir: %w", err)
	}

	tempPath := filepath.Join(s.uploadDir, uuid.New().String()+".apk")
	src, err := fileHeader.Open()
	if err != nil {
		return models.TVAppReleaseRecord{}, models.TVAppReleaseABIInfo{}, fmt.Errorf("open uploaded tv apk: %w", err)
	}
	defer src.Close()

	dst, err := os.Create(tempPath)
	if err != nil {
		return models.TVAppReleaseRecord{}, models.TVAppReleaseABIInfo{}, fmt.Errorf("create tv apk temp file: %w", err)
	}
	if _, err := dst.ReadFrom(src); err != nil {
		dst.Close()
		_ = os.Remove(tempPath)
		return models.TVAppReleaseRecord{}, models.TVAppReleaseABIInfo{}, fmt.Errorf("write tv apk temp file: %w", err)
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(tempPath)
		return models.TVAppReleaseRecord{}, models.TVAppReleaseABIInfo{}, fmt.Errorf("close tv apk temp file: %w", err)
	}

	meta, err := ParseTVAPKMetadata(tempPath, fileHeader.Filename)
	if err != nil {
		_ = os.Remove(tempPath)
		return models.TVAppReleaseRecord{}, models.TVAppReleaseABIInfo{}, err
	}
	if normalized := models.NormalizeAppClientType(clientType); normalized != "" && normalized != meta.ClientType {
		_ = os.Remove(tempPath)
		return models.TVAppReleaseRecord{}, models.TVAppReleaseABIInfo{}, models.NewTVAPKDomainError(models.TVAPKErrorClientTypeMismatch, "所选客户端类型与上传 APK 不匹配")
	}

	targetDir := filepath.Join(s.storage, "app-apks", models.AppClientTypeSlug(meta.ClientType), fmt.Sprintf("%d", meta.VersionCode))
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		_ = os.Remove(tempPath)
		return models.TVAppReleaseRecord{}, models.TVAppReleaseABIInfo{}, fmt.Errorf("create tv apk target dir: %w", err)
	}
	targetPath := filepath.Join(targetDir, buildStoredTVAPKFileName(meta))
	if err := moveTVAPKFile(tempPath, targetPath); err != nil {
		_ = os.Remove(tempPath)
		_ = os.Remove(targetPath)
		return models.TVAppReleaseRecord{}, models.TVAppReleaseABIInfo{}, fmt.Errorf("move tv apk to storage: %w", err)
	}

	release, abiInfo, err := s.repo.CreateOrUpdateTVAppDraftReleaseWithABI(ctx, meta, targetPath, userID, username, replaceExisting)
	if err != nil {
		_ = os.Remove(targetPath)
		return models.TVAppReleaseRecord{}, models.TVAppReleaseABIInfo{}, err
	}
	s.cleanupAppAPKs(ctx, meta.ClientType)
	return release, abiInfo, nil
}

func (s *TVAPKService) UpdateRelease(ctx context.Context, releaseID int64, input models.AdminTvAppReleaseUpdateInput) (models.TVAppReleaseRecord, error) {
	return s.repo.UpdateTVAppReleaseNotes(ctx, releaseID, input.ReleaseNotes, input.Remarks)
}

func (s *TVAPKService) Publish(ctx context.Context, releaseID int64, input models.AdminTvAppReleasePublishInput) (models.TVAppReleaseRecord, error) {
	return s.repo.PublishTVAppRelease(ctx, releaseID, input.ReleaseNotes, input.Remarks)
}

func (s *TVAPKService) Offline(ctx context.Context, releaseID int64) (models.TVAppReleaseRecord, error) {
	return s.repo.OfflineTVAppRelease(ctx, releaseID)
}

func (s *TVAPKService) Restore(ctx context.Context, releaseID int64) (models.TVAppReleaseRecord, error) {
	return s.repo.RestoreTVAppRelease(ctx, releaseID)
}

func (s *TVAPKService) DeleteDraft(ctx context.Context, releaseID int64) error {
	client, err := s.repo.DeleteTVAppDraftRelease(ctx, releaseID)
	if err != nil {
		return err
	}
	s.cleanupAppAPKs(ctx, client)
	return nil
}

func (s *TVAPKService) FamilyReleases(ctx context.Context, clientType string) ([]models.TVAppFamilyRelease, error) {
	return s.repo.ListTVAppFamilyReleases(ctx, clientType, models.AppReleaseRetention)
}

func (s *TVAPKService) FindReleaseAPK(ctx context.Context, releaseID int64, abi string) (models.TVAppReleaseABIInfo, error) {
	if normalized := models.TVNormalizeABI(abi); normalized != "" {
		return s.repo.GetTVAppReleaseAPKByABI(ctx, releaseID, normalized)
	}
	return s.repo.GetTVAppReleaseAPKByABI(ctx, releaseID, models.NormalizeReleaseArtifactSlot(models.AppClientTypeAndroidPhone, abi))
}

func buildStoredTVAPKFileName(meta models.TVAppAPKParsedMetadata) string {
	// 下载名使用 APK 原文件名。磁盘路径每次独立，拒绝和回滚只影响本次上传。
	return fmt.Sprintf("%s-v%d-%s-%s.apk", models.AppClientTypeSlug(meta.ClientType), meta.VersionCode, uuid.NewString(), meta.ABI)
}

// 数据库已提交。即使客户端断开也尝试回收，失败时保留待办供该应用下次成功上传时重试。
func (s *TVAPKService) cleanupAppAPKs(ctx context.Context, client string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	files, err := s.repo.PendingAppAPKFiles(ctx, client)
	if err != nil {
		slog.Warn("读取待清理安装包失败", "client", client, "error", err)
		return
	}
	var done []string
	for _, file := range files {
		if err := removeAppAPK(s.storage, client, file); err != nil {
			slog.Warn("安装包暂未清理", "client", client, "version", file.VersionCode, "error", err)
			continue
		}
		done = append(done, file.StoredPath)
	}
	if len(done) > 0 {
		if err := s.repo.FinishAppAPKCleanup(ctx, client, done); err != nil {
			slog.Warn("保存安装包清理结果失败", "client", client, "error", err)
		}
	}
}

func removeAppAPK(storage, client string, file models.AppAPKCleanupFile) error {
	slug := models.AppClientTypeSlug(client)
	version := fmt.Sprint(file.VersionCode)
	path := filepath.Clean(file.StoredPath)
	dir := filepath.Dir(path)
	expected := filepath.Join(storage, "app-apks", slug, version)
	// 分端前的 TV 安装包存储在 tv-app/<版本号>。
	legacy := client == models.AppClientTypeAndroidTV && dir == filepath.Join(storage, "tv-app", version)
	if slug == "" || file.VersionCode <= 0 || (dir != expected && !legacy) || filepath.Ext(path) != ".apk" {
		return fmt.Errorf("安装包路径与客户端或版本不符")
	}
	// 校验整个子路径，防止版本目录被软链接指向其他位置。只删除指定的普通文件。
	for current := path; current != filepath.Clean(storage); current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || (current == path && !info.Mode().IsRegular()) {
			return fmt.Errorf("安装包路径含软链接或非常规文件")
		}
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func moveTVAPKFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := out.ReadFrom(in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Remove(src)
}
