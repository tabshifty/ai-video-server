package services

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/time/rate"

	"video-server/internal/cloud"
	"video-server/internal/cloudguard"
	"video-server/internal/repository"
	"video-server/internal/tvskip"
)

type tvSkipSource interface {
	SkipPlaylist(context.Context, cloud.DriveFile) (cloud.DirectPlaylist, bool, error)
	ReadSkipPart(context.Context, cloud.DirectPlaylist, int, int64, *rate.Limiter) ([]byte, error)
}

type skipWindow struct {
	first, last int // 左闭右开的分片序号
	offset, end int64
}

var errSkipTimeline = errors.New("播放清单不完整或时间轴不一致")

// 清单的分片长短不一，先累加原始时长再取整。分别向外取满五分钟。
func skipWindows(p cloud.DirectPlaylist, seconds int) ([2]skipWindow, int64, error) {
	var windows [2]skipWindow
	if len(p.Parts) == 0 || len(p.Parts) > 20000 || !strings.Contains(p.Text, "#EXT-X-ENDLIST") || strings.Contains(p.Text, "#EXT-X-DISCONTINUITY") {
		return windows, 0, errSkipTimeline
	}
	at := []int64{0}
	var total float64
	pending := false
	for _, raw := range strings.Split(p.Text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if dur, ok := strings.CutPrefix(line, "#EXTINF:"); ok {
			v, _, _ := strings.Cut(dur, ",")
			n, err := strconv.ParseFloat(v, 64)
			if pending || err != nil || !(n > 0 && n <= 60) {
				return windows, 0, errSkipTimeline
			}
			total += n
			pending = true
		} else if !strings.HasPrefix(line, "#") {
			if !pending {
				return windows, 0, errSkipTimeline
			}
			at = append(at, int64(math.Round(total*1000)))
			pending = false
		}
	}
	duration := at[len(at)-1]
	if pending || len(at) != len(p.Parts)+1 || duration < 720000 || duration > 86400000 || seconds > 0 && math.Abs(total-float64(seconds)) > 2 {
		return windows, 0, errSkipTimeline
	}
	h := sort.Search(len(at), func(i int) bool { return at[i] >= 300000 })
	t := sort.Search(len(at), func(i int) bool { return at[i] > duration-300000 }) - 1
	if h > t || h > 180 || len(p.Parts)-t > 180 {
		return windows, 0, errSkipTimeline
	}
	windows[0] = skipWindow{0, h, 0, at[h]}
	windows[1] = skipWindow{t, len(p.Parts), at[t], duration}
	return windows, duration, nil
}

// FFmpeg 按需读取，内存里至多持有一片。传给解码器的只有 MPEG-TS 数据，地址不进入命令行。
type skipStream struct {
	ctx         context.Context
	source      tvSkipSource
	playlist    cloud.DirectPlaylist
	index, last int
	buf         []byte
	bytes       int64
	err         error
	budget      int64
	limiter     *rate.Limiter
}

func (s *skipStream) Read(dst []byte) (int, error) {
	if len(s.buf) == 0 {
		if s.index == s.last {
			return 0, io.EOF
		}
		b, err := s.source.ReadSkipPart(s.ctx, s.playlist, s.index, s.budget-s.bytes, s.limiter)
		s.bytes += int64(len(b))
		if err != nil || len(b) == 0 || s.bytes > s.budget {
			s.err = err
			if err == nil {
				s.err = io.ErrUnexpectedEOF
			}
			return 0, io.ErrUnexpectedEOF
		}
		s.buf = b
		s.index++
	}
	n := copy(dst, s.buf)
	s.buf = s.buf[n:]
	return n, nil
}

func skipReadFailure(ctx context.Context, out *repository.TVSkipResult, err error) {
	out.HTTPStatus = cloud.HTTPStatus(err)
	out.Failure = out.Stage + "失败，" + cloud.PlaybackFailureReason(err)
	if ctx.Err() != nil {
		return
	}
	out.Risk = cloud.SkipRisk(err)
	if out.Risk != "" {
		switch {
		case out.HTTPStatus == 429:
			out.Fault = cloudguard.RateLimited
		case errors.Is(err, cloud.ErrLoginRequired):
			out.Fault = cloudguard.Login
		default:
			out.Fault = cloudguard.Verification
		}
	}
}

func analyzeTVSkip(ctx context.Context, source tvSkipSource, job repository.TVSkipJob, downloadDir string) (out repository.TVSkipResult) {
	out.Stage = "检查解码工具"
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		out.Failure = "缺少 FFmpeg，无法提取指纹"
		return
	}
	if job.LocalPath != "" {
		if fp, ok := localTVSkip(ctx, job, downloadDir); ok {
			out.Fingerprint = fp
			return
		}
		if ctx.Err() != nil {
			return
		}
	}
	out.Stage = "读取 115 转码清单"
	p, audioOnly, err := source.SkipPlaylist(ctx, job.File)
	if err != nil {
		skipReadFailure(ctx, &out, err)
		return
	}
	out.Stage = "核对清单时间轴"
	windows, duration, err := skipWindows(p, job.File.Duration)
	if err != nil {
		out.Failure = "分集不足 12 分钟或播放时间轴异常"
		return
	}
	var sample [2]tvskip.Sample
	speed := job.Mbps * 125000
	if job.Lease != nil && job.Lease.BytesPerSecond > 0 {
		speed = min(speed, job.Lease.BytesPerSecond)
	}
	stream := skipStream{ctx: ctx, source: source, playlist: p, budget: job.Budget, limiter: rate.NewLimiter(rate.Limit(speed), 32<<10)}
	for i, w := range windows {
		out.Stage = "读取 115 分片"
		stream.index, stream.last = w.first, w.last
		part, e := decodeTVSkip(ctx, &stream, audioOnly)
		out.Bytes = stream.bytes
		if stream.err != nil {
			if errors.Is(stream.err, cloud.ErrSkipBudget) && job.Budget < repository.TVSkipMaxBytes {
				out.Deferred, out.Insufficient = true, true
			} else if errors.Is(stream.err, cloud.ErrSkipBudget) {
				out.Failure = "分片超出单集取样上限"
			} else {
				skipReadFailure(ctx, &out, stream.err)
			}
			return
		}
		out.Stage = "解码首尾分片"
		if e != nil || stream.index != w.last || len(stream.buf) > 0 {
			out.Failure = "无法解码首尾分片"
			return
		}
		if math.Abs(float64(len(part.PCM))/22.05-float64(w.end-w.offset)) > 2000 {
			out.Failure = "解码时长与播放时间轴不符"
			return
		}
		part.OffsetMS = w.offset
		sample[i] = part
	}
	out.Stage = "提取音画指纹"
	out.Fingerprint, err = tvskip.Build(sample[0], sample[1], duration)
	if err != nil {
		out.Failure = "音画样本不完整或不同步"
	}
	return
}

// 仅复用下载任务中身份匹配、仍在受管目录内且大小和时长相符的本地文件。
func localTVSkip(ctx context.Context, job repository.TVSkipJob, dir string) (tvskip.Fingerprint, bool) {
	var empty tvskip.Fingerprint
	path, err := resolveManagedLocalPath(dir, job.LocalPath)
	if err != nil {
		return empty, false
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != job.File.Size {
		return empty, false
	}
	const formats = "mov,matroska,webm,mpegts,avi,asf,flv,mpeg,rm"
	b, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file", "-format_whitelist", formats,
		"-show_entries", "format=duration", "-of", "default=nw=1:nk=1", path).Output()
	if err != nil {
		return empty, false
	}
	duration, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	if err != nil || !(duration >= 720 && duration <= 86400) || job.File.Duration > 0 && math.Abs(duration-float64(job.File.Duration)) > 2 {
		return empty, false
	}
	ms := int64(math.Round(duration * 1000))
	var parts [2]tvskip.Sample
	for i, start := range []int64{0, ms - 300000} {
		input := []string{"-protocol_whitelist", "file", "-format_whitelist", formats, "-ss", strconv.FormatFloat(float64(start)/1000, 'f', 3, 64), "-t", "300", "-i", path}
		part, e := decodeSkipInput(ctx, nil, false, input)
		if e != nil || math.Abs(float64(len(part.PCM))/22.05-300000) > 2000 {
			return empty, false
		}
		part.OffsetMS = start
		parts[i] = part
	}
	fp, err := tvskip.Build(parts[0], parts[1], ms)
	return fp, err == nil
}

func decodeTVSkip(ctx context.Context, input io.Reader, audioOnly bool) (tvskip.Sample, error) {
	return decodeSkipInput(ctx, input, audioOnly, []string{"-protocol_whitelist", "pipe", "-f", "mpegts", "-i", "pipe:0"})
}

// 两路输出分别传给标准输出和匿名管道。只解码一次，限制输出时长和大小，退出不留媒体文件。
func decodeSkipInput(ctx context.Context, input io.Reader, audioOnly bool, inputArgs []string) (tvskip.Sample, error) {
	var s tvskip.Sample
	args := []string{"-nostdin", "-v", "error", "-xerror", "-threads", "4", "-filter_threads", "2"}
	args = append(args, inputArgs...)
	args = append(args,
		"-map", "0:a:0", "-ac", "1", "-ar", "11025", "-t", "361", "-fs", "8388608", "-f", "s16le", "pipe:1")
	if !audioOnly {
		args = append(args, "-map", "0:v:0", "-vf", "setpts=PTS-STARTPTS,fps=5:round=near,scale=80:48:flags=area", "-pix_fmt", "gray", "-threads", "1", "-t", "361", "-fs", "8388608", "-f", "rawvideo", "pipe:3")
	}
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var pcm bytes.Buffer
	cmd.Stdin, cmd.Stdout = input, &pcm
	if audioOnly {
		if err := cmd.Run(); err != nil {
			return s, err
		}
	} else {
		gray, out, err := os.Pipe()
		if err != nil {
			return s, err
		}
		cmd.ExtraFiles = []*os.File{out}
		err = cmd.Start()
		_ = out.Close()
		if err != nil {
			_ = gray.Close()
			return s, err
		}
		s.Gray, err = io.ReadAll(io.LimitReader(gray, 8<<20))
		_ = gray.Close()
		if e := cmd.Wait(); e != nil {
			return s, e
		}
		if err != nil || len(s.Gray) == 0 {
			return s, errSkipTimeline
		}
	}
	s.PCM = pcm.Bytes()
	return s, nil
}
