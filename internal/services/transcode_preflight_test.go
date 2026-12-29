package services

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"video-server/pkg/ffmpeg"
)

func TestEmptyAVIPreflight(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("需要 FFmpeg")
	}
	root := t.TempDir()
	path := filepath.Join(root, "empty.avi")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x90:duration=1", "-c:v", "mpeg4", path).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pos := bytes.Index(data, []byte("movi"))
	if pos < 0 || os.Truncate(path, int64(pos+4)) != nil {
		t.Fatal("未构造出仅含文件头的 AVI")
	}
	_, err = NewTranscodeService(root).Prepare(context.Background(), uuid.New(), path, "short", false, nil)
	if !errors.Is(err, ffmpeg.ErrMissingVideoData) {
		t.Fatal("没有提前识别空 AVI", err)
	}
}

func TestRequiredSingleRate(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	p := ffmpeg.VideoProbe{Duration: 600, Width: 1280, Height: 720, FPS: 60, Codec: "hevc", BitrateKbps: 3600}
	d, err := NewTranscodeService(dir).chooseCompression(p, "short", false)
	if err != nil || d.compatible || len(d.trialRates) != 1 {
		t.Fatal(d, err)
	}
	if err = d.sample(context.Background(), "unused", filepath.Join(dir, "trial"), p); err != nil || len(d.samples.Trials) != 0 || d.playbackFallback || d.opts.VideoBitrateKbps != d.retryLimit || len(d.samples.Starts) != 2 || strings.Contains(d.reason, "失败") {
		t.Fatal(d, err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}
