package ffmpeg

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMP4OutputTimebase(t *testing.T) {
	for _, profile := range []TranscodeProfile{TranscodeProfileAVCCompat, TranscodeProfileHEVCPrimary} {
		for _, opts := range []TranscodeOptions{{}, {CopyVideo: true}, {SampleDuration: 2}} {
			args := buildTranscodeVideoArgs("source", "out.mp4", profile, opts)
			assertArgPair(t, args, "-video_track_timescale", "90000")
			if !opts.CopyVideo {
				assertArgPair(t, args, "-fps_mode:v", "vfr")
				assertArgPair(t, args, "-enc_time_base:v", "demux")
			}
		}
	}
	for base, want := range map[string]string{
		"1/60000": "60000", "1001/24000": "24000", "1/1000": "16000",
		"1/1000000": "1000000", "1/1000001": "90000", "1/2110191104": "90000",
		"1/0": "90000", "N/A": "90000",
	} {
		args := buildTranscodeVideoArgs("in", "out.mp4", TranscodeProfileAVCCompat, TranscodeOptions{SourceTimeBase: base})
		assertArgPair(t, args, "-video_track_timescale", want)
	}
}

// 同一组帧中间停顿 3 秒。高刻度时 FFmpeg 可成功退出，但会把余下帧压成单刻度间隔。
func TestMP4JumpAndCollapsedTimeline(t *testing.T) {
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skip(err)
		}
	}
	ctx := context.Background()
	dir := t.TempDir()
	makeClip := func(name, scale string, jump bool) string {
		t.Helper()
		p := filepath.Join(dir, name+".mp4")
		args := []string{"-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x96:rate=30:duration=5", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo:d=8"}
		if jump {
			args = append(args, "-vf", "setpts=PTS+3/TB*gte(N\\,60)")
		}
		args = append(args, "-fps_mode", "passthrough", "-c:v", "libx264", "-bf", "0", "-preset", "ultrafast", "-c:a", "aac", "-video_track_timescale", scale, p)
		if out, err := exec.CommandContext(ctx, "ffmpeg", args...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		return p
	}
	bad := makeClip("collapsed", "1500000000", true)
	if _, err := Probe(ctx, bad); !errors.Is(err, ErrInvalidMediaData) || !strings.Contains(err.Error(), "时间轴") {
		t.Errorf("未拦截视频轨时间轴异常 %v", err)
	}
	if _, err := ProbeRotation(ctx, bad); !errors.Is(err, ErrInvalidMediaData) {
		t.Errorf("方向修正未拦截损坏时间轴 %v", err)
	}
	good := makeClip("pause", "90000", true)
	high := makeClip("continuous", "1500000000", false)
	for path, want := range map[string]float64{good: 8, high: 5, makeClip("low", "30", false): 5} {
		got, err := Probe(ctx, path)
		if err != nil || got.VideoFrames != 150 || math.Abs(got.VideoDuration-want) > .001 {
			t.Errorf("合法时间轴 %v %.4f %d", err, got.VideoDuration, got.VideoFrames)
		}
	}
	out := filepath.Join(dir, "copy.mp4")
	if err := TranscodeVideo(ctx, high, out, TranscodeProfileAVCCompat, TranscodeOptions{CopyVideo: true, CopyAudio: true, SourceTimeBase: "1/1500000000"}); err != nil {
		t.Fatal(err)
	}
	tb, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "V:0", "-show_entries", "stream=time_base", "-of", "csv=p=0", out).Output()
	if err != nil || strings.TrimSpace(string(tb)) != "1/90000" {
		t.Errorf("转封装刻度 %q %v", tb, err)
	}
}

func TestMP4SampleDeltas(t *testing.T) {
	box := func(tag string, body []byte) []byte {
		b := binary.BigEndian.AppendUint32(nil, uint32(len(body)+8))
		return append(append(b, tag...), body...)
	}
	track := func(id uint32, pairs ...uint32) []byte {
		h := make([]byte, 20)
		h[0] = 1
		h = binary.BigEndian.AppendUint32(h, id)
		stts := binary.BigEndian.AppendUint32(make([]byte, 4), uint32(len(pairs)/2))
		for _, v := range pairs {
			stts = binary.BigEndian.AppendUint32(stts, v)
		}
		mdia := box("mdia", box("minf", box("stbl", box("stts", stts))))
		return box("trak", append(box("tkhd", h), mdia...))
	}
	for _, tc := range []struct {
		name  string
		pairs []uint32
		bad   bool
	}{
		{"分段单刻度", []uint32{120, 3000, 4, 1, 4, 1, 1, 3000}, true},
		{"长段压缩", []uint32{405, 38665449, 23390, 1, 1, 38665449}, true},
		{"不连续的舍入", []uint32{7, 1, 1, 90000, 7, 1}, false},
		{"正常音画停顿", []uint32{50, 3000, 1, 7020000, 40, 3000}, false},
		{"空索引", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// 媒体区内伪造标签和旁轨的异常时间表都不能影响指定正片。
			other := track(1, 9000, 1)
			body := append(other, track(7, tc.pairs...)...)
			large := append([]byte{0, 0, 0, 1}, "moov"...)
			large = binary.BigEndian.AppendUint64(large, uint64(len(body)+16))
			data := append(box("mdat", box("moov", track(7, 999, 1))), append(large, body...)...)
			file := func() *io.SectionReader { return io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data))) }
			if err := checkMP4Track(context.Background(), file(), 7); errors.Is(err, ErrInvalidMediaData) != tc.bad || (!tc.bad && err != nil) {
				t.Fatalf("错误判断 %v", err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if err := checkMP4Track(ctx, file(), 7); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		})
	}
}

func TestMP4BoxBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name     string
		data     []byte
		wantSize int64
		wantErr  error
	}{
		{"末盒延伸到文件尾", []byte("\x00\x00\x00\x00moovbody"), 4, nil},
		{"普通盒越界", []byte("\x00\x00\x00\x11moov"), 0, nil},
		{"扩展长度溢出", []byte("\x00\x00\x00\x01moov\xff\xff\xff\xff\xff\xff\xff\xff"), 0, nil},
		{"头部不足", []byte("abc"), 0, io.ErrUnexpectedEOF},
		{"扩展长度不足", []byte("\x00\x00\x00\x01moovx"), 0, io.ErrUnexpectedEOF},
		{"无索引", []byte("\x00\x00\x00\x08free"), 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := io.NewSectionReader(bytes.NewReader(tc.data), 0, int64(len(tc.data)))
			box, err := mp4Child(context.Background(), r, "moov")
			if !errors.Is(err, tc.wantErr) || (box == nil) != (tc.wantSize == 0) || box != nil && box.Size() != tc.wantSize {
				t.Fatalf("读取索引边界异常 %v %v", box, err)
			}
		})
	}
}

func TestMP4HardwareJump(t *testing.T) {
	if os.Getenv("TEST_VIDEO_HARDWARE") != "1" {
		t.Skip("设置 TEST_VIDEO_HARDWARE=1 测试高刻度硬编")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "high.mp4")
	ctx := context.Background()
	if out, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=320x240:rate=30:duration=5", "-c:v", "libx264", "-bf", "0", "-video_track_timescale", "1500000000", src).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	source, err := Probe(ctx, src)
	if err != nil || source.VideoTimeBase() != "1/1500000000" {
		t.Fatalf("高刻度样本时间基 %q %v", source.VideoTimeBase(), err)
	}
	for _, profile := range []TranscodeProfile{TranscodeProfileAVCCompat, TranscodeProfileHEVCPrimary} {
		dst := filepath.Join(dir, string(profile)+".mp4")
		opts := TranscodeOptions{SourceTimeBase: source.VideoTimeBase(), SDRFilter: "setpts=PTS+3/TB*gte(N\\,60)"}
		if err := TranscodeVideo(ctx, src, dst, profile, opts); err != nil {
			t.Fatal(err)
		}
		got, err := Probe(ctx, dst)
		if err != nil || got.VideoFrames != 150 || math.Abs(got.VideoDuration-8) > .001 || got.videoTrack.TimeBase != "1/90000" {
			t.Fatalf("%s 未保留帧数或停顿 %d %.6f %s %v", profile, got.VideoFrames, got.VideoDuration, got.videoTrack.TimeBase, err)
		}
	}
}
