package models

import (
	"time"

	"github.com/google/uuid"
)

// Drama is a short drama: a single-season, episode-ordered short-form series.
type Drama struct {
	ID          uuid.UUID `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	CoverPath   string    `json:"-"`
	CoverURL    string    `json:"cover_url"`
	Year        *int      `json:"year"`
	Region      string    `json:"region"`
	Tags        []string  `json:"tags"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	EpisodeCount      int `json:"episode_count"`
	ReadyEpisodeCount int `json:"ready_episode_count"`
}

// DramaDetail is a drama with its ordered episodes.
type DramaDetail struct {
	Drama
	Episodes []DramaEpisode `json:"episodes"`
}

// DramaEpisode links one video row to an episode number inside a drama.
type DramaEpisode struct {
	VideoID            uuid.UUID `json:"video_id"`
	EpisodeNo          int       `json:"episode_no"`
	Title              string    `json:"title"`
	Status             string    `json:"status"`
	DurationSeconds    int       `json:"duration_seconds"`
	Width              int       `json:"width"`
	Height             int       `json:"height"`
	ThumbnailPath      string    `json:"-"`
	ThumbnailURL       string    `json:"thumbnail_url"`
	TranscodedFileSize int64     `json:"transcoded_file_size"`
	CreatedAt          time.Time `json:"created_at"`
}

// DramaListFilter is the admin list query for dramas.
type DramaListFilter struct {
	Keyword  string
	Status   string
	Page     int
	PageSize int
}

// DramaProgress is the last received per-account position inside one drama.
type DramaProgress struct {
	VideoID      uuid.UUID `json:"video_id"`
	WatchSeconds int       `json:"watch_seconds"`
	Completed    bool      `json:"completed"`
}

// PlayableDrama is the client catalog card, without storage paths or admin data.
type PlayableDrama struct {
	ID       uuid.UUID `json:"id"`
	Title    string    `json:"title"`
	CoverURL string    `json:"cover_url"`
}
