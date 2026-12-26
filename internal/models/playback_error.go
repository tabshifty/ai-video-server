package models

import (
	"time"

	"github.com/google/uuid"
)

// PlaybackError 只保存结构化诊断字段，影片标题从视频表查询。
type PlaybackError struct {
	ID          int64                `json:"id"`
	CreatedAt   time.Time            `json:"created_at"`
	VideoID     uuid.UUID            `json:"video_id"`
	Title       string               `json:"title"`
	Entry       string               `json:"entry"`
	Device      string               `json:"device"`
	Version     string               `json:"version"`
	PositionMS  int64                `json:"position_ms"`
	Retries     int                  `json:"retries"`
	Code        string               `json:"code"`
	Cause       string               `json:"cause"`
	HTTPStatus  int                  `json:"http_status"`
	Diagnostics *PlaybackDiagnostics `json:"diagnostics,omitempty"`
}

// PlaybackDiagnostics 仅记录选中的音视频格式和解码状态，不保存厂商异常原文。
type PlaybackDiagnostics struct {
	VideoDecoder   string  `json:"video_decoder,omitempty"`
	VideoMIME      string  `json:"video_mime,omitempty"`
	VideoCodec     string  `json:"video_codec,omitempty"`
	Width          int     `json:"width,omitempty"`
	Height         int     `json:"height,omitempty"`
	FrameRate      float64 `json:"frame_rate,omitempty"`
	AudioDecoder   string  `json:"audio_decoder,omitempty"`
	AudioMIME      string  `json:"audio_mime,omitempty"`
	AudioCodec     string  `json:"audio_codec,omitempty"`
	Channels       int     `json:"channels,omitempty"`
	SampleRate     int     `json:"sample_rate,omitempty"`
	FailedTrack    string  `json:"failed_track,omitempty"`
	FormatSupport  string  `json:"format_support,omitempty"`
	DiagnosticCode *int32  `json:"diagnostic_code,omitempty"`
}

// PlaybackErrorFilter 使用接收时间和递减主键分页。
type PlaybackErrorFilter struct {
	From, To             *time.Time
	Device, Video, Entry string
	Before               int64
}
