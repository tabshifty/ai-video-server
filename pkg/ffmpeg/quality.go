package ffmpeg

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

var vmafLine = regexp.MustCompile(`(?m)^(?:\[(?:Parsed_)?libvmaf[^\]]*\] )?VMAF score:\s*([0-9.]+)\s*$`)

// VMAF 对齐同一时间窗口。独立试压片从零开始，正式输出从源时间点开始。
func VMAF(ctx context.Context, src, dst string, start, length float64, clip, uhd bool) (float64, error) {
	return VMAFWithReference(ctx, src, dst, start, length, clip, uhd, "")
}

func VMAFWithReference(ctx context.Context, src, dst string, start, length float64, clip, uhd bool, reference string) (float64, error) {
	if reference != "" {
		reference += ","
	}
	// 两个完整文件用相同的输入 -ss，保留相对该时刻的首帧偏移。
	// 各自减 STARTPTS 会把边界舍入差放大到一整帧。只有独立试压片
	// 需要将两端重置到首帧。不同容器时基舍入后按最近时间戳配对。
	offset, timing := start, "settb=AVTB"
	if clip {
		offset = 0
		timing += ",setpts=PTS-STARTPTS"
	}
	model := "vmaf_v0.6.1"
	if uhd {
		model = "vmaf_4k_v0.6.1"
	}
	filter := "[0:V:0]" + timing + "[d];[1:V:0]" + reference + timing + "[r];[d][r]libvmaf=n_threads=4:shortest=1:ts_sync_mode=nearest:model=version=" + model
	var log diagnosticBuffer
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-nostats", "-ss", fmt.Sprint(offset), "-t", fmt.Sprint(length), "-i", dst, "-ss", fmt.Sprint(start), "-t", fmt.Sprint(length), "-i", src, "-lavfi", filter, "-an", "-f", "null", "-")
	cmd.Stdout, cmd.Stderr = &log, &log
	err := cmd.Run()
	m := vmafLine.FindStringSubmatch(log.String())
	if err != nil || len(m) != 2 {
		return 0, fmt.Errorf("VMAF 评分不可用，请检查滤镜、模型与分辨率")
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || math.IsNaN(v) || v < 0 || v > 100 {
		return 0, fmt.Errorf("VMAF 评分异常")
	}
	return v, nil
}

// DifficultWindows 在每个时段比较三个候选窗口的非关键帧负载。
// 只读取小段压缩包，不解码整片。时间戳缺失或定位不准时保留中点。
func DifficultWindows(ctx context.Context, path string, starts []float64, duration, length float64) []float64 {
	if len(starts) == 0 {
		return starts
	}
	gap := duration / float64(len(starts)) / 4
	var intervals []string
	for _, mid := range starts {
		for _, at := range []float64{mid - gap, mid, mid + gap} {
			// 定位可能退到上一个关键帧，额外读取 5 秒后按时间戳过滤。
			intervals = append(intervals, fmt.Sprintf("%.3f%%+%.3f", at, length+5))
		}
	}
	raw, e := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "V:0", "-read_intervals", strings.Join(intervals, ","), "-show_entries", "packet=pts_time,size,flags", "-of", "json", path).Output()
	var data struct {
		Packets []struct {
			PTS   string `json:"pts_time"`
			Size  string `json:"size"`
			Flags string `json:"flags"`
		} `json:"packets"`
	}
	if e != nil || json.Unmarshal(raw, &data) != nil {
		return starts
	}
	weights := make([]int64, len(intervals))
	for _, packet := range data.Packets {
		if strings.Contains(packet.Flags, "K") {
			continue
		}
		at, e := strconv.ParseFloat(packet.PTS, 64)
		if e != nil {
			continue
		}
		n, _ := strconv.ParseInt(packet.Size, 10, 64)
		for i, mid := range starts {
			for j, start := range []float64{mid - gap, mid, mid + gap} {
				if at >= start && at < start+length {
					weights[3*i+j] += n
				}
			}
		}
	}
	out := append([]float64(nil), starts...)
	for i, mid := range starts {
		best := weights[i*3+1]
		for j, start := range []float64{mid - gap, mid, mid + gap} {
			if v := weights[3*i+j]; v > best {
				best = v
				out[i] = start
			}
		}
	}
	return out
}
