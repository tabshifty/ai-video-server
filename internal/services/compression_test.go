package services

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"video-server/internal/models"
	"video-server/pkg/ffmpeg"
)

func TestShortAVCLevel52(t *testing.T) {
	s := NewTranscodeService(t.TempDir())
	p := ffmpeg.VideoProbe{Codec: "h264", Level: 51, Width: 2160, Height: 3840, FPS: 59.94, Duration: 20, BitrateKbps: 8000,
		Compatibility: ffmpeg.PlaybackCompatibilityProbe{VideoStreamFound: true, PixelFormat: "yuv420p"}}
	d, err := s.chooseCompression(p, "short", false)
	if err != nil || !d.opts.CopyVideo || !d.opts.AVCLevel52 || d.plan.Mode != "remux" {
		t.Fatalf("低标等级应无损转封装 %+v %v", d, err)
	}
	if err := validatePlayback(p, p, d.opts); err == nil || !strings.Contains(err.Error(), "5.2") {
		t.Fatalf("未拦截低标成片 %v", err)
	}
	p.Level = 52
	if err := validatePlayback(p, p, d.opts); err != nil {
		t.Fatal(err)
	}
	d, err = s.chooseCompression(p, "short", false)
	if err != nil || !d.opts.CopyVideo || d.opts.AVCLevel52 {
		t.Fatalf("正确等级应可复用 %+v %v", d, err)
	}
	p.Codec = "hevc"
	d, err = s.chooseCompression(p, "short", false)
	if err != nil || d.opts.CopyVideo || !d.opts.AVCLevel52 {
		t.Fatalf("AVC 硬编需要 5.2 %+v %v", d, err)
	}
	d, err = s.chooseCompression(p, "movie", false)
	if err != nil || d.opts.AVCLevel52 {
		t.Fatalf("不改变 HEVC 策略 %+v %v", d, err)
	}
}

func TestShortAVCLevel52Hardware(t *testing.T) {
	if os.Getenv("TEST_VIDEO_HARDWARE") != "1" {
		t.Skip("设置 TEST_VIDEO_HARDWARE=1 验证 VideoToolbox 等级和转封装")
	}
	root := t.TempDir()
	src := filepath.Join(root, "portrait.mp4")
	if log, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=2160x3840:rate=60000/1001:duration=1",
		"-c:v", "h264_videotoolbox", "-profile:v", "high", "-level:v", "5.1", "-b:v", "8000k", src).CombinedOutput(); err != nil {
		t.Fatal(err, string(log))
	}
	ctx := context.Background()
	before, err := ffmpeg.Probe(ctx, src)
	if err != nil || before.Level != 51 {
		t.Fatalf("源视频等级 %d %v", before.Level, err)
	}
	for _, encode := range []bool{false, true} {
		s := NewTranscodeService(root)
		s.Legacy = encode // 既有兼容流默认复用，旧策略强制硬编。
		result, err := s.Prepare(ctx, uuid.New(), src, "short", true, nil)
		if err != nil {
			t.Fatal(err)
		}
		out, err := ffmpeg.Probe(ctx, result.TranscodedPath)
		if err != nil || out.Level != 52 || out.Width != 2160 || out.Height != 3840 ||
			out.VideoFrames != before.VideoFrames || out.FPS != before.FPS {
			t.Fatalf("硬编=%t 成片 %+v %v", encode, out, err)
		}
		if !encode {
			hash := func(file string) []byte {
				sum, err := exec.Command("ffmpeg", "-v", "error", "-i", file, "-map", "0:V:0", "-f", "hash", "-").Output()
				if err != nil {
					t.Fatal(err)
				}
				return sum
			}
			if !bytes.Equal(hash(src), hash(result.TranscodedPath)) {
				t.Fatal("转封装改变了画面")
			}
		}
	}
}

func TestCompatiblePlayback(t *testing.T) {
	if _, e := exec.LookPath("ffmpeg"); e != nil {
		t.Skip(e)
	}
	for _, tc := range []struct{ ext, audio, mode string }{{"mp4", "aac", "reuse"}, {"mkv", "aac", "remux"}, {"mov", "pcm_s16le", "audio"}} {
		t.Run(tc.mode, func(t *testing.T) {
			root := t.TempDir()
			id := uuid.New()
			dir := filepath.Join(root, "videos", id.String())
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(dir, "video-avc."+tc.ext)
			if out, e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=size=320x240:rate=24", "-f", "lavfi", "-i", "sine=frequency=440", "-t", "2", "-c:v", "libx264", "-c:a", tc.audio, src).CombinedOutput(); e != nil {
				t.Fatal(e, string(out))
			}
			hash := func(path string) string {
				b, e := exec.Command("ffmpeg", "-v", "error", "-i", path, "-map", "0:V:0", "-f", "hash", "-").Output()
				if e != nil {
					t.Fatal(e)
				}
				return string(b)
			}
			before := hash(src)
			r, e := NewTranscodeService(root).Process(context.Background(), id, src, "short", nil)
			if e != nil {
				t.Fatal(e)
			}
			if hash(src) != before || hash(r.TranscodedPath) != before || r.Metadata["transcode_mode"] != tc.mode || r.Metadata["audio_codec"] != "aac" {
				t.Fatalf("%+v", r)
			}
		})
	}
}
func TestCompressionSafety(t *testing.T) {
	for _, row := range []struct {
		size int64
		ok   bool
	}{{899, true}, {900, true}, {901, false}, {1001, false}} {
		if savesEnough(1000, row.size) != row.ok {
			t.Fatal(row)
		}
	}
	p := ffmpeg.VideoProbe{Codec: "hevc", Width: 1920, Height: 1080, Duration: 12, AudioTrackCount: 1, AudioChannels: 2}
	for _, bad := range []func(*ffmpeg.VideoProbe){func(q *ffmpeg.VideoProbe) { q.Duration = 9 }, func(q *ffmpeg.VideoProbe) { q.Width = 1080 }, func(q *ffmpeg.VideoProbe) { q.AudioTrackCount = 0 }} {
		q := p
		bad(&q)
		if validatePlayback(p, q, ffmpeg.TranscodeOptions{}) == nil {
			t.Fatal(q)
		}
	}
}

func TestCompressionPolicy(t *testing.T) {
	s := NewTranscodeService(t.TempDir())
	p := ffmpeg.VideoProbe{Codec: "hevc", Width: 1920, Height: 1080, BitrateKbps: 2000, Compatibility: ffmpeg.PlaybackCompatibilityProbe{VideoStreamFound: true, PixelFormat: "yuv420p"}}
	d, e := s.chooseCompression(p, "av", false)
	if e != nil || d.compatible || d.profile.PlaybackCodec != "h264" {
		t.Fatal(d, e)
	}
	s.ExtraHEVC = map[string]bool{"av": true}
	d, e = s.chooseCompression(p, "av", false)
	if e != nil || !d.opts.CopyVideo {
		t.Fatal(d, e)
	}
	p.Compatibility.HDR = true
	if _, e = s.chooseCompression(p, "movie", false); e == nil {
		t.Fatal("缺失色彩元数据的风险片源不应放行")
	}
	p.Compatibility.ColorTransfer = "smpte2084"
	p.Compatibility.ColorSpace = "bt2020nc"
	p.Compatibility.ColorPrimaries = "bt2020"
	p.Compatibility.PixelFormat = "yuv420p10le"
	p.BitrateKbps = 22000
	d, e = s.chooseCompression(p, "movie", false)
	if e != nil || !d.opts.CopyVideo {
		t.Fatal(d, e)
	}
	if d, e = s.chooseCompression(p, "short", false); e != nil || d.opts.CopyVideo || d.profile.PlaybackCodec != "h264" {
		t.Fatal("短视频应转成 SDR", d, e)
	}
	p.Compatibility.DolbyVision = true
	if _, e = s.chooseCompression(p, "movie", false); e == nil {
		t.Fatal("DV 未阻断")
	}
	for seconds, count := range map[float64]int{299.99: 0, 300: 2, 1799: 2, 1800: 3, 3600: 5} {
		q := sampleSchedule(seconds)
		if count == 0 && q != nil || count > 0 && (q == nil || len(q.Starts) != count) {
			t.Fatal(seconds, q)
		}
	}
	if acceptable([]float64{100, 89.99}) || acceptable([]float64{75.84, 66.22, 77.01, 82.71, 78.98}) || !acceptable([]float64{90, 96}) || acceptable(nil) {
		t.Fatal("评分边界")
	}
}

func TestHardwareCompression(t *testing.T) {
	if os.Getenv("TEST_VIDEO_HARDWARE") != "1" {
		t.Skip("设置 TEST_VIDEO_HARDWARE=1 验证真实硬件与 VMAF")
	}
	root := t.TempDir()
	src := filepath.Join(root, "sample.mp4")
	if out, e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=10", "-t", "301", "-c:v", "libx264", "-preset", "ultrafast", "-crf", "0", src).CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	service := NewTranscodeService(root)
	r, e := service.Process(context.Background(), uuid.New(), src, "movie", nil)
	if e != nil {
		t.Fatal(e)
	}
	m := r.Metadata["compression"].(map[string]any)
	q := m["samples"].(*qualitySamples)
	t.Log(m, q)
	if q == nil || len(q.Trials) == 0 || len(q.Trials[0].Scores) != 2 {
		t.Fatal("实际采样失败")
	}
	if m["mode"] == "hardware" && len(q.Final) != 2 {
		t.Fatal("没有复验")
	}
}

func TestHardwareFailureKeepsOnlyPlayableSource(t *testing.T) {
	tool, e := exec.LookPath("ffmpeg")
	if e != nil {
		t.Skip(e)
	}
	root := t.TempDir()
	id := uuid.New()
	dir := filepath.Join(root, "videos", id.String())
	if e = os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	input := filepath.Join(dir, "input.tmp")
	if out, e := exec.Command(tool, "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30", "-t", "1", "-c:v", "libx264", "-crf", "0", "-f", "mp4", input).CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	t.Setenv("REAL_FFMPEG", tool)
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	script := `#!/bin/sh
for last do :; done
case " $* " in
  *"_videotoolbox "*) echo partial > "$last"; echo "No space left on device" >&2; exit 1 ;;
esac
exec "$REAL_FFMPEG" "$@"
`
	if e = os.WriteFile(filepath.Join(root, "ffmpeg"), []byte(script), 0755); e != nil {
		t.Fatal(e)
	}
	svc := NewTranscodeService(root)
	ctx := context.Background()
	svc.Legacy = true
	if _, e = svc.Process(ctx, id, input, "movie", nil); e == nil {
		t.Fatal("强制编码失败后误报就绪")
	}
	files, e := os.ReadDir(dir)
	if e != nil || len(files) != 1 || files[0].Name() != "input.tmp" {
		t.Fatal("临时文件未清除", files, e)
	}
	svc.Legacy = false
	r, e := svc.Process(ctx, id, input, "movie", nil)
	if e != nil || r.Metadata["transcode_mode"] != "reuse" || r.Metadata["playback_codec"] != "h264" {
		t.Fatal(r, e)
	}
	a, _ := os.Stat(input)
	b, _ := os.Stat(r.TranscodedPath)
	if !os.SameFile(a, b) {
		t.Fatal("没有保留原视频")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if _, e = svc.Process(ctx, id, input, "movie", func(TranscodeProgress) { cancel() }); e == nil {
		t.Fatal("取消后发布了文件")
	}
	files, e = os.ReadDir(dir)
	if e != nil || len(files) != 3 {
		t.Fatal("取消后残留文件", files, e)
	}
}

func TestHEVCOptInAndRollback(t *testing.T) {
	svc := NewTranscodeService(t.TempDir())
	src := ffmpeg.VideoProbe{Width: 1080, Height: 1920, FPS: 60, Codec: "h264", BitrateKbps: 30000, Compatibility: ffmpeg.PlaybackCompatibilityProbe{VideoStreamFound: true, PixelFormat: "yuv420p"}}
	for _, typ := range []string{"short", "av", "drama"} {
		svc.Legacy = false
		svc.ExtraHEVC = nil
		d, e := svc.chooseCompression(src, typ, false)
		if e != nil || d.profile.PlaybackCodec != "h264" || d.plan.TargetBitrateKbps != 9000 {
			t.Fatal(typ, d, e)
		}
		svc.ExtraHEVC = map[string]bool{typ: true}
		d, e = svc.chooseCompression(src, typ, false)
		if e != nil || d.profile.PlaybackCodec != "hevc" {
			t.Fatal(typ, d, e)
		}
		svc.Legacy = true
		d, e = svc.chooseCompression(src, typ, false)
		if e != nil || d.profile.PlaybackCodec != "h264" || d.plan.TargetBitrateKbps != 4000 {
			t.Fatal(typ, d, e)
		}
	}
}

func TestProtectedHEVCStreamCopy(t *testing.T) {
	if os.Getenv("TEST_VIDEO_HARDWARE") != "1" {
		t.Skip("启用视频样本验证后运行")
	}
	for _, trc := range []string{"bt709", "smpte2084", "arib-std-b67"} {
		t.Run(trc, func(t *testing.T) {
			root := t.TempDir()
			src := filepath.Join(root, "input.mkv")
			// 直接写入码流 VUI，部分构建仅传通用容器选项会丢失传递和色域。
			vui := map[string]string{"bt709": "1:transfer=1:colormatrix=1", "smpte2084": "9:transfer=16:colormatrix=9", "arib-std-b67": "9:transfer=18:colormatrix=9"}[trc]
			if b, e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=24", "-t", "1", "-c:v", "libx265", "-preset", "ultrafast", "-pix_fmt", "yuv420p10le", "-x265-params", "colorprim="+vui, src).CombinedOutput(); e != nil {
				t.Fatal(e, string(b))
			}
			ctx := context.Background()
			r, e := NewTranscodeService(root).Process(ctx, uuid.New(), src, "movie", nil)
			if e != nil {
				t.Fatal(e)
			}
			out, e := ffmpeg.Probe(ctx, r.TranscodedPath)
			c := out.Compatibility
			if e != nil || r.Metadata["transcode_mode"] != "remux" || c.CodecTag != "hvc1" || c.ColorTransfer != trc || c.PixelFormat != "yuv420p10le" || c.HDR != (trc != "bt709") {
				t.Fatal(out, e)
			}
			hash := func(path string) string {
				raw, e := exec.Command("ffmpeg", "-v", "error", "-i", path, "-map", "0:V:0", "-f", "hash", "-").Output()
				if e != nil {
					t.Fatal(e)
				}
				return string(raw)
			}
			if hash(src) != hash(r.TranscodedPath) {
				t.Fatal("复制后帧内容发生变化")
			}

			short, e := NewTranscodeService(root).Process(ctx, uuid.New(), src, "short", nil)
			if e != nil {
				t.Fatal(e)
			}
			sdr, e := ffmpeg.Probe(ctx, short.TranscodedPath)
			cc := sdr.Compatibility
			if e != nil || sdr.Codec != "h264" || cc.HDR || cc.DolbyVision || cc.PixelFormat != "yuv420p" || cc.ColorTransfer != "bt709" || cc.ColorPrimaries != "bt709" || cc.ColorSpace != "bt709" {
				t.Fatal(sdr, e)
			}
			score, e := ffmpeg.VMAFWithReference(ctx, src, short.TranscodedPath, 0, 1, false, false, ffmpeg.SDRFilter(c))
			// 一秒短片仅验证 SDR 参考画面可评分，沿用本测试的回归下限。
			if e != nil || score < 60 {
				t.Fatal("SDR 参考画面评分", score, e)
			}
			t.Logf("%s 转 8bit SDR，VMAF %.2f", trc, score)
		})
	}
}

func TestSampleQualityFallback(t *testing.T) {
	for _, mode := range []string{"retry", "low", "unavailable", "recheck"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			id := uuid.New()
			src := filepath.Join(root, "in.mp4")
			if e := os.WriteFile(src, make([]byte, 1024), 0600); e != nil {
				t.Fatal(e)
			}
			t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("MODE", mode)
			t.Setenv("CAPTURE", filepath.Join(root, "encoded"))
			probe := `#!/bin/sh
case " $* " in
  *" -read_intervals "*) echo '{}';exit ;;
esac
echo '{"streams":[{"codec_type":"video","codec_name":"h264","avg_frame_rate":"30/1","pix_fmt":"yuv420p","width":1280,"height":720,"bit_rate":"5000000"}],"format":{"duration":"3600","format_name":"mp4","tags":{"major_brand":"isom"}}}'
`
			tool := `#!/bin/sh
for last do :; done
case " $* " in
  *" -lavfi "*)
    case "$MODE:$*" in
      unavailable:*) exit 1 ;;
      low:*|recheck:*transcode-*.mp4*) score=89.99 ;;
      *) score=93 ;;
    esac
    case "$MODE:$*" in
      retry:*sample.mp4*) read -r k < "$CAPTURE.rate"; if [ "$k" = "650k" ]; then score=88; fi ;;
      recheck:*sample.mp4*) score=94 ;;
    esac
    echo "VMAF score: $score" ;;
  *" -xerror "*) printf '\n0,video\n' ;;
  *"_videotoolbox "*)
    case "$last" in *.sample.mp4) ;; *) echo encode >> "$CAPTURE" ;; esac
    while [ "$1" != "-b:v" ]; do shift; done
    echo "$2" > "$last"; echo "$2" > "$CAPTURE.rate" ;;
  *) echo jpg > "$last" ;;
esac
`

			for name, body := range map[string]string{"ffprobe": probe, "ffmpeg": tool} {
				if e := os.WriteFile(filepath.Join(root, name), []byte(body), 0755); e != nil {
					t.Fatal(e)
				}
			}
			r, e := NewTranscodeService(root).Process(context.Background(), id, src, "short", nil)
			if e != nil {
				t.Fatal(e)
			}
			q := r.Metadata["compression"].(map[string]any)["samples"].(*qualitySamples)
			runs, _ := os.ReadFile(os.Getenv("CAPTURE"))
			if mode == "retry" {
				if len(q.Trials) != 2 || len(q.Final) != 5 || string(runs) != "encode\n" {
					t.Fatal(q, string(runs))
				}
			} else if r.Metadata["transcode_mode"] != "reuse" || len(q.Final) != 0 || mode == "recheck" && (len(q.Rejected) != 1 || string(runs) != "encode\n") || mode != "recheck" && len(runs) > 0 {
				t.Fatal(q, string(runs), r.Metadata)
			}
			files, e := os.ReadDir(filepath.Dir(r.TranscodedPath))
			if e != nil || len(files) != 2 {
				t.Fatal(files, e)
			}
			if mode == "retry" {
				return
			}
			// 模拟已有 1 小时主文件，仅申请稀疏文件空间。失败不能重封装或换路径。
			if e = os.Truncate(r.TranscodedPath, 2250000000); e != nil {
				t.Fatal(e)
			}
			st, e := os.Stat(r.TranscodedPath)
			if e != nil {
				t.Fatal(e)
			}
			v := models.Video{ID: id, Type: "short", Status: "ready", TranscodedPath: r.TranscodedPath}
			svc := NewTranscodeService(root)
			estimate, e := svc.PreviewStorage(context.Background(), v)
			if e != nil {
				t.Fatal(e)
			}
			kept, e := svc.OptimizeStorage(context.Background(), v, estimate, nil)
			if e != nil || kept.TranscodedPath != v.TranscodedPath || kept.Metadata["compression"].(map[string]any)["mode"] != "reuse" {
				t.Fatal(kept, e)
			}
			v.Metadata, e = json.Marshal(kept.Metadata)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = svc.PreviewStorage(context.Background(), v); (e == nil) != (mode == "unavailable") {
				t.Fatalf("只应允许暂时无法评分的任务再次预估 %s %v", mode, e)
			}
			after, e := os.Stat(kept.TranscodedPath)
			if e != nil || !os.SameFile(st, after) || st.Size() != after.Size() {
				t.Fatal(e, after)
			}
			files, e = os.ReadDir(filepath.Dir(v.TranscodedPath))
			if e != nil || len(files) != 2 {
				t.Fatal(files, e)
			}

		})
	}
}

func TestPortraitMP4WithCover(t *testing.T) {
	if _, e := exec.LookPath("ffmpeg"); e != nil {
		t.Skip(e)
	}
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if b, e := exec.Command("ffmpeg", append([]string{"-v", "error"}, args...)...).CombinedOutput(); e != nil {
			t.Fatal(e, string(b))
		}
	}
	src, rotated, covered, cover := filepath.Join(root, "input.mp4"), filepath.Join(root, "rotated.mp4"), filepath.Join(root, "covered.mp4"), filepath.Join(root, "cover.jpg")
	run("-f", "lavfi", "-i", "color=size=320x180:rate=24", "-t", "1", "-c:v", "libx264", src)
	run("-display_rotation", "90", "-i", src, "-c", "copy", rotated)
	run("-f", "lavfi", "-i", "color=size=64x64", "-frames:v", "1", cover)
	run("-i", rotated, "-i", cover, "-map", "0:V:0", "-map", "1:v:0", "-c", "copy", "-disposition:v:1", "attached_pic", covered)
	for _, path := range []string{rotated, covered} {
		r, e := NewTranscodeService(root).Process(context.Background(), uuid.New(), path, "short", nil)
		if e != nil {
			t.Fatal(e)
		}
		if r.Width != 180 || r.Height != 320 {
			t.Fatalf("显示尺寸错误 %dx%d", r.Width, r.Height)
		}
		if path == covered && r.Metadata["transcode_mode"] != "remux" {
			t.Fatal("未移除封面流")
		}
	}
}

func TestMain10SDRPlaybackPolicy(t *testing.T) {
	svc := NewTranscodeService(t.TempDir())
	src := ffmpeg.VideoProbe{Codec: "hevc", Width: 1920, Height: 1080, Duration: 2554.112, FPS: 29.97, BitrateKbps: 2074, Format: "mov,mp4,m4a,3gp,3g2,mj2", MajorBrand: "mp42", VideoTracks: 1, AudioTrackCount: 1, AudioCodec: "aac", AudioChannels: 2, AudioKbps: 72,
		Compatibility: ffmpeg.PlaybackCompatibilityProbe{VideoStreamFound: true, Profile: "Main 10", CodecTag: "hvc1", PixelFormat: "yuv420p10le", ColorPrimaries: "bt709", ColorTransfer: "bt709", ColorSpace: "bt709"}}
	d, err := svc.chooseCompression(src, "short", false)
	if err != nil || d.opts.CopyVideo || !d.opts.CopyAudio || d.profile.PlaybackCodec != "h264" || d.opts.VideoBitrateKbps != 1600 || d.retryLimit > 1850 {
		t.Fatal(d, err)
	}
	svc.Legacy = true
	if _, err = svc.chooseCompression(src, "short", false); err == nil || !strings.Contains(err.Error(), "HEVC 10bit SDR") {
		t.Fatal("旧策略仍应拒绝降位深", err)
	}
	svc.Legacy = false
	src.Width, src.Height, src.Duration, src.BitrateKbps, src.AudioKbps = 1280, 720, 4911.46, 1997, 125
	d, err = svc.chooseCompression(src, "short", false)
	if err != nil || d.opts.CopyVideo || d.opts.VideoBitrateKbps != 650 || d.retryLimit != 1100 {
		t.Fatal("81 分钟片源未进入节省空间策略", d, err)
	}
	src.Compatibility.ColorTransfer = "smpte2084"
	src.Compatibility.HDR = true
	src.Compatibility.ColorSpace, src.Compatibility.ColorPrimaries = "bt2020nc", "bt2020"
	src.Compatibility.DolbyVision = true
	src.Compatibility.DolbyVisionProfile, src.Compatibility.DolbyVisionCompatID = 8, 1
	d, err = svc.chooseCompression(src, "short", false)
	if err != nil || d.opts.CopyVideo || d.profile.PlaybackCodec != "h264" {
		t.Fatal("杜比视界短视频应转为 SDR", d, err)
	}
	if _, err = svc.chooseCompression(src, "av", false); err == nil {
		t.Fatal("其他分类不应解除限制")
	}
}

func TestShortSDRStorageAndValidation(t *testing.T) {
	svc := NewTranscodeService(t.TempDir())
	p := longSource()
	p.VideoTracks, p.AudioStreamIndex, p.Codec = 1, new(int), "hevc"
	p.Compatibility = ffmpeg.PlaybackCompatibilityProbe{VideoStreamFound: true, HDR: true, DolbyVision: true, DolbyVisionProfile: 8, DolbyVisionCompatID: 1, PixelFormat: "yuv420p10le", ColorTransfer: "smpte2084", ColorPrimaries: "bt2020", ColorSpace: "bt2020nc"}
	estimate, err := svc.storageEstimate(p, "short", 1838400000)
	if err != nil || !estimate.ConvertsSDR || estimate.Codec != "h264" {
		t.Fatal(estimate, err)
	}
	if _, err = svc.storageEstimate(p, "movie", 1838400000); err == nil {
		t.Fatal("不应修改电影 HDR")
	}
	opts := ffmpeg.TranscodeOptions{SDRFilter: ffmpeg.SDRFilter(p.Compatibility)}
	out := p
	out.Compatibility = ffmpeg.PlaybackCompatibilityProbe{PixelFormat: "yuv420p", ColorTransfer: "bt709", ColorSpace: "bt709", ColorPrimaries: "bt709"}
	if e := validatePlayback(p, out, opts); e != nil {
		t.Fatal(e)
	}
	if validatePlayback(p, out, ffmpeg.TranscodeOptions{}) == nil {
		t.Fatal("未声明 SDR 转换不能丢弃 HDR")
	}
	for _, bad := range []func(*ffmpeg.VideoProbe){
		func(o *ffmpeg.VideoProbe) { o.Compatibility.DolbyVision = true },
		func(o *ffmpeg.VideoProbe) { o.Compatibility.ColorSpace = "bt2020nc" },
		func(o *ffmpeg.VideoProbe) { o.Compatibility.ColorTransfer = "smpte2084" },
		func(o *ffmpeg.VideoProbe) { o.Compatibility.PixelFormat = "yuv420p10le" },
		func(o *ffmpeg.VideoProbe) { o.AudioTrackCount = 0 },
	} {
		q := out
		bad(&q)
		if validatePlayback(p, q, opts) == nil {
			t.Fatal(q)
		}
	}
}

func TestRequiredPlaybackFallback(t *testing.T) {
	for _, mode := range []string{"low", "recheck", "unavailable", "broken", "pass"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			src := filepath.Join(root, "original.mp4")
			id := uuid.New()
			t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("MODE", mode)
			t.Setenv("LOG", filepath.Join(root, "rates"))
			if err := os.WriteFile(src, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			tools := map[string]string{
				"ffprobe": `#!/bin/sh
case " $* " in *" -read_intervals "*) echo '{}';exit ;; esac
case "$*" in
 *original.mp4*) codec=hevc; fmt=yuv420p10le ;;
 *) codec=h264; fmt=yuv420p ;;
esac
echo '{"streams":[{"codec_type":"video","codec_name":"'$codec'","avg_frame_rate":"30/1","pix_fmt":"'$fmt'","width":1920,"height":1080,"bit_rate":"4361187","color_transfer":"bt709","color_space":"bt709","color_primaries":"bt709"},{"codec_type":"audio","codec_name":"aac","channels":2,"bit_rate":"54702"}],"format":{"duration":"3575.25","format_name":"mp4"}}'
`,
				"ffmpeg": `#!/bin/sh
for last do :; done
case " $* " in
  *" -lavfi "*)
    score=78
    case "$MODE:$*" in
      unavailable:*) exit 1 ;;
      pass:*|recheck:*sample.mp4*) score=95 ;;
    esac
    echo "VMAF score: $score" ;;
  *" -xerror "*)
    if [ "$MODE" = broken ]; then echo "Invalid data found when processing input" >&2; exit 183; fi
    printf '\n0,video\n1,audio\n' ;;
  *"_videotoolbox "*)
    case "$*" in *"out_transfer=bt709"*) ;; *) exit 2 ;; esac
    while [ "$#" -gt 0 ] && [ "$1" != "-b:v" ]; do shift; done
    echo "$2" > "$last"
    case "$last" in *.sample.mp4) ;; *) echo "$2" >> "$LOG" ;; esac ;;
  *) echo jpg > "$last" ;;
esac
`}
			for name, script := range tools {
				if err := os.WriteFile(filepath.Join(root, name), []byte(script), 0755); err != nil {
					t.Fatal(err)
				}
			}
			r, err := NewTranscodeService(root).Process(context.Background(), id, src, "short", nil)
			if in, _ := os.ReadFile(src); string(in) != "original" {
				t.Fatal("准备阶段不能清理原文件")
			}
			files, _ := os.ReadDir(filepath.Join(root, "videos", id.String()))
			if mode == "broken" {
				if err == nil || !strings.Contains(err.Error(), "解码失败") || strings.Contains(err.Error(), "重新上传") || len(files) != 0 {
					t.Fatal("成片解码失败不可发布，也不能据此判定原件损坏", err, files)
				}
				return
			}
			if err != nil || len(files) != 2 {
				t.Fatal(err, files)
			}
			want := "2550k\n"
			if mode == "pass" || mode == "recheck" {
				want = "1600k\n"
			}
			rates, _ := os.ReadFile(os.Getenv("LOG"))
			m := r.Metadata["compression"].(map[string]any)
			q := m["samples"].(*qualitySamples)
			if string(rates) != want || m["mode"] != "compatibility" || m["codec"] != "h264" || m["playback_fallback"] != (mode != "pass") {
				t.Fatal(string(rates), m)
			}
			if (mode == "low" || mode == "recheck") && (len(q.Final) != 3 || acceptable(q.Final)) {
				t.Fatal("兼容版真实分数应保留", q)
			}
			if mode == "low" && (len(q.Trials) != 1 || q.Trials[0].Rate != 1600) {
				t.Fatal("必要转换到达上限时不再重复试压", q)
			}
		})
	}
}

func TestPlaybackRejectsShortenedVideoTrack(t *testing.T) {
	src := ffmpeg.VideoProbe{Width: 1920, Height: 1080, Duration: 4592.661333, VideoDuration: 4591.653733, AudioDuration: 4592.661333, AudioTrackCount: 1, AudioCodec: "aac", AudioChannels: 2}
	out := src
	out.VideoDuration -= 0.04
	if err := validatePlayback(src, out, ffmpeg.TranscodeOptions{}); err != nil {
		t.Fatal(err)
	}
	out.VideoDuration -= 8
	if err := validatePlayback(src, out, ffmpeg.TranscodeOptions{}); err == nil {
		t.Fatal("音频完整不能掩盖视频提前中断")
	}
}

func requireFFmpegTools(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(err)
		}
	}
}

func TestVariableFrameRateRemux(t *testing.T) {
	requireFFmpegTools(t)
	root := t.TempDir()
	src := filepath.Join(root, "variable.mkv")
	// 前两秒 30 fps，后两秒 10 fps。MKV 仍报告 30 fps，转封装后 MP4 按整片计算。
	if data, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=320x240:rate=30:duration=4",
		"-vf", "select='lt(t,2)+not(mod(n,3))'", "-fps_mode", "passthrough", "-c:v", "libx264", src).CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	result, err := NewTranscodeService(root).Process(context.Background(), uuid.New(), src, "short", nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Metadata["transcode_mode"] != "remux" {
		t.Fatalf("未走转封装路径：%v", result.Metadata)
	}
}

func TestPlaybackAVIEmptySlots(t *testing.T) {
	requireFFmpegTools(t)
	ctx := context.Background()
	dir := t.TempDir()
	input, dst := filepath.Join(dir, "sparse.avi"), filepath.Join(dir, "out.mp4")
	// 每五个时间位置空一个，AVI 写入 100 个索引项，但只有 80 个实际画面。
	if data, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=25:duration=4",
		"-vf", "select='not(eq(mod(n,5),1))'", "-fps_mode", "passthrough", "-c:v", "mpeg4", "-bf", "0", input).CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	if data, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-i", input,
		"-fps_mode", "vfr", "-enc_time_base", "demux", "-c:v", "libx264", dst).CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	src, err := ffmpeg.Probe(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	out, err := ffmpeg.Probe(ctx, dst)
	if err != nil {
		t.Fatal(err)
	}
	if src.VideoFrames != 100 || out.VideoFrames != 80 || !frameRateChanged(src.FPS, out.FPS) {
		t.Fatalf("未构造出带空索引项的 AVI，输入 %+v，输出 %+v", src, out)
	}
	validate := func() error { return validatePlaybackFile(ctx, input, dst, src, out, ffmpeg.TranscodeOptions{}) }
	if err := validate(); err != nil {
		t.Fatal(err)
	}
	for _, frames := range []int64{79, 81} {
		out.VideoFrames = frames
		if validate() == nil {
			t.Fatalf("实际应为 80 帧，放过了 %d 帧", frames)
		}
	}
	out.VideoFrames = 80
	src.VideoFrames++
	if validate() == nil {
		t.Fatal("末包未到达声明终点时不能按空索引项放行")
	}
}

func TestPlaybackEditedMP4(t *testing.T) {
	requireFFmpegTools(t)
	ctx := context.Background()
	dir := t.TempDir()
	base, input, dst := filepath.Join(dir, "base.mp4"), filepath.Join(dir, "edited.mp4"), filepath.Join(dir, "out.mp4")
	run := func(args ...string) {
		t.Helper()
		if data, err := exec.CommandContext(ctx, "ffmpeg", append([]string{"-v", "error"}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(data))
		}
	}
	// 前 9 帧以半速播放。非关键帧处剪切会把这 9 帧留在索引中，供解码器预读。
	run("-f", "lavfi", "-i", "testsrc2=size=160x90:rate=24:duration=4.75", "-vf", "setpts=PTS+min(N\\,9)",
		"-fps_mode", "vfr", "-c:v", "libx264", "-bf", "0", "-g", "120", base)
	run("-ss", "0.75", "-i", base, "-c", "copy", input)
	run("-i", input, "-fps_mode", "vfr", "-enc_time_base", "demux", "-c:v", "libx264", dst)
	src, err := ffmpeg.Probe(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	out, err := ffmpeg.Probe(ctx, dst)
	if err != nil {
		t.Fatal(err)
	}
	if src.VideoFrames != 114 || out.VideoFrames != 105 || !frameRateChanged(src.FPS, out.FPS) {
		t.Fatalf("样片未触发剪辑复核，输入 %+v，输出 %+v", src, out)
	}
	validate := func(q ffmpeg.VideoProbe) error {
		return validatePlaybackFile(ctx, input, dst, src, q, ffmpeg.TranscodeOptions{})
	}
	if err := validate(out); err != nil {
		t.Fatal(err)
	}
	// 只依赖包和解码证据，不依赖容器白名单。转封装也可能去掉预读包。
	format := src.Format
	src.Format = "unknown"
	if err := validatePlaybackFile(ctx, input, dst, src, out, ffmpeg.TranscodeOptions{CopyVideo: true}); err != nil {
		t.Errorf("未按可见画面复核剪辑，%v", err)
	}
	src.Format = format
	if visible, err := ffmpeg.VerifyDisplayTimeline(ctx, dst, input, out, src); err != nil || visible != out.VideoFrames {
		t.Fatalf("成片含预读包时应按实际画面计数，得到 %d，%v", visible, err)
	}
	// 帧数、首尾和总时长都相同，仅中间一段画面推迟 20 毫秒。
	shifted := filepath.Join(dir, "shifted.mp4")
	run("-i", input, "-vf", `setpts=PTS+if(between(N\,20\,40)\,0.020/TB\,0)`, "-fps_mode", "vfr", "-enc_time_base", "demux", "-c:v", "libx264", shifted)
	changed, err := ffmpeg.Probe(ctx, shifted)
	if err != nil || changed.VideoFrames != out.VideoFrames || changed.VideoDuration != out.VideoDuration {
		t.Fatalf("构造时间轴错位样片失败，%+v %v", changed, err)
	}
	err = validatePlaybackFile(ctx, input, shifted, src, changed, ffmpeg.TranscodeOptions{})
	if _, ok := err.(PlaybackValidationError); !ok {
		t.Errorf("中间画面错位应明确判定为成片校验失败，%v", err)
	}
	for _, frames := range []int64{104, 106} {
		bad := out
		bad.VideoFrames = frames
		if validate(bad) == nil {
			t.Fatalf("剪辑后实际应为 105 帧，放过了 %d 帧", frames)
		}
	}
	out.VideoDuration -= 0.6
	if validate(out) == nil {
		t.Fatal("剪辑信息不能掩盖短片变速")
	}
}

func TestPlaybackFrameRateVerification(t *testing.T) {
	src := ffmpeg.VideoProbe{Width: 320, Height: 240, Duration: 4, VideoDuration: 4, FPS: 30, VideoFrames: 80}
	for _, tc := range []struct {
		name     string
		frames   int64
		duration float64
		wantErr  bool
	}{
		{"标称帧率不同", 80, 4, false},
		{"丢帧", 60, 4, true},
		{"补帧", 100, 4, true},
		{"短片变速", 80, 3.5, true},
		{"无法复核帧数", 0, 4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := src
			out.FPS, out.VideoFrames, out.VideoDuration = 20, tc.frames, tc.duration
			err := validatePlaybackFile(context.Background(), "", "", src, out, ffmpeg.TranscodeOptions{})
			if (err != nil) != tc.wantErr || err != nil && (!strings.Contains(err.Error(), "30.000") || !strings.Contains(err.Error(), "20.000")) {
				t.Fatalf("帧率复核结果异常：%v", err)
			}
		})
	}
	// 正常帧率波动无需读取文件。
	src.VideoFrames = 0
	out := src
	out.FPS = 29.97
	if err := validatePlaybackFile(context.Background(), "", "", src, out, ffmpeg.TranscodeOptions{}); err != nil {
		t.Fatal(err)
	}
}

func TestPlaybackFrameCropping(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	const probe = `#!/bin/sh
for field in crop_left crop_right crop_top crop_bottom; do
  case "$*" in *"$field"*) ;; *) exit 1 ;; esac
done
echo '{"streams":[{"codec_type":"video","codec_name":"hevc","width":1920,"height":1440,
"side_data_list":[{"side_data_type":"Frame Cropping","crop_left":88,"crop_right":88,"crop_top":66,"crop_bottom":66},
{"side_data_type":"Display Matrix","rotation":-90}]}],"format":{"duration":"2.95"}}'
`
	if err := os.WriteFile(filepath.Join(root, "ffprobe"), []byte(probe), 0755); err != nil {
		t.Fatal(err)
	}
	src, err := ffmpeg.Probe(context.Background(), "input.mov")
	if err != nil {
		t.Fatal(err)
	}
	d, err := NewTranscodeService(root).chooseCompression(src, "short", false)
	if err != nil {
		t.Fatal(err)
	}
	out := ffmpeg.VideoProbe{Width: 1308, Height: 1744, Duration: 2.95}
	if err := validatePlayback(src, out, d.opts); err != nil {
		t.Fatal(err)
	}
	if src.Width != 1920 || src.Height != 1440 || d.opts.SourceWidth != 1308 || d.opts.SourceHeight != 1744 {
		t.Fatalf("原始尺寸与转码显示尺寸不符，源 %dx%d，转码 %dx%d", src.Width, src.Height, d.opts.SourceWidth, d.opts.SourceHeight)
	}
	if d.plan.ResolutionTier != resolutionTier1080 {
		t.Fatalf("裁剪后分辨率分档错误 %s", d.plan.ResolutionTier)
	}
	// 转封装保留裁剪与旋转标记，入库尺寸应与重编码一致。
	_, w, h, _ := resolveProbeFields(src, nil, d.plan)
	if w != out.Width || h != out.Height {
		t.Fatalf("入库尺寸错误 %dx%d", w, h)
	}
	uncropped := ffmpeg.VideoProbe{Width: 1440, Height: 1920, Duration: 2.95}
	if validatePlayback(uncropped, out, d.opts) == nil || validatePlayback(src, uncropped, d.opts) == nil {
		t.Fatal("不能放过无裁剪标记的等比缩小或丢失裁剪的输出")
	}
}

func TestPlaybackRechecksUnderreportedMP4Duration(t *testing.T) {
	requireFFmpegTools(t)
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "fragmented.mp4")
	if data, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=size=160x90:rate=25:duration=5", "-c:v", "libx264", "-movflags", "+empty_moov+frag_keyframe", path).CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	actual, err := ffmpeg.Probe(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	src := actual
	src.Duration, src.VideoDuration, src.VideoFrames = 3, 3, 0
	if err := validatePlaybackFile(ctx, path, "", src, actual, ffmpeg.TranscodeOptions{}); err != nil {
		t.Errorf("可从源包验证的尾段不应被拒绝 %v", err)
	}
	for _, duration := range []float64{1, 8} {
		out := actual
		out.Duration, out.VideoDuration = duration, duration
		if err := validatePlaybackFile(ctx, path, "", src, out, ffmpeg.TranscodeOptions{}); err == nil {
			t.Fatalf("放过时长异常的成片 %v", duration)
		}
	}
}

func TestRemuxTransportStreamContinuityGaps(t *testing.T) {
	requireFFmpegTools(t)
	root := t.TempDir()
	path := filepath.Join(root, "video.ts")
	// 仅打断 TS 计数器，保留所有视频负载，模拟拼接时错误标记的完整帧。
	data, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=10:duration=1.6", "-c:v", "libx264", "-bf", "0", "-streamid", "0:256", "-f", "mpegts", "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	frames := 0
	for i := 0; i+188 <= len(data); i += 188 {
		if data[i+1]&31 != 1 || data[i+2] != 0 {
			continue
		}
		if data[i+1]&64 != 0 {
			frames++
		}
		data[i+3] = data[i+3]&0xf0 | (data[i+3]+byte((frames-1)/3))&15
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	result, err := NewTranscodeService(root).Process(ctx, uuid.New(), path, "short", nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := ffmpeg.Probe(ctx, result.TranscodedPath)
	if err != nil || out.VideoFrames != 16 {
		t.Fatalf("拼接处出现丢帧，输出 %d 帧，%v", out.VideoFrames, err)
	}
}

func TestCorruptReusedMP4(t *testing.T) {
	requireFFmpegTools(t)
	root := t.TempDir()
	src := filepath.Join(root, "source.mp4")
	id := uuid.New()
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=30:duration=9.4",
		"-c:v", "libx264", "-g", "30", "-movflags", "+faststart", src).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	// 用非零乱码破坏媒体数据，验证全零抽查之外的损坏仍会在 4.70 秒处被严格解码拦截。
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.Index(data, []byte("mdat")) + 4
	if start < 4 {
		t.Fatal("缺少媒体数据")
	}
	for i := start + (len(data)-start)/3; i < len(data); i++ {
		data[i] = 0xff
	}
	if err := os.WriteFile(src, data, 0600); err != nil {
		t.Fatal(err)
	}
	_, err = NewTranscodeService(root).Process(context.Background(), id, src, "short", nil)
	if err == nil || !strings.Contains(err.Error(), "4.70") || !strings.Contains(err.Error(), "源文件") || !strings.Contains(err.Error(), "重新上传") {
		t.Fatalf("未提示原件解码失败及修复办法，%v", err)
	}
	if got, err := os.ReadFile(src); err != nil || !bytes.Equal(got, data) {
		t.Fatal("原件应保持不变", err)
	}
	if files, err := os.ReadDir(filepath.Join(root, "videos", id.String())); err != nil || len(files) != 0 {
		t.Fatal("不得发布残片", files, err)
	}
}
