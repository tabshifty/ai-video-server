package ffmpeg

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"strings"
)

// CheckSegments 要求实际解出帧。仅检查进程退出码会漏掉空片段。
func CheckSegments(ctx context.Context, path string, p VideoProbe) error {
	points := []float64{0}
	if p.Duration > 2 {
		points = append(points, p.Duration/2, math.Max(0, p.Duration-1))
	}
	for _, at := range points {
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
		if p.AudioTrackCount > 0 && at == 0 && !strings.Contains(frames, "\n1,") {
			return fmt.Errorf("播放文件没有可解码的音频帧")
		}
	}
	return nil
}
