package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"video-server/pkg/ffmpeg"
)

func savesEnough(input, output int64) bool {
	return input > 0 && output > 0 && output <= input/10*9+input%10*9/10
}

func frameRateChanged(src, out float64) bool {
	return src > 0 && out > 0 && math.Abs(out-src) > math.Max(1, src*.05)
}

// PlaybackValidationError 仅标识探测成功后明确不符合要求的媒体参数。
type PlaybackValidationError string

func (e PlaybackValidationError) Error() string { return string(e) }

func validatePlaybackFile(ctx context.Context, input, dst string, src, out ffmpeg.VideoProbe, opts ffmpeg.TranscodeOptions) error {
	// 分片 MP4 可能只在头部声明前几个片段。只在输出偏长时读完整个源文件，
	// 用实际轨道终点复核，不能拿输出自身的长度放宽校验。
	if src.VideoFrames == 0 && strings.Contains(src.Format, "mp4") && out.Duration-src.Duration > math.Max(1, src.Duration*.01) {
		full, err := ffmpeg.ProbePacketDurations(ctx, input)
		if err != nil {
			return fmt.Errorf("无法复核源文件时长，%w", err)
		}
		if full.VideoDuration > src.VideoDuration && full.VideoStart+full.VideoDuration > src.Duration {
			src.VideoDuration = full.VideoDuration
			src.AudioDuration = max(src.AudioDuration, full.AudioDuration)
			src.Duration = max(full.VideoStart+full.VideoDuration, full.AudioStart+full.AudioDuration)
		}
	}
	if frameRateChanged(src.FPS, out.FPS) {
		indexed := src.VideoFrames
		var err error
		src.VideoFrames, err = ffmpeg.VideoFrameCount(ctx, input, src)
		if err != nil {
			return fmt.Errorf("输出帧率发生变化（%.3f → %.3f 帧/秒），无法复核源视频帧数，%w", src.FPS, out.FPS, err)
		}
		out.VideoFrames, err = ffmpeg.VideoFrameCount(ctx, dst, out)
		if err != nil {
			return fmt.Errorf("输出帧率发生变化（%.3f → %.3f 帧/秒），无法复核输出视频帧数，%w", src.FPS, out.FPS, err)
		}
		if indexed > out.VideoFrames && src.Format == "avi" {
			// AVI 可用零长度索引项延长上一帧的显示时间。
			verified, err := ffmpeg.VerifyAVIFrameCount(ctx, input, indexed, out.VideoFrames)
			if err != nil {
				return fmt.Errorf("输出帧率发生变化（%.3f → %.3f 帧/秒），无法复核源视频索引帧数，%w", src.FPS, out.FPS, err)
			}
			if verified {
				src.VideoFrames = out.VideoFrames
			}
		} else if indexed > 0 && src.Format != "avi" && indexed != out.VideoFrames {
			// 两端的剪辑列表都可能包含不参与播放的预读帧。
			visible, err := ffmpeg.VerifyDisplayTimeline(ctx, input, dst, src, out)
			if err != nil {
				return fmt.Errorf("输出帧率发生变化（%.3f → %.3f 帧/秒），无法复核画面时间轴，%w", src.FPS, out.FPS, err)
			}
			if visible > 0 {
				src.VideoFrames, out.VideoFrames = visible, visible
			}
		}
	}
	if err := validatePlayback(src, out, opts); err != nil {
		return PlaybackValidationError(err.Error())
	}
	return nil
}

func outputDisplaySize(src ffmpeg.VideoProbe, limit int) (int, int) {
	w, h := src.DisplaySize()
	if limit > 0 && max(w, h) > limit {
		ratio := float64(limit) / float64(max(w, h))
		w = int(math.Round(float64(w)*ratio/2)) * 2
		h = int(math.Round(float64(h)*ratio/2)) * 2
	}
	return w, h
}

func validatePlayback(src, out ffmpeg.VideoProbe, opts ffmpeg.TranscodeOptions) error {
	if opts.Decode != "" {
		// 原有帧率容差可能放过少数丢帧。索引不可靠时也先交回软件路径复核。
		if src.VideoFrames > 0 && src.VideoFrames != out.VideoFrames {
			return fmt.Errorf("硬解前后帧数不一致")
		}
		if out.Rotation != 0 || out.Compatibility.PixelFormat != "yuv420p" {
			return fmt.Errorf("硬解成片方向或像素格式异常")
		}
		a, b := src.Compatibility, out.Compatibility
		if opts.SDRFilter == "" && (a.ColorPrimaries != "" && a.ColorPrimaries != b.ColorPrimaries ||
			a.ColorSpace != "" && a.ColorSpace != b.ColorSpace || a.ColorTransfer != "" && a.ColorTransfer != b.ColorTransfer) {
			return fmt.Errorf("硬解成片未保留原有色彩标记")
		}
	}
	w, h := outputDisplaySize(src, opts.MaxVideoDimension)
	ow, oh := out.DisplaySize()
	if opts.AVCLevel52 && out.Codec == "h264" && out.Level < 52 {
		return fmt.Errorf("高帧率 AVC 输出等级低于 5.2，已保留输入")
	}
	if w != ow || h != oh || ow <= 0 || oh <= 0 || out.Duration <= 0 || math.Abs(out.Duration-src.Duration) > math.Max(1, src.Duration*.01) {
		return fmt.Errorf("输出显示尺寸或时长异常，预计 %dx%d %.2f 秒，实际 %dx%d %.2f 秒", w, h, src.Duration, ow, oh, out.Duration)
	}
	// 音轨可能掩盖视频提前结束。不能只按成片自己的轨道长度验尾。
	if src.VideoDuration > 0 && out.VideoDuration > 0 {
		if out.VideoStart+out.VideoDuration+1 < src.VideoStart+src.VideoDuration {
			return fmt.Errorf("输出视频轨提前结束，已保留输入")
		}
		if math.Abs(src.VideoDuration-out.VideoDuration) > math.Max(1, src.VideoDuration*.01) {
			return fmt.Errorf("输出正片时长异常")
		}
	}
	if frameRateChanged(src.FPS, out.FPS) {
		// MKV 的平均帧率可能是标称值。用相同口径的时长复核，避免放过短片变速。
		srcSeconds, outSeconds := src.VideoDuration, out.VideoDuration
		if srcSeconds <= 0 || outSeconds <= 0 {
			srcSeconds, outSeconds = src.Duration, out.Duration
		}
		if src.VideoFrames <= 0 || src.VideoFrames != out.VideoFrames ||
			frameRateChanged(float64(src.VideoFrames)/srcSeconds, float64(out.VideoFrames)/outSeconds) {
			return fmt.Errorf("输出帧率发生变化，源视频 %.3f 帧/秒（%d 帧），输出 %.3f 帧/秒（%d 帧）", src.FPS, src.VideoFrames, out.FPS, out.VideoFrames)
		}
	}
	if out.AudioTrackCount != min(src.AudioTrackCount, 1) || out.AudioTrackCount > 0 && (out.AudioCodec != "aac" || out.AudioChannels <= 0 || out.AudioChannels < src.AudioChannels) {
		return fmt.Errorf("输出音轨缺失或声道异常")
	}
	if src.AudioDuration > 0 && out.AudioDuration > 0 && out.AudioDuration+1 < math.Min(src.Duration, src.AudioDuration) {
		return fmt.Errorf("输出音轨被截断")
	}
	a, b := src.Compatibility, out.Compatibility
	if opts.SDRFilter != "" {
		if b.HDR || b.DolbyVision || b.PixelFormat != "yuv420p" || b.ColorTransfer != "bt709" || b.ColorSpace != "bt709" || b.ColorPrimaries != "bt709" {
			return fmt.Errorf("输出未正确转换为 8bit SDR（BT.709）")
		}
		return nil
	}
	if a.HDR != b.HDR || a.DolbyVision != b.DolbyVision || protectedColor(src) && (a.PixelFormat != b.PixelFormat || a.ColorTransfer != b.ColorTransfer || a.ColorPrimaries != b.ColorPrimaries || a.ColorSpace != b.ColorSpace) {
		return fmt.Errorf("输出色彩信息不一致")
	}
	return nil
}

func protectedColor(p ffmpeg.VideoProbe) bool {
	c := p.Compatibility
	return c.DolbyVision || c.HDR || strings.Contains(c.ColorPrimaries, "2020") || strings.Contains(c.ColorSpace, "2020") || strings.Contains(c.PixelFormat, "10") || strings.Contains(c.PixelFormat, "12") || strings.Contains(c.PixelFormat, "14") || strings.Contains(c.PixelFormat, "16")
}

// 上传暂存通常没有原扩展名，直接复用须以实际 MP4 品牌为准。
func reusableMP4(src ffmpeg.VideoProbe) bool {
	if src.VideoTracks != 1 || src.AudioTrackCount > 1 || !strings.Contains(src.Format, "mp4") || (src.Codec == "hevc" && src.Compatibility.CodecTag != "hvc1") {
		return false
	}
	switch src.MajorBrand {
	case "isom", "iso2", "iso4", "iso5", "iso6", "mp41", "mp42", "avc1", "M4V":
		return true
	}
	return false
}

func compatibleVideo(p ffmpeg.VideoProbe, hevc bool) bool {
	c := p.Compatibility
	if c.DolbyVision || !c.VideoStreamFound {
		return false
	}
	if p.Codec == "hevc" && hevc {
		return c.PixelFormat == "yuv420p" || c.PixelFormat == "yuv420p10le" || c.PixelFormat == "p010le"
	}
	return p.Codec == "h264" && max(p.Width, p.Height) <= avcCompatMaxVideoDimension && c.PixelFormat == "yuv420p" && !protectedColor(p)
}

type compressionDecision struct {
	profile          transcodeOutputProfile
	plan             transcodePlan
	opts             ffmpeg.TranscodeOptions
	compatible       bool
	reason           string
	samples          *qualitySamples
	trialRates       []int
	retryLimit       int
	retryable        bool
	playbackFallback bool
	decodeFallback   bool
}

// 同一任务只回退一次。试压发现硬解不可用时，后续样段和正式编码都用软件解码。
func (d *compressionDecision) retrySoftwareDecode(ctx context.Context, path string, err error) bool {
	if err == nil || d.opts.Decode == "" || ctx.Err() != nil || errors.Is(err, ffmpeg.ErrSourceDamage) {
		return false
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "no space left on device") || strings.Contains(msg, "permission denied") ||
		strings.Contains(msg, "read-only file system") || strings.Contains(msg, "hardware encoder unavailable") ||
		strings.Contains(msg, "disk quota exceeded") || strings.Contains(msg, "input/output error") ||
		strings.Contains(msg, "cannot create compression session") || strings.Contains(msg, "timed out") {
		return false
	}
	if e := os.Remove(path); e != nil && !os.IsNotExist(e) {
		return false
	}
	d.opts.Decode = ""
	d.decodeFallback = true
	return true
}

func (s *TranscodeService) chooseCompression(p ffmpeg.VideoProbe, typ string, existing bool) (compressionDecision, error) {
	hevc := isLongformVideoType(typ) || !s.Legacy && s.ExtraHEVC[typ]
	targetType := typ
	if hevc {
		targetType = "movie"
	}
	w, h := p.DisplaySize()
	d := compressionDecision{profile: chooseTranscodeOutputProfile("", targetType), plan: buildTranscodePlan(p, nil, targetType), compatible: compatibleVideo(p, hevc)}
	d.opts = ffmpeg.TranscodeOptions{SourceDuration: probeDurationSeconds(p.Duration), SourceWidth: w, SourceHeight: h, MaxVideoDimension: d.profile.MaxVideoDimension, AudioStreamIndex: p.AudioStreamIndex, VideoBitrateKbps: d.plan.TargetBitrateKbps}
	d.opts.SourceTimeBase = p.VideoTimeBase()
	if normalizeVideoType(typ) == "short" && !hevc {
		ow, oh := outputDisplaySize(p, d.opts.MaxVideoDimension)
		d.opts.AVCLevel52 = ffmpeg.RequiresAVCLevel52(ow, oh, p.FPS)
	}
	if p.AudioChannels > 2 {
		d.opts.AudioKbps = p.AudioChannels * 64
	}
	if p.AudioChannels == 1 {
		d.opts.AudioKbps = 80
	}
	d.opts.CopyAudio = p.AudioCodec == "aac" && p.AudioChannels > 0 && (p.AudioKbps == 0 || p.AudioKbps <= max(128, p.AudioChannels*64))
	if !s.Legacy && normalizeVideoType(typ) == "short" && protectedColor(p) {
		d.opts.SDRFilter = ffmpeg.SDRFilter(p.Compatibility)
		d.compatible = false
	} else if protectedColor(p) {
		if p.Compatibility.DolbyVision {
			return d, fmt.Errorf("杜比视界片源无法确认安全播放，已保留输入")
		}
		c := p.Compatibility
		if c.ColorPrimaries == "" || c.ColorTransfer == "" || c.ColorSpace == "" {
			return d, fmt.Errorf("高位深或广色域片源缺少色彩标记，已保留输入")
		}
		if !d.compatible {
			if c.HDR {
				return d, fmt.Errorf("当前播放策略无法安全保留 HDR 色彩，已保留输入")
			}
			if !hevc && p.Codec == "hevc" && (c.PixelFormat == "yuv420p10le" || c.PixelFormat == "p010le") && c.ColorTransfer == "bt709" && c.ColorPrimaries == "bt709" && c.ColorSpace == "bt709" {
				label := map[string]string{"short": "短视频", "av": "AV", "drama": "短剧"}[normalizeVideoType(typ)]
				if label == "" {
					label = "当前视频类型"
				}
				return d, fmt.Errorf("片源为 HEVC 10bit SDR（BT.709），%s尚未启用 HEVC 播放。转为 AVC 会降低位深，已保留原文件", label)
			}
			return d, fmt.Errorf("当前播放策略无法安全保留片源位深或色域（%s，%s），已保留输入", p.Codec, c.PixelFormat)
		}
		d.copyStream(p, "保护原始位深和色彩")
		return d, nil
	}
	if s.Legacy {
		d.reason = "沿用原编码策略"
		d.opts.CopyAudio = false
		return d, nil
	}
	low, normal, high := rateRange(w, h, hevc, p.FPS)
	if p.Duration >= 300 {
		d.trialRates, d.retryLimit = longVideoRates(p, low, normal, high, d.compatible)
		if d.compatible && (existing || len(d.trialRates) == 0) {
			d.copyStream(p, "已有兼容视频流，避免重复压缩或预计收益不足")
			return d, nil
		}
		d.setRate(d.trialRates[0])
		d.reason = "按长视频时长分档试压"
		return d, nil
	}
	rate := normal
	if d.compatible && (p.FPS > 40 || p.BitrateKbps > normal*4) {
		rate = high
	}
	if p.FPS <= 40 && p.BitrateKbps > 0 && p.BitrateKbps < normal {
		rate = low
	}
	if !d.compatible && p.BitrateKbps > 0 {
		rate = min(rate, max(50, videoRateBudget(p)))
	}
	if d.compatible && (existing || p.BitrateKbps <= normal || !savesEnough(int64(p.BitrateKbps), int64(rate))) {
		d.copyStream(p, "已有兼容视频流，避免重复压缩")
		return d, nil
	}
	d.setRate(rate)
	d.reason = "按分辨率、帧率和片源码率选档"
	if !d.compatible {
		d.reason = "原视频流需要兼容性转换"
	}
	return d, nil
}

func (d *compressionDecision) setRate(k int) {
	d.opts.VideoBitrateKbps = k
	d.plan.TargetBitrateKbps = k
	d.plan.BitrateCapped = d.plan.SourceBitrateKbps > k
	d.plan.Mode = transcodeModeBitrate
}
func (d *compressionDecision) copyStream(p ffmpeg.VideoProbe, reason string) {
	d.reason = reason
	// 保留已正确标级的原流。只有确认等级偏低时才在新容器中改写 SPS。
	d.opts.AVCLevel52 = d.opts.AVCLevel52 && p.Codec == "h264" && p.Level > 0 && p.Level < 52
	if d.opts.AVCLevel52 {
		d.reason += "，无损修正 AVC 等级至 5.2"
	}
	d.opts.CopyVideo = true
	d.opts.Decode = ""
	d.opts.MaxVideoDimension = 0
	d.setRate(0)
	d.plan.BitrateCapped = false
	d.profile = chooseTranscodeOutputProfile("", "short")
	if p.Codec == "hevc" {
		d.profile = chooseTranscodeOutputProfile("", "movie")
	}
	d.plan.TranscodeProfile = d.profile.TranscodeProfile
	d.plan.Mode = "remux"
	if p.AudioTrackCount > 0 && !d.opts.CopyAudio {
		d.plan.Mode = "audio"
	}
}

func rateRange(w, h int, hevc bool, fps float64) (int, int, int) {
	tier := 0
	long, short := max(w, h), min(w, h)
	switch {
	case long >= 3840 || short >= 2160:
		tier = 4
	case long >= 2560 || short >= 1440:
		tier = 3
	case long >= 1920 || short >= 1080:
		tier = 2
	case long >= 1280 || short >= 720:
		tier = 1
	}
	tiers := [5][3]int{{350, 500, 800}, {700, 1100, 1800}, {1500, 2500, 4000}, {2200, 3500, 5500}, {4000, 6000, 8500}}
	if !hevc {
		tiers = [5][3]int{{500, 750, 1100}, {950, 1500, 1800}, {2000, 3200, 5000}, {3200, 5000, 7500}, {5200, 8000, 12000}}
	}
	r := tiers[tier]
	if fps > 50 {
		// 60fps 竖屏 AVC 的高动态样本在 5 Mbps 下低于画质底线。
		r[2] *= 2
		if !hevc && tier == 2 {
			r[2] = 9000
		}
	}
	return r[0], r[1], r[2]
}

// Process 返回未发布的独立文件。只有任务持久化成功后才允许清理旧文件。
func (s *TranscodeService) Process(ctx context.Context, id uuid.UUID, input, typ string, progress func(TranscodeProgress)) (TranscodeResult, error) {
	return s.Prepare(ctx, id, input, typ, false, progress)
}

func (s *TranscodeService) Prepare(ctx context.Context, id uuid.UUID, input, typ string, existing bool, progress func(TranscodeProgress)) (result TranscodeResult, err error) {
	return s.prepare(ctx, id, input, typ, existing, nil, progress)
}

func (s *TranscodeService) prepare(ctx context.Context, id uuid.UUID, input, typ string, existing bool, optimization *StorageEstimate, progress func(TranscodeProgress)) (result TranscodeResult, err error) {
	started := time.Now()
	dir := filepath.Join(s.storageRoot, "videos", id.String())
	if err = os.MkdirAll(dir, 0755); err != nil {
		return result, err
	}
	base := filepath.Join(dir, "transcode-"+uuid.NewString())
	dst, thumb := base+".mp4", base+".jpg"
	if err = CheckVideoOwnedPath(s.storageRoot, id, dst); err != nil {
		return result, err
	}
	src, err := ffmpeg.Probe(ctx, input)
	if err != nil {
		if errors.Is(err, ffmpeg.ErrInvalidMediaData) {
			return result, fmt.Errorf("%w，%w，请换用完整原件重新上传", ffmpeg.ErrSourceDamage, err)
		}
		return result, err
	}
	if src.AudioTrackCount > 0 && src.AudioStreamIndex == nil {
		return result, fmt.Errorf("源文件包含音频，但没有可识别编码的音轨，无法保留声音")
	}
	if src.Rotation%90 != 0 {
		return result, fmt.Errorf("未验证的旋转角度，保留输入")
	}
	size, err := RequiredRegularFileSize(input)
	if err != nil {
		return result, err
	}
	if optimization == nil {
		if err = ffmpeg.CheckSourcePackets(ctx, input, src, size); err != nil {
			return result, err
		}
	}
	if src.Width <= 0 || src.Height <= 0 || src.Codec == "" || src.Duration <= 0 || src.Compatibility.PixelFormat == "" {
		return result, PlaybackValidationError("无法确认正片尺寸、时长或像素格式")
	}
	if optimization != nil {
		estimate, e := s.storageEstimate(src, typ, size)
		if e != nil {
			return result, e
		}
		if estimate.ConvertsSDR != optimization.ConvertsSDR || estimate.RetryLimit != optimization.RetryLimit || !slices.Equal(estimate.Rates, optimization.Rates) || estimate.Codec != optimization.Codec || size != optimization.InputBytes {
			return result, fmt.Errorf("视频或策略已更新，请重新预估")
		}
	}
	d, err := s.chooseCompression(src, typ, existing)
	if err != nil {
		return result, err
	}
	if !s.Legacy {
		d.opts.PreferHardwareDecode(src)
	}
	if optimization != nil {
		// 仅已发布的存量文件可退回原播放路径，首次导入仍须完成格式转换。
		d.compatible = true
	}
	defer func() {
		if err != nil {
			os.Remove(dst)
			os.Remove(thumb)
		}
	}()
	if !s.Legacy && !d.opts.CopyVideo && src.Duration >= 300 {
		if err = d.sample(ctx, input, base, src); err != nil {
			return result, err
		}
	}
	d.opts.ProgressHandler = func(p ffmpeg.TranscodeProgress) {
		if progress != nil {
			progress(TranscodeProgress{p.SourceDurationSeconds, p.ProcessedSeconds, p.RemainingSeconds, math.Min(99, p.ProgressPercent)})
		}
	}
	if progress != nil {
		progress(TranscodeProgress{SourceDurationSeconds: d.opts.SourceDuration, RemainingSeconds: d.opts.SourceDuration})
	}
	var out ffmpeg.VideoProbe
	var bytes int64
	var encode time.Duration
	for {
		if optimization != nil && d.opts.CopyVideo {
			// 存量优化失败时保留原路径与所有附件，避免重写大文件。
			return TranscodeResult{TranscodedPath: input, Metadata: map[string]any{"compression": map[string]any{
				"mode": "reuse", "reason": d.reason, "codec": src.Codec, "samples": d.samples, "retryable": d.retryable,
				"input_bytes": size, "output_bytes": size, "saved_bytes": int64(0), "saved_percent": 0,
				"encode_ms": encode.Milliseconds(),
			}}}, nil
		}
		if d.plan.Mode == "remux" && !d.opts.AVCLevel52 && reusableMP4(src) {
			d.plan.Mode = "reuse"
			// 外部导入文件可能被原地修改，禁止与其共享可写的文件内容。
			if CheckVideoOwnedPath(s.storageRoot, id, input) != nil || os.Link(input, dst) != nil {
				err = ffmpeg.CopyFile(dst, input)
			}
		} else {
			start := time.Now()
			err = ffmpeg.TranscodeVideo(ctx, input, dst, d.profile.FFmpegProfile, d.opts)
			if !d.opts.CopyVideo {
				encode += time.Since(start)
			}
		}
		if err == nil {
			bytes, err = RequiredRegularFileSize(dst)
		}
		if err == nil {
			out, err = ffmpeg.Probe(ctx, dst)
			if errors.Is(err, ffmpeg.ErrInvalidMediaData) {
				err = fmt.Errorf("成片%w", err)
			}
		}
		if err == nil && d.opts.CopyVideo && src.Rotation != out.Rotation {
			err = fmt.Errorf("复用的视频方向发生变化")
		}
		if err == nil && (out.Codec != d.profile.PlaybackCodec || out.Codec == "hevc" && out.Compatibility.CodecTag != "hvc1") {
			err = fmt.Errorf("输出编码异常")
		}
		if err == nil {
			err = validatePlaybackFile(ctx, input, dst, src, out, d.opts)
			// TS 在拼接处可能把可解码的包标成损坏。转封装丢帧时只重试一次，
			// 保留这些包后仍须通过原有校验，并严格解码完整成片。
			if err != nil && ctx.Err() == nil && src.Format == "mpegts" && d.opts.CopyVideo && !d.opts.KeepTSPackets {
				d.opts.KeepTSPackets = true
				continue
			}
		}
		if err == nil && d.opts.KeepTSPackets {
			err = ffmpeg.CheckFullDecode(ctx, dst)
		}
		if err == nil {
			var reference string
			// 仅允许已通过帧率复核或两端正片帧数明确相等的文件对照原片停帧。
			if frameRateChanged(src.FPS, out.FPS) || (src.VideoFrames > 0 && src.VideoFrames == out.VideoFrames) {
				reference = input
			}
			err = ffmpeg.CheckSegmentsWithReference(ctx, dst, out, reference)
			// 仅直接复用的文件与源文件逐字节一致，不能把重编码或转封装异常归因于源文件。
			if d.plan.Mode == "reuse" && errors.Is(err, ffmpeg.ErrInvalidMediaData) {
				err = fmt.Errorf("%w，请换用完整文件重新上传。%w", ffmpeg.ErrSourceDamage, err)
			}
		}
		if errors.Is(err, ffmpeg.ErrSourceDamage) {
			return result, err
		}
		if d.retrySoftwareDecode(ctx, dst, err) {
			err = nil
			continue
		}
		// 只允许画质评分触发兼容回退。编码、格式、音轨、色彩和解码错误始终阻止发布。
		if err == nil && !d.opts.CopyVideo && d.samples != nil {
			err = d.verifyOrFallback(ctx, input, dst)
		}
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		if !d.opts.CopyVideo && !s.Legacy && d.compatible && (err != nil || !savesEnough(size, bytes)) {
			reason := "实际节省不足 10%，保留兼容视频流"
			if err != nil {
				d.retryable = true
				reason = "硬编或输出校验失败，保留兼容视频流"
			}
			if d.samples != nil {
				if len(d.samples.Final) > 0 && !acceptable(d.samples.Final) {
					d.retryable = false
					reason = "成片画质复验未达标，保留兼容视频流"
				}
				d.samples.Rejected = d.samples.Final
				d.samples.Final = nil
			}
			d.copyStream(src, reason)
			err = nil
			if e := os.Remove(dst); e != nil && !os.IsNotExist(e) {
				return result, e
			}
			continue
		}
		if err != nil {
			return result, err
		}
		break
	}
	if optimization == nil {
		if err = ffmpeg.Thumbnail(ctx, dst, thumb); err != nil {
			return result, err
		}
		if _, err = RequiredRegularFileSize(thumb); err != nil {
			return result, err
		}
		if err = syncRotationFile(thumb); err != nil {
			return result, err
		}
	} else {
		thumb = ""
	}
	if err = syncRotationFile(dst); err != nil {
		return result, err
	}
	if err = syncRotationDirectory(dir); err != nil {
		return result, err
	}
	duration, w, h, meta := resolveProbeFields(out, nil, d.plan)
	if out.AudioTrackCount == 0 {
		meta["audio_codec"] = ""
	}
	meta["playback_path"] = dst
	meta["playback_codec"] = out.Codec
	meta["playback_file_revision"] = filepath.Base(base)
	mode := d.plan.Mode
	if !d.opts.CopyVideo {
		mode = "hardware"
		if !d.compatible {
			mode = "compatibility"
		}
	}
	if d.opts.SDRFilter != "" {
		d.reason += "，转为 8bit SDR（BT.709）"
	}
	meta["compression"] = map[string]any{
		"mode": mode, "reason": d.reason, "codec": out.Codec,
		"hardware_decode": d.opts.Decode != "", "decode_fallback": d.decodeFallback,
		"playback_fallback": d.playbackFallback,
		"input_bytes":       size, "output_bytes": bytes, "saved_bytes": size - bytes,
		"saved_percent": float64(size-bytes) * 100 / float64(size),
		"elapsed_ms":    time.Since(started).Milliseconds(), "encode_ms": encode.Milliseconds(),
		"samples": d.samples, "bitrate_source": src.BitrateSource, "fps": src.FPS,
	}
	meta[PlaybackCompatibilityMetadataKey] = BuildPlaybackCompatibilityMetadata(src.Compatibility, nil, out.Compatibility, nil)
	return TranscodeResult{TranscodedPath: dst, ThumbnailPath: thumb, Duration: duration, Width: w, Height: h, Metadata: meta}, nil
}
