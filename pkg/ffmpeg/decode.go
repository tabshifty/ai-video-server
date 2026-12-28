package ffmpeg

import "strings"

// 零值沿用 FFmpeg 软件解码。只有直连模式会把硬件帧交给编码器。
type DecodeMode string

const (
	decodeDirect       DecodeMode = "videotoolbox"
	decodeHLG          DecodeMode = "videotoolbox_hlg"
	decodeHLGClockwise DecodeMode = "videotoolbox_hlg_clockwise"
)

// PreferHardwareDecode 只对已验证的输入和滤镜组合启用硬解。
// 仅支持单视频轨，确保 display_rotation:v:0 一定作用于映射的正片。
func (o *TranscodeOptions) PreferHardwareDecode(p VideoProbe) {
	o.Decode = ""
	if o.CopyVideo || p.VideoTracks != 1 || !strings.Contains(p.Format, "mp4") ||
		p.croppedWidth != 0 || p.unsupportedDecode || p.Width <= 0 || p.Height <= 0 ||
		p.Width%2 != 0 || p.Height%2 != 0 || max(p.Width, p.Height) > 4096 ||
		buildMaxDimensionScaleFilter(p.Width, p.Height, o.MaxVideoDimension) != "" {
		return
	}
	c := p.Compatibility
	if o.SDRFilter == "" {
		if (p.Codec == "h264" || p.Codec == "hevc") && c.PixelFormat == "yuv420p" &&
			!c.HDR && !c.DolbyVision && p.Rotation == 0 && !p.hasDisplayMatrix &&
			!strings.Contains(c.ColorSpace, "2020") && !strings.Contains(c.ColorPrimaries, "2020") {
			o.Decode = decodeDirect
		}
		return
	}
	if p.Codec != "hevc" || c.PixelFormat != "yuv420p10le" || !c.DolbyVision ||
		c.DolbyVisionProfile != 8 || c.DolbyVisionCompatID != 4 || c.ColorTransfer != "arib-std-b67" ||
		c.ColorSpace != "bt2020nc" || c.ColorPrimaries != "bt2020" || o.SDRFilter != SDRFilter(c) {
		return
	}
	switch {
	case p.Rotation == 0 && !p.hasDisplayMatrix:
		o.Decode = decodeHLG
	case p.Rotation == 270 && p.hasDisplayMatrix:
		o.Decode = decodeHLGClockwise
	}
}

// 手机竖拍 MOV 可能用画面高度作平移，把旋转后的坐标移回正象限。
// 只接受顺时针 90° 的单位矩阵或其标准平移，不能丢掉镜像、缩放等变换。
func clockwiseMatrix(raw string, height int) bool {
	v := matrixValues(raw)
	return len(v) == 9 && v[0] == 0 && v[1] == 65536 && v[2] == 0 && v[3] == -65536 && v[4] == 0 && v[5] == 0 &&
		(v[6] == 0 || v[6] == int64(height)*65536) && v[7] == 0 && v[8] == 1073741824
}
