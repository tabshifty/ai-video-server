package services

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"video-server/pkg/ffmpeg"
)

func TestCompressionDecodeFallback(t *testing.T) {
	for _, tc := range []struct {
		mode, want string
		fail       bool
	}{
		{"success", "hw", false},
		{"unsupported", "hw sw", false},
		{"drop", "hw sw", false},
		{"badoutput", "hw sw", false},
		{"color", "hw sw", false},
		{"both", "hw sw", true},
		{"cancel", "hw", true},
		{"disk", "hw", true},
		{"sample", "hw sw sw sw", false},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("LOG", filepath.Join(dir, "calls"))
			t.Setenv("MODE", tc.mode)
			src := filepath.Join(dir, "source.mp4")
			for name, script := range map[string]string{
				"source.mp4": "original",
				"ffprobe": `#!/bin/sh
case " $* " in *" -read_intervals "*) echo '{}';exit ;; esac
for last do :; done
codec=h264; frames=300; duration=10; trc=bt709
if [ "$MODE" = sample ]; then duration=320; frames=9600; fi
case "$last" in
 *source.mp4) codec=hevc ;;
 *) read -r decoder < "$last" || exit 1
    case "$MODE:$decoder" in drop:hw) frames=299 ;; badoutput:hw) codec=hevc ;; color:hw) trc= ;; esac ;;
esac
echo '{"streams":[{"codec_type":"video","codec_name":"'$codec'","color_transfer":"'$trc'","field_order":"progressive","avg_frame_rate":"30/1","nb_frames":"'$frames'","pix_fmt":"yuv420p","width":1920,"height":1080,"bit_rate":"6000000"}],"format":{"duration":"'$duration'","format_name":"mp4"}}'
`,
				"ffmpeg": `#!/bin/sh
for last do :; done
case " $* " in
 *" -lavfi "*) echo "VMAF score: 95" ;;
 *" -xerror "*) printf '\n0,video\n' ;;
 *" -c:v h264_videotoolbox "*)
   case " $* " in *" -hwaccel videotoolbox "*) d=hw ;; *) d=sw ;; esac
   echo "$d" >> "$LOG"
   test ! -e "$last" || exit 3
   echo "$d" > "$last"
   echo out_time_us=1000000
   echo progress=continue
   case "$MODE:$d" in
     disk:hw) echo 'No space left on device' >&2; exit 1 ;;
     unsupported:hw|sample:hw|both:*|cancel:hw) exit 1 ;;
   esac ;;
 *) echo jpg > "$last" ;;
esac
`,
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			id := uuid.New()
			res, err := NewTranscodeService(dir).Process(ctx, id, src, "short", func(p TranscodeProgress) {
				if tc.mode == "cancel" && p.ProcessedSeconds > 0 {
					cancel()
				}
			})
			log, _ := os.ReadFile(os.Getenv("LOG"))
			if strings.Join(strings.Fields(string(log)), " ") != tc.want || (err != nil) != tc.fail {
				t.Fatalf("调用 %q，错误 %v", log, err)
			}
			if b, _ := os.ReadFile(src); string(b) != "original" {
				t.Fatal("改动了源文件")
			}
			files, _ := os.ReadDir(filepath.Join(dir, "videos", id.String()))
			if tc.fail {
				if len(files) != 0 {
					t.Fatal("失败后残留文件", files)
				}
				return
			}
			m := res.Metadata["compression"].(map[string]any)
			if len(files) != 2 || m["hardware_decode"] != (tc.mode == "success") || m["decode_fallback"] != (tc.mode != "success") || m["mode"] != "compatibility" {
				t.Fatal(files, m)
			}
		})
	}
}

// 使用本机原片的临时片段对比新旧解码路径，原片不参与清理或入库。
func TestHardwareDecodeReference(t *testing.T) {
	input := os.Getenv("TEST_VIDEO_DECODE_INPUT")
	if input == "" {
		t.Skip("设置 TEST_VIDEO_DECODE_INPUT 验证实际 VideoToolbox 转码")
	}
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mp4")
	if err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-i", input, "-t", "3", "-map", "0:V:0", "-map", "0:a:0?", "-c", "copy", "-strict", "unofficial", src).Run(); err != nil {
		t.Fatal(err)
	}
	p, err := ffmpeg.Probe(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	s := NewTranscodeService(dir)
	d, err := s.chooseCompression(p, "short", false)
	if err != nil || d.opts.CopyVideo {
		t.Fatalf("请提供需要重编码的原片 %v", err)
	}
	t.Logf("原片 %s %dx%d 旋转 %d°，杜比视界 %d.%d", p.Codec, p.Width, p.Height, p.Rotation, p.Compatibility.DolbyVisionProfile, p.Compatibility.DolbyVisionCompatID)
	res, err := s.Process(ctx, uuid.New(), src, "short", nil)
	if err != nil {
		t.Fatal(err)
	}
	m := res.Metadata["compression"].(map[string]any)
	if m["hardware_decode"] != true || m["decode_fallback"] != false {
		t.Fatalf("未使用硬解 %+v", m)
	}
	ref := filepath.Join(dir, "reference.mp4")
	if err := ffmpeg.TranscodeVideo(ctx, src, ref, d.profile.FFmpegProfile, d.opts); err != nil {
		t.Fatal(err)
	}
	a, err := os.ReadFile(res.TranscodedPath)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(ref)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatalf("软硬解成片不同 %d / %d 字节 %v", len(a), len(b), err)
	}
	t.Logf("两条路径输出一致 %d 字节", len(a))
}
