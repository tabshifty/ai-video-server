package ffmpeg

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func requireFFmpegTools(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(err)
		}
	}
}

func TestCheckSegmentsAudioTail(t *testing.T) {
	requireFFmpegTools(t)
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

func TestCheckSegmentsAVIPause(t *testing.T) {
	requireFFmpegTools(t)
	dir := t.TempDir()
	ctx := context.Background()
	clip := func(name, filter string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		data, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=25:duration=4",
			"-vf", filter, "-fps_mode", "passthrough", "-c:v", "mpeg4", "-bf", "0", path).CombinedOutput()
		if err != nil {
			t.Fatal(err, string(data))
		}
		return path
	}
	out := clip("out.mp4", "select='not(between(n,48,68))'")
	p, err := Probe(ctx, out)
	if err != nil {
		t.Fatal(err)
	}
	if err = CheckSegments(ctx, out, p); err == nil || !strings.Contains(err.Error(), "没有视频帧") {
		t.Fatalf("缺少原片佐证时不能放行，%v", err)
	}
	for _, tc := range []struct {
		name, filter string
		ok           bool
	}{
		{"相同停帧", "select='not(between(n,48,68))'", true},
		{"原片有帧", "null", false},
		{"停帧错位", "select='not(between(n,53,73))'", false},
		{"下一帧更晚", "select='not(between(n,48,76))'", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := clip(tc.name+".avi", tc.filter)
			err := CheckSegmentsWithReference(ctx, out, p, src)
			if (err == nil) != tc.ok {
				t.Fatalf("抽查结果异常，%v", err)
			}
		})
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

func TestCheckSegmentsDelayedAudio(t *testing.T) {
	requireFFmpegTools(t)
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "delayed.mp4")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=size=160x90:duration=4", "-itsoffset", "1.5", "-f", "lavfi", "-i", "sine=duration=2", "-c:v", "libx264", "-c:a", "aac", path).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	p, err := Probe(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err = CheckSegments(ctx, path, p); err != nil {
		t.Fatalf("延迟出现的音轨应能正常复核 %v", err)
	}
}

func TestVerifyAVITimeline(t *testing.T) {
	const valid = "packet|0|1|K__\npacket|2|1|___\npacket|3|1|___\nstream|3\n"
	for _, tc := range []struct {
		name, data string
		want       bool
	}{
		{"中间空一帧", valid, true},
		{"缺少片头", strings.Replace(valid, "packet|0", "packet|1", 1), false},
		{"时间戳重复", strings.Replace(valid, "packet|2", "packet|0", 1), false},
		{"标记损坏", strings.Replace(valid, "___", "__C", 1), false},
		{"丢弃包", strings.Replace(valid, "___", "_D_", 1), false},
		{"解码丢帧", strings.Replace(valid, "stream|3", "stream|2", 1), false},
		{"解码器报错但仍返回计数", valid + "Invalid data found when processing input\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := verifyAVITimeline(bufio.NewScanner(strings.NewReader(tc.data)), 4, 3)
			if err != nil || got != tc.want {
				t.Fatalf("复核结果 %t，预期 %t，错误 %v", got, tc.want, err)
			}
		})
	}
}

func TestVideoFrameCountTransportStream(t *testing.T) {
	requireFFmpegTools(t)
	path := filepath.Join(t.TempDir(), "video.ts")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=size=160x90:duration=1:rate=25", "-c:v", "libx264", path).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	if n, err := VideoFrameCount(context.Background(), path, VideoProbe{}); err != nil || n != 25 {
		t.Fatalf("正片帧数 %d, %v", n, err)
	}
}

func TestFrameCountRejectsDecoderErrors(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	script := `#!/bin/sh
echo 'Invalid data found when processing input' >&2
echo '{"streams":[{"nb_read_frames":"80"}]}'
`
	if err := os.WriteFile(filepath.Join(root, "ffprobe"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	if n, err := VideoFrameCount(context.Background(), "corrupt.mkv", VideoProbe{}); err == nil || n != 0 {
		t.Fatalf("解码已报错，不能用残缺的 %d 帧核对输出", n)
	}
}

func TestCheckSegmentsDecodeError(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(root, "ffmpeg"), []byte("#!/bin/sh\necho \"$DIAGNOSTIC\" >&2\nexit 183\n"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		diagnostic string
		invalid    bool
	}{
		{"[h264] Invalid NAL unit size (-1 > 1234).", true},
		{"[aac] Decoding error: Invalid data found when processing input", true},
		{"[aac] Decoding error: Invalid data found when processing input\nInput/output error", false},
		{"/private/Invalid NAL unit size.mov: Permission denied", false},
		{"", false},
		{"Permission denied", false},
	} {
		t.Setenv("DIAGNOSTIC", tc.diagnostic)
		err := CheckSegments(context.Background(), "test.mp4", VideoProbe{Duration: 9.4})
		if err == nil || !strings.Contains(err.Error(), "exit status 183") || strings.Contains(err.Error(), "音视频数据无效") != tc.invalid {
			t.Errorf("诊断 %q 的错误分类不符，%v", tc.diagnostic, err)
		}
	}
}

func TestDisplayTimeline(t *testing.T) {
	const valid = "packet|KD_\npacket|K__\nframe|0.100000|||\npacket|___\nframe|0.140000\n"
	for _, tc := range []struct {
		name, data string
		want       bool
	}{
		{"预读包与附加信息", valid, true},
		{"仅两位标记", strings.ReplaceAll(valid, "_\n", "\n"), true},
		{"损坏包", strings.Replace(valid, "___", "__C", 1), false},
		{"重复标记", strings.Replace(valid, "KD_", "DD_", 1), false},
		{"未解释的缺帧", strings.Replace(valid, "KD_", "K__", 1), false},
		{"时间戳重复", strings.Replace(valid, "0.140000", "0.100000", 1), false},
		{"时间倒退", strings.Replace(valid, "0.140000", "0.099000", 1), false},
		{"时间戳缺失", strings.Replace(valid, "0.140000", "N/A", 1), false},
		{"时间戳非数值", strings.Replace(valid, "0.140000", "NaN", 1), false},
		{"解码器返回帧数但报错", valid + "Invalid data found when processing input\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := displayTimeline{lines: bufio.NewScanner(strings.NewReader(tc.data))}
			for {
				if _, ok := d.next(); !ok {
					break
				}
			}
			if d.complete(3) != tc.want || d.complete(4) {
				t.Fatalf("未正确验证包与画面，%+v", d)
			}
		})
	}
}

func TestProbeMediaFailureClassification(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	script := `#!/bin/sh
for file do :; done
if [ "$file" = "valid" ]; then
  printf 'packet|K__\nframe|0.0\n'
  exit 0
fi
echo "$DIAGNOSTIC" >&2
echo '/private/input.mp4: unavailable' >&2
exit "$EXIT"
`
	if err := os.WriteFile(filepath.Join(root, "ffprobe"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, tc := range []struct{ diagnostic, side, want string }{
		{"[h264 @ 0x100] Invalid NAL unit size (100 > 1).", "源文件", "视频数据块"},
		{"[mpeg4 @ 0x200] slice end not reached\n[mpeg4 @ 0x200] header damaged", "成片", "帧头"},
		{"[mov,mp4,m4a @ 0x300] moov atom not found", "探测", "moov"},
		{"[mov,mp4,m4a @ 0x300] moov atom not found\nInput/output error", "探测", ""},
		{"Permission denied", "探测", ""},
		{"Input/output error", "源文件", ""},
		{"[mpeg4 @ 0x200] header damaged\nInput/output error", "源文件", ""},
	} {
		t.Setenv("DIAGNOSTIC", tc.diagnostic)
		var err error
		p := VideoProbe{VideoFrames: 1}
		if tc.side == "探测" {
			t.Setenv("EXIT", "1")
			_, err = Probe(ctx, "invalid")
		} else {
			t.Setenv("EXIT", "0")
			src, dst := "invalid", "valid"
			if tc.side == "成片" {
				src, dst = dst, src
			}
			_, err = VerifyDisplayTimeline(ctx, src, dst, p, p)
		}
		if err == nil || errors.Is(err, ErrInvalidMediaData) != (tc.want != "") || strings.Contains(err.Error(), "/private/") || !strings.Contains(err.Error(), tc.want) || tc.want != "" && tc.side != "探测" && !strings.Contains(err.Error(), tc.side) {
			t.Errorf("%s %s 的诊断不符，%v", tc.side, tc.diagnostic, err)
		}
	}
}
