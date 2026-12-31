package models

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Cloud download task statuses. The state machine is:
// pending -> submitting -> queued -> ready -> downloading -> completed,
// with failed (retryable terminal) and blocked (waiting for a human).
const (
	CloudDownloadPending     = "pending"
	CloudDownloadSubmitting  = "submitting"
	CloudDownloadQueued      = "queued"
	CloudDownloadReady       = "ready"
	CloudDownloadDownloading = "downloading"
	CloudDownloadCompleted   = "completed"
	CloudDownloadFailed      = "failed"
	CloudDownloadBlocked     = "blocked"
)

// Cloud download blocked reasons.
const (
	CloudBlockedLoginRequired  = "login_required"
	CloudBlockedQuotaExhausted = "quota_exhausted"
	CloudBlockedBrowserDown    = "browser_down"
	CloudBlockedNeedsAttention = "needs_attention"
)

// Cloud download task provenance. The first explicit action keeps its source;
// later submissions of the same info hash do not rewrite it.
const (
	CloudDownloadSourceLTX       = "ltx"
	CloudDownloadSourceForumPost = "forum_post"
	CloudDownloadSourceToolbox   = "toolbox"
	CloudDownloadSourceManual    = "manual"
)

// CloudDownloadBatchLimit is the maximum number of links one explicit batch
// submit may contain. It is enforced by both the handler and the service.
const CloudDownloadBatchLimit = 50

// Per-link outcomes for an explicit batch submit.
const (
	CloudBatchSubmitted        = "submitted"
	CloudBatchRetried          = "retried"
	CloudBatchSkippedCompleted = "skipped_completed"
	CloudBatchSkippedActive    = "skipped_active"
	CloudBatchDuplicate        = "duplicate"
	CloudBatchInvalid          = "invalid"
	CloudBatchFailed           = "failed"
)

var (
	// ErrCloudDownloadNotFound means the task id does not exist.
	ErrCloudDownloadNotFound = errors.New("cloud: download task not found")
	// ErrCloudDownloadNotRetryable means the task is not in a manual retry state.
	ErrCloudDownloadNotRetryable = errors.New("cloud: download task is not retryable")
	// ErrCloudLocalFileExists prevents an unnecessary second local copy.
	ErrCloudLocalFileExists = errors.New("本地文件仍在，无需重新下载")
	// ErrCloudLocalFileNotFound means the local-file request targets no task.
	ErrCloudLocalFileNotFound = errors.New("cloud: local file task not found")
	// ErrCloudLocalFileNotCompleted means only a completed download may be
	// discarded; active transfers still own the file.
	ErrCloudLocalFileNotCompleted = errors.New("cloud: local file deletion requires a completed task")
	// ErrCloudLocalFileImportActive means an import is still reading the file.
	ErrCloudLocalFileImportActive = errors.New("cloud: local file is being imported")
	// ErrCloudLocalFileNotRecorded means the task never recorded a local file.
	ErrCloudLocalFileNotRecorded = errors.New("cloud: local file path is not recorded")
	// ErrCloudLocalFileUnavailable means the stored path is not a managed
	// regular file inside DOWNLOAD_DIR.
	ErrCloudLocalFileUnavailable = errors.New("cloud: local file path is not managed")
)

// CloudLocalFilePreview describes the downloaded file before an explicit
// deletion. Absent files are reported, not treated as errors.
type CloudLocalFilePreview struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	// Managed reports that Path resolves inside DOWNLOAD_DIR. An unmanaged
	// path is shown but cannot be deleted.
	Managed bool `json:"managed"`
	Exists  bool `json:"exists"`
	Deleted bool `json:"deleted"`
}

// CloudDownloadTerminal reports whether a status needs no further work.
func CloudDownloadTerminal(status string) bool {
	return status == CloudDownloadCompleted || status == CloudDownloadFailed
}

// CloudDownloadFilter 仅用于管理端列表，归档与下载状态独立。
type CloudDownloadFilter struct {
	Filename      string
	Status        string
	IngestBatchID *uuid.UUID
	Archived      bool
}

// CloudProtocolDrive 表示文件已经在网盘，只需拉取到本地。
const CloudProtocolDrive = "drive"

// CloudDownloadTask tracks an external link or a selected 115 file.
type CloudDownloadTask struct {
	MagnetState   string      `json:"magnet_state,omitempty"`
	MagnetNote    string      `json:"magnet_note,omitempty"`
	Target        CloudTarget `json:"target"`
	PreVideoID    *uuid.UUID  `json:"pre_video_id,omitempty"`
	CloudOnly     bool        `json:"cloud_only,omitempty"`
	ID            int64       `json:"id"`
	PostID        *uuid.UUID  `json:"post_id"`
	PostTitle     string      `json:"post_title"`
	Source        string      `json:"source"`
	Protocol      string      `json:"protocol"`
	InfoHash      string      `json:"info_hash"`
	SourceURL     string      `json:"source_url"`
	DeclaredName  string      `json:"declared_name"`
	DeclaredSize  *int64      `json:"declared_size"`
	Status        string      `json:"status"`
	BlockedReason string      `json:"blocked_reason"`
	ErrorMessage  string      `json:"error_message"`
	RetryCount    int         `json:"retry_count"`
	PickCode      string      `json:"pick_code"`
	// CloudPlaybackLinked 表示该文件仍是视频播放源，与任务创建时的 CloudOnly 模式独立。
	CloudPlaybackLinked bool `json:"cloud_playback_linked"`
	// CloudFileID is 115's delete_file_id (the actual cloud file); CloudParentID
	// is its wp_path_id. They are deliberately separate from the 115 task's
	// file_id, which can be the parent cloud-download directory.
	CloudFileID       string     `json:"-"`
	DriveSHA1         string     `json:"-"`
	CloudParentID     string     `json:"-"`
	CloudUserID       string     `json:"-"`
	CloudFileCategory int        `json:"-"`
	CloudStatus       string     `json:"cloud_status"`
	ProgressPercent   *float64   `json:"progress_percent"`
	ProgressUpdatedAt *time.Time `json:"progress_updated_at"`
	LocalPath         string     `json:"local_path"`
	// DownloadTriggeredAt is set exactly once before the native download is
	// triggered, so a redelivered job does not start a second local copy.
	DownloadTriggeredAt *time.Time `json:"download_triggered_at"`
	// GuardTransfer 只用于识别历史受管续传。凭据不下发，新任务由 115 浏览器下载。
	GuardTransfer *uuid.UUID `json:"-"`
	// LocalFileDeletedAt marks an explicit admin deletion of the downloaded
	// file. Local cleanup is orthogonal to the 115 download result, so the
	// task keeps status=completed; LocalPath stays as history.
	LocalFileDeletedAt *time.Time `json:"local_file_deleted_at"`
	LocalFileDeletedBy *uuid.UUID `json:"local_file_deleted_by"`
	CreatedBy          *uuid.UUID `json:"created_by"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	StartedAt          *time.Time `json:"started_at"`
	FinishedAt         *time.Time `json:"finished_at"`
	ArchivedAt         *time.Time `json:"archived_at,omitempty"`
	// IngestBatchID binds this task to one batch ingest. A task belongs to at
	// most one batch, mirroring how Source is claimed by the first explicit
	// action; later batches keep the original binding.
	IngestBatchID *uuid.UUID `json:"ingest_batch_id,omitempty"`
	// IngestTitle is the final per-link title captured when the batch was
	// submitted (title_mode=filename). Empty means the batch title applies.
	IngestTitle string `json:"ingest_title,omitempty"`
	// IngestForced records that the admin released this link although its
	// declared suffix could not be recognised as a video. It is a label, not a
	// promise: the import stage still probes the real content.
	IngestForced bool `json:"ingest_forced,omitempty"`
	// Import is the explicit media-library import summary, when one exists.
	Import *CloudDownloadImportSummary `json:"import,omitempty"`
	// DramaImport is the short-drama import batch summary, when one exists.
	DramaImport *CloudDownloadDramaImportSummary `json:"drama_import,omitempty"`
	// FileDeletion is the optional 115 recycle-bin cleanup summary.
	FileDeletion *CloudDownloadFileDeletionSummary `json:"file_deletion,omitempty"`
}

// MarshalJSON 保持旧任务的管理接口，网盘选择产生的提取码仅用于后台下载。
func (t CloudDownloadTask) MarshalJSON() ([]byte, error) {
	type task CloudDownloadTask
	if t.Protocol == CloudProtocolDrive {
		t.PickCode = ""
	}
	return json.Marshal(task(t))
}

// CloudDownloadStatus is the compact per-hash view used by the forum list.
type CloudDownloadStatus struct {
	IngestBatchID    *uuid.UUID `json:"ingest_batch_id,omitempty"`
	ImportStatus     string     `json:"import_status,omitempty"`
	LocalFileDeleted bool       `json:"local_file_deleted,omitempty"`
	TaskID           int64      `json:"task_id"`
	Status           string     `json:"status"`
	BlockedReason    string     `json:"blocked_reason"`
}

// CloudDownloadBatchItem is one link's outcome in an explicit batch submit.
type CloudDownloadBatchItem struct {
	// Attached indicates actual batch membership, independently of download status.
	Attached bool   `json:"attached,omitempty"`
	Link     string `json:"link"`
	InfoHash string `json:"info_hash,omitempty"`
	Status   string `json:"status"`
	TaskID   *int64 `json:"task_id,omitempty"`
	Message  string `json:"message,omitempty"`
	// Forced marks a link the admin explicitly released although its declared
	// filename could not be recognised as a video. It only promises that the
	// download runs; the import stage still probes the real content.
	Forced bool `json:"forced,omitempty"`
}

// CloudDownloadBatchSummary counts item outcomes for the batch response.
type CloudDownloadBatchSummary struct {
	Total            int `json:"total"`
	Submitted        int `json:"submitted"`
	Retried          int `json:"retried"`
	SkippedCompleted int `json:"skipped_completed"`
	SkippedActive    int `json:"skipped_active"`
	Duplicate        int `json:"duplicate"`
	Invalid          int `json:"invalid"`
	Failed           int `json:"failed"`
	Forced           int `json:"forced"`
}

// CloudDownloadBatchResult is returned by the explicit batch endpoint.
type CloudDownloadBatchResult struct {
	Items   []CloudDownloadBatchItem  `json:"items"`
	Summary CloudDownloadBatchSummary `json:"summary"`
}

// CloudDownloadDramaImportSummary lets the task list hide or relabel the
// "导入为短剧" action once a batch already exists.
type CloudDownloadDramaImportSummary struct {
	ID            uuid.UUID `json:"id"`
	Status        string    `json:"status"`
	DramaID       uuid.UUID `json:"drama_id"`
	DramaTitle    string    `json:"drama_title"`
	ImportedFiles int       `json:"imported_files"`
	FailedFiles   int       `json:"failed_files"`
}

// CloudTarget 是提交时选定的目录，不能替代下载完成后 115 返回的实际父目录。
type CloudTarget struct {
	ID      string `json:"id,omitempty"`
	Path    string `json:"path,omitempty"`
	Account string `json:"account,omitempty"`
}

// DriveMagnet 标识视频管理发起的免落盘、手动选片任务。
func (t CloudDownloadTask) DriveMagnet() bool {
	return t.Source != CloudDownloadSourceLTX && t.Protocol == "magnet" && t.CloudOnly && t.IngestBatchID == nil
}
