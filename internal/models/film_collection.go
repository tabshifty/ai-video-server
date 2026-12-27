package models

import "github.com/google/uuid"

// AVCollectionOption 仅供单片编辑使用，不加载海报和成员统计。
type AVCollectionOption struct {
	ID     uuid.UUID `json:"id"`
	Title  string    `json:"title"`
	Active bool      `json:"active"`
	Joined bool      `json:"joined"`
}

type AVCollectionChanges struct {
	Add    []uuid.UUID `json:"add"`
	Remove []uuid.UUID `json:"remove"`
}

// FilmCollectionInput 使用空封面操作保留当前封面。
type FilmCollectionInput struct {
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	SortOrder    int32      `json:"sort_order"`
	Active       bool       `json:"active"`
	CoverAction  string     `json:"cover_action,omitempty"`
	CoverData    []byte     `json:"cover_data,omitempty"`
	CoverVideoID *uuid.UUID `json:"cover_video_id,omitempty"`
}

// FilmCollection 区分全部关联与当前可播放数量。
type FilmCollection struct {
	ID          uuid.UUID `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	SortOrder   int32     `json:"sort_order"`
	Active      bool      `json:"active"`
	PosterURL   string    `json:"poster_url"`
	MemberCount int       `json:"member_count"`
	VideoCount  int       `json:"video_count"`
}

// FilmCandidate 是后台选片列表中的一部影片。
type FilmCandidate struct {
	ID          uuid.UUID `json:"id"`
	Title       string    `json:"title"`
	Code        string    `json:"code"`
	ReleaseDate string    `json:"release_date,omitempty"`
	Actors      string    `json:"actors"`
	PosterURL   string    `json:"poster_url"`
	Joined      bool      `json:"joined"`
	Status      string    `json:"status"`
	Duration    int       `json:"duration"`
	Quality     string    `json:"quality"`
}
