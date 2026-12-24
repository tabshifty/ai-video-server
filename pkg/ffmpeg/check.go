package ffmpeg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strings"
)

// VideoFrameCount 优先读取正片帧数。缺少索引时需要完整解码，仅在帧率存疑时调用。
func VideoFrameCount(ctx context.Context, path string, p VideoProbe) (int64, error) {
	if p.VideoFrames > 0 {
		return p.VideoFrames, nil
	}
	return decodedFrameCount(ctx, path)
}

func decodedFrameCount(ctx context.Context, path string) (int64, error) {
	data, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "V:0",
		"-count_frames", "-show_entries", "stream=nb_read_frames", "-of", "json", path).Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe 执行失败，%w", err)
	}
	// MPEG-TS 还会在 programs 中重复列出相同的流，只读取顶层正片。
	var result struct {
		Streams []struct {
			Frames int64 `json:"nb_read_frames,string"`
		} `json:"streams"`
	}
	if json.Unmarshal(data, &result) != nil || len(result.Streams) != 1 || result.Streams[0].Frames <= 0 {
		return 0, fmt.Errorf("ffprobe 未返回有效帧数")
	}
	return result.Streams[0].Frames, nil
}

// VerifyEditedFrameCount 只在索引差额完全来自不显示的包且实际解码帧数吻合时认可剪辑。
func VerifyEditedFrameCount(ctx context.Context, path string, indexed, expected int64) (bool, error) {
	// 先核对正片包标记，避免对普通丢帧或损坏的长视频再做整片解码。
	data, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "V:0",
		"-show_entries", "packet=flags", "-of", "csv=p=0", path).Output()
	if err != nil {
		return false, fmt.Errorf("读取源视频包标记失败，%w", err)
	}
	var packets, discarded int64
	for len(data) > 0 {
		var flags []byte
		flags, data, _ = bytes.Cut(data, []byte("\n"))
		if len(flags) == 0 {
			continue
		}
		if bytes.IndexByte(flags, 'C') >= 0 {
			return false, nil
		}
		packets++
		if bytes.IndexByte(flags, 'D') >= 0 {
			discarded++
		}
	}
	if packets != indexed || discarded == 0 || packets-discarded != expected {
		return false, nil
	}
	frames, err := decodedFrameCount(ctx, path)
	return frames == expected, err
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

// ErrInvalidMediaData 表示严格解码时 FFmpeg 明确报告了无效的音视频数据。
var ErrInvalidMediaData = errors.New("音视频数据无效")

func decodeOutput(ctx context.Context, args ...string) ([]byte, error) {
	data, err := exec.CommandContext(ctx, "ffmpeg", args...).Output()
	if err == nil {
		return data, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// 退出码会被截断，不能仅凭 183 判定片源损坏，也不把含路径的原始日志写入任务。
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		log := string(exit.Stderr)
		if strings.Contains(log, "Invalid NAL unit size") || strings.Contains(log, "Invalid data found when processing input") {
			return nil, fmt.Errorf("%w（%w）", ErrInvalidMediaData, err)
		}
	}
	return nil, err
}

// CheckFullDecode 对保留了可疑数据包的转封装成片执行整片严格解码。
func CheckFullDecode(ctx context.Context, path string) error {
	if _, err := decodeOutput(ctx, "-v", "error", "-xerror", "-i", path,
		"-map", "0:V:0", "-map", "0:a:0?", "-f", "null", "-"); err != nil {
		return fmt.Errorf("转封装成片完整解码失败，%w", err)
	}
	return nil
}

// CheckSegments 要求实际解出帧。仅检查进程退出码会漏掉空片段。
func CheckSegments(ctx context.Context, path string, p VideoProbe) error {
	for i, at := range videoCheckPoints(p) {
		args := []string{"-v", "error", "-xerror", "-ss", fmt.Sprintf("%.3f", at), "-i", path, "-t", "0.6", "-map", "0:V:0"}
		if p.AudioTrackCount > 0 {
			args = append(args, "-map", "0:a:0")
		}
		args = append(args, "-f", "framehash", "-hash", "adler32", "-")
		data, err := decodeOutput(ctx, args...)
		if err != nil {
			return fmt.Errorf("播放文件从 %.2f 秒开始抽查时解码失败，%w", at, err)
		}
		frames := string(data)
		if !strings.Contains(frames, "\n0,") {
			return fmt.Errorf("播放文件 %.2f 秒处没有视频帧", at)
		}
		if p.AudioTrackCount > 0 && i == 0 && !strings.Contains(frames, "\n1,") {
			// 有些录制文件在画面出现数秒后才开始录音。按实际音轨起点单独验证。
			if p.AudioStart > at && p.AudioStart < p.Duration {
				audio, err := decodeOutput(ctx, "-v", "error", "-xerror", "-ss", fmt.Sprintf("%.3f", p.AudioStart),
					"-i", path, "-t", "0.6", "-map", "0:a:0", "-f", "framehash", "-hash", "adler32", "-")
				if err != nil {
					return fmt.Errorf("播放文件从 %.2f 秒开始抽查时音频解码失败，%w", p.AudioStart, err)
				}
				if strings.Contains(string(audio), "\n0,") {
					continue
				}
			}
			return fmt.Errorf("播放文件没有可解码的音频帧")
		}
	}
	return nil
}
