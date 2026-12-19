package ffmpeg

import "testing"

func TestPrimaryStream(t *testing.T) {
	raw := []byte(`{"streams":[{"codec_type":"video","codec_name":"mjpeg","width":100,"disposition":{"attached_pic":1}},{"codec_type":"video","codec_name":"hevc","width":1280,"height":720,"avg_frame_rate":"60000/1001","pix_fmt":"yuv420p10le","side_data_list":[{"rotation":90}]},{"codec_type":"audio","codec_name":"aac","bit_rate":"128000"}],"format":{"bit_rate":"2128000","duration":"10"}}`)
	p, e := parseProbeOutput(raw)
	if e != nil || p.Width != 1280 || p.BitrateKbps != 2000 || p.Codec != "hevc" {
		t.Fatalf("%+v %v", p, e)
	}
	c, e := parsePlaybackCompatibilityProbeOutput(raw)
	if e != nil || c.HDR || c.Codec != "hevc" {
		t.Fatalf("%+v %v", c, e)
	}
}

func TestUncertainContainerRate(t *testing.T) {
	p, e := parseProbeOutput([]byte(`{"streams":[{"codec_type":"video","codec_name":"hevc","avg_frame_rate":"60000/1001","side_data_list":[{"rotation":-90}]},{"codec_type":"audio"}],"format":{"bit_rate":"1234000"}}`))
	if e != nil || p.FPS < 59 || p.FPS > 60 || p.Rotation != 270 || p.BitrateKbps != 0 || p.BitrateSource != "unknown" {
		t.Fatalf("%+v %v", p, e)
	}
}

func TestInvalidFrameCropping(t *testing.T) {
	for _, crop := range []string{`"crop_left":-1`, `"crop_top":8,"crop_bottom":8`, `"crop_right":17`} {
		raw := []byte(`{"streams":[{"codec_type":"video","width":16,"height":16,"side_data_list":[{"side_data_type":"Frame Cropping",` + crop + `}]}]}`)
		if _, err := parseProbeOutput(raw); err == nil {
			t.Errorf("应拒绝无效裁剪 %s", crop)
		}
	}
}
