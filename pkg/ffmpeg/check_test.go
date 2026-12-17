package ffmpeg

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckSegmentsAudioTail(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(err)
		}
	}
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "tail.mp4")
	data, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=30:duration=4", "-f", "lavfi", "-i", "sine=frequency=440:duration=5.01", "-c:v", "libx264", "-c:a", "aac", path).CombinedOutput()
	if err != nil {
		t.Fatal(err, string(data))
	}
	p, err := Probe(ctx, path)
	if err != nil || p.Duration-p.VideoDuration < 1 {
		t.Fatal(p, err)
	}
	if err = CheckSegments(ctx, path, p); err != nil {
		t.Errorf("音轨多出的尾声不应导致整片失败: %v", err)
	}
	// 声明视频应延续至音频末尾，实际没有帧时仍须阻止发布。
	p.VideoDuration = p.Duration
	if err = CheckSegments(ctx, path, p); err == nil || !strings.Contains(err.Error(), "没有视频帧") {
		t.Fatalf("未识别空尾段: %v", err)
	}
}

func TestVideoCheckPoints(t *testing.T) {
	p, err := parseProbeOutput([]byte(`{"streams":[{"codec_type":"video","disposition":{"attached_pic":1},"duration":"1"},{"codec_type":"video","start_time":"10.012","duration":"4591.653733","codec_name":"hevc"}],"format":{"start_time":"10","duration":"4592.661333"}}`))
	if err != nil {
		t.Fatal(err)
	}
	points := videoCheckPoints(p)
	if len(points) != 3 || points[0] < 0.0119 || points[0] > 0.0121 || points[2] < 4590.6657 || points[2] > 4590.6658 {
		t.Fatal(points)
	}
	if pts := videoCheckPoints(VideoProbe{Duration: 10}); len(pts) != 3 || pts[1] != 5 || pts[2] != 9 {
		t.Fatal(pts)
	}
	if pts := videoCheckPoints(VideoProbe{Duration: 4, VideoDuration: 1}); len(pts) != 1 || pts[0] != 0 {
		t.Fatal(pts)
	}
}
