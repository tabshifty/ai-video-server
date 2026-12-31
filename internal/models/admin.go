package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type AdminStats struct {
	TotalVideos       int64          `json:"total_videos"`
	ShortVideos       int64          `json:"short_videos"`
	MovieVideos       int64          `json:"movie_videos"`
	AVVideos          int64          `json:"av_videos"`
	DramaCount        int64          `json:"drama_count"`
	DramaEpisodeCount int64          `json:"drama_episode_count"`
	TotalUsers        int64          `json:"total_users"`
	TodayUploads      int64          `json:"today_uploads"`
	QueueAvailable    bool           `json:"queue_available"`
	QueueLength       int64          `json:"queue_length"`
	DiskTotalBytes    uint64         `json:"disk_total_bytes"`
	DiskFreeBytes     uint64         `json:"disk_free_bytes"`
	WeeklyUploadTrend []DailyUploads `json:"weekly_upload_trend"`
}

type DailyUploads struct {
	Day   string `json:"day"`
	Count int64  `json:"count"`
}

type AVScraperSiteConfig struct {
	Network              AVNetwork           `json:"network"`
	EnabledSites         []string            `json:"enabled_sites"`
	CategorySiteOrder    map[string][]string `json:"category_site_order"`
	PosterCropEnabled    bool                `json:"poster_crop_enabled"`
	PosterCropMode       string              `json:"poster_crop_mode"`
	PosterCropConfigured bool                `json:"-"`
}

type AdminSubtitleSummary struct {
	Local    int  `json:"local"`
	Cloud    int  `json:"cloud"`
	Embedded int  `json:"embedded"`
	SUP      bool `json:"sup"`
	Probed   *int `json:"probed"`
	Scanning bool `json:"scanning"`
	Failed   bool `json:"failed"`
}

type AdminVideoListItem struct {
	Subtitles       *AdminSubtitleSummary `json:"subtitles,omitempty"`
	CloudLinked     bool                  `json:"cloud_linked,omitempty"`
	Localizing      bool                  `json:"localizing,omitempty"`
	LocalizeFailed  bool                  `json:"localize_failed,omitempty"`
	CloudOnly       bool                  `json:"cloud_only,omitempty"`
	ID              uuid.UUID             `json:"id"`
	Title           string                `json:"title"`
	Type            string                `json:"type"`
	Status          string                `json:"status"`
	Thumbnail       string                `json:"thumbnail"`
	UploadUserID    *uuid.UUID            `json:"upload_user_id"`
	UploadUser      string                `json:"upload_user"`
	DurationSeconds int                   `json:"duration_seconds"`
	// FileSize 是列表展示口径：优先 transcoded_file_size（转码后大小），
	// 缺失时回落到 file_hashes.file_size（上传原始大小），两者都无则为 0。
	FileSize  int64     `json:"file_size"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type AdminVideoDetail struct {
	CloudOnly          bool                   `json:"cloud_only,omitempty"`
	ID                 uuid.UUID              `json:"id"`
	UserID             *uuid.UUID             `json:"user_id"`
	ImageCollectionID  *uuid.UUID             `json:"image_collection_id"`
	Title              string                 `json:"title"`
	Description        string                 `json:"description"`
	Type               string                 `json:"type"`
	Status             string                 `json:"status"`
	DurationSeconds    int                    `json:"duration_seconds"`
	TranscodedFileSize *int64                 `json:"transcoded_file_size"`
	Width              int                    `json:"width"`
	Height             int                    `json:"height"`
	OriginalPath       string                 `json:"original_path"`
	TranscodedPath     string                 `json:"transcoded_path"`
	ThumbnailPath      string                 `json:"thumbnail_path"`
	Metadata           json.RawMessage        `json:"metadata"`
	Tags               []string               `json:"tags"`
	Actors             []AdminVideoActor      `json:"actors"`
	Collections        []AdminVideoCollection `json:"collections"`
	AVOptions          []AVCollectionOption   `json:"av_collection_options"`
	ImageCollection    *AdminImageCollection  `json:"image_collection,omitempty"`
	CreatedAt          time.Time              `json:"created_at"`
	UpdatedAt          time.Time              `json:"updated_at"`
}

type AdminVideoSubtitle struct {
	ID            uuid.UUID       `json:"id"`
	VideoID       uuid.UUID       `json:"video_id"`
	SourceType    string          `json:"source_type"`
	Status        string          `json:"status"`
	LanguageCode  string          `json:"language_code"`
	Label         string          `json:"label"`
	Format        string          `json:"format"`
	MIMEType      string          `json:"mime_type"`
	StoredPath    string          `json:"stored_path"`
	FileSize      int64           `json:"file_size"`
	IsDefault     bool            `json:"is_default"`
	SortOrder     int             `json:"sort_order"`
	Metadata      json.RawMessage `json:"metadata"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
	EmbeddedIndex int             `json:"embedded_index"`
}

type VideoTagStat struct {
	Tag       string `json:"tag"`
	UsedCount int64  `json:"used_count"`
}

type AdminVideoActor struct {
	Aliases    []string  `json:"aliases,omitempty"`
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	AvatarURL  string    `json:"avatar_url"`
	Active     bool      `json:"active"`
	BindSource string    `json:"bind_source"`
}

type AdminVideoCollection struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CoverURL  string    `json:"cover_url"`
	SortOrder int       `json:"sort_order"`
	Active    bool      `json:"active"`
}

type AdminVideoFilter struct {
	Page         int
	PageSize     int
	Keyword      string
	Type         string
	Status       string
	CollectionID *uuid.UUID
	User         string
	Tag          string
	StartTime    *time.Time
	EndTime      *time.Time
	SortBy       string
	SortOrder    string
}

type AdminBatchVideoPatch struct {
	UpdateTitle             bool
	Title                   string
	UpdateCollectionIDs     bool
	CollectionIDs           []uuid.UUID
	UpdateImageCollectionID bool
	ImageCollectionID       *uuid.UUID
	UpdateTags              bool
	Tags                    []string
	TagsMode                string
}

type AdminUserListItem struct {
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// TranscodeFailureSummary 独立于状态筛选与分页，可限定到一部视频。
type TranscodeFailureSummary struct {
	Pending    int `json:"pending"`
	Running    int `json:"running"`
	Attempts   int `json:"attempts"`
	Videos     int `json:"videos"`
	Unresolved int `json:"unresolved"`
}

type AdminTaskListItem struct {
	CanRetry              bool            `json:"can_retry"`
	VideoStatus           string          `json:"video_status"`
	Compression           json.RawMessage `json:"compression,omitempty"`
	ID                    int64           `json:"id"`
	VideoID               *uuid.UUID      `json:"video_id"`
	VideoTitle            string          `json:"video_title"`
	UserID                *uuid.UUID      `json:"user_id"`
	Status                string          `json:"status"`
	RetryCount            int             `json:"retry_count"`
	VideoFailureCount     int             `json:"video_failure_count"`
	FailureKind           string          `json:"failure_kind,omitempty"`
	Error                 string          `json:"error"`
	StartedAt             *time.Time      `json:"started_at"`
	FinishedAt            *time.Time      `json:"finished_at"`
	SourceDurationSeconds *int            `json:"source_duration_seconds"`
	ProcessedSeconds      *int            `json:"processed_seconds"`
	RemainingSeconds      *int            `json:"remaining_seconds"`
	ProgressPercent       *float64        `json:"progress_percent"`
	ProgressUpdatedAt     *time.Time      `json:"progress_updated_at"`
}

type AdminPasswordVaultEntry struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Account   string    `json:"account"`
	URL       string    `json:"url"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type AdminPasswordVaultInput struct {
	Name     string `json:"name"`
	Account  string `json:"account"`
	Password string `json:"password"`
	URL      string `json:"url"`
	Note     string `json:"note"`
}

type AdminActor struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Aliases    []string  `json:"aliases"`
	Gender     string    `json:"gender"`
	Country    string    `json:"country"`
	BirthDate  string    `json:"birth_date"`
	AvatarURL  string    `json:"avatar_url"`
	Source     string    `json:"source"`
	ExternalID string    `json:"external_id"`
	Notes      string    `json:"notes"`
	Active     bool      `json:"active"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type AdminActorInput struct {
	Name       string   `json:"name"`
	Aliases    []string `json:"aliases"`
	Gender     string   `json:"gender"`
	Country    string   `json:"country"`
	BirthDate  string   `json:"birth_date"`
	AvatarURL  string   `json:"avatar_url"`
	Source     string   `json:"source"`
	ExternalID string   `json:"external_id"`
	Notes      string   `json:"notes"`
	Active     bool     `json:"active"`
}

type AdminCollection struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CoverURL    string    `json:"cover_url"`
	SortOrder   int       `json:"sort_order"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type AdminCollectionInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	CoverURL    string `json:"cover_url"`
	SortOrder   int    `json:"sort_order"`
	Active      bool   `json:"active"`
}

type AdminImageListItem struct {
	ID           uuid.UUID  `json:"id"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	Status       string     `json:"status"`
	Active       bool       `json:"active"`
	StoredPath   string     `json:"stored_path"`
	StoredMIME   string     `json:"stored_mime"`
	FileSize     int64      `json:"file_size"`
	Width        int        `json:"width"`
	Height       int        `json:"height"`
	UploadUser   string     `json:"upload_user"`
	UploadUserID *uuid.UUID `json:"upload_user_id"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type AdminImageActor struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	AvatarURL  string    `json:"avatar_url"`
	Active     bool      `json:"active"`
	BindSource string    `json:"bind_source"`
}

type AdminImageCollection struct {
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	Description    string     `json:"description"`
	CoverURL       string     `json:"cover_url"`
	ManualCoverURL string     `json:"manual_cover_url"`
	CoverImageID   *uuid.UUID `json:"cover_image_id"`
	SortOrder      int        `json:"sort_order"`
	Active         bool       `json:"active"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type AdminImageDetail struct {
	ID           uuid.UUID              `json:"id"`
	UserID       *uuid.UUID             `json:"user_id"`
	Title        string                 `json:"title"`
	Description  string                 `json:"description"`
	Status       string                 `json:"status"`
	Active       bool                   `json:"active"`
	OriginalPath string                 `json:"original_path"`
	StoredPath   string                 `json:"stored_path"`
	OriginalMIME string                 `json:"original_mime"`
	StoredMIME   string                 `json:"stored_mime"`
	OriginalExt  string                 `json:"original_ext"`
	StoredExt    string                 `json:"stored_ext"`
	FileSize     int64                  `json:"file_size"`
	Width        int                    `json:"width"`
	Height       int                    `json:"height"`
	Metadata     json.RawMessage        `json:"metadata"`
	Actors       []AdminImageActor      `json:"actors"`
	Collections  []AdminImageCollection `json:"collections"`
	CreatedAt    time.Time              `json:"created_at"`
	UpdatedAt    time.Time              `json:"updated_at"`
}

type AdminImageFilter struct {
	Page         int
	PageSize     int
	Keyword      string
	Status       string
	Active       *bool
	StoredMIMEs  []string
	ActorID      *uuid.UUID
	CollectionID *uuid.UUID
}

type AdminImageCollectionInput struct {
	Name         string     `json:"name"`
	Description  string     `json:"description"`
	CoverURL     string     `json:"cover_url"`
	CoverImageID *uuid.UUID `json:"cover_image_id"`
	SortOrder    int        `json:"sort_order"`
	Active       bool       `json:"active"`
}

type AdminTvAppReleaseFilter struct {
	Page             int
	PageSize         int
	ClientType       string
	Keyword          string
	Status           string
	ABICompleteness  string
	CurrentPublished bool
}

type AdminTvAppReleaseABIItem struct {
	ID           int64           `json:"id"`
	ReleaseID    int64           `json:"release_id"`
	ABI          string          `json:"abi"`
	FileName     string          `json:"file_name"`
	StoredPath   string          `json:"stored_path"`
	FileSize     int64           `json:"file_size"`
	MIMEType     string          `json:"mime_type"`
	SHA256       string          `json:"sha256"`
	IsDebuggable bool            `json:"is_debuggable"`
	UploadedAt   time.Time       `json:"uploaded_at"`
	ReplacedAt   *time.Time      `json:"replaced_at,omitempty"`
	UploadUserID *uuid.UUID      `json:"upload_user_id,omitempty"`
	UploadUser   string          `json:"upload_user"`
	Metadata     json.RawMessage `json:"metadata"`
}

type AdminTvAppReleaseListItem struct {
	ID                  int64                      `json:"id"`
	ClientType          string                     `json:"client_type"`
	PackageName         string                     `json:"package_name"`
	VersionCode         int64                      `json:"version_code"`
	VersionName         string                     `json:"version_name"`
	ReleaseNotes        string                     `json:"release_notes"`
	Remarks             string                     `json:"remarks"`
	PublishStatus       string                     `json:"publish_status"`
	PublishedAt         *time.Time                 `json:"published_at,omitempty"`
	LastStatusChangedAt time.Time                  `json:"last_status_changed_at"`
	OriginalUploadedAt  time.Time                  `json:"original_uploaded_at"`
	CreatedAt           time.Time                  `json:"created_at"`
	UpdatedAt           time.Time                  `json:"updated_at"`
	LatestRecommended   bool                       `json:"latest_recommended"`
	VisibleToFamily     bool                       `json:"visible_to_family"`
	MissingABIs         []string                   `json:"missing_abis"`
	UploadedABIs        []string                   `json:"uploaded_abis"`
	ABIComplete         bool                       `json:"abi_complete"`
	ABIItems            []AdminTvAppReleaseABIItem `json:"abi_items"`
}

type AdminTvAppReleaseDetail = AdminTvAppReleaseListItem

type AdminTvAppReleaseUpdateInput struct {
	ReleaseNotes string `json:"release_notes"`
	Remarks      string `json:"remarks"`
}

type AdminTvAppReleasePublishInput struct {
	ReleaseNotes string `json:"release_notes"`
	Remarks      string `json:"remarks"`
}

type AVNetwork struct {
	Enabled bool                    `json:"enabled"`
	Proxy   string                  `json:"proxy"`
	Sites   map[string]AVSitePolicy `json:"sites"`
}
type AVSitePolicy struct {
	Mode       string  `json:"mode"`
	Proxy      string  `json:"proxy"`
	Connect    int     `json:"connect"`
	Timeout    int     `json:"timeout"`
	Retries    int     `json:"retries"`
	Rate       float64 `json:"rate"`
	Concurrent int     `json:"concurrent"`
}
