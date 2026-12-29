package queue

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"video-server/internal/services"
	"video-server/pkg/ffmpeg"
)

// 进度上报是可丢弃的中间状态。退避不影响独立的成功发布和失败落库。
type progressBackoff struct {
	delay time.Duration
	next  time.Time
}

func (b progressBackoff) blocked(now time.Time) bool { return now.Before(b.next) }

func (b *progressBackoff) failed(now time.Time) {
	b.delay = min(30*time.Second, max(time.Second, 2*b.delay))
	b.next = now.Add(b.delay)
}

func sourceDamage(err error) bool {
	return errors.Is(err, ffmpeg.ErrSourceDamage) || errors.Is(err, ffmpeg.ErrMissingVideoData)
}

// 文件被替换或仍在写入时保留队列重试，手动重试始终重新读取原件。
func stableSourceDamage(cause error, path string, before os.FileInfo) bool {
	if !sourceDamage(cause) || before == nil || !before.Mode().IsRegular() {
		return false
	}
	after, err := os.Stat(path)
	return err == nil && os.SameFile(before, after) && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime())
}

// 类别只用于诊断。不能用文本分类来决定是否停止重试。
func transcodeFailureKind(err error) string {
	var mismatch services.PlaybackValidationError
	msg := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled), strings.Contains(msg, "timed out"):
		return "timeout"
	case strings.Contains(msg, "input/output error"):
		return "storage_io"
	case sourceDamage(err):
		return "source_damage"
	case errors.Is(err, os.ErrPermission), strings.Contains(msg, "permission denied"), strings.Contains(msg, "read-only file system"):
		return "permission"
	case errors.Is(err, os.ErrNotExist), strings.Contains(msg, "no such file or directory"):
		return "missing_file"
	case strings.Contains(msg, "no space left"), strings.Contains(msg, "disk quota"):
		return "storage_full"
	case errors.As(err, &mismatch), errors.Is(err, ffmpeg.ErrInvalidMediaData), errors.Is(err, ffmpeg.ErrNoVideoFrames), errors.Is(err, ffmpeg.ErrNoAudioFrames):
		return "validation"
	case strings.Contains(msg, "ffprobe"):
		return "probe"
	case strings.Contains(msg, "ffmpeg progress"):
		return "progress"
	case strings.Contains(msg, "ffmpeg"), strings.Contains(msg, "hardware encoder"):
		return "encode"
	default:
		return "other"
	}
}
