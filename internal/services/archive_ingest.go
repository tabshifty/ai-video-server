package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"

	"video-server/internal/models"
)

// 目标目录由当前上传或新视频独占。仅在文件写完、大小校验通过且关闭成功后发布。
func writeArchiveCopy(ctx context.Context, dst string, src io.Reader, expected int64) error {
	part, err := os.CreateTemp(filepath.Dir(dst), ".archive-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(part.Name())
	written, copyErr := io.Copy(part, archiveContextReader{ctx: ctx, reader: src})
	closeErr := part.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if expected >= 0 && written != expected {
		return fmt.Errorf("文件写入不完整：收到 %d 字节，预期 %d 字节", written, expected)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(part.Name(), dst)
}

// 文件路径仅用于读取和查重，保存新记录时一定传入正式视频目录下的独立副本。
func (s *ArchiveImportService) saveArchiveVideo(ctx context.Context, file models.ArchiveImportFileListItem, in LocalUploadInput) (UploadResult, error) {
	info, err := os.Lstat(file.FilePath)
	if err != nil {
		return UploadResult{}, err
	}
	if !info.Mode().IsRegular() || info.Size() != file.FileSize {
		return UploadResult{}, fmt.Errorf("视频源文件类型或大小已变化，请检查解压目录")
	}
	src, err := os.Open(file.FilePath)
	if err != nil {
		return UploadResult{}, err
	}
	defer src.Close()
	h := sha256.New()
	if _, err := io.Copy(h, archiveContextReader{ctx: ctx, reader: src}); err != nil {
		return UploadResult{}, fmt.Errorf("计算解压视频哈希失败: %w", err)
	}
	in.FilePath = file.FilePath
	in.FileSize = info.Size()
	in.Hash = hex.EncodeToString(h.Sum(nil))
	in.HashVerified = true
	preview, err := s.uploadSvc.PreviewUploadedFile(ctx, in)
	if err != nil {
		return UploadResult{}, err
	}
	if preview.VideoID == uuid.Nil {
		return UploadResult{}, fmt.Errorf("视频查重结果缺少视频编号")
	}
	if preview.AlreadyExists {
		// 预览命中后原视频可能被并发删除。只尝试追加关系，不允许用解压路径新建视频。
		if s.repo == nil {
			return UploadResult{}, fmt.Errorf("媒体关系服务不可用")
		}
		video, err := s.repo.GetVideoByID(ctx, preview.VideoID)
		if err != nil {
			return UploadResult{}, err
		}
		if video.Type != in.Type {
			return UploadResult{}, ErrHashTypeConflict
		}
		attached, err := AttachExistingVideoCollections(ctx, s.repo, video, in.CollectionIDs, in.ImageCollectionID)
		if err != nil {
			return UploadResult{}, err
		}
		return UploadResult{
			VideoID:              video.ID,
			Status:               video.Status,
			AlreadyExists:        true,
			AddedCollections:     attached.AddedCollections,
			AddedImageCollection: attached.AddedImageCollection,
			SkippedPendingDelete: attached.VideoPendingDelete,
		}, nil
	}
	in.VideoID = preview.VideoID
	in.FilePath, err = s.copyArchiveVideoSourceFile(ctx, in.VideoID, file, src, info)
	if err != nil {
		return UploadResult{}, err
	}
	result, err := s.uploadSvc.SaveImportedFile(ctx, in, 0)
	if err != nil || result.VideoID != in.VideoID {
		// 包括两个批次同时导入同一视频，预览均未命中、提交时只保留其中一份。
		s.reclaimArchiveVideoSource(ctx, in.VideoID, in.FilePath)
	}
	return result, err
}

func (s *ArchiveImportService) copyArchiveVideoSourceFile(ctx context.Context, videoID uuid.UUID, file models.ArchiveImportFileListItem, src *os.File, info os.FileInfo) (string, error) {
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	parent := filepath.Join(s.storageRoot, "videos")
	if err := os.MkdirAll(parent, 0755); err != nil {
		return "", err
	}
	sourceDir := filepath.Join(parent, videoID.String())
	// 独占新目录，绝不覆盖既有文件。
	if err := os.Mkdir(sourceDir, 0755); err != nil {
		return "", fmt.Errorf("创建视频源目录失败: %w", err)
	}
	target := filepath.Join(sourceDir, archiveVideoSourceFilename(file))
	if err := writeArchiveCopy(ctx, target, src, info.Size()); err != nil {
		s.removeEmptyArchiveDir(sourceDir)
		return "", fmt.Errorf("复制视频源文件失败: %w", err)
	}
	current, err := src.Stat()
	if err != nil || !os.SameFile(info, current) || current.Size() != info.Size() || !current.ModTime().Equal(info.ModTime()) {
		_ = os.Remove(target)
		s.removeEmptyArchiveDir(sourceDir)
		return "", fmt.Errorf("复制期间视频源文件发生变化，请重试")
	}
	return target, nil
}

func (s *ArchiveImportService) reclaimArchiveVideoSource(ctx context.Context, videoID uuid.UUID, path string) {
	// 保存返回错误时可能已提交。查询失败或仍存在引用时保留副本，供后续巡检确认。
	check, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var referenced bool
	err := s.db.QueryRow(check, `SELECT EXISTS (
        SELECT 1 FROM videos WHERE id=$1 OR original_path=$2 OR transcoded_path=$2 OR thumbnail_path=$2
    )`, videoID, path).Scan(&referenced)
	if err == nil && !referenced {
		if err = os.Remove(path); err == nil || os.IsNotExist(err) {
			s.removeEmptyArchiveDir(filepath.Dir(path))
			return
		}
	}
	if err != nil && s.logger != nil {
		s.logger.Warn("压缩包视频源文件待巡检", "video_id", videoID, "path", path, "error", err)
	}
}
