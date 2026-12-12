package ffmpeg

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestParseProbeOutputSelectsRecognizedAudio(t *testing.T) {
	for _, tc := range []struct {
		name         string
		streams      string
		wantIndex    int
		wantCodec    string
		wantChannels int
		wantCount    int
	}{
		{name: "未知空间音频在前", streams: `{"codec_type":"video"},{"codec_type":"audio","channels":4},{"codec_type":"audio","codec_name":"aac","channels":2}`, wantIndex: 1, wantCodec: "aac", wantChannels: 2, wantCount: 2},
		{name: "显式未知编码", streams: `{"codec_type":"audio","codec_name":"unknown","channels":4},{"codec_type":"data"},{"codec_type":"audio","codec_name":"aac","channels":2}`, wantIndex: 1, wantCodec: "aac", wantChannels: 2, wantCount: 2},
		{name: "显式无编码", streams: `{"codec_type":"audio","codec_name":"none","channels":4},{"codec_type":"audio","codec_name":"aac","channels":2}`, wantIndex: 1, wantCodec: "aac", wantChannels: 2, wantCount: 2},
		{name: "保留首条已识别多声道", streams: `{"codec_type":"audio","codec_name":"ac3","channels":6},{"codec_type":"audio","codec_name":"aac","channels":2}`, wantIndex: 0, wantCodec: "ac3", wantChannels: 6, wantCount: 2},
		{name: "不从后续音轨拼接声道数", streams: `{"codec_type":"audio","codec_name":"aac"},{"codec_type":"audio","codec_name":"ac3","channels":6}`, wantIndex: 0, wantCodec: "aac", wantChannels: 0, wantCount: 2},
		{name: "全部未知", streams: `{"codec_type":"audio","channels":4}`, wantIndex: -1, wantCount: 1},
		{name: "没有音频", streams: `{"codec_type":"video"}`, wantIndex: -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe, err := parseProbeOutput([]byte(`{"streams":[` + tc.streams + `]}`))
			if err != nil {
				t.Fatal(err)
			}
			index := -1
			if probe.AudioStreamIndex != nil {
				index = *probe.AudioStreamIndex
			}
			if index != tc.wantIndex || probe.AudioCodec != tc.wantCodec || probe.AudioChannels != tc.wantChannels || probe.AudioTrackCount != tc.wantCount {
				t.Fatalf("probe=%+v index=%d; want index=%d codec=%s channels=%d count=%d", probe, index, tc.wantIndex, tc.wantCodec, tc.wantChannels, tc.wantCount)
			}
		})
	}
}

func TestTranscodeUnknownFirstAudioFFmpeg(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("VideoToolbox requires macOS")
	}
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skip(name + " unavailable")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dir := t.TempDir()
	src := filepath.Join(dir, "unknown-first.mov")
	// 用 PCM 与 AAC 构造双音轨，再只修改 PCM 的采样描述标签以复现未知首轨。
	args := []string{"-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x96:rate=10", "-f", "lavfi", "-i", "sine=frequency=440", "-f", "lavfi", "-i", "sine=frequency=880", "-t", "1", "-map", "0:v:0", "-map", "1:a:0", "-map", "2:a:0", "-c:v", "libx264", "-c:a:0", "pcm_s16le", "-c:a:1", "aac", src}
	if out, err := exec.CommandContext(ctx, "ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v %s", err, out)
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(raw, []byte("sowt")) != 1 {
		t.Fatal("expected one PCM sample description")
	}
	if err := os.WriteFile(src, bytes.Replace(raw, []byte("sowt"), []byte("apac"), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	probe, err := Probe(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	if probe.AudioStreamIndex == nil || *probe.AudioStreamIndex != 1 || probe.AudioCodec != "aac" || probe.AudioChannels != 1 || probe.AudioTrackCount != 2 {
		t.Fatalf("unexpected selection: %+v", probe)
	}
	legacy := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-i", src, "-map", "0:a:0", "-f", "null", "-")
	if out, err := legacy.CombinedOutput(); err == nil || !strings.Contains(string(out), "no decoder found") {
		t.Fatalf("expected original decoder failure, err=%v output=%s", err, out)
	}
	for _, profile := range []TranscodeProfile{TranscodeProfileAVCCompat, TranscodeProfileHEVCPrimary} {
		t.Run(string(profile), func(t *testing.T) {
			dst := filepath.Join(dir, string(profile)+".mp4")
			if err := TranscodeVideo(ctx, src, dst, profile, TranscodeOptions{AudioStreamIndex: probe.AudioStreamIndex, VideoBitrateKbps: 300}); err != nil {
				t.Fatal(err)
			}
			output, err := Probe(ctx, dst)
			if err != nil {
				t.Fatal(err)
			}
			if output.AudioTrackCount != 1 || output.AudioCodec != "aac" || output.AudioChannels != 1 || output.Duration <= 0 {
				t.Fatalf("unexpected output: %+v", output)
			}
			if out, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-i", dst, "-map", "0:a:0", "-f", "null", "-").CombinedOutput(); err != nil {
				t.Fatalf("output audio cannot decode: %v %s", err, out)
			}
		})
	}
}

func TestBuildTranscodeVideoArgsSelectedAudio(t *testing.T) {
	index := 1
	for _, profile := range []TranscodeProfile{TranscodeProfileHEVCPrimary, TranscodeProfileAVCCompat} {
		t.Run(string(profile), func(t *testing.T) {
			args := buildTranscodeVideoArgs("in.mov", "out.mp4", profile, TranscodeOptions{AudioStreamIndex: &index})
			assertArgPair(t, args, "-map", "0:a:1")
			assertArgPairAbsent(t, args, "-map", "0:a:0?")
			assertArgPairAbsent(t, args, "-map", "0:a?")
			for i, arg := range args {
				if arg == "-i" {
					assertArgPair(t, args[:i], "-drop_changed:a:1", "1")
					assertArgAbsent(t, args, "-drop_changed:a:0")
					break
				}
			}
		})
	}
}
