package ffmpeg

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContainerPreflight(t *testing.T) {
	box := func(kind string, n uint32) string {
		return string(binary.BigEndian.AppendUint32(nil, n)) + kind
	}
	mp4 := box("ftyp", 16) + "isom0000" + box("moov", 8)
	ext := box("mdat", 1)
	avi := "RIFF" + string(binary.LittleEndian.AppendUint32(nil, 16)) + "AVI LIST" + string(binary.LittleEndian.AppendUint32(nil, 4)) + "movi"
	for _, tc := range []struct {
		name, format, data string
		bad                bool
	}{
		{"截断", "mov,mp4", mp4 + box("mdat", 101) + "x", true},
		{"扩展长度截断", "mp4", mp4 + ext + string(binary.BigEndian.AppendUint64(nil, 1<<35)), true},
		{"完整", "mp4", mp4 + box("mdat", 9) + "x", false},
		{"开放长度", "mp4", mp4 + box("mdat", 0) + "x", false},
		{"填充不足不推断媒体截断", "mp4", mp4 + box("free", 100), false},
		{"内嵌标签", "mp4", mp4 + box("free", 16) + box("mdat", 1000), false},
		{"不是容器", "mp4", "unknown" + box("mdat", 999), false},
		{"空AVI", "avi", avi, true},
		{"AVI有后续数据", "avi", avi + "00dc", false},
		{"AVI已有媒体列表", "avi", avi[:12] + "LIST" + string(binary.LittleEndian.AppendUint32(nil, 8)) + "movi00dc" + avi[12:], false},
		{"非AVI", "avi", "other format movi", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "source")
			if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
				t.Fatal(err)
			}
			err := CheckSourcePackets(context.Background(), path, VideoProbe{Format: tc.format}, int64(len(tc.data)))
			if tc.bad != errors.Is(err, ErrMissingVideoData) || tc.bad && !strings.Contains(err.Error(), "重新上传") {
				t.Fatal("预检不符", err)
			}
		})
	}
}

func TestTranscodeLimitsStderr(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	script := "#!/bin/sh\ni=0; while [ $i -lt 4000 ]; do echo 'repetitive decoder output /private/input.mp4' >&2; i=$((i+1)); done\necho 'No space left on device' >&2; exit 1"
	if err := os.WriteFile(filepath.Join(dir, "ffmpeg"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for i, err := range []error{
		TranscodeVideo(ctx, "in", "out", TranscodeProfileAVCCompat, TranscodeOptions{}),
		Thumbnail(ctx, "in", "out"),
		ThumbnailAt(ctx, "in", "out", 1),
	} {
		if err == nil || len(err.Error()) > 4096 || !strings.Contains(err.Error(), "No space left on device") || strings.Contains(err.Error(), "/private/") {
			t.Errorf("第 %d 项错误应受限且保留真实原因", i+1)
		}
	}
}
