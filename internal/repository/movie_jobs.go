package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
)

// SaveMovie 仅替换电影刮削拥有的字段。与后续任务原子提交，保留播放源和人工绑定。
func (r *VideoRepository) SaveMovie(ctx context.Context, u models.MovieUpdate) error {
	raw, err := json.Marshal(u.Metadata)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var changed bool
	err = tx.QueryRow(ctx, `SELECT tmdb_id IS DISTINCT FROM $2::int FROM videos
 WHERE id=$1 AND type='movie' AND status NOT IN ('cloud_pending','pending_delete') FOR UPDATE`, u.VideoID, u.TMDBID).Scan(&changed)
	if err != nil {
		return err
	}
	if u.JobID != uuid.Nil {
		var valid bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM movie_jobs WHERE id=$1 AND video_id=$2 AND kind='match' AND state='running')`, u.JobID, u.VideoID).Scan(&valid); err != nil || !valid {
			return err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE videos SET tmdb_id=$2,title=$3,description=$4,
 thumbnail_path=CASE WHEN $6 AND tmdb_id IS NOT NULL THEN '' ELSE thumbnail_path END,
 metadata=(COALESCE(metadata,'{}'::jsonb) - ARRAY['tmdb','manual','tmdb_search','scrape_error','movie_queue_error','cn_release_date']::text[]
 - (CASE WHEN $6 THEN ARRAY['backdrop_path','backdrop_url'] ELSE ARRAY[]::text[] END)) || $5::jsonb,updated_at=now()
 WHERE id=$1`, u.VideoID, u.TMDBID, u.Title, u.Description, raw, changed)
	if err != nil {
		return err
	}
	if changed {
		if _, err = tx.Exec(ctx, `DELETE FROM video_actors WHERE video_id=$1 AND source='scrape_tmdb'`, u.VideoID); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `DELETE FROM movie_jobs WHERE video_id=$1`, u.VideoID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO movie_jobs(video_id,kind,input)
 SELECT $1::uuid,kind,input FROM (VALUES ('poster',$2::text),('backdrop',$3::text),('actors','')) x(kind,input)
 WHERE kind='actors' OR input<>''`, u.VideoID, u.Poster, u.Backdrop)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ClaimMovieJob 过期租约可重领，每次认领更换 ID，旧进程不能发布。
func (r *VideoRepository) ClaimMovieJob(ctx context.Context, kind string) (models.MovieJob, error) {
	var j models.MovieJob
	err := r.pool.QueryRow(ctx, `WITH picked AS (
 SELECT j.id FROM movie_jobs j JOIN videos v ON v.id=j.video_id
 WHERE v.type='movie' AND v.status NOT IN ('cloud_pending','pending_delete') AND j.kind=$1 AND j.due_at<=now()
 AND j.state IN ('queued','running') ORDER BY j.due_at LIMIT 1 FOR UPDATE OF j SKIP LOCKED)
 UPDATE movie_jobs j SET state='running', attempts=attempts+1,id=gen_random_uuid(),due_at=now()+interval '15 minutes'
 FROM picked p,videos v WHERE j.id=p.id AND v.id=j.video_id
 RETURNING j.id,j.video_id,j.kind,j.input,COALESCE(v.tmdb_id,0),COALESCE(v.title,'')`, kind).Scan(&j.ID, &j.VideoID, &j.Kind, &j.Input, &j.TMDBID, &j.Title)
	return j, err
}

// FailMovieJob 歧义直接待确认，网络错误最多尝试三次。
func (r *VideoRepository) FailMovieJob(ctx context.Context, id uuid.UUID, review bool, message string) error {
	_, err := r.pool.Exec(ctx, `UPDATE movie_jobs SET state=CASE WHEN $2 THEN 'review' WHEN attempts>=3 THEN 'failed' ELSE 'queued' END,
 message=$3,due_at=now()+attempts*interval '30 seconds' WHERE id=$1`, id, review, message)
	return err
}

// FinishMovieJob 与确认刮削以相同顺序锁视频和任务，禁止过期图片和演员覆盖新数据。
func (r *VideoRepository) FinishMovieJob(ctx context.Context, j models.MovieJob, path string, ids []uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var current int
	if err = tx.QueryRow(ctx, `SELECT COALESCE(tmdb_id,0) FROM videos WHERE id=$1 AND type='movie' FOR UPDATE`, j.VideoID).Scan(&current); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM movie_jobs WHERE id=$1 AND video_id=$2 AND kind=$3`, j.ID, j.VideoID, j.Kind)
	if err != nil {
		return err
	}
	if current != j.TMDBID || tag.RowsAffected() != 1 {
		return pgx.ErrNoRows
	}
	switch j.Kind {
	case "actors":
		if _, err = tx.Exec(ctx, `DELETE FROM video_actors WHERE video_id=$1 AND source='scrape_tmdb'`, j.VideoID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO video_actors(video_id,actor_id,source) SELECT $1,unnest($2::uuid[]),'scrape_tmdb'
 ON CONFLICT(video_id,actor_id) DO NOTHING`, j.VideoID, ids)
	case "poster":
		_, err = tx.Exec(ctx, `UPDATE videos SET thumbnail_path=$2,updated_at=now() WHERE id=$1`, j.VideoID, path)
	case "backdrop":
		_, err = tx.Exec(ctx, `UPDATE videos SET metadata=jsonb_set(jsonb_set(metadata||jsonb_build_object('backdrop_path',$2::text,'backdrop_url',$2::text),
 '{tmdb,backdrop_path}',to_jsonb($2::text)),'{tmdb,backdrop_url}',to_jsonb($2::text)),updated_at=now() WHERE id=$1`, j.VideoID, path)
	default:
		return errors.New("未知电影补全任务")
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// MovieReviews 返回需要人工处理的任务，包括重试耗尽的图片和演员。
func (r *VideoRepository) MovieReviews(ctx context.Context) ([]models.MovieJob, error) {
	rows, err := r.pool.Query(ctx, `SELECT j.id,j.video_id,j.kind,j.state,j.message,COALESCE(NULLIF(v.title,''),j.input)
 FROM movie_jobs j JOIN videos v ON v.id=j.video_id WHERE v.type='movie' AND v.status='ready'
 AND j.state IN ('review','failed') ORDER BY j.due_at LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.MovieJob{}
	for rows.Next() {
		var j models.MovieJob
		if err = rows.Scan(&j.ID, &j.VideoID, &j.Kind, &j.State, &j.Message, &j.Title); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// RetryMovieJob 只重新安排未完成的电影任务。
func (r *VideoRepository) RetryMovieJob(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `UPDATE movie_jobs SET state='queued',attempts=0,due_at=now(),message='' WHERE id=$1 AND state IN ('failed','review')`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return errors.New("任务已变化")
	}
	return err
}

// QueueMissingMovies 仅对已关联 115、未匹配且尚无任务的电影补刮。
func (r *VideoRepository) QueueMissingMovies(ctx context.Context) (int64, error) {
	tag, err := r.pool.Exec(ctx, `INSERT INTO movie_jobs(video_id,kind,input)
 SELECT v.id,'match',s.file_name FROM videos v JOIN video_cloud_sources s ON s.video_id=v.id
 WHERE NOT s.localized AND v.type='movie' AND v.status='ready' AND v.tmdb_id IS NULL FOR UPDATE OF v
 ON CONFLICT(video_id,kind) DO NOTHING`)
	return tag.RowsAffected(), err
}

// QueueMovieMatch 将旧入口的电影识别也交给统一的重试和人工确认流程。
func (r *VideoRepository) QueueMovieMatch(ctx context.Context, id uuid.UUID, name string) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO movie_jobs(video_id,kind,input)
 SELECT id,'match',$2 FROM videos WHERE id=$1 AND type='movie' AND tmdb_id IS NULL AND status NOT IN ('cloud_pending','pending_delete') FOR UPDATE
 ON CONFLICT(video_id,kind) DO NOTHING`, id, name)
	return err
}
