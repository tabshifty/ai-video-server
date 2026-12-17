package services

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"video-server/pkg/ffmpeg"
)

func longSource() ffmpeg.VideoProbe {
	return ffmpeg.VideoProbe{Width: 1920, Height: 1080, Duration: 2400, FPS: 30, Codec: "h264", BitrateKbps: 6000, AudioTrackCount: 1, AudioKbps: 128, AudioCodec: "aac", AudioChannels: 2, Compatibility: ffmpeg.PlaybackCompatibilityProbe{VideoStreamFound: true, PixelFormat: "yuv420p"}}
}

func TestLongVideoDecision(t *testing.T) {
	s := NewTranscodeService(t.TempDir())
	p := longSource()
	for _, tc := range []struct {
		seconds float64
		typ     string
		target  int
	}{
		{299.99, "movie", 2500}, {300, "movie", 1500}, {1799.9, "movie", 1500}, {1800, "movie", 1200}, {3599.9, "movie", 1200}, {3600, "movie", 1000},
		{1800, "short", 1600}, {3600, "av", 1350}, {3600, "drama", 1350},
	} {
		p.Duration = tc.seconds
		d, e := s.chooseCompression(p, tc.typ, false)
		if e != nil || d.opts.CopyVideo || d.opts.VideoBitrateKbps != tc.target {
			t.Errorf("%s %.2fs 期望 %d 实际 %d, %v", tc.typ, p.Duration, tc.target, d.opts.VideoBitrateKbps, e)
		}
	}
	p.Width, p.Height = 1080, 1920
	s.ExtraHEVC = map[string]bool{"short": true}
	d, e := s.chooseCompression(p, "short", false)
	if e != nil || d.opts.VideoBitrateKbps != 1000 {
		t.Fatal(d, e)
	}
	d, e = s.chooseCompression(p, "short", true)
	if e != nil || !d.opts.CopyVideo {
		t.Fatal("普通重转码应继续保留唯一主文件", e)
	}
	p.BitrateKbps = 1100
	d, e = s.chooseCompression(p, "short", false)
	if e != nil || !d.opts.CopyVideo {
		t.Fatal("可节省不足一成", e)
	}
}

func TestLongVideoTrialBudgets(t *testing.T) {
	s := NewTranscodeService(t.TempDir())
	p := longSource()
	for _, tt := range []struct {
		duration float64
		rates    []int
	}{
		{300, []int{1500, 2500}}, {1800, []int{1200, 2000}}, {3600, []int{1000, 1800}},
	} {
		p.Duration = tt.duration
		d, e := s.chooseCompression(p, "movie", false)
		if e != nil || !slices.Equal(tt.rates, d.trialRates) {
			t.Fatal(d, e)
		}
	}
	p.BitrateKbps = 1800
	d, _ := s.chooseCompression(p, "movie", false)
	if !slices.Equal(d.trialRates, []int{1000, 1600}) {
		t.Fatal(d.trialRates)
	}
	p.FPS = 60
	p.BitrateKbps = 28000
	d, _ = s.chooseCompression(p, "movie", false)
	if len(d.trialRates) != 2 || d.trialRates[0] < 1800 || d.trialRates[1] < 4000 {
		t.Fatal(d.trialRates)
	}
	s.Legacy = true
	d, _ = s.chooseCompression(p, "movie", false)
	if len(d.trialRates) != 0 || d.opts.VideoBitrateKbps != 5000 {
		t.Fatal(d)
	}
}

func TestStorageEstimate(t *testing.T) {
	svc := NewTranscodeService(t.TempDir())
	p := longSource()
	p.VideoTracks = 1
	p.AudioStreamIndex = new(int)
	size := int64(1838400000)
	preview, e := svc.storageEstimate(p, "movie", size)
	if e != nil || preview.Codec != "hevc" || preview.InputBytes != size || preview.MinSaving != 1050000000 || preview.MaxSaving != 1440000000 {
		t.Fatal(preview, e)
	}
	for _, change := range []func(*ffmpeg.VideoProbe){
		func(q *ffmpeg.VideoProbe) { q.Duration = 1799 },
		func(q *ffmpeg.VideoProbe) { q.AudioTrackCount = 2 },
		func(q *ffmpeg.VideoProbe) { q.Compatibility.PixelFormat = "yuv420p10le" },
		func(q *ffmpeg.VideoProbe) { q.Codec = "vp9" },
		func(q *ffmpeg.VideoProbe) { q.BitrateKbps = 1000 },
	} {
		q := p
		change(&q)
		if _, e = svc.storageEstimate(q, "movie", size); e == nil {
			t.Fatal("不应允许替换", q)
		}
	}
}

// 以半小时合成片的 1080p 试压验证选档和回退，不在日常单测生成大文件。
func TestLongVideoHardwareSamples(t *testing.T) {
	if os.Getenv("TEST_LONG_VIDEO_SAMPLES") != "1" {
		t.Skip("按需启用 1080p 长片硬编试压")
	}
	root := t.TempDir()
	seed, src := filepath.Join(root, "seed.mp4"), filepath.Join(root, "input.mp4")
	run := func(args ...string) {
		t.Helper()
		if b, e := exec.Command("ffmpeg", append([]string{"-v", "error"}, args...)...).CombinedOutput(); e != nil {
			t.Fatal(e, string(b))
		}
	}
	run("-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=30", "-t", "10", "-c:v", "libx264", "-preset", "veryfast", "-b:v", "5500k", "-g", "30", seed)
	run("-stream_loop", "179", "-i", seed, "-c", "copy", src)
	ctx := context.Background()
	p, e := ffmpeg.Probe(ctx, src)
	if e != nil || p.Duration != 1800 {
		t.Fatal(p, e)
	}
	svc := NewTranscodeService(root)
	d, e := svc.chooseCompression(p, "movie", false)
	if e != nil || len(d.trialRates) != 2 {
		t.Fatal(d, e)
	}
	if e = d.sample(ctx, src, filepath.Join(root, "candidate"), p); e != nil {
		t.Fatal(e)
	}
	q := d.samples
	t.Logf("输入 %d kbps，试压 %+v，结果 %s", p.BitrateKbps, q, d.reason)
	if len(q.Trials) == 0 || len(q.Trials) > 2 || len(q.Starts) != 3 || q.Trials[0].Rate != 1200 ||
		len(q.Trials) == 2 && q.Trials[1].Rate != d.retryRate(q.Trials[0].Scores) || d.opts.CopyVideo == acceptable(q.Trials[len(q.Trials)-1].Scores) {
		t.Fatal(q, d)
	}
}

func TestAdaptiveLongVideoRetry(t *testing.T) {
	s := NewTranscodeService(t.TempDir())
	p := longSource()
	d, _ := s.chooseCompression(p, "movie", false)
	if d.retryRate([]float64{92, 88}) != 2000 || d.retryRate([]float64{95, 87.99}) != 2500 {
		t.Fatal(d)
	}
	p.BitrateKbps = 2510
	d, _ = s.chooseCompression(p, "movie", false)
	if r := d.retryRate([]float64{78}); r != 2200 {
		t.Fatal(r)
	}
}

func TestCompatibilityRateLimit(t *testing.T) {
	svc := NewTranscodeService(t.TempDir())
	for _, tc := range []struct {
		duration, fps float64
		source, limit int
	}{
		{3575, 30, 4361, 2550},
		{3575, 60, 12000, 2550},
		{3600, 30, 12000, 2300},
		{1800, 30, 2000, 1750},
		{1800, 30, 1200, 1050},
		{1800, 30, 0, 2550},
		{60, 60, 20000, 3200},
	} {
		p := longSource()
		p.Codec, p.Duration, p.FPS, p.BitrateKbps = "hevc", tc.duration, tc.fps, tc.source
		d, e := svc.chooseCompression(p, "short", false)
		if e != nil || d.compatible || d.opts.VideoBitrateKbps <= 0 || d.opts.VideoBitrateKbps > tc.limit {
			t.Errorf("%+v 兼容档目标 %d, %v", tc, d.opts.VideoBitrateKbps, e)
			continue
		}
		if tc.duration >= 300 && (d.retryLimit != tc.limit || d.trialRates[len(d.trialRates)-1] != tc.limit || d.retryRate([]float64{50}) != tc.limit) {
			t.Errorf("%+v 试压 %v 上限 %d", tc, d.trialRates, d.retryLimit)
		}
	}
}
