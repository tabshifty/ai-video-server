package ffmpeg

import (
	"slices"
	"strings"
	"testing"
)

func TestVideoToolboxDecode(t *testing.T) {
	const sdr = `{"streams":[{"codec_type":"video","codec_name":"hevc","width":1920,"height":1080,"pix_fmt":"yuv420p","field_order":"progressive","color_range":"tv"}],"format":{"format_name":"mov,mp4"}}`
	const dv = `{"streams":[{"codec_type":"video","codec_name":"hevc","width":3840,"height":2160,"pix_fmt":"yuv420p10le","color_range":"tv","color_transfer":"arib-std-b67","color_space":"bt2020nc","color_primaries":"bt2020","side_data_list":[{"side_data_type":"DOVI configuration record","dv_profile":8,"dv_bl_signal_compatibility_id":4},{"side_data_type":"Display Matrix","rotation":-90,"displaymatrix":"00000000: 0 65536 0\n00000001: -65536 0 0\n00000002: 141557760 0 1073741824"}]}],"format":{"format_name":"mov,mp4"}}`
	for _, tc := range []struct {
		name, raw string
		hdr, want bool
	}{
		{"HEVC", sdr, false, true},
		{"AVC", strings.ReplaceAll(sdr, "hevc", "h264"), false, true},
		{"DV84", dv, true, true},
		{"镜像", strings.ReplaceAll(dv, "-65536", "65536"), true, false},
		{"DV5", strings.ReplaceAll(dv, `"dv_profile":8`, `"dv_profile":5`), true, false},
		{"PQ", strings.ReplaceAll(dv, "arib-std-b67", "smpte2084"), true, false},
		{"不转SDR", dv, false, false},
		{"隔行", strings.ReplaceAll(sdr, "progressive", "tt"), false, false},
		{"全范围", strings.ReplaceAll(sdr, `"tv"`, `"pc"`), false, false},
		{"裁剪", strings.ReplaceAll(sdr, `"width":1920`, `"width":1920,"side_data_list":[{"side_data_type":"Frame Cropping","crop_left":2}]`), false, false},
		{"其他编码", strings.ReplaceAll(sdr, "hevc", "av1"), false, false},
		{"其他容器", strings.ReplaceAll(sdr, "mov,mp4", "mpegts"), false, false},
		{"需要缩放", strings.ReplaceAll(sdr, "1920", "5120"), false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := parseProbeOutput([]byte(tc.raw))
			if err != nil {
				t.Fatal(err)
			}
			w, h := p.DisplaySize()
			opts := TranscodeOptions{SourceWidth: w, SourceHeight: h, MaxVideoDimension: 4096, SampleStart: 2, SampleDuration: 5, AVCLevel52: true}
			if tc.hdr {
				opts.SDRFilter = SDRFilter(p.Compatibility)
			}
			opts.PreferHardwareDecode(p)
			args := buildTranscodeVideoArgs("in", "out", TranscodeProfileAVCCompat, opts)
			if !tc.want {
				assertArgAbsent(t, args, "-hwaccel")
				return
			}
			input := args[:slices.Index(args, "-i")]
			assertArgPair(t, input, "-hwaccel", "videotoolbox")
			assertArgPair(t, input, "-hwaccel_output_format", "videotoolbox_vld")
			assertArgPair(t, args, "-allow_sw", "0")
			assertArgPair(t, args, "-level:v", "5.2")
			assertArgPair(t, args, "-enc_time_base:v", "demux")
			if tc.hdr {
				assertArgPair(t, input, "-display_rotation:v:0", "0")
				assertArgPair(t, args, "-vf", "hwdownload,format=p010le,format=yuv420p10le,transpose=clock,"+opts.SDRFilter)
				assertArgPair(t, args, "-pix_fmt", "yuv420p")
			} else {
				assertArgAbsent(t, args, "-vf")
				assertArgPair(t, args, "-pix_fmt", "videotoolbox_vld")
			}
			opts.CopyVideo = true
			assertArgAbsent(t, buildTranscodeVideoArgs("in", "out", TranscodeProfileAVCCompat, opts), "-hwaccel")
		})
	}
}
