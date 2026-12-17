package services

import (
	"math"

	"video-server/pkg/ffmpeg"
)

// 按各编码器和分辨率原有的低档、普通档分别缩放。1080p HEVC 从
// 1500/2500 降到 1200/2000、1000/1800。可选压缩的高帧率片源保留更高的补试预算。
func longVideoRates(p ffmpeg.VideoProbe, low, normal, high int, compatible bool) ([]int, int) {
	first, second := low, normal
	round := func(k float64) int { return int(math.Round(k/50)) * 50 }
	switch {
	case p.Duration >= 3600:
		first, second = round(float64(low)*2/3), round(float64(normal)*.72)
	case p.Duration >= 1800:
		first, second = round(float64(low)*.8), round(float64(normal)*.8)
	}
	// 必须转换时只使用按时长折算的常规档，不因帧率或评分上浮。
	// 低码率源的预算也约束首档，避免最低档比片源还大。
	ceiling := videoRateBudget(p)
	if !compatible {
		if p.BitrateKbps > 0 {
			second = min(second, max(50, ceiling))
		}
		if p.FPS > 40 || first >= second {
			return []int{second}, second
		}
		return []int{first, second}, second
	}
	if p.FPS > 40 {
		first, second = second, high
	}
	if first > ceiling {
		return nil, 0
	}
	// 仅原流可用的可选压缩允许在收益预算内上浮 25%。
	limit := min(min(high, second*5/4/50*50), ceiling)
	second = min(second, limit)
	if second <= first {
		return []int{first}, first
	}
	return []int{first, second}, limit
}

func (d compressionDecision) retryRate(scores []float64) int {
	for _, score := range scores {
		if score < 88 {
			return d.retryLimit
		}
	}
	return d.trialRates[len(d.trialRates)-1]
}

// 复用音轨时按总码率节省约一成估算，向下对齐到 50 kbps。
func videoRateBudget(p ffmpeg.VideoProbe) int {
	return (p.BitrateKbps*9 - p.AudioKbps) / 10 / 50 * 50
}
