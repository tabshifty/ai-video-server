package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os/exec"
	"testing"
)

func TestAudioClockRepair(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("缺少 " + tool)
		}
	}
	// 用非零起点复现拖动后的片段。让 AAC 头仍标 44.1 kHz，压缩时间轴到 48 kHz。
	generate := func(filter string) []byte {
		t.Helper()
		cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=160x90:r=30:d=5", "-f", "lavfi", "-i", "sine=sample_rate=44100:duration=5.44", "-ac", "2", "-af", filter, "-c:a", "aac", "-c:v", "libx264", "-output_ts_offset", "580", "-muxdelay", "0", "-f", "mpegts", "pipe:1")
		ts, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		return ts
	}
	normal := generate("anull")
	bad := generate("asetpts=PTS*44100/48000")
	if _, ok := mismatchedAudioClock(bad); !ok {
		t.Fatal("漏检了音频时间轴偏差")
	}
	ctx := context.Background()
	for _, sample := range [][]byte{normal, bad[:188*20], bad[:len(bad)-1]} {
		if !bytes.Equal(correctAudioClock(ctx, sample), sample) {
			t.Fatal("修改了正常或不完整的分片")
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if !bytes.Equal(correctAudioClock(cancelled, bad), bad) {
		t.Fatal("取消后未退回原片")
	}
	fixed := correctAudioClock(ctx, bad)
	if bytes.Equal(bad, fixed) {
		t.Fatal("未修正分片")
	}
	verify := func(data []byte, tool string, args ...string) []byte {
		t.Helper()
		cmd := exec.Command(tool, args...)
		cmd.Stdin = bytes.NewReader(data)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	hash := func(data []byte) []byte {
		return verify(data, "ffmpeg", "-v", "error", "-i", "pipe:0", "-map", "0:v:0", "-fps_mode", "passthrough", "-f", "hash", "pipe:1")
	}
	if !bytes.Equal(hash(bad), hash(fixed)) {
		t.Fatal("视频画面发生变化")
	}
	pcm := verify(fixed, "ffmpeg", "-v", "error", "-i", "pipe:0", "-map", "0:a:0", "-f", "s16le", "pipe:1")
	if seconds := float64(len(pcm)) / (44100 * 4); math.Abs(seconds-5) > 0.06 {
		t.Fatalf("音频时长 %.3f", seconds)
	}
	var probe struct {
		Streams []struct {
			Start float64 `json:"start_time,string"`
		}
	}
	raw := verify(fixed, "ffprobe", "-v", "error", "-show_entries", "stream=start_time", "-of", "json", "pipe:0")
	if err := json.Unmarshal(raw, &probe); err != nil || len(probe.Streams) != 2 {
		t.Fatal(string(raw))
	}
	for _, stream := range probe.Streams {
		if math.Abs(stream.Start-580) > 0.06 {
			t.Fatalf("分片起点偏移 %.3f", stream.Start)
		}
	}
}
