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
		d.samples.Final = nil
		d.setRate(d.retryLimit)
		d.reason = err.Error() + "，使用兼容转换档"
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
	if d.compatible {
		return fallback(fmt.Errorf("样段画质低于底线"))
	}
	return fmt.Errorf("没有满足画质底线的兼容候选")
}

const minWindowScore = 60
const minMeanScore = 75

func acceptable(scores []float64) bool {
	var total float64
	for _, score := range scores {
		if score < minWindowScore || score > 100 || math.IsNaN(score) {
			return false
		}
		total += score
	}
	return len(scores) > 0 && total >= minMeanScore*float64(len(scores))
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

func (q *qualitySamples) verify(ctx context.Context, input, path, reference string) error {
	started := time.Now()
	defer func() { q.Elapsed += time.Since(started).Milliseconds() }()
	for _, at := range q.Starts {
		score, err := ffmpeg.VMAFWithReference(ctx, input, path, at, q.Length, false, q.UHD, reference)
		if err != nil {
			return err
		}
		q.Final = append(q.Final, score)
		if score < minWindowScore {
			return fmt.Errorf("输出 %.1f 秒处复验未通过", at)
		}
	}
	if !acceptable(q.Final) {
		return fmt.Errorf("成片样段平均画质未达标")
	}
	return nil
}
