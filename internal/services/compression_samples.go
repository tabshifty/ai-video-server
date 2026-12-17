package services

import (
	"context"
	"fmt"
	"math"
	"os"
	"time"

	"video-server/pkg/ffmpeg"
)

type qualitySamples struct {
	Starts   []float64     `json:"starts"`
	Length   float64       `json:"length"`
	Trials   []sampleTrial `json:"trials"`
	Rejected []float64     `json:"rejected,omitempty"`
	Final    []float64     `json:"final"`
	Elapsed  int64         `json:"elapsed_ms"`
	UHD      bool          `json:"uhd"`
}

type sampleTrial struct {
	Rate   int       `json:"kbps"`
	Bytes  int64     `json:"bytes"`
	Scores []float64 `json:"scores"`
}

func sampleSchedule(duration float64) *qualitySamples {
	if duration < 300 {
		return nil
	}
	count, length := 2, 5.
	if duration >= 1800 {
		count, length = 3, 8
	}
	if duration >= 3600 {
		count, length = 5, 10
	}
	q := &qualitySamples{Length: length}
	for i := 0; i < count; i++ {
		q.Starts = append(q.Starts, float64(2*i+1)*duration/float64(2*count)-length/2)
	}
	return q
}

func (d *compressionDecision) sample(ctx context.Context, input, base string, p ffmpeg.VideoProbe) error {
	started := time.Now()
	q := sampleSchedule(p.Duration)
	d.samples = q
	defer func() { q.Elapsed = time.Since(started).Milliseconds() }()
	q.Starts = ffmpeg.DifficultWindows(ctx, input, q.Starts, p.Duration, q.Length)
	q.UHD = classifyResolutionTier(p.Width, p.Height) == resolutionTier4K

	fallback := func(err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.compatible {
			d.copyStream(p, err.Error()+"，保留兼容视频流")
			return nil
		}
		d.usePlaybackFallback(p, err.Error())
		return nil
	}
	for i, k := range d.trialRates {
		if i == 1 {
			k = d.retryRate(q.Trials[0].Scores)
		}
		trial := sampleTrial{Rate: k}
		for _, at := range q.Starts {
			size, score, err := d.tryClip(ctx, input, base+".sample.mp4", at, k)
			if err != nil {
				d.retryable = true
				return fallback(err)
			}
			trial.Bytes += size
			trial.Scores = append(trial.Scores, score)
		}
		q.Trials = append(q.Trials, trial)
		if acceptable(trial.Scores) {
			d.setRate(k)
			d.reason = fmt.Sprintf("长视频按时长试压，%d kbps 档画质达标", k)
			return nil
		}
	}
	return fallback(fmt.Errorf("试压未达到每段 VMAF 至少 %d 分的要求", minWindowScore))
}

// 必要转换不能退回不可播放的原流。改用该分辨率的硬编高档，不受节省空间预算限制。
// 如果成片已经使用高档，则复用本次编码，避免相同参数再跑一遍。
func (d *compressionDecision) usePlaybackFallback(p ffmpeg.VideoProbe, reason string) {
	_, _, high := rateRange(p.Width, p.Height, d.profile.PlaybackCodec == "hevc", p.FPS)
	d.setRate(max(high, d.opts.VideoBitrateKbps))
	d.playbackFallback = true
	d.reason = fmt.Sprintf("%s，使用 %d kbps 兼容播放档", reason, d.opts.VideoBitrateKbps)
}

const minWindowScore = 90

func acceptable(scores []float64) bool {
	for _, score := range scores {
		if score < minWindowScore || score > 100 || math.IsNaN(score) {
			return false
		}
	}
	return len(scores) > 0
}

func (d *compressionDecision) tryClip(ctx context.Context, input, path string, at float64, rate int) (int64, float64, error) {
	defer os.Remove(path)
	opts := d.opts
	opts.SampleStart, opts.SampleDuration = at, d.samples.Length
	opts.VideoBitrateKbps = rate
	if err := ffmpeg.TranscodeVideo(ctx, input, path, d.profile.FFmpegProfile, opts); err != nil {
		return 0, 0, fmt.Errorf("硬件试压失败")
	}
	size, err := RequiredRegularFileSize(path)
	if err != nil {
		return 0, 0, err
	}
	score, err := ffmpeg.VMAFWithReference(ctx, input, path, at, opts.SampleDuration, true, d.samples.UHD, opts.SDRFilter)
	return size, score, err
}

// verifyOrFallback 仅在通过播放校验后调用。返回 true 时丢弃低码率候选，最多重编一次。
func (d *compressionDecision) verifyOrFallback(ctx context.Context, input, path string, src ffmpeg.VideoProbe) (bool, error) {
	err := d.verify(ctx, input, path)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if d.compatible {
		return false, err
	}
	if d.playbackFallback {
		if err != nil {
			d.reason += "，" + err.Error()
		}
	} else if err != nil {
		previousRate := d.opts.VideoBitrateKbps
		d.usePlaybackFallback(src, err.Error())
		if d.opts.VideoBitrateKbps > previousRate {
			d.samples.Rejected, d.samples.Final = d.samples.Final, nil
			return true, nil
		}
	}
	if d.playbackFallback {
		d.reason += "，播放校验通过"
	}
	return false, nil
}

func (d *compressionDecision) verify(ctx context.Context, input, path string) error {
	q := d.samples
	started := time.Now()
	defer func() { q.Elapsed += time.Since(started).Milliseconds() }()
	for _, at := range q.Starts {
		score, err := ffmpeg.VMAFWithReference(ctx, input, path, at, q.Length, false, q.UHD, d.opts.SDRFilter)
		if err != nil {
			return err
		}
		q.Final = append(q.Final, score)
		if !d.playbackFallback && !acceptable([]float64{score}) {
			return fmt.Errorf("输出 %.1f 秒处 VMAF 复验未达到 %d 分", at, minWindowScore)
		}
	}
	if !acceptable(q.Final) {
		return fmt.Errorf("兼容版部分样段低于 %d 分", minWindowScore)
	}
	return nil
}
