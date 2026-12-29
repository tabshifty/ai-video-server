package ffmpeg

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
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
	return decodedFrameCount(ctx, path)
}

// 只记录是否有错误，避免损坏长片的解码日志占用大量内存。
type probeErrorFlag bool

func (f *probeErrorFlag) Write(p []byte) (int, error) {
	if len(p) > 0 {
		*f = true
	}
	return len(p), nil
}

func decodedFrameCount(ctx context.Context, path string) (int64, error) {
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "V:0",
		"-count_frames", "-show_entries", "stream=nb_read_frames", "-of", "json", path)
	var diagnostic probeErrorFlag
	cmd.Stderr = &diagnostic
	data, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe 执行失败，%w", err)
	}
	if diagnostic {
		return 0, errors.New("正片解码报错，无法确认完整帧数")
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

// VerifyAVIFrameCount 复核 AVI 空索引项。仅接受从零开始、每包占一个时基单位且覆盖到末尾的时间轴。
func VerifyAVIFrameCount(ctx context.Context, path string, indexed, expected int64) (bool, error) {
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "V:0",
		"-count_frames", "-show_entries", "packet=dts,duration,flags:stream=nb_read_frames",
		"-of", "compact=p=1:nk=1", path)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return false, err
	}
	// ffprobe 遇到解码错误仍可能成功退出。错误行和无法识别的输出都不能作为放行依据。
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return false, err
	}
	verified, scanErr := verifyAVITimeline(bufio.NewScanner(stdout), indexed, expected)
	_ = stdout.Close()
	if err := cmd.Wait(); err != nil {
		return false, err
	}
	return verified, scanErr
}

func verifyAVITimeline(lines *bufio.Scanner, indexed, expected int64) (bool, error) {
	var packets, decoded, next int64
	for lines.Scan() {
		fields := strings.Split(lines.Text(), "|")
		switch {
		case len(fields) == 4 && fields[0] == "packet":
			dts, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil || dts < next || dts >= indexed || (packets == 0 && dts != 0) ||
				fields[2] != "1" || strings.ContainsAny(fields[3], "CD") {
				return false, nil
			}
			next = dts + 1
			packets++
		case len(fields) == 2 && fields[0] == "stream":
			n, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil || decoded != 0 {
				return false, nil
			}
			decoded = n
		default:
			return false, nil
		}
	}
	return next == indexed && packets == expected && decoded == expected && expected > 0 && expected < indexed, lines.Err()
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

// ErrInvalidMediaData 表示探测或严格解码时明确报告了无效的音视频数据。
var ErrInvalidMediaData = errors.New("音视频数据无效")

// ErrSourceDamage 仅用于已从原件本身取得的明确损坏证据。
var ErrSourceDamage = errors.New("源文件损坏")

var ErrNoVideoFrames = errors.New("没有视频帧")
var ErrNoAudioFrames = errors.New("播放文件没有可解码的音频帧")

// 仅识别解码器的诊断行，避免文件名、权限错误和退出码触发错误分类。
func mediaDamage(line string) error {
	prefix, message, ok := strings.Cut(line, "] ")
	if !ok || !strings.HasPrefix(prefix, "[") || !strings.Contains(prefix, " @ ") {
		return nil
	}
	switch {
	case strings.HasPrefix(message, "Invalid NAL unit size"):
		return fmt.Errorf("%w，视频数据块长度异常", ErrInvalidMediaData)
	case message == "header damaged":
		return fmt.Errorf("%w，视频帧头损坏", ErrInvalidMediaData)
	case message == "moov atom not found":
		return fmt.Errorf("%w，缺少 moov 索引", ErrInvalidMediaData)
	}
	return nil
}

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
		if msg := storageDiagnostic(log); msg != "" {
			return nil, fmt.Errorf("%w，%s", err, msg)
		}
		for _, line := range strings.Split(log, "\n") {
			if strings.HasPrefix(line, "[") && (strings.Contains(line, "] Invalid NAL unit size") || strings.HasSuffix(line, "Invalid data found when processing input")) {
				return nil, fmt.Errorf("%w（%w）", ErrInvalidMediaData, err)
			}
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
	return CheckSegmentsWithReference(ctx, path, p, "")
}

// CheckSegmentsWithReference 允许已核对帧数的成片用原片佐证中点停帧。
func CheckSegmentsWithReference(ctx context.Context, path string, p VideoProbe, reference string) error {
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
			if i == 1 && reference != "" && matchingPause(ctx, reference, path, at) {
				continue
			}
			return fmt.Errorf("播放文件 %.2f 秒处%w", at, ErrNoVideoFrames)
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
			return ErrNoAudioFrames
		}
	}
	return nil
}

// 保留可变帧率时间戳，比较两端从同一位置开始解出的首帧。片头、片尾仍须直接解出帧。
func matchingPause(ctx context.Context, src, dst string, at float64) bool {
	firstFrameMS := func(path string) (int64, bool) {
		data, err := decodeOutput(ctx, "-v", "error", "-xerror", "-ss", fmt.Sprintf("%.3f", at),
			"-i", path, "-t", "2", "-map", "0:V:0", "-frames:v", "1", "-fps_mode", "passthrough",
			"-enc_time_base", "1:1000", "-f", "framehash", "-hash", "adler32", "-")
		if err != nil {
			return 0, false
		}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "0,") {
				fields := strings.Split(line, ",")
				if len(fields) >= 3 {
					pts, err := strconv.ParseInt(strings.TrimSpace(fields[2]), 10, 64)
					return pts, err == nil && pts >= 600 && pts < 2000
				}
			}
		}
		return 0, false
	}
	a, ok := firstFrameMS(src)
	if !ok {
		return false
	}
	b, ok := firstFrameMS(dst)
	// AVI 的定位时间会舍入到源时基，最多容许 50 毫秒误差。
	return ok && math.Abs(float64(a-b)) <= 50
}
