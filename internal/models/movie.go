package models

import "github.com/google/uuid"

// MovieUpdate 将影片身份与后续待补全的资料一起提交，不包含视频状态。
type MovieUpdate struct {
	VideoID, JobID                       uuid.UUID
	TMDBID                               int
	Title, Description, Poster, Backdrop string
	Metadata                             map[string]any
}

// MovieJob 的 ID 同时用于防止过期任务覆盖重刮结果。
type MovieJob struct {
	ID      uuid.UUID `json:"id"`
	VideoID uuid.UUID `json:"video_id"`
	Kind    string    `json:"kind"`
	Input   string    `json:"-"`
	Title   string    `json:"title"`
	Message string    `json:"message"`
	State   string    `json:"state"`
	TMDBID  int       `json:"-"`
}
