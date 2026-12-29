package ffmpeg

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

var ErrWebPEncodingUnavailable = errors.New("webp encoding unavailable")

// VideoProbe holds basic media attributes from ffprobe.
type VideoProbe struct {
	FPS           float64
	Level         int   `json:"-"` // ffprobe 视频等级，AVC 5.2 表示为 52。
	VideoFrames   int64 `json:"-"`
	Rotation      int
	croppedWidth  int
	croppedHeight int
	Format        string
	MajorBrand    string
	VideoTracks   int
	OtherTracks   int
	AudioKbps     int
	VideoDuration float64
	VideoStart    float64 // 视频首帧相对容器起点的偏移，单位为秒。
	AudioStart    float64 // 已选音轨相对容器起点的偏移，单位为秒。
	AudioDuration float64
	BitrateSource string
	Compatibility PlaybackCompatibilityProbe

	unsupportedDecode bool
	hasDisplayMatrix  bool
	videoTrack        mp4Track

	Duration        float64 `json:"duration"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Codec           string  `json:"codec"`
	BitrateKbps     int     `json:"bitrate_kbps"`
	AudioCodec      string  `json:"audio_codec"`
	AudioChannels   int     `json:"audio_channels"`
	AudioTrackCount int     `json:"audio_track_count"`
	// AudioStreamIndex is relative to audio streams; nil means no recognized codec.
	AudioStreamIndex *int `json:"-"`
}

// DisplaySize 返回 FFmpeg 应用容器裁剪和旋转矩阵后的显示尺寸。
func (p VideoProbe) DisplaySize() (int, int) {
	w, h := p.Width, p.Height
	if p.croppedWidth > 0 && p.croppedHeight > 0 {
		w, h = p.croppedWidth, p.croppedHeight
	}
	if p.Rotation == 90 || p.Rotation == 270 {
		return h, w
	}
	return w, h
}

// PlaybackCompatibilityProbe holds playback compatibility attributes from ffprobe.
type PlaybackCompatibilityProbe struct {
	VideoStreamFound    bool
	Codec               string
	Profile             string
	CodecTag            string
	PixelFormat         string
	ColorTransfer       string
	ColorPrimaries      string
	ColorSpace          string
	DolbyVision         bool
	DolbyVisionProfile  int
	DolbyVisionLevel    int
	DolbyVisionCompatID int
	HDR                 bool
}

type SubtitleProbe struct {
	Index     int
	Codec     string
	Language  string
	Title     string
	IsDefault bool
}

// TranscodeOptions controls video transcoding behavior.
type TranscodeOptions struct {
	Decode                      DecodeMode
	KeepTSPackets               bool
	CopyVideo, CopyAudio        bool
	AudioKbps                   int
	SampleStart, SampleDuration float64
	VideoBitrateKbps            int
	SourceDuration              int
	SourceTimeBase              string
	SourceWidth                 int
	SourceHeight                int
	MaxVideoDimension           int
	AVCLevel52                  bool
	SpatialAQ                   bool
	SDRFilter                   string
	// AudioStreamIndex selects a probed audio stream; nil retains optional first audio.
	AudioStreamIndex *int
	ProgressHandler  func(TranscodeProgress)
}

type TranscodeProfile string

const (
	TranscodeProfileHEVCPrimary TranscodeProfile = "hevc_primary"
	TranscodeProfileAVCCompat   TranscodeProfile = "avc_compat"
)

// TranscodeProgress represents ffmpeg realtime progress.
type TranscodeProgress struct {
	SourceDurationSeconds int     `json:"source_duration_seconds"`
	ProcessedSeconds      int     `json:"processed_seconds"`
	RemainingSeconds      int     `json:"remaining_seconds"`
	ProgressPercent       float64 `json:"progress_percent"`
}

func preferredHardwareHevcEncoder() string { return "hevc_videotoolbox" }

func preferredHardwareAvcEncoder() string { return "h264_videotoolbox" }

// RequiresAVCLevel52 按 H.264 表 A-1 的每帧及每秒宏块数判断。VideoToolbox
// 自动选级可能给 4K 60 帧写入 5.1。超出 5.2 能力时不能强行标为 5.2。
func RequiresAVCLevel52(width, height int, fps float64) bool {
	if width <= 0 || height <= 0 || width > 4096 || height > 4096 {
		return false
	}
	blocks := ((width + 15) / 16) * ((height + 15) / 16)
	rate := float64(blocks) * fps
	return blocks <= 36864 && rate > 983040 && rate <= 2073600
}

func buildTranscodeVideoArgs(inputPath, outputPath string, profile TranscodeProfile, options TranscodeOptions) []string {
	encoder := preferredHardwareHevcEncoder()
	switch profile {
	case TranscodeProfileAVCCompat:
		encoder = preferredHardwareAvcEncoder()
	case TranscodeProfileHEVCPrimary:
	default:
		panic(fmt.Sprintf("unsupported transcode profile: %s", profile))
	}
	audioMap := "0:a:0?"
	dropChanged := "-drop_changed:a:0"
	if options.AudioStreamIndex != nil {
		audioMap = fmt.Sprintf("0:a:%d", *options.AudioStreamIndex)
		dropChanged = fmt.Sprintf("-drop_changed:a:%d", *options.AudioStreamIndex)
	}
	args := []string{"-y", "-hide_banner", "-loglevel", "error"}
	if options.SampleDuration > 0 {
		args = append(args, "-ss", fmt.Sprint(options.SampleStart), "-t", fmt.Sprint(options.SampleDuration))
	}
	packetFlags := "+discardcorrupt"
	if options.CopyVideo && options.KeepTSPackets {
		packetFlags = "-discardcorrupt"
	}
	decode := options.Decode
	if options.CopyVideo {
		decode = ""
	}
	maxErrorRate := "1.0"
	if decode != "" {
		// 硬解丢帧可能仍以成功退出，先严格检查，回退时恢复原容错策略。
		maxErrorRate = "0"
		args = append(args, "-hwaccel", "videotoolbox", "-hwaccel_output_format", "videotoolbox_vld")
		if decode == decodeHLGClockwise {
			args = append(args, "-display_rotation:v:0", "0")
		}
	}
	args = append(args,
		"-max_error_rate", maxErrorRate,
		"-fflags", packetFlags,
		"-err_detect", "ignore_err",
		// 丢弃音频参数突变帧，避免损坏的 AAC 触发无法完成的声道重采样。
		dropChanged, "1",
		"-i", inputPath,
		"-map", "0:V:0",
		"-map", audioMap,
	)
	if options.CopyVideo {
		args = append(args, "-c:v", "copy")
		if profile == TranscodeProfileAVCCompat && options.AVCLevel52 {
			args = append(args, "-bsf:v", "h264_metadata=level=5.2")
		}
	} else {
		var filters []string
		pixelFormat := "yuv420p"
		switch decode {
		case decodeDirect:
			pixelFormat = "videotoolbox_vld"
		case decodeHLG, decodeHLGClockwise:
			// 先恢复 10 位平面帧，旋转、色调映射与评分参考仍使用软件路径。
			filters = append(filters, "hwdownload", "format=p010le", "format=yuv420p10le")
			if decode == decodeHLGClockwise {
				filters = append(filters, "transpose=clock")
			}
		}
		if options.SDRFilter != "" {
			filters = append(filters, options.SDRFilter)
			args = append(args, "-color_primaries", "bt709", "-color_trc", "bt709", "-colorspace", "bt709", "-color_range", "tv")
		}
		if scaleFilter := buildMaxDimensionScaleFilter(options.SourceWidth, options.SourceHeight, options.MaxVideoDimension); scaleFilter != "" {
			filters = append(filters, scaleFilter)
		}
		if len(filters) != 0 {
			args = append(args, "-vf", strings.Join(filters, ","))
		}
		args = append(args,
			"-c:v", encoder,
			// 保留源时间戳精度，避免混合帧率视频的密集帧被舍入到同一时刻。
			"-fps_mode:v", "vfr",
			"-enc_time_base:v", "demux",
			"-pix_fmt", pixelFormat,
			"-allow_sw", "0",
		)
		switch profile {
		case TranscodeProfileAVCCompat:
			if options.AVCLevel52 {
				args = append(args, "-profile:v", "high", "-level:v", "5.2")
			}
		case TranscodeProfileHEVCPrimary:
			args = append(args, "-tag:v", "hvc1")
			if options.SpatialAQ {
				args = append(args, "-spatial_aq", "1")
			}
		}
		if options.VideoBitrateKbps <= 0 {
			options.VideoBitrateKbps = 4000
		}
		args = append(args, "-b:v", strconv.Itoa(options.VideoBitrateKbps)+"k", "-maxrate", strconv.Itoa(options.VideoBitrateKbps*2)+"k", "-bufsize", strconv.Itoa(options.VideoBitrateKbps*4)+"k")
	}
	if options.CopyVideo && profile == TranscodeProfileHEVCPrimary {
		args = append(args, "-tag:v", "hvc1")
	}
	if options.SampleDuration > 0 {
		args = append(args, "-an")
	} else if options.CopyAudio {
		args = append(args, "-c:a", "copy")
	} else {
		if options.AudioKbps == 0 {
			options.AudioKbps = 128
		}
		args = append(args, "-c:a", "aac", "-b:a", strconv.Itoa(options.AudioKbps)+"k")
	}
	args = append(args,
		"-video_track_timescale", outputTimescale(options.SourceTimeBase),
		"-movflags", "+faststart",
		"-progress", "pipe:1",
		"-nostats",
		outputPath,
	)
	return args
}

func buildMaxDimensionScaleFilter(width, height, maxDimension int) string {
	if width <= 0 || height <= 0 || maxDimension <= 0 {
		return ""
	}
	if width <= maxDimension && height <= maxDimension {
		return ""
	}
	if maxDimension%2 != 0 {
		maxDimension--
	}
	if maxDimension < 2 {
		return ""
	}
	switch {
	case width > height:
		return fmt.Sprintf("scale=%d:-2", maxDimension)
	case height > width:
		return fmt.Sprintf("scale=-2:%d", maxDimension)
	default:
		return fmt.Sprintf("scale=%d:%d", maxDimension, maxDimension)
	}
}

func TranscodeVideo(ctx context.Context, inputPath, outputPath string, profile TranscodeProfile, options TranscodeOptions) error {
	args := buildTranscodeVideoArgs(inputPath, outputPath, profile, options)
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("ffmpeg setup stdout pipe: %w", err)
	}
	var stderr diagnosticBuffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ffmpeg start failed: %w", err)
	}

	progressErrCh := make(chan error, 1)
	go func() {
		progressErrCh <- readTranscodeProgress(stdout, options.SourceDuration, options.ProgressHandler)
	}()

	progressErr := <-progressErrCh
	waitErr := cmd.Wait()
	return buildTranscodeVideoError(profile, waitErr, progressErr, stderr.String())
}

func buildTranscodeVideoError(profile TranscodeProfile, waitErr, progressErr error, stderr string) error {
	if waitErr != nil {
		encoder := preferredHardwareHevcEncoder()
		if profile == TranscodeProfileAVCCompat {
			encoder = preferredHardwareAvcEncoder()
		}
		if isEncoderUnavailableOutput(stderr, encoder) {
			return fmt.Errorf("hardware encoder unavailable for %s: %s", profile, encoder)
		}
		return fmt.Errorf("ffmpeg transcode failed: %w，%s", waitErr, transcodeDiagnostic(stderr))
	}
	if progressErr != nil {
		return fmt.Errorf("ffmpeg progress read failed: %w", progressErr)
	}
	return nil
}

// TranscodeHEVC transcodes source into H.265/AAC output using videotoolbox.
func TranscodeHEVC(ctx context.Context, inputPath, outputPath string, options TranscodeOptions) error {
	return TranscodeVideo(ctx, inputPath, outputPath, TranscodeProfileHEVCPrimary, options)
}

func readTranscodeProgress(r io.Reader, sourceDuration int, handler func(TranscodeProgress)) error {
	if handler == nil {
		_, err := io.Copy(io.Discard, r)
		return err
	}
	scanner := bufio.NewScanner(r)
	buffer := make([]byte, 0, 128*1024)
	scanner.Buffer(buffer, 1024*1024)

	processedSeconds := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		seconds, parsed := parseProgressValueToSeconds(key, value)
		if parsed {
			processedSeconds = seconds
			continue
		}
		if key == "progress" {
			handler(buildTranscodeProgress(processedSeconds, sourceDuration))
		}
	}
	return scanner.Err()
}

func parseProgressValueToSeconds(key, value string) (int, bool) {
	switch key {
	case "out_time_ms", "out_time_us":
		raw, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil || raw < 0 {
			return 0, false
		}
		return int(math.Round(float64(raw) / 1_000_000.0)), true
	case "out_time":
		return parseFFmpegTimestamp(value)
	default:
		return 0, false
	}
}

func parseFFmpegTimestamp(raw string) (int, bool) {
	raw = strings.TrimSpace(raw)
	parts := strings.Split(raw, ":")
	if len(parts) != 3 {
		return 0, false
	}
	hours, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || hours < 0 {
		return 0, false
	}
	minutes, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || minutes < 0 {
		return 0, false
	}
	secondsFloat, err := strconv.ParseFloat(parts[2], 64)
	if err != nil || secondsFloat < 0 {
		return 0, false
	}
	total := float64(hours*3600+minutes*60) + secondsFloat
	return int(math.Round(total)), true
}

func buildTranscodeProgress(processedSeconds, sourceDuration int) TranscodeProgress {
	if processedSeconds < 0 {
		processedSeconds = 0
	}
	remainingSeconds := 0
	progressPercent := 0.0
	if sourceDuration > 0 {
		if processedSeconds > sourceDuration {
			processedSeconds = sourceDuration
		}
		remainingSeconds = sourceDuration - processedSeconds
		progressPercent = (float64(processedSeconds) / float64(sourceDuration)) * 100
		if progressPercent < 0 {
			progressPercent = 0
		}
		if progressPercent > 100 {
			progressPercent = 100
		}
	}
	return TranscodeProgress{
		SourceDurationSeconds: sourceDuration,
		ProcessedSeconds:      processedSeconds,
		RemainingSeconds:      remainingSeconds,
		ProgressPercent:       math.Round(progressPercent*100) / 100,
	}
}

// Thumbnail captures first frame as thumbnail image.
func Thumbnail(ctx context.Context, inputPath, outputPath string) error {
	return thumbnail(ctx, inputPath, outputPath, "")
}

// ThumbnailAt captures a frame at target time (seconds) as thumbnail image.
func ThumbnailAt(ctx context.Context, inputPath, outputPath string, atSeconds float64) error {
	if atSeconds < 0 {
		atSeconds = 0
	}
	return thumbnail(ctx, inputPath, outputPath, strconv.FormatFloat(atSeconds, 'f', 3, 64))
}

func thumbnail(ctx context.Context, inputPath, outputPath, at string) error {
	args := []string{"-y", "-hide_banner", "-loglevel", "error"}
	if at != "" {
		args = append(args, "-ss", at)
	}
	args = append(args, "-i", inputPath, "-map", "0:V:0", "-frames:v", "1", "-q:v", "2", outputPath)
	var log diagnosticBuffer
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	cmd.Stderr = &log
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg thumbnail failed: %w，%s", err, transcodeDiagnostic(log.String()))
	}
	return nil
}

// Probe reads media metadata via ffprobe JSON output.
func Probe(ctx context.Context, inputPath string) (VideoProbe, error) {
	return probeMedia(ctx, inputPath, false)
}

// ProbePacketDurations 读至文件末尾，复核分片 MP4 在头部低估的轨道时长。
func ProbePacketDurations(ctx context.Context, inputPath string) (VideoProbe, error) {
	return probeMedia(ctx, inputPath, true)
}

func probeMedia(ctx context.Context, inputPath string, countPackets bool) (VideoProbe, error) {
	args := []string{
		"-v", "error",
		"-show_entries", "stream=id,time_base,codec_type,width,height,codec_name,bit_rate,channels,duration,start_time,avg_frame_rate,nb_frames,codec_tag_string,profile,level,pix_fmt,field_order,color_range,color_transfer,color_primaries,color_space:stream_disposition=attached_pic,timed_thumbnails,still_image:stream_side_data=side_data_type,rotation,displaymatrix,crop_left,crop_right,crop_top,crop_bottom,dv_profile,dv_level,dv_bl_signal_compatibility_id:format=duration,start_time,bit_rate,format_name:format_tags=major_brand",
		"-of", "json",
	}
	if countPackets {
		args = append(args, "-count_packets")
	}
	cmd := exec.CommandContext(ctx, "ffprobe", append(args, inputPath)...)
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return VideoProbe{}, ctx.Err()
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			log := string(exit.Stderr)
			if msg := storageDiagnostic(log); msg != "" {
				return VideoProbe{}, fmt.Errorf("ffprobe failed: %w，%s", err, msg)
			}
			for _, line := range strings.Split(log, "\n") {
				if damage := mediaDamage(strings.TrimSpace(line)); damage != nil {
					return VideoProbe{}, damage
				}
			}
		}
		return VideoProbe{}, fmt.Errorf("ffprobe failed: %w", err)
	}
	probe, err := parseProbeOutput(out)
	if err == nil {
		err = probe.videoTrack.checkTiming(ctx, inputPath, probe.Format)
	}
	return probe, err
}

type disposition struct {
	Picture    int `json:"attached_pic"`
	Thumbnails int `json:"timed_thumbnails"`
	Still      int `json:"still_image"`
}

func (d disposition) cover() bool { return d.Picture != 0 || d.Thumbnails != 0 || d.Still != 0 }

func parseProbeOutput(raw []byte) (VideoProbe, error) {
	var payload struct {
		Streams []struct {
			mp4Track
			CodecType   string      `json:"codec_type"`
			Disposition disposition `json:"disposition"`
			FPS         string      `json:"avg_frame_rate"`
			FieldOrder  string      `json:"field_order"`
			ColorRange  string      `json:"color_range"`
			Level       int         `json:"level"`
			Frames      string      `json:"nb_frames"`
			Duration    string      `json:"duration"`
			StartTime   string      `json:"start_time"`
			Side        []struct {
				Type     string `json:"side_data_type"`
				Rotation int    `json:"rotation"`
				Matrix   string `json:"displaymatrix"`
				Left     int    `json:"crop_left"`
				Right    int    `json:"crop_right"`
				Top      int    `json:"crop_top"`
				Bottom   int    `json:"crop_bottom"`
			} `json:"side_data_list"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
			CodecName string `json:"codec_name"`
			BitRate   string `json:"bit_rate"`
			Channels  int    `json:"channels"`
		} `json:"streams"`
		Format struct {
			Name      string `json:"format_name"`
			StartTime string `json:"start_time"`
			Tags      struct {
				MajorBrand string `json:"major_brand"`
			} `json:"tags"`
			Duration string `json:"duration"`
			BitRate  string `json:"bit_rate"`
		} `json:"format"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return VideoProbe{}, fmt.Errorf("unmarshal ffprobe output: %w", err)
	}

	compat, err := parsePlaybackCompatibilityProbeOutput(raw)
	if err != nil {
		return VideoProbe{}, err
	}
	probe := VideoProbe{Compatibility: compat, Format: payload.Format.Name, MajorBrand: strings.TrimSpace(payload.Format.Tags.MajorBrand), BitrateSource: "unknown"}
	remaining := parseBitrateBits(payload.Format.BitRate)
	base, formatErr := strconv.ParseFloat(payload.Format.StartTime, 64)
	found := false
	for _, stream := range payload.Streams {
		switch strings.TrimSpace(stream.CodecType) {
		case "video":
			probe.VideoTracks++
			if stream.Disposition.cover() {
				continue
			}
			if found {
				remaining = 0
				continue
			}
			found = true
			probe.videoTrack = stream.mp4Track
			probe.VideoFrames, _ = strconv.ParseInt(stream.Frames, 10, 64)
			probe.VideoDuration, _ = strconv.ParseFloat(stream.Duration, 64)
			start, videoErr := strconv.ParseFloat(stream.StartTime, 64)
			if videoErr == nil && formatErr == nil && start > base {
				probe.VideoStart = start - base
			}
			probe.Width, probe.Height = stream.Width, stream.Height
			probe.Level = stream.Level
			probe.Codec = strings.ToLower(strings.TrimSpace(stream.CodecName))
			probe.BitrateKbps = parseBitrateKbps(stream.BitRate, "")
			if probe.BitrateKbps > 0 {
				probe.BitrateSource = "stream"
			}
			var num, den int
			if _, e := fmt.Sscanf(stream.FPS, "%d/%d", &num, &den); e == nil && num > 0 && den > 0 {
				probe.FPS = float64(num) / float64(den)
			}
			probe.unsupportedDecode = (stream.FieldOrder != "" && stream.FieldOrder != "progressive" && stream.FieldOrder != "unknown") ||
				(stream.ColorRange != "" && stream.ColorRange != "tv" && stream.ColorRange != "unknown")
			for _, side := range stream.Side {
				if side.Type == "Display Matrix" {
					if probe.hasDisplayMatrix || !clockwiseMatrix(side.Matrix, stream.Height) {
						probe.unsupportedDecode = true
					}
					probe.hasDisplayMatrix = true
				}
				// MOV 的 clap 在未旋转的帧上定义可见区域，ffprobe 的宽高仍包含被裁去的边缘。
				if side.Type == "Frame Cropping" {
					if min(side.Left, side.Right, side.Top, side.Bottom) < 0 ||
						side.Left >= stream.Width || side.Right >= stream.Width-side.Left ||
						side.Top >= stream.Height || side.Bottom >= stream.Height-side.Top {
						return VideoProbe{}, fmt.Errorf("视频裁剪范围无效")
					}
					probe.croppedWidth = stream.Width - side.Left - side.Right
					probe.croppedHeight = stream.Height - side.Top - side.Bottom
				}
				if side.Rotation != 0 {
					probe.Rotation = (side.Rotation%360 + 360) % 360
				}
			}
		case "audio":
			bits := parseBitrateBits(stream.BitRate)
			if bits <= 0 {
				remaining = 0
			} else {
				remaining -= bits
			}
			audioIndex := probe.AudioTrackCount
			probe.AudioTrackCount++
			codec := strings.TrimSpace(strings.ToLower(stream.CodecName))
			if probe.AudioStreamIndex == nil && codec != "" && codec != "none" && codec != "unknown" {
				probe.AudioStreamIndex = &audioIndex
				probe.AudioCodec = codec
				probe.AudioKbps = int(bits / 1000)
				probe.AudioDuration, _ = strconv.ParseFloat(stream.Duration, 64)
				if start, err := strconv.ParseFloat(stream.StartTime, 64); err == nil && formatErr == nil && start > base {
					probe.AudioStart = start - base
				}
				probe.AudioChannels = stream.Channels
			}
		default:
			probe.OtherTracks++
			remaining = 0
		}
	}
	if payload.Format.Duration != "" {
		var duration float64
		if _, err := fmt.Sscanf(payload.Format.Duration, "%f", &duration); err == nil {
			probe.Duration = duration
		}
	}
	if found && probe.BitrateKbps == 0 && remaining >= 1000 {
		probe.BitrateKbps = int(remaining / 1000)
		probe.BitrateSource = "estimated"
	}
	return probe, nil
}

// ProbePlaybackCompatibility reads video playback compatibility metadata via ffprobe.
func ProbePlaybackCompatibility(ctx context.Context, inputPath string) (PlaybackCompatibilityProbe, error) {
	cmd := exec.CommandContext(ctx, "ffprobe",
		"-v", "error",
		"-show_entries", "stream=codec_type,codec_name,codec_tag_string,profile,pix_fmt,color_transfer,color_primaries,color_space:stream_disposition=attached_pic,timed_thumbnails,still_image:stream_side_data=side_data_type,dv_profile,dv_level,dv_bl_signal_compatibility_id",
		"-of", "json",
		inputPath,
	)
	out, err := cmd.Output()
	if err != nil {
		return PlaybackCompatibilityProbe{}, fmt.Errorf("ffprobe playback compatibility failed: %w", err)
	}
	return parsePlaybackCompatibilityProbeOutput(out)
}

func parsePlaybackCompatibilityProbeOutput(raw []byte) (PlaybackCompatibilityProbe, error) {
	type sideDataPayload struct {
		SideDataType              string          `json:"side_data_type"`
		DolbyVisionProfile        json.RawMessage `json:"dv_profile"`
		DolbyVisionLevel          json.RawMessage `json:"dv_level"`
		DolbyVisionSignalCompatID json.RawMessage `json:"dv_bl_signal_compatibility_id"`
	}
	var payload struct {
		Streams []struct {
			Disposition    disposition       `json:"disposition"`
			CodecType      string            `json:"codec_type"`
			CodecName      string            `json:"codec_name"`
			CodecTagString string            `json:"codec_tag_string"`
			Profile        string            `json:"profile"`
			PixelFormat    string            `json:"pix_fmt"`
			ColorTransfer  string            `json:"color_transfer"`
			ColorPrimaries string            `json:"color_primaries"`
			ColorSpace     string            `json:"color_space"`
			SideDataList   []sideDataPayload `json:"side_data_list"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return PlaybackCompatibilityProbe{}, fmt.Errorf("unmarshal playback compatibility probe output: %w", err)
	}
	for _, stream := range payload.Streams {
		if stream.Disposition.cover() || strings.TrimSpace(stream.CodecType) != "video" {
			continue
		}
		probe := PlaybackCompatibilityProbe{
			VideoStreamFound: true,
			Codec:            strings.TrimSpace(stream.CodecName),
			Profile:          strings.TrimSpace(stream.Profile),
			CodecTag:         strings.TrimSpace(stream.CodecTagString),
			PixelFormat:      strings.TrimSpace(stream.PixelFormat),
			ColorTransfer:    strings.TrimSpace(stream.ColorTransfer),
			ColorPrimaries:   strings.TrimSpace(stream.ColorPrimaries),
			ColorSpace:       strings.TrimSpace(stream.ColorSpace),
		}
		for _, sideData := range stream.SideDataList {
			probe.DolbyVisionProfile = firstPositiveInt(
				probe.DolbyVisionProfile,
				parsePositiveIntJSON(sideData.DolbyVisionProfile),
			)
			probe.DolbyVisionLevel = firstPositiveInt(
				probe.DolbyVisionLevel,
				parsePositiveIntJSON(sideData.DolbyVisionLevel),
			)
			probe.DolbyVisionCompatID = firstPositiveInt(
				probe.DolbyVisionCompatID,
				parsePositiveIntJSON(sideData.DolbyVisionSignalCompatID),
			)
			if strings.Contains(strings.ToLower(sideData.SideDataType), "dovi") ||
				strings.Contains(strings.ToLower(sideData.SideDataType), "dolby vision") {
				probe.DolbyVision = true
			}
		}
		probe.DolbyVision = probe.DolbyVision || isDolbyVisionVideo(probe)
		probe.HDR = isHDRVideo(probe)
		return probe, nil
	}
	return PlaybackCompatibilityProbe{}, nil
}

func isDolbyVisionVideo(probe PlaybackCompatibilityProbe) bool {
	if probe.DolbyVisionProfile > 0 {
		return true
	}
	joined := strings.ToLower(strings.Join([]string{
		probe.Codec,
		probe.Profile,
		probe.CodecTag,
	}, " "))
	return strings.Contains(joined, "dolby vision") ||
		strings.Contains(joined, "dovi") ||
		strings.Contains(joined, "dvhe") ||
		strings.Contains(joined, "dvh1") ||
		strings.Contains(joined, "dvav") ||
		strings.Contains(joined, "dva1")
}

func isHDRVideo(probe PlaybackCompatibilityProbe) bool {
	switch strings.ToLower(probe.ColorTransfer) {
	case "smpte2084", "arib-std-b67":
		return true
	}
	return probe.DolbyVision
}

func firstPositiveInt(values ...int) int {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

func parsePositiveIntJSON(raw json.RawMessage) int {
	value := strings.TrimSpace(string(raw))
	if value == "" || value == "null" {
		return 0
	}
	var number int
	if err := json.Unmarshal(raw, &number); err == nil {
		return firstPositiveInt(number)
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return parsePositiveInt(text)
	}
	return 0
}

func parsePositiveInt(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0
	}
	return value
}

func ProbeSubtitles(ctx context.Context, inputPath string) ([]SubtitleProbe, error) {
	cmd := exec.CommandContext(ctx, "ffprobe",
		"-v", "error",
		"-show_entries", "stream=index,codec_name,codec_type:stream_tags=language,title:stream_disposition=default",
		"-of", "json",
		inputPath,
	)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ffprobe subtitle probe failed: %w", err)
	}
	return parseSubtitleProbeOutput(out)
}

func parseSubtitleProbeOutput(raw []byte) ([]SubtitleProbe, error) {
	var payload struct {
		Streams []struct {
			Index     int    `json:"index"`
			CodecName string `json:"codec_name"`
			CodecType string `json:"codec_type"`
			Tags      struct {
				Language string `json:"language"`
				Title    string `json:"title"`
			} `json:"tags"`
			Disposition struct {
				Default int `json:"default"`
			} `json:"disposition"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("unmarshal subtitle probe output: %w", err)
	}
	tracks := make([]SubtitleProbe, 0, len(payload.Streams))
	for _, stream := range payload.Streams {
		if strings.TrimSpace(stream.CodecType) != "subtitle" {
			continue
		}
		tracks = append(tracks, SubtitleProbe{
			Index:     stream.Index,
			Codec:     strings.TrimSpace(stream.CodecName),
			Language:  strings.TrimSpace(stream.Tags.Language),
			Title:     strings.TrimSpace(stream.Tags.Title),
			IsDefault: stream.Disposition.Default == 1,
		})
	}
	return tracks, nil
}

func ExtractSubtitleToWebVTT(ctx context.Context, inputPath string, streamIndex int, outputPath string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("create subtitle output dir: %w", err)
	}
	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-y",
		"-i", inputPath,
		"-map", fmt.Sprintf("0:%d", streamIndex),
		"-vn",
		"-an",
		"-c:s", "webvtt",
		outputPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg extract subtitle failed: %w, output=%s", err, string(out))
	}
	return nil
}

func buildExtractSubtitleToAssArgs(inputPath string, streamIndex int, outputPath string) []string {
	return []string{
		"-y",
		"-i", inputPath,
		"-map", fmt.Sprintf("0:%d", streamIndex),
		"-vn",
		"-an",
		"-c:s", "copy",
		outputPath,
	}
}

func ExtractSubtitleToAss(ctx context.Context, inputPath string, streamIndex int, outputPath string) error {
	return CopySubtitleStream(ctx, inputPath, streamIndex, outputPath)
}

// CopySubtitleStream 保留 ASS 样式或蓝光 PGS 位图，由输出扩展名指定封装。
func CopySubtitleStream(ctx context.Context, inputPath string, streamIndex int, outputPath string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("create subtitle output dir: %w", err)
	}
	cmd := exec.CommandContext(ctx, "ffmpeg", buildExtractSubtitleToAssArgs(inputPath, streamIndex, outputPath)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg copy subtitle stream failed: %w, output=%s", err, string(out))
	}
	return nil
}

func buildConvertSubtitleToWebVTTArgs(inputPath, outputPath string) []string {
	return []string{
		"-y",
		"-i", inputPath,
		"-vn",
		"-an",
		"-c:s", "webvtt",
		"-f", "webvtt",
		outputPath,
	}
}

func ConvertSubtitleToWebVTT(ctx context.Context, inputPath, outputPath string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("create subtitle output dir: %w", err)
	}
	cmd := exec.CommandContext(ctx, "ffmpeg", buildConvertSubtitleToWebVTTArgs(inputPath, outputPath)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg convert subtitle failed: %w, output=%s", err, string(out))
	}
	return nil
}

func parseBitrateKbps(streamBitrate, formatBitrate string) int {
	bitsPerSecond := parseBitrateBits(streamBitrate)
	if bitsPerSecond <= 0 {
		bitsPerSecond = parseBitrateBits(formatBitrate)
	}
	if bitsPerSecond <= 0 {
		return 0
	}
	return int(bitsPerSecond / 1000)
}

func parseBitrateBits(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0
	}
	return value
}

// ConvertToWebP converts an input image to WebP format.
func ConvertToWebP(ctx context.Context, inputPath, outputPath string, quality int) error {
	if quality <= 0 || quality > 100 {
		quality = 82
	}
	primaryArgs := append(
		[]string{"-y", "-i", inputPath},
		append(webpEncodeArgs(true, quality), outputPath)...,
	)
	if out, err := runFFmpegCombinedOutput(ctx, primaryArgs...); err != nil {
		primaryOutput := string(out)
		if errors.Is(err, exec.ErrNotFound) {
			cwebpOut, cwebpErr := runCWebPEncode(ctx, inputPath, outputPath, quality)
			if cwebpErr != nil {
				return fmt.Errorf(
					"%w: ffmpeg convert webp failed: %v, output=%s, cwebp_output=%s",
					ErrWebPEncodingUnavailable,
					err,
					primaryOutput,
					string(cwebpOut),
				)
			}
			return nil
		}
		if !isEncoderUnavailableOutput(primaryOutput, "libwebp") {
			return fmt.Errorf("ffmpeg convert webp failed: %w, output=%s", err, primaryOutput)
		}
		fallbackArgs := append(
			[]string{"-y", "-i", inputPath},
			append(webpEncodeArgs(false, quality), outputPath)...,
		)
		fallbackOut, fallbackErr := runFFmpegCombinedOutput(ctx, fallbackArgs...)
		if fallbackErr == nil {
			return nil
		}
		fallbackOutput := string(fallbackOut)
		if !isEncoderUnavailableOutput(fallbackOutput, "webp") {
			return fmt.Errorf(
				"ffmpeg convert webp failed: %w, output=%s, fallback_output=%s",
				fallbackErr,
				primaryOutput,
				fallbackOutput,
			)
		}
		cwebpOut, cwebpErr := runCWebPEncode(ctx, inputPath, outputPath, quality)
		if cwebpErr != nil {
			return fmt.Errorf(
				"%w: ffmpeg convert webp failed: %v, output=%s, fallback_output=%s, cwebp_output=%s",
				ErrWebPEncodingUnavailable,
				cwebpErr,
				primaryOutput,
				fallbackOutput,
				string(cwebpOut),
			)
		}
	}
	return nil
}

// ResizeImage resizes an image with optional fit mode and output format.
func ResizeImage(ctx context.Context, inputPath, outputPath string, width, height int, fit, format string, quality int) error {
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}
	if width == 0 && height == 0 {
		return fmt.Errorf("width or height is required")
	}
	if quality <= 0 || quality > 100 {
		quality = 82
	}

	scaleExpr := buildScaleExpr(width, height, fit)
	args := []string{
		"-y",
		"-i", inputPath,
		"-vf", scaleExpr,
	}
	switch format {
	case "gif":
		args = append(args, "-f", "gif")
	case "webp":
		primaryArgs := append(append([]string{}, args...), webpEncodeArgs(true, quality)...)
		primaryArgs = append(primaryArgs, outputPath)
		primaryOut, primaryErr := runFFmpegCombinedOutput(ctx, primaryArgs...)
		if primaryErr == nil {
			return nil
		}
		primaryOutput := string(primaryOut)
		if !isEncoderUnavailableOutput(primaryOutput, "libwebp") {
			return fmt.Errorf("ffmpeg resize image failed: %w, output=%s", primaryErr, string(primaryOut))
		}
		fallbackArgs := append(append([]string{}, args...), webpEncodeArgs(false, quality)...)
		fallbackArgs = append(fallbackArgs, outputPath)
		fallbackOut, fallbackErr := runFFmpegCombinedOutput(ctx, fallbackArgs...)
		if fallbackErr == nil {
			return nil
		}
		fallbackOutput := string(fallbackOut)
		if !isEncoderUnavailableOutput(fallbackOutput, "webp") {
			return fmt.Errorf(
				"ffmpeg resize image failed: %w, output=%s, fallback_output=%s",
				fallbackErr,
				primaryOutput,
				fallbackOutput,
			)
		}
		if cwebpErr := resizeImageToWebPViaCWebP(ctx, inputPath, outputPath, scaleExpr, quality); cwebpErr != nil {
			return fmt.Errorf(
				"ffmpeg resize image failed: %w, output=%s, fallback_output=%s, cwebp_error=%v",
				fallbackErr,
				primaryOutput,
				fallbackOutput,
				cwebpErr,
			)
		}
		return nil
	}
	args = append(args, outputPath)
	if out, err := runFFmpegCombinedOutput(ctx, args...); err != nil {
		return fmt.Errorf("ffmpeg resize image failed: %w, output=%s", err, string(out))
	}
	return nil
}

func runFFmpegCombinedOutput(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	return cmd.CombinedOutput()
}

func runCWebPEncode(ctx context.Context, inputPath, outputPath string, quality int) ([]byte, error) {
	cwebpPath, err := exec.LookPath("cwebp")
	if err != nil {
		return nil, fmt.Errorf("cwebp not found: %w", err)
	}
	args := []string{
		"-q", strconv.Itoa(quality),
		inputPath,
		"-o", outputPath,
	}
	cmd := exec.CommandContext(ctx, cwebpPath, args...)
	return cmd.CombinedOutput()
}

func resizeImageToWebPViaCWebP(ctx context.Context, inputPath, outputPath, scaleExpr string, quality int) error {
	tmpFile, err := os.CreateTemp(filepath.Dir(outputPath), ".resize-webp-*.png")
	if err != nil {
		return fmt.Errorf("create resize temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	if closeErr := tmpFile.Close(); closeErr != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close resize temp file: %w", closeErr)
	}
	defer os.Remove(tmpPath)

	ffmpegArgs := []string{
		"-y",
		"-i", inputPath,
		"-vf", scaleExpr,
		"-frames:v", "1",
		tmpPath,
	}
	ffmpegOut, ffmpegErr := runFFmpegCombinedOutput(ctx, ffmpegArgs...)
	if ffmpegErr != nil {
		return fmt.Errorf("prepare resize frame failed: %w, output=%s", ffmpegErr, string(ffmpegOut))
	}
	cwebpOut, cwebpErr := runCWebPEncode(ctx, tmpPath, outputPath, quality)
	if cwebpErr != nil {
		return fmt.Errorf("cwebp encode failed: %w, output=%s", cwebpErr, string(cwebpOut))
	}
	return nil
}

func webpEncodeArgs(preferLibWebP bool, quality int) []string {
	if preferLibWebP {
		return []string{
			"-c:v", "libwebp",
			"-q:v", strconv.Itoa(quality),
			"-compression_level", "6",
			"-preset", "picture",
		}
	}
	return []string{
		"-c:v", "webp",
		"-q:v", strconv.Itoa(quality),
	}
}

func isEncoderUnavailableOutput(output, encoder string) bool {
	normalized := strings.ToLower(output)
	encoder = strings.ToLower(strings.TrimSpace(encoder))
	if encoder == "" {
		return false
	}
	return strings.Contains(normalized, fmt.Sprintf("unknown encoder '%s'", encoder)) ||
		strings.Contains(normalized, fmt.Sprintf(`unknown encoder "%s"`, encoder)) ||
		(strings.Contains(normalized, "encoder not found") && strings.Contains(normalized, encoder))
}

// CopyFile copies a file using OS file IO.
func CopyFile(dstPath, srcPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	dst, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer dst.Close()
	if _, err := dst.ReadFrom(src); err != nil {
		return err
	}
	return nil
}

func buildScaleExpr(width, height int, fit string) string {
	fit = filepath.Clean("/" + fit)
	fit = fit[1:]
	if fit == "" {
		fit = "inside"
	}
	switch fit {
	case "cover":
		wExpr := "iw"
		hExpr := "ih"
		if width > 0 {
			wExpr = strconv.Itoa(width)
		}
		if height > 0 {
			hExpr = strconv.Itoa(height)
		}
		return fmt.Sprintf("scale=%s:%s:force_original_aspect_ratio=increase,crop=%s:%s", wExpr, hExpr, wExpr, hExpr)
	case "contain":
		wExpr := "-1"
		hExpr := "-1"
		if width > 0 {
			wExpr = strconv.Itoa(width)
		}
		if height > 0 {
			hExpr = strconv.Itoa(height)
		}
		return fmt.Sprintf("scale=%s:%s:force_original_aspect_ratio=decrease,pad=%s:%s:(ow-iw)/2:(oh-ih)/2", wExpr, hExpr, wExpr, hExpr)
	default:
		wExpr := "-2"
		hExpr := "-2"
		if width > 0 {
			wExpr = strconv.Itoa(width)
		}
		if height > 0 {
			hExpr = strconv.Itoa(height)
		}
		return fmt.Sprintf("scale=%s:%s:force_original_aspect_ratio=decrease", wExpr, hExpr)
	}
}
