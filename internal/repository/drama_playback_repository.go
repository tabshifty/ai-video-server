package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

// ListPlayableDramas returns only dramas with ready episodes in stable update order.
func (r *VideoRepository) ListPlayableDramas(ctx context.Context, page, size int) ([]models.PlayableDrama, int, error) {
	const visible = `EXISTS (SELECT 1 FROM drama_episodes e JOIN videos v ON v.id=e.video_id WHERE e.drama_id=d.id AND v.status='ready' AND v.type='drama')`
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM dramas d WHERE `+visible).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count playable dramas: %w", err)
	}
	rows, err := r.pool.Query(ctx, `SELECT d.id,d.title,d.cover_path,d.updated_at,
 (SELECT e.video_id FROM drama_episodes e JOIN videos v ON v.id=e.video_id WHERE e.drama_id=d.id AND v.status='ready' AND v.type='drama' ORDER BY e.episode_no LIMIT 1)
 FROM dramas d WHERE `+visible+` ORDER BY d.updated_at DESC,d.id DESC LIMIT $1 OFFSET $2`, size, (page-1)*size)
	if err != nil {
		return nil, 0, fmt.Errorf("list playable dramas: %w", err)
	}
	defer rows.Close()
	items := make([]models.PlayableDrama, 0, size)
	for rows.Next() {
		var d models.Drama
		var first uuid.UUID
		if err := rows.Scan(&d.ID, &d.Title, &d.CoverPath, &d.UpdatedAt, &first); err != nil {
			return nil, 0, fmt.Errorf("scan playable drama: %w", err)
		}
		cover := fmt.Sprintf("/api/v1/videos/%s/thumbnail", first)
		if d.CoverPath != "" {
			cover = fmt.Sprintf("/api/v1/dramas/%s/cover?v=%d", d.ID, d.UpdatedAt.Unix())
		}
		items = append(items, models.PlayableDrama{ID: d.ID, Title: d.Title, CoverURL: cover})
	}
	return items, total, rows.Err()
}

// GetDramaProgress reads only the authenticated account's last position.
func (r *VideoRepository) GetDramaProgress(ctx context.Context, userID, dramaID uuid.UUID) (*models.DramaProgress, error) {
	var p models.DramaProgress
	err := r.pool.QueryRow(ctx, `SELECT video_id,watch_seconds,completed FROM drama_watch_progress WHERE user_id=$1 AND drama_id=$2`, userID, dramaID).Scan(&p.VideoID, &p.WatchSeconds, &p.Completed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get drama progress: %w", err)
	}
	return &p, nil
}

// SaveDramaProgress validates membership and serializes writes through PostgreSQL's
// conflict row lock. The last accepted write wins, including offline replays.
func (r *VideoRepository) SaveDramaProgress(ctx context.Context, userID, dramaID uuid.UUID, p models.DramaProgress) error {
	tag, err := r.pool.Exec(ctx, `INSERT INTO drama_watch_progress(user_id,drama_id,video_id,watch_seconds,completed)
 SELECT $1,e.drama_id,e.video_id,LEAST($4,GREATEST(COALESCE(v.duration_seconds,$4),0)),$5
 FROM drama_episodes e JOIN videos v ON v.id=e.video_id
 WHERE e.drama_id=$2 AND e.video_id=$3 AND v.status='ready' AND v.type='drama'
 ON CONFLICT(user_id,drama_id) DO UPDATE SET video_id=EXCLUDED.video_id,watch_seconds=EXCLUDED.watch_seconds,completed=EXCLUDED.completed,updated_at=clock_timestamp()`, userID, dramaID, p.VideoID, p.WatchSeconds, p.Completed)
	if err != nil {
		return fmt.Errorf("save drama progress: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDramaEpisodeNotFound
	}
	return nil
}

// ListPlayableDramaEpisodes applies visibility in SQL before exposing ordered episodes.
func (r *VideoRepository) ListPlayableDramaEpisodes(ctx context.Context, dramaID uuid.UUID) ([]models.DramaEpisode, error) {
	rows, err := r.pool.Query(ctx, `SELECT e.video_id,e.episode_no,COALESCE(NULLIF(e.title,''),v.title),
 COALESCE(v.duration_seconds,0),COALESCE(v.thumbnail_path,''),v.created_at
 FROM drama_episodes e JOIN videos v ON v.id=e.video_id
 WHERE e.drama_id=$1 AND v.status='ready' AND v.type='drama' ORDER BY e.episode_no`, dramaID)
	if err != nil {
		return nil, fmt.Errorf("list playable drama episodes: %w", err)
	}
	defer rows.Close()
	items := make([]models.DramaEpisode, 0)
	for rows.Next() {
		var e models.DramaEpisode
		if err := rows.Scan(&e.VideoID, &e.EpisodeNo, &e.Title, &e.DurationSeconds, &e.ThumbnailPath, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan playable episode: %w", err)
		}
		e.Status = "ready"
		items = append(items, e)
	}
	return items, rows.Err()
}
