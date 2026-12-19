package ffmpeg

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

// VideoFrameCount 优先读取正片帧数。缺少索引时需要完整解码，仅在帧率存疑时调用。
func VideoFrameCount(ctx context.Context, path string, p VideoProbe) (int64, error) {
	if p.VideoFrames > 0 {
		return p.VideoFrames, nil
	}
	data, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "V:0",
		"-count_frames", "-show_entries", "stream=nb_read_frames", "-of", "default=nw=1:nk=1", path).Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe 执行失败，%w", err)
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("ffprobe 未返回有效帧数")
	}
	return n, nil
}

// -ss 以容器起点为零。音轨可能长于正片，不能把音轨尾声当作缺帧。
func videoCheckPoints(p VideoProbe) []float64 {
	start, duration := p.VideoStart, p.VideoDuration
	if !(start >= 0 && start < p.Duration) {
		start = 0
	}
	if !(duration > 0) || math.IsInf(duration, 0) {
		duration = p.Duration - start
	}
	if duration <= 2 {
		return []float64{start}
	}
	return []float64{start, start + duration/2, start + duration - 1}
}

// CheckSegments 要求实际解出帧。仅检查进程退出码会漏掉空片段。
func CheckSegments(ctx context.Context, path string, p VideoProbe) error {
	for i, at := range videoCheckPoints(p) {
		args := []string{"-v", "error", "-xerror", "-ss", fmt.Sprintf("%.3f", at), "-i", path, "-t", "0.6", "-map", "0:V:0"}
		if p.AudioTrackCount > 0 {
			args = append(args, "-map", "0:a:0")
		}
		args = append(args, "-f", "framehash", "-hash", "adler32", "-")
		data, err := exec.CommandContext(ctx, "ffmpeg", args...).Output()
		if err != nil {
			return fmt.Errorf("播放文件 %.2f 秒处解码失败: %w", at, err)
		}
		frames := string(data)
		if !strings.Contains(frames, "\n0,") {
			return fmt.Errorf("播放文件 %.2f 秒处没有视频帧", at)
		}
		if p.AudioTrackCount > 0 && i == 0 && !strings.Contains(frames, "\n1,") {
			return fmt.Errorf("播放文件没有可解码的音频帧")
		}
	}
	return nil
}
