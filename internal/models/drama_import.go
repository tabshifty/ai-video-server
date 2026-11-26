package models

import (
	"time"

	"github.com/google/uuid"
)

// DramaImportBatch is one explicit import of a downloaded archive/directory
// into a short drama.
type DramaImportBatch struct {
	ID            uuid.UUID `json:"id"`
	CloudTaskID   *int64    `json:"cloud_task_id"`
	DramaID       uuid.UUID `json:"drama_id"`
	DramaTitle    string    `json:"drama_title"`
	SourcePath    string    `json:"source_path"`
	SourceKind    string    `json:"source_kind"`
	ArchiveFormat string    `json:"archive_format"`
	// EpisodeNo is the fixed episode number for single-file imports; 0 means
	// parse every file name inside an archive/directory.
	EpisodeNo       int        `json:"episode_no"`
	Status          string     `json:"status"`
	ReplaceExisting bool       `json:"replace_existing"`
	TotalFiles      int        `json:"total_files"`
	ImportedFiles   int        `json:"imported_files"`
	SkippedFiles    int        `json:"skipped_files"`
	FailedFiles     int        `json:"failed_files"`
	Error           string     `json:"error"`
	CreatedBy       *uuid.UUID `json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	FinishedAt      *time.Time `json:"finished_at"`

	Files []DramaImportFile `json:"files,omitempty"`
}

// DramaImportFile is one episode file candidate inside a batch.
type DramaImportFile struct {
	ID           int64      `json:"id"`
	RelativePath string     `json:"relative_path"`
	EpisodeNo    int        `json:"episode_no"`
	VideoID      *uuid.UUID `json:"video_id"`
	Status       string     `json:"status"`
	Reason       string     `json:"reason"`
	CreatedAt    time.Time  `json:"created_at"`
}

// DramaImportCreateInput is the admin request that starts an import.
type DramaImportCreateInput struct {
	DramaID         uuid.UUID `json:"drama_id"`
	Password        string    `json:"password"`
	ReplaceExisting bool      `json:"replace_existing"`
	EpisodeNo       int       `json:"episode_no"`
}

// DramaImportPreview describes the local source before starting an import.
type DramaImportPreview struct {
	SourceKind    string `json:"source_kind"`
	ArchiveFormat string `json:"archive_format"`
	FileName      string `json:"file_name"`
	EpisodeNo     int    `json:"episode_no"`
	FileCount     int    `json:"file_count"`
}
