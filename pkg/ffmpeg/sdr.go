package ffmpeg

import "strings"

// SDRFilter 同时用于正式编码和评分的参考画面，避免把色调映射本身当作压缩损失。
// 普通 HDR 和带兼容基础层的杜比视界走 swscale。非兼容层（如 Profile 5）
// 必须能解析杜比元数据，不能当成 PQ 直接处理，否则肤色可能变绿。
func SDRFilter(c PlaybackCompatibilityProbe) string {
	filter := "scale=out_primaries=bt709:out_transfer=bt709:out_color_matrix=bt709:out_range=tv:intent=perceptual"
	if c.DolbyVision {
		switch {
		case c.DolbyVisionProfile == 7, c.DolbyVisionProfile == 8 && c.DolbyVisionCompatID == 1:
			filter += ":in_transfer=smpte2084:in_primaries=bt2020:in_color_matrix=bt2020nc"
		case c.DolbyVisionProfile == 8 && c.DolbyVisionCompatID == 4:
			filter += ":in_transfer=arib-std-b67:in_primaries=bt2020:in_color_matrix=bt2020nc"
		case c.DolbyVisionProfile == 8 && c.DolbyVisionCompatID == 2:
			filter += ":in_transfer=bt709:in_primaries=bt709:in_color_matrix=bt709"
		default:
			filter = "libplacebo=apply_dolbyvision=true:colorspace=bt709:color_primaries=bt709:color_trc=bt709:range=tv:format=yuv420p"
		}
	}
	filters := []string{filter, "format=yuv420p"}
	for _, name := range []string{"DOVI_RPU_BUFFER", "DOVI_METADATA", "MASTERING_DISPLAY_METADATA", "CONTENT_LIGHT_LEVEL", "DYNAMIC_HDR_PLUS", "DYNAMIC_HDR_VIVID"} {
		filters = append(filters, "sidedata=mode=delete:type="+name)
	}
	return strings.Join(filters, ",")
}
