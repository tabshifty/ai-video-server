package ffmpeg

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ErrMissingVideoData 标识已确认结构缺失或连续正片包全为零的原件。
var ErrMissingVideoData = errors.New("源文件缺少视频数据")

// CheckSourcePackets 只读容器顶层结构和少量抽样包。证据不充分时交给原校验流程。
func CheckSourcePackets(ctx context.Context, path string, p VideoProbe, size int64) error {
	if !strings.Contains(p.Format, "mp4") && p.Format != "avi" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	if err := checkContainer(ctx, f, size, p.Format == "avi"); err != nil {
		return err
	}
	if p.Format == "avi" || (p.Codec != "h264" && p.Codec != "hevc") || p.VideoDuration <= 0 {
		return nil
	}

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

// 只沿已知边界前进，不在压缩数据内搜索标签。未知长度、填充或异常索引不能证明坏片。
func checkContainer(ctx context.Context, f *os.File, size int64, avi bool) error {
	var h [16]byte
	var pos int64
	if avi {
		if _, err := f.ReadAt(h[:12], 0); err != nil || string(h[:4]) != "RIFF" || string(h[8:12]) != "AVI " {
			return nil
		}
		pos = 12
	}
	for i := 0; i < 64 && pos <= size-8; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := f.ReadAt(h[:8], pos); err != nil {
			return nil
		}
		if avi {
			n := int64(binary.LittleEndian.Uint32(h[4:8]))
			if string(h[:4]) == "LIST" && n >= 4 {
				if _, err := f.ReadAt(h[8:12], pos+8); err == nil && string(h[8:12]) == "movi" {
					if pos+12 != size {
						return nil
					}
					return fmt.Errorf("%w，AVI 仅有文件头，没有正片数据，请重新上传完整原件", ErrMissingVideoData)
				}
			}
			pos += 8 + n + n%2
			continue
		}
		kind := string(h[4:8])
		n := uint64(binary.BigEndian.Uint32(h[:4]))
		header := uint64(8)
		if n == 1 {
			if _, err := f.ReadAt(h[8:], pos+8); err != nil {
				return nil
			}
			n = binary.BigEndian.Uint64(h[8:])
			header = 16
		}
		if n < header {
			return nil
		}
		if n > uint64(size-pos) {
			if kind == "mdat" {
				return fmt.Errorf("%w，媒体数据被截断，缺少 %d 字节，请重新上传完整原件", ErrMissingVideoData, n-uint64(size-pos))
			}
			return nil
		}
		pos += int64(n)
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
