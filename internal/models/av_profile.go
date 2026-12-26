package models

import (
	"time"

	"github.com/google/uuid"
)

type AVContent struct {
	// 只记录已采用的站点译文，供重新聚合时核对原文与来源。
	Adopted      map[string]LTXText  `json:"adopted,omitempty"`
	OriginalCode string              `json:"original_code,omitempty"`
	Fields       map[string]string   `json:"fields"`
	Sources      map[string]string   `json:"sources"`
	Locks        map[string]bool     `json:"locks"`
	Orders       map[string][]string `json:"orders"`
	Artwork      []AVArtwork         `json:"artwork"`
}

// AVPortraitVariant 同时标识鉴权图片请求和本地缓存版本。
const AVPortraitVariant = "portrait-v2"

type AVArtwork struct {
	OriginalID string    `json:"original_id,omitempty"`
	Hash       string    `json:"hash"`
	ID         uuid.UUID `json:"id"`
	Kind       string    `json:"kind"`
	Site       string    `json:"site"`
	Width      int       `json:"width"`
	Height     int       `json:"height"`
}

type AVProfile struct {
	ID       uuid.UUID `json:"id"`
	Code     string    `json:"code"`
	Revision int64     `json:"revision"`
	AVContent
	Versions []string     `json:"versions"`
	History  []AVSnapshot `json:"history"`
}

type AVSnapshot struct {
	JobID  int64             `json:"job_id,omitempty"`
	Site   string            `json:"site"`
	Result string            `json:"result"`
	At     time.Time         `json:"at"`
	Fields map[string]string `json:"fields"`
}

type AVJob struct {
	DateReview string     `json:"date_review,omitempty"`
	Profile    *uuid.UUID `json:"-"`
	ID         int64      `json:"id"`
	Video      uuid.UUID  `json:"video"`
	Attempt    uuid.UUID  `json:"-"`
	Batch      uuid.UUID  `json:"batch"`
	Mode       string     `json:"mode"`
	Site       string     `json:"site"`
	Title      string     `json:"title"`
	State      string     `json:"state"`
	Message    string     `json:"message"`
}
