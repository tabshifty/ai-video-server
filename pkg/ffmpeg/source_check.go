package ffmpeg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ErrMissingVideoData 只标识已确认连续视频包全为零的源文件。
var ErrMissingVideoData = errors.New("源文件缺少视频数据")

// CheckSourcePackets 在转码前抽查本地 MOV、MP4。未能确认缺失时仍走原有转码和成片校验。
func CheckSourcePackets(ctx context.Context, path string, p VideoProbe, size int64) error {
	if !strings.Contains(p.Format, "mp4") || (p.Codec != "h264" && p.Codec != "hevc") || p.VideoDuration <= 0 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	// 先少量抽读，避免正常文件额外启动 ffprobe。片尾单独取样以覆盖尾段缺失。
	steps := []int64{4, 8, 12, 16, 20, 24, 28, 31}
	suspect := false
	for _, step := range steps {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if zeroRange(f, size/32*step, 4096) {
			suspect = true
			break
		}
	}
	if !suspect {
		return nil
	}

	// 文件中的零填充可能来自 free 等合法容器块，只信首条正片流实际指向的完整包。
	var intervals []string
	for _, step := range steps {
		at := p.VideoStart + p.VideoDuration*float64(step)/32
		intervals = append(intervals, fmt.Sprintf("%.3f%%+#2", at))
	}
	data, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "V:0",
		"-read_intervals", strings.Join(intervals, ","), "-show_entries", "packet=pts_time,pos,size,flags", "-of", "json", path).Output()
	if err != nil {
		return ctx.Err()
	}
	var probe struct {
		Packets []struct {
			PTS   float64 `json:"pts_time,string"`
			Pos   int64   `json:"pos,string"`
			Size  int64   `json:"size,string"`
			Flags string  `json:"flags"`
		} `json:"packets"`
	}
	if json.Unmarshal(data, &probe) != nil {
		return nil
	}
	for i := 0; i+1 < len(probe.Packets); i += 2 {
		a, b := probe.Packets[i], probe.Packets[i+1]
		if a.Pos <= 0 || a.Size <= 0 || b.Size <= 0 || a.Pos > size-a.Size || b.Pos > size-b.Size ||
			b.Pos < a.Pos+a.Size || strings.Contains(a.Flags+b.Flags, "D") {
			continue
		}
		if zeroRange(f, a.Pos, a.Size) && zeroRange(f, b.Pos, b.Size) {
			return fmt.Errorf("%w，约 %.2f 秒处连续视频包全为零。已保留原件，请获取完整文件后重新上传", ErrMissingVideoData, min(a.PTS, b.PTS))
		}
	}
	return nil
}

func zeroRange(f *os.File, pos, size int64) bool {
	var buf [4096]byte
	for size > 0 {
		part := buf[:min(int64(len(buf)), size)]
		if _, err := f.ReadAt(part, pos); err != nil || len(bytes.Trim(part, "\x00")) != 0 {
			return false
		}
		pos += int64(len(part))
		size -= int64(len(part))
	}
	return true
}
