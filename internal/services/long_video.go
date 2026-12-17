package services

import (
	"math"

	"video-server/pkg/ffmpeg"
)

// 按各编码器和分辨率原有的低档、普通档分别缩放。1080p HEVC 从
// 1500/2500 降到 1200/2000、1000/1800。高速片源保留更高的补试预算。
func longVideoRates(p ffmpeg.VideoProbe, low, normal, high int, compatible bool) ([]int, int) {
	first, second := low, normal
	round := func(k float64) int { return int(math.Round(k/50)) * 50 }
	switch {
	case p.Duration >= 3600:
		first, second = round(float64(low)*2/3), round(float64(normal)*.72)
	case p.Duration >= 1800:
		first, second = round(float64(low)*.8), round(float64(normal)*.8)
	}
	if p.FPS > 40 {
		first, second = second, high
	}
	// 首档离底线较远时，用同一次补试多给最多 25% 预算。
	limit := min(high, second*5/4/50*50)
	// 兼容转换也要控制补试上限，不能因原流不兼容直接跳到高码率。
	// 码率未知或预算不足时，已兼容的原流可直接复用。
	ceiling := (p.BitrateKbps*9 - p.AudioKbps) / 10 / 50 * 50
	if compatible && first > ceiling {
		return nil, 0
	}
	if ceiling > 0 {
		limit = min(limit, max(first, ceiling))
		second = min(second, limit)
	}
	if second <= first {
		return []int{first}, first
	}
	return []int{first, second}, limit
}

func (d compressionDecision) retryRate(scores []float64) int {
	for _, score := range scores {
		if score < minMeanScore-3 {
			return d.retryLimit
		}
	}
	return d.trialRates[len(d.trialRates)-1]
}
