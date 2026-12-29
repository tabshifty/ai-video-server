package ffmpeg

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVMAFTimebase(t *testing.T) {
	if out, err := exec.Command("ffmpeg", "-hide_banner", "-filters").CombinedOutput(); err != nil || !strings.Contains(string(out), "libvmaf") {
		t.Skip("需要 libvmaf")
	}
	root := t.TempDir()
	run := func(name string, args ...string) string {
		t.Helper()
		p := filepath.Join(root, name+".mp4")
		if out, err := exec.Command("ffmpeg", append(append([]string{"-v", "error"}, args...), p)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		return p
	}
	src := run("source", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=30000/1001:duration=5,noise=alls=70:allf=t+u:all_seed=31", "-c:v", "libx264", "-preset", "ultrafast", "-crf", "14", "-video_track_timescale", "90000")
	copyPath := run("copy", "-i", src, "-c", "copy", "-video_track_timescale", "1000")
	shifted := run("shifted", "-i", src, "-vf", "trim=start_frame=1,setpts=PTS-STARTPTS", "-c:v", "libx264", "-crf", "0")
	changed := run("stretch", "-i", src, "-vf", "setpts=1.1*PTS", "-fps_mode", "vfr", "-c:v", "libx264", "-crf", "0")
	clip := run("sample", "-ss", "0.25", "-t", "2", "-i", src, "-c:v", "libx264", "-crf", "0", "-fps_mode", "passthrough", "-video_track_timescale", "1000")
	for _, tc := range []struct {
		name, path  string
		start       float64
		clip, equal bool
	}{
		{"容器时基不同", copyPath, .25, false, true},
		{"取样边界舍入", copyPath, 1.0011, false, true},
		{"独立样段", clip, .25, true, true},
		{"内容错开一帧", shifted, .25, false, false},
		{"真实变速", changed, .25, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			score, err := VMAF(context.Background(), src, tc.path, tc.start, 2, tc.clip, false)
			t.Logf("VMAF %.3f", score)
			if err != nil || tc.equal && score < 99 || !tc.equal && score >= 90 {
				t.Fatalf("画面对应关系异常，%.3f %v", score, err)
			}
		})
	}
}
