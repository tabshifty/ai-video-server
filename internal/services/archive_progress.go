package services

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
)

type ArchiveCursor struct {
	Revision int64     `json:"revision"`
	Attempt  uuid.UUID `json:"attempt"`
}

type ArchiveJobChange struct {
	Snapshot  json.RawMessage `json:"snapshot,omitempty"`
	ID        uuid.UUID       `json:"id"`
	FileID    uuid.UUID       `json:"file_id"`
	State     string          `json:"state"`
	LastError string          `json:"last_error"`
	Status    string          `json:"status"`
	Reason    string          `json:"reason"`
	VideoID   *uuid.UUID      `json:"linked_video_id"`
	ImageID   *uuid.UUID      `json:"linked_image_id"`
}

type ArchiveProgress struct {
	ArchiveCursor
	HasPartialFiles bool               `json:"has_partial_files"`
	Version         int64              `json:"version"`
	Status          string             `json:"status"`
	Title           string             `json:"title"`
	LastError       string             `json:"last_error"`
	Extract         json.RawMessage    `json:"extract"`
	Changes         []ArchiveJobChange `json:"changes"`
}

// 读取完整清单前记录游标，加载期间的状态变化会在下次轮询重放。
func (s *ArchiveImportService) archiveCursor(ctx context.Context, id uuid.UUID) (ArchiveCursor, error) {
	var c ArchiveCursor
	err := s.db.QueryRow(ctx, `SELECT progress_revision,COALESCE(extract_attempt,'00000000-0000-0000-0000-000000000000') FROM archive_import_batches WHERE id=$1`, id).Scan(&c.Revision, &c.Attempt)
	return c, err
}

// 作业更新和批次游标在同一事务提交。按批次串行分配，避免按时间戳轮询丢失迟提交的作业。
func (s *ArchiveImportService) ArchiveProgress(ctx context.Context, id uuid.UUID, since int64) (ArchiveProgress, error) {
	r := ArchiveProgress{Changes: []ArchiveJobChange{}}
	err := s.db.QueryRow(ctx, `SELECT b.progress_revision,COALESCE(b.extract_attempt,'00000000-0000-0000-0000-000000000000'),
 COALESCE(w.version,0),b.status,b.title,b.last_error,b.extract_progress,
 CASE WHEN b.status='failed' AND w.batch_id IS NULL THEN EXISTS(SELECT 1 FROM archive_import_files f WHERE f.batch_id=b.id) ELSE false END
 FROM archive_import_batches b LEFT JOIN archive_import_workspaces w ON b.id=w.batch_id WHERE b.id=$1`, id).Scan(&r.Revision, &r.Attempt, &r.Version, &r.Status, &r.Title, &r.LastError, &r.Extract, &r.HasPartialFiles)
	if err != nil || since < 0 || since >= r.Revision || r.Version == 0 {
		return r, err
	}
	rows, err := s.db.Query(ctx, `SELECT DISTINCT ON (j.file_id) j.id,j.file_id,j.state,j.last_error,f.status,f.reason,f.linked_video_id,f.linked_image_id,
 CASE WHEN j.snapshot ? 'submission_id' THEN j.snapshot END
 FROM archive_import_workspace_jobs j JOIN archive_import_files f ON f.id=j.file_id
 WHERE j.batch_id=$1 AND j.progress_revision>$2 AND j.progress_revision<=$3
 ORDER BY j.file_id,j.progress_revision DESC`, id, since, r.Revision)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	for rows.Next() {
		var c ArchiveJobChange
		if err = rows.Scan(&c.ID, &c.FileID, &c.State, &c.LastError, &c.Status, &c.Reason, &c.VideoID, &c.ImageID, &c.Snapshot); err != nil {
			return r, err
		}
		r.Changes = append(r.Changes, c)
	}
	return r, rows.Err()
}
