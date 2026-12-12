package models

import (
	"time"

	"github.com/google/uuid"
)

// RotationBatch holds the preview and execution summary of a direction correction batch.
type RotationBatch struct {
	ID             uuid.UUID           `json:"id"`
	Angle          int                 `json:"angle"`
	CreatedAt      time.Time           `json:"created_at"`
	PreviewedAt    *time.Time          `json:"previewed_at"`
	SubmittedAt    *time.Time          `json:"submitted_at"`
	FinishedAt     *time.Time          `json:"finished_at"`
	TemporaryBytes int64               `json:"temporary_bytes"`
	Counts         RotationBatchCounts `json:"counts"`
}

// RotationBatchCounts describes the mutually exclusive item states in a batch.
type RotationBatchCounts struct {
	Total     int `json:"total"`
	Checking  int `json:"checking"`
	Ready     int `json:"ready"`
	Queued    int `json:"queued"`
	Starting  int `json:"starting"`
	Cleanup   int `json:"cleanup"`
	Succeeded int `json:"succeeded"`
	Skipped   int `json:"skipped"`
	Failed    int `json:"failed"`
	Stopped   int `json:"stopped"`
}

// RotationBatchItem uses its own ID as the existing single-video job ID.
type RotationBatchItem struct {
	ID             uuid.UUID `json:"id"`
	BatchID        uuid.UUID `json:"-"`
	RequestedBy    uuid.UUID `json:"-"`
	VideoID        uuid.UUID `json:"video_id"`
	Title          string    `json:"title"`
	Angle          int       `json:"-"`
	Status         string    `json:"status"`
	Version        string    `json:"-"`
	Reason         string    `json:"reason"`
	TemporaryBytes int64     `json:"temporary_bytes"`
	Progress       float64   `json:"progress"`
}
