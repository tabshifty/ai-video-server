package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
)

var (
	ErrDramaNotFound            = errors.New("drama not found")
	ErrDramaEpisodeNotFound     = errors.New("drama episode not found")
	ErrDramaEpisodeVideoInvalid = errors.New("drama episode video must be type=drama")
)

const dramaSelectColumns = `
SELECT d.id, d.title, d.description, d.cover_path, d.year, d.region, d.tags, d.status,
       d.created_at, d.updated_at,
       (SELECT COUNT(*) FROM drama_episodes e WHERE e.drama_id = d.id),
       (SELECT COUNT(*) FROM drama_episodes e
          JOIN videos v ON v.id = e.video_id
         WHERE e.drama_id = d.id AND v.status = 'ready')
FROM dramas d`

func scanDrama(row pgx.Row) (models.Drama, error) {
	var d models.Drama
	var year *int
	if err := row.Scan(&d.ID, &d.Title, &d.Description, &d.CoverPath, &year, &d.Region, &d.Tags, &d.Status,
		&d.CreatedAt, &d.UpdatedAt, &d.EpisodeCount, &d.ReadyEpisodeCount); err != nil {
		return models.Drama{}, err
	}
	d.Year = year
	return d, nil
}

// ListDramas returns one page of dramas ordered by most recently updated.
func (r *VideoRepository) ListDramas(ctx context.Context, f models.DramaListFilter) ([]models.Drama, int, error) {
	where := []string{"TRUE"}
	args := []any{}
	next := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if keyword := strings.TrimSpace(f.Keyword); keyword != "" {
		// 字面子串匹配，不把 % 和 _ 当通配符。
		where = append(where, "strpos(lower(d.title), lower("+next(keyword)+")) > 0")
	}
	if status := strings.TrimSpace(f.Status); status != "" {
		where = append(where, "d.status = "+next(status))
	}
	baseWhere := strings.Join(where, " AND ")

	var total int
	countSQL := "SELECT COUNT(*) FROM dramas d WHERE " + baseWhere
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count dramas: %w", err)
	}

	limit := f.PageSize
	if limit <= 0 {
		limit = 20
	}
	offset := (f.Page - 1) * limit
	if offset < 0 {
		offset = 0
	}
	args = append(args, limit, offset)
	listSQL := dramaSelectColumns + " WHERE " + baseWhere +
		fmt.Sprintf(" ORDER BY d.updated_at DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args))

	rows, err := r.pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list dramas: %w", err)
	}
	defer rows.Close()

	items := make([]models.Drama, 0, limit)
	for rows.Next() {
		d, err := scanDrama(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan drama: %w", err)
		}
		items = append(items, d)
	}
	return items, total, rows.Err()
}

// GetDrama returns one drama with episode counters.
func (r *VideoRepository) GetDrama(ctx context.Context, dramaID uuid.UUID) (models.Drama, error) {
	d, err := scanDrama(r.pool.QueryRow(ctx, dramaSelectColumns+" WHERE d.id = $1", dramaID))
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Drama{}, ErrDramaNotFound
	}
	if err != nil {
		return models.Drama{}, fmt.Errorf("get drama: %w", err)
	}
	return d, nil
}

// ListDramaEpisodes returns episodes ordered by episode number.
func (r *VideoRepository) ListDramaEpisodes(ctx context.Context, dramaID uuid.UUID) ([]models.DramaEpisode, error) {
	rows, err := r.pool.Query(ctx, `
SELECT e.video_id, e.episode_no,
       COALESCE(NULLIF(e.title, ''), v.title),
       v.status,
       COALESCE(v.duration_seconds, 0),
       COALESCE(v.width, 0),
       COALESCE(v.height, 0),
       COALESCE(v.thumbnail_path, ''),
       COALESCE(v.transcoded_file_size,
                (SELECT MAX(fh.file_size) FROM file_hashes fh WHERE fh.video_id = v.id), 0),
       v.created_at
FROM drama_episodes e
JOIN videos v ON v.id = e.video_id
WHERE e.drama_id = $1
ORDER BY e.episode_no ASC
`, dramaID)
	if err != nil {
		return nil, fmt.Errorf("list drama episodes: %w", err)
	}
	defer rows.Close()

	items := make([]models.DramaEpisode, 0, 16)
	for rows.Next() {
		var e models.DramaEpisode
		if err := rows.Scan(&e.VideoID, &e.EpisodeNo, &e.Title, &e.Status, &e.DurationSeconds,
			&e.Width, &e.Height, &e.ThumbnailPath, &e.TranscodedFileSize, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan drama episode: %w", err)
		}
		items = append(items, e)
	}
	return items, rows.Err()
}

// CreateDrama inserts a drama and fills its timestamps.
func (r *VideoRepository) CreateDrama(ctx context.Context, d *models.Drama) error {
	if d.Tags == nil {
		d.Tags = []string{}
	}
	err := r.pool.QueryRow(ctx, `
INSERT INTO dramas (title, description, cover_path, year, region, tags, status)
VALUES ($1,$2,$3,$4,$5,$6,$7)
RETURNING id, created_at, updated_at
`, d.Title, d.Description, d.CoverPath, d.Year, d.Region, d.Tags, d.Status,
	).Scan(&d.ID, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert drama: %w", err)
	}
	return nil
}

// UpdateDrama updates metadata and returns the new updated_at.
func (r *VideoRepository) UpdateDrama(ctx context.Context, d models.Drama) (time.Time, error) {
	if d.Tags == nil {
		d.Tags = []string{}
	}
	var updatedAt time.Time
	err := r.pool.QueryRow(ctx, `
UPDATE dramas
SET title=$2, description=$3, year=$4, region=$5, tags=$6, status=$7, updated_at=NOW()
WHERE id=$1
RETURNING updated_at
`, d.ID, d.Title, d.Description, d.Year, d.Region, d.Tags, d.Status).Scan(&updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, ErrDramaNotFound
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("update drama: %w", err)
	}
	return updatedAt, nil
}

// SetDramaCover stores the cover file path and returns the new updated_at.
func (r *VideoRepository) SetDramaCover(ctx context.Context, dramaID uuid.UUID, coverPath string) (time.Time, error) {
	var updatedAt time.Time
	err := r.pool.QueryRow(ctx, `
UPDATE dramas SET cover_path=$2, updated_at=NOW() WHERE id=$1 RETURNING updated_at
`, dramaID, coverPath).Scan(&updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, ErrDramaNotFound
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("set drama cover: %w", err)
	}
	return updatedAt, nil
}

// DeleteDrama removes the drama and every episode video row, returning the
// removed video ids so callers can delete their media directories.
func (r *VideoRepository) DeleteDrama(ctx context.Context, dramaID uuid.UUID) ([]uuid.UUID, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin delete drama tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT TRUE FROM dramas WHERE id=$1 FOR UPDATE`, dramaID).Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrDramaNotFound
		}
		return nil, fmt.Errorf("lock drama: %w", err)
	}

	rows, err := tx.Query(ctx, `SELECT video_id FROM drama_episodes WHERE drama_id=$1`, dramaID)
	if err != nil {
		return nil, fmt.Errorf("list drama episode videos: %w", err)
	}
	videoIDs := make([]uuid.UUID, 0, 16)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan drama episode video id: %w", err)
		}
		videoIDs = append(videoIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM dramas WHERE id=$1`, dramaID); err != nil {
		return nil, fmt.Errorf("delete drama: %w", err)
	}
	for _, videoID := range videoIDs {
		if err := deleteVideoDependencies(ctx, tx, videoID); err != nil {
			return nil, fmt.Errorf("delete drama episode video %s: %w", videoID, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit delete drama tx: %w", err)
	}
	return videoIDs, nil
}

// ReplaceDramaEpisode binds videoID to episodeNo, replacing the previous
// episode video when the number already exists. It returns the replaced video
// id (uuid.Nil when the episode number was free).
func (r *VideoRepository) ReplaceDramaEpisode(ctx context.Context, dramaID uuid.UUID, episodeNo int, videoID uuid.UUID, title string) (uuid.UUID, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("begin replace drama episode tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT TRUE FROM dramas WHERE id=$1 FOR UPDATE`, dramaID).Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrDramaNotFound
		}
		return uuid.Nil, fmt.Errorf("lock drama: %w", err)
	}

	oldVideoID := uuid.Nil
	err = tx.QueryRow(ctx, `
DELETE FROM drama_episodes WHERE drama_id=$1 AND episode_no=$2 RETURNING video_id
`, dramaID, episodeNo).Scan(&oldVideoID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("delete replaced drama episode: %w", err)
	}

	if oldVideoID != uuid.Nil {
		if err := deleteVideoDependencies(ctx, tx, oldVideoID); err != nil {
			return uuid.Nil, fmt.Errorf("delete replaced drama video: %w", err)
		}
	}

	tag, err := tx.Exec(ctx, `
INSERT INTO drama_episodes (drama_id, episode_no, video_id, title)
SELECT $1,$2,$3,$4 FROM videos WHERE id=$3 AND type='drama'
`, dramaID, episodeNo, videoID, title)
	if err != nil {
		return uuid.Nil, fmt.Errorf("insert drama episode: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return uuid.Nil, ErrDramaEpisodeVideoInvalid
	}
	if _, err := tx.Exec(ctx, `UPDATE dramas SET updated_at=NOW() WHERE id=$1`, dramaID); err != nil {
		return uuid.Nil, fmt.Errorf("touch drama: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("commit replace drama episode tx: %w", err)
	}
	return oldVideoID, nil
}

// DeleteDramaEpisode removes one episode link and its video row.
func (r *VideoRepository) DeleteDramaEpisode(ctx context.Context, dramaID, videoID uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin delete drama episode tx: %w", err)
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `DELETE FROM drama_episodes WHERE drama_id=$1 AND video_id=$2`, dramaID, videoID)
	if err != nil {
		return fmt.Errorf("delete drama episode: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDramaEpisodeNotFound
	}
	if err := deleteVideoDependencies(ctx, tx, videoID); err != nil {
		return fmt.Errorf("delete drama episode video: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE dramas SET updated_at=NOW() WHERE id=$1`, dramaID); err != nil {
		return fmt.Errorf("touch drama: %w", err)
	}
	return tx.Commit(ctx)
}

// UpdateDramaEpisodeTitle keeps the episode title and the video title in sync.
func (r *VideoRepository) UpdateDramaEpisodeTitle(ctx context.Context, dramaID, videoID uuid.UUID, title string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin update drama episode title tx: %w", err)
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `UPDATE drama_episodes SET title=$3 WHERE drama_id=$1 AND video_id=$2`, dramaID, videoID, title)
	if err != nil {
		return fmt.Errorf("update drama episode title: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDramaEpisodeNotFound
	}
	if _, err := tx.Exec(ctx, `UPDATE videos SET title=$2, updated_at=NOW() WHERE id=$1`, videoID, title); err != nil {
		return fmt.Errorf("update drama video title: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE dramas SET updated_at=NOW() WHERE id=$1`, dramaID); err != nil {
		return fmt.Errorf("touch drama: %w", err)
	}
	return tx.Commit(ctx)
}

// CompactDramaEpisodes renumbers the drama's episodes to 1..N preserving order.
func (r *VideoRepository) CompactDramaEpisodes(ctx context.Context, dramaID uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin compact drama episodes tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT TRUE FROM dramas WHERE id=$1 FOR UPDATE`, dramaID).Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrDramaNotFound
		}
		return fmt.Errorf("lock drama: %w", err)
	}
	// 先整体后移，避免逐行更新时撞上 (drama_id, episode_no) 唯一约束。
	if _, err := tx.Exec(ctx, `UPDATE drama_episodes SET episode_no = episode_no + 1000000 WHERE drama_id=$1`, dramaID); err != nil {
		return fmt.Errorf("shift drama episode numbers: %w", err)
	}
	if _, err := tx.Exec(ctx, `
WITH ordered AS (
  SELECT video_id, ROW_NUMBER() OVER (ORDER BY episode_no) AS rn
  FROM drama_episodes WHERE drama_id=$1
)
UPDATE drama_episodes de SET episode_no = ordered.rn
FROM ordered WHERE de.video_id = ordered.video_id AND de.drama_id=$1
`, dramaID); err != nil {
		return fmt.Errorf("renumber drama episodes: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE dramas SET updated_at=NOW() WHERE id=$1`, dramaID); err != nil {
		return fmt.Errorf("touch drama: %w", err)
	}
	return tx.Commit(ctx)
}

// CountDramas returns the number of dramas and drama episodes.
func (r *VideoRepository) CountDramas(ctx context.Context) (dramas int64, episodes int64, err error) {
	err = r.pool.QueryRow(ctx, `
SELECT (SELECT COUNT(*) FROM dramas), (SELECT COUNT(*) FROM drama_episodes)
`).Scan(&dramas, &episodes)
	if err != nil {
		return 0, 0, fmt.Errorf("count dramas: %w", err)
	}
	return dramas, episodes, nil
}

// FindDramaEpisodeVideoID returns the video currently bound to one episode slot.
func (r *VideoRepository) FindDramaEpisodeVideoID(ctx context.Context, dramaID uuid.UUID, episodeNo int) (uuid.UUID, bool, error) {
	var videoID uuid.UUID
	err := r.pool.QueryRow(ctx, `
SELECT video_id FROM drama_episodes WHERE drama_id=$1 AND episode_no=$2
`, dramaID, episodeNo).Scan(&videoID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("find drama episode video: %w", err)
	}
	return videoID, true, nil
}

// FindDramaEpisodeByVideoID resolves the drama an episode video belongs to.
func (r *VideoRepository) FindDramaEpisodeByVideoID(ctx context.Context, videoID uuid.UUID) (dramaID uuid.UUID, episodeNo int, dramaTitle string, found bool, err error) {
	err = r.pool.QueryRow(ctx, `
SELECT e.drama_id, e.episode_no, d.title
FROM drama_episodes e JOIN dramas d ON d.id = e.drama_id
WHERE e.video_id = $1
`, videoID).Scan(&dramaID, &episodeNo, &dramaTitle)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, 0, "", false, nil
	}
	if err != nil {
		return uuid.Nil, 0, "", false, fmt.Errorf("find drama episode by video: %w", err)
	}
	return dramaID, episodeNo, dramaTitle, true, nil
}
