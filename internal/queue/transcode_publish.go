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
	"video-server/internal/models"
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

func (p *Processor) failPrepared(ctx context.Context, v models.Video, job int64, cause error) {
	recovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := services.RequiredRegularFileSize(v.TranscodedPath); err == nil {
		if e := p.repo.UpdateVideoStatus(recovery, v.ID, "ready"); e != nil {
			p.logger.Error("恢复旧播放状态失败", "error", e)
		}
		if e := p.repo.FinishTranscodingJob(recovery, job, "failed", cause.Error()); e != nil {
			p.logger.Error("记录重转码失败", "error", e)
		}
		return
	}
	p.finalizeTranscodeFailure(recovery, v.ID, job, cause.Error())
}
