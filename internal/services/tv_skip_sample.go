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

	"video-server/internal/cloud"
	"video-server/internal/tvskip"
)

const maxSkipBytes int64 = 512 << 20

type tvSkipSource interface {
	SkipPlaylist(context.Context, cloud.DriveFile) (cloud.DirectPlaylist, bool, error)
	ReadSkipPart(context.Context, cloud.DirectPlaylist, int, int64) ([]byte, error)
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
	failed      bool
}

func (s *skipStream) Read(dst []byte) (int, error) {
	if len(s.buf) == 0 {
		if s.index == s.last {
			return 0, io.EOF
		}
		b, err := s.source.ReadSkipPart(s.ctx, s.playlist, s.index, maxSkipBytes-s.bytes)
		s.bytes += int64(len(b))
		if err != nil || len(b) == 0 || s.bytes > maxSkipBytes {
			s.failed = true
			return 0, io.ErrUnexpectedEOF
		}
		s.buf = b
		s.index++
	}
	n := copy(dst, s.buf)
	s.buf = s.buf[n:]
	return n, nil
}

func analyzeTVSkip(ctx context.Context, source tvSkipSource, file cloud.DriveFile) (tvskip.Fingerprint, int64, string) {
	var empty tvskip.Fingerprint
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return empty, 0, "缺少 FFmpeg，无法提取指纹"
	}
	p, audioOnly, err := source.SkipPlaylist(ctx, file)
	if err != nil {
		return empty, 0, "无法读取 115 转码清单，请检查登录状态或转码进度"
	}
	windows, duration, err := skipWindows(p, file.Duration)
	if err != nil {
		return empty, 0, "分集不足 12 分钟或播放时间轴异常"
	}
	var sample [2]tvskip.Sample
	stream := skipStream{ctx: ctx, source: source, playlist: p}
	for i, w := range windows {
		stream.index, stream.last = w.first, w.last
		part, e := decodeTVSkip(ctx, &stream, audioOnly)
		if stream.failed {
			return empty, stream.bytes, "读取 115 分片失败或超出取样上限"
		}
		if e != nil || stream.index != w.last || len(stream.buf) > 0 {
			return empty, stream.bytes, "无法解码首尾分片"
		}
		if math.Abs(float64(len(part.PCM))/22.05-float64(w.end-w.offset)) > 2000 {
			return empty, stream.bytes, "解码时长与播放时间轴不符"
		}
		part.OffsetMS = w.offset
		sample[i] = part
	}
	fp, err := tvskip.Build(sample[0], sample[1], duration)
	if err != nil {
		return empty, stream.bytes, "音画样本不完整或不同步"
	}
	return fp, stream.bytes, ""
}

// 两路输出分别传给标准输出和匿名管道。只解码一次，限制输出时长和大小，退出不留媒体文件。
func decodeTVSkip(ctx context.Context, input io.Reader, audioOnly bool) (tvskip.Sample, error) {
	var s tvskip.Sample
	args := []string{"-nostdin", "-v", "error", "-xerror", "-threads", "4", "-filter_threads", "2", "-protocol_whitelist", "pipe", "-f", "mpegts", "-i", "pipe:0",
		"-map", "0:a:0", "-ac", "1", "-ar", "11025", "-t", "361", "-fs", "8388608", "-f", "s16le", "pipe:1"}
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
