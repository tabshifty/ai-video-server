package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/services"
)

type retiredFile struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified int64  `json:"mtime_ns,string"`
}

func (p *Processor) canRetire(id uuid.UUID, path string) bool {
	if path == "" {
		return false
	}
	if services.CheckVideoOwnedPath(p.storageRoot, id, path) == nil {
		return true
	}
	if p.UploadTempDir == "" {
		return false
	}
	parent := filepath.Dir(path)
	if !services.IsSameFilePath(parent, p.UploadTempDir) && !services.IsSameFilePath(parent, filepath.Join(p.UploadTempDir, "assembled")) {
		return false
	}
	actual, e := filepath.EvalSymlinks(parent)
	root, err := filepath.EvalSymlinks(p.UploadTempDir)
	if e != nil || err != nil || !services.IsSameFilePath(actual, root) && !services.IsSameFilePath(actual, filepath.Join(root, "assembled")) {
		return false
	}
	name := filepath.Base(path)
	if services.IsSameFilePath(parent, p.UploadTempDir) {
		if strings.HasPrefix(name, "telegram-") && strings.HasSuffix(name, ".part") {
			return true
		}
		if !strings.HasSuffix(name, ".tmp") {
			return false
		}
		name = strings.TrimSuffix(name, ".tmp")
	} else if len(name) > 37 && name[36] == '-' {
		name = name[:36]
	}
	_, err = uuid.Parse(name)
	return err == nil
}

func (p *Processor) retiredFiles(v models.Video, playback, thumb string) []retiredFile {
	var pending []retiredFile
	for _, path := range []string{v.OriginalPath, v.TranscodedPath, v.ThumbnailPath} {
		if !p.canRetire(v.ID, path) || services.IsSameFilePath(path, playback) || services.IsSameFilePath(path, thumb) {
			continue
		}
		st, err := os.Lstat(path)
		if err == nil && st.Mode().IsRegular() {
			pending = append(pending, retiredFile{path, st.Size(), st.ModTime().UnixNano()})
		}
	}
	return pending
}

func (p *Processor) resumeCleanup(ctx context.Context, v models.Video) error {
	var metadata struct {
		Pending []retiredFile `json:"transcode_cleanup"`
	}
	if json.Unmarshal(v.Metadata, &metadata) != nil || len(metadata.Pending) == 0 {
		return nil
	}
	return p.cleanupRetired(ctx, v.ID, v.TranscodedPath, metadata.Pending, time.Time{})
}

func (p *Processor) cleanupRetired(ctx context.Context, id uuid.UUID, playback string, pending []retiredFile, started time.Time) error {
	if _, err := services.RequiredRegularFileSize(playback); err != nil {
		return err
	}
	for _, file := range pending {
		if services.IsSameFilePath(file.Path, playback) || !p.canRetire(id, file.Path) {
			continue
		}
		st, err := os.Lstat(file.Path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() || file.Modified != st.ModTime().UnixNano() || file.Size != st.Size() {
			continue
		}
		used, err := p.repo.TranscodeReferenced(ctx, id, file.Path)
		if err != nil {
			return err
		}
		if used {
			continue
		}
		if err = os.Remove(file.Path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("清理已替代文件失败: %w", err)
		}
	}
	var elapsed int64
	if !started.IsZero() {
		elapsed = time.Since(started).Milliseconds()
	}
	return p.repo.ClearTranscodeCleanup(ctx, id, playback, elapsed)
}

// failPrepared 返回视频状态和作业失败原因是否均已写入。
func (p *Processor) failPrepared(ctx context.Context, v models.Video, job int64, cause error) bool {
	recovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := services.RequiredRegularFileSize(v.TranscodedPath); err == nil {
		videoErr := p.repo.UpdateVideoStatus(recovery, v.ID, "ready")
		if videoErr != nil {
			p.logger.Error("恢复旧播放状态失败", "error", videoErr)
		}
		jobErr := p.repo.FinishTranscodingJob(recovery, job, "failed", cause.Error(), transcodeFailureKind(cause))
		if jobErr != nil {
			p.logger.Error("记录重转码失败", "error", jobErr)
		}
		return videoErr == nil && jobErr == nil
	}
	return p.finalizeTranscodeFailure(recovery, v.ID, job, cause)
}

// 优化期间继续读取旧文件。只有成功替换的旧主文件进入清理清单。
func (p *Processor) optimizeStorage(ctx context.Context, v models.Video, estimate services.StorageEstimate, job int64, started time.Time, progress func(services.TranscodeProgress)) (err error) {
	var candidate string
	defer func() {
		if err == nil {
			return
		}
		recovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if candidate != "" {
			current, e := p.repo.GetVideoByID(recovery, v.ID)
			if e != nil || current.TranscodedPath == candidate {
				return
			}
			_ = os.Remove(candidate)
		}
		if e := p.repo.FinishTranscodingJob(recovery, job, "failed", err.Error(), transcodeFailureKind(err)); e != nil {
			p.logger.Error("记录空间优化失败", "error", e)
		}
	}()
	result, err := p.trans.OptimizeStorage(ctx, v, estimate, progress)
	if err != nil {
		return err
	}
	changed := result.TranscodedPath != v.TranscodedPath
	if changed {
		candidate = result.TranscodedPath
	}
	current, err := p.trans.PreviewStorage(ctx, v)
	if err != nil || current.Revision != estimate.Revision {
		return fmt.Errorf("原文件发生变化或无法复核，已停止优化")
	}
	summary := result.Metadata["compression"].(map[string]any)
	summary["job_id"] = job
	summary["elapsed_ms"] = time.Since(started).Milliseconds()
	var cleanup []retiredFile
	if changed {
		cleanup = p.retiredFiles(models.Video{ID: v.ID, TranscodedPath: v.TranscodedPath}, result.TranscodedPath, "")
		if len(cleanup) != 1 {
			return fmt.Errorf("无法确认旧主文件归属，取消优化")
		}
		result.Metadata["transcode_cleanup"] = cleanup
	}
	size, err := services.RequiredRegularFileSize(result.TranscodedPath)
	if err != nil {
		return err
	}
	if size != summary["output_bytes"] {
		return fmt.Errorf("成片大小变化，取消优化")
	}
	if err = p.repo.PublishStorageOptimization(ctx, v, job, result.TranscodedPath, size, result.Metadata); err != nil {
		if err == repository.ErrSharedPlayback {
			return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
		}
		return err
	}
	if changed {
		return p.cleanupRetired(ctx, v.ID, result.TranscodedPath, cleanup, started)
	}
	return nil
}
