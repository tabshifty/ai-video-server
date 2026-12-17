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

var vmafLine = regexp.MustCompile(`VMAF score:\s*([0-9.]+)`)

// VMAF 对齐同一时间窗口。独立试压片从零开始，正式输出从源时间点开始。
func VMAF(ctx context.Context, src, dst string, start, length float64, clip, uhd bool) (float64, error) {
	return VMAFWithReference(ctx, src, dst, start, length, clip, uhd, "")
}

func VMAFWithReference(ctx context.Context, src, dst string, start, length float64, clip, uhd bool, reference string) (float64, error) {
	if reference != "" {
		reference += ","
	}
	offset := start
	if clip {
		offset = 0
	}
	model := "vmaf_v0.6.1"
	if uhd {
		model = "vmaf_4k_v0.6.1"
	}
	filter := "[0:V:0]settb=AVTB,setpts=PTS-STARTPTS[d];[1:V:0]" + reference + "settb=AVTB,setpts=PTS-STARTPTS[r];[d][r]libvmaf=n_threads=4:shortest=1:model=version=" + model
	data, err := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-nostats", "-ss", fmt.Sprint(offset), "-t", fmt.Sprint(length), "-i", dst, "-ss", fmt.Sprint(start), "-t", fmt.Sprint(length), "-i", src, "-lavfi", filter, "-an", "-f", "null", "-").CombinedOutput()
	m := vmafLine.FindSubmatch(data)
	if err != nil || len(m) != 2 {
		return 0, fmt.Errorf("VMAF 评分不可用，请检查滤镜、模型与分辨率")
	}
	v, err := strconv.ParseFloat(string(m[1]), 64)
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
