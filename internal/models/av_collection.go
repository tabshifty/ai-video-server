package models

import "github.com/google/uuid"

// AVCollectionInput 使用空封面操作保留当前封面。
type AVCollectionInput struct {
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	SortOrder    int32      `json:"sort_order"`
	Active       bool       `json:"active"`
	CoverAction  string     `json:"cover_action,omitempty"`
	CoverData    []byte     `json:"cover_data,omitempty"`
	CoverVideoID *uuid.UUID `json:"cover_video_id,omitempty"`
}

// AVCollection 区分全部关联与当前可播放数量。
type AVCollection struct {
	ID          uuid.UUID `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	SortOrder   int32     `json:"sort_order"`
	Active      bool      `json:"active"`
	PosterURL   string    `json:"poster_url"`
	MemberCount int       `json:"member_count"`
	VideoCount  int       `json:"video_count"`
}

// AVCandidate 是后台选片列表中的一个视频。
type AVCandidate struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	Code      string    `json:"code"`
	Actors    string    `json:"actors"`
	PosterURL string    `json:"poster_url"`
	Joined    bool      `json:"joined"`
	Status    string    `json:"status"`
	Duration  int       `json:"duration"`
	Quality   string    `json:"quality"`
}
