package models

import (
	"time"

	"github.com/google/uuid"
)

// PlaybackError 只保存结构化诊断字段，影片标题从视频表查询。
type PlaybackError struct {
	ID         int64     `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	VideoID    uuid.UUID `json:"video_id"`
	Title      string    `json:"title"`
	Entry      string    `json:"entry"`
	Device     string    `json:"device"`
	Version    string    `json:"version"`
	PositionMS int64     `json:"position_ms"`
	Retries    int       `json:"retries"`
	Code       string    `json:"code"`
	Cause      string    `json:"cause"`
	HTTPStatus int       `json:"http_status"`
}

// PlaybackErrorFilter 使用接收时间和递减主键分页。
type PlaybackErrorFilter struct {
	From, To             *time.Time
	Device, Video, Entry string
	Before               int64
}
