package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/tvskip"
)

// ViewerSeries 是观众专用的整剧投影。没有续播时不返回目标视频。
type ViewerSeries struct {
	ID            uuid.UUID       `json:"id"`
	Title         string          `json:"title"`
	Description   string          `json:"description"`
	Year          int             `json:"year"`
	Completed     bool            `json:"completed"`
	Rating        float64         `json:"rating"`
	Actors        []string        `json:"actors"`
	Genres        []string        `json:"genres"`
	Poster        string          `json:"poster"`
	Backdrop      string          `json:"backdrop"`
	Created       time.Time       `json:"created_at"`
	Updated       time.Time       `json:"updated_at"`
	Favorite      bool            `json:"favorite"`
	WatchedOrder  int64           `json:"watched_order"`
	ResumeSeason  int             `json:"resume_season"`
	ResumeNumber  int             `json:"resume_number"`
	ResumeSeconds int             `json:"resume_seconds"`
	ResumeVideo   *uuid.UUID      `json:"resume_video,omitempty"`
	Episodes      []ViewerEpisode `json:"episodes,omitempty"`
}

type ViewerEpisode struct {
	ID           uuid.UUID        `json:"id"`
	Revision     int              `json:"revision"`
	VideoID      *uuid.UUID       `json:"video_id,omitempty"`
	Season       int              `json:"season"`
	Number       int              `json:"number"`
	Title        string           `json:"title"`
	Description  string           `json:"description"`
	Still        string           `json:"still"`
	Playable     bool             `json:"playable"`
	SeasonEnd    bool             `json:"season_end"`
	Seconds      int              `json:"seconds"`
	Duration     int              `json:"duration"`
	Completed    bool             `json:"completed"`
	WatchedAt    *time.Time       `json:"watched_at,omitempty"`
	WatchedOrder int64            `json:"watched_order"`
	SkipSegments []tvskip.Segment `json:"skip_segments,omitempty"`
}

// 整剧续播和片尾连播共用季终条件，目录中最后一集不自动等于季终。
const viewerEnd = `(t.completed AND (t.episode_count=0 OR e.number=t.episode_count)
 AND NOT EXISTS(SELECT FROM tv_episodes x WHERE x.series_id=e.series_id AND x.season=e.season AND x.number>e.number))`

const viewerReady = `SELECT e.id,e.series_id,e.video_id,e.season,e.number,v.duration_seconds
 FROM tv_episodes e JOIN videos v ON v.id=e.video_id AND v.type='episode' AND v.status='ready'
 JOIN video_cloud_sources c ON c.video_id=v.id AND NOT c.localized WHERE NOT e.invalid`

func (r *VideoRepository) ViewerCatalog(ctx context.Context, user uuid.UUID) ([]ViewerSeries, error) {
	return r.viewerSeries(ctx, user, nil)
}

func (r *VideoRepository) viewerSeries(ctx context.Context, user uuid.UUID, id *uuid.UUID) ([]ViewerSeries, error) {
	rows, err := r.pool.Query(ctx, `
 WITH ready AS (`+viewerReady+` AND ($2::uuid IS NULL OR e.series_id=$2)),
 recent AS (
  SELECT DISTINCT ON(e.series_id) e.series_id,e.season,e.number,p.seconds,p.completed,p.watched_order,
   `+viewerEnd+` AS season_end
  FROM tv_episode_progress p JOIN tv_episodes e ON e.id=p.episode_id
  JOIN tv_seasons t USING(series_id,season)
  WHERE p.user_id=$1 AND p.watched_order>0 AND ($2::uuid IS NULL OR e.series_id=$2)
  ORDER BY e.series_id,p.watched_order DESC
 )
 SELECT s.id,s.title,s.description,s.year,s.completed,s.rating,s.actors,s.genres,s.poster,s.backdrop,s.created_at,s.updated_at,
   f.user_id IS NOT NULL,COALESCE(p.watched_order,0),COALESCE(n.season,0),COALESCE(n.number,0),n.video_id,
   CASE WHEN NOT p.completed AND (COALESCE(n.duration_seconds,0)<=0 OR p.seconds<n.duration_seconds)
    AND n.video_id IS NOT NULL THEN p.seconds ELSE 0 END
 FROM tv_series s JOIN (SELECT DISTINCT series_id FROM ready) a ON s.id=a.series_id
 LEFT JOIN tv_series_favorites f ON f.series_id=s.id AND f.user_id=$1
 LEFT JOIN recent p ON p.series_id=s.id
 LEFT JOIN ready n ON n.series_id=s.id
   AND n.season=CASE WHEN p.completed AND p.season_end THEN p.season+1 ELSE p.season END
   AND n.number=CASE WHEN NOT p.completed THEN p.number WHEN p.season_end THEN 1 ELSE p.number+1 END
 ORDER BY s.updated_at DESC,s.id`, user, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ViewerSeries, error) {
		var s ViewerSeries
		err := row.Scan(&s.ID, &s.Title, &s.Description, &s.Year, &s.Completed, &s.Rating, &s.Actors, &s.Genres, &s.Poster, &s.Backdrop, &s.Created, &s.Updated, &s.Favorite, &s.WatchedOrder, &s.ResumeSeason, &s.ResumeNumber, &s.ResumeVideo, &s.ResumeSeconds)
		return s, err
	})
}

func (r *VideoRepository) ViewerDetail(ctx context.Context, user, id uuid.UUID) (ViewerSeries, error) {
	list, err := r.viewerSeries(ctx, user, &id)
	if err != nil {
		return ViewerSeries{}, err
	}
	if len(list) == 0 {
		return ViewerSeries{}, pgx.ErrNoRows
	}
	s := list[0]
	rows, err := r.pool.Query(ctx, `WITH ready AS (`+viewerReady+` AND e.series_id=$2)
 SELECT e.id,e.revision,r.video_id,e.season,e.number,e.title,e.description,e.still,r.id IS NOT NULL,`+viewerEnd+`,
 COALESCE(p.seconds,0),COALESCE((NULLIF(s.duration_ms,0)+500)/1000,NULLIF(r.duration_seconds,0),p.duration,0),COALESCE(p.completed,false),p.watched_at,COALESCE(p.watched_order,0),`+tvSkipEffective+`
 FROM tv_episodes e JOIN tv_seasons t USING(series_id,season)
 LEFT JOIN ready r ON e.id=r.id `+tvSkipJoin+` AND q.series_id=$2
 LEFT JOIN tv_episode_progress p ON p.episode_id=e.id AND p.user_id=$1
 WHERE e.series_id=$2 ORDER BY e.season,e.number`, user, id)
	if err != nil {
		return ViewerSeries{}, err
	}
	s.Episodes, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (ViewerEpisode, error) {
		var e ViewerEpisode
		err := row.Scan(&e.ID, &e.Revision, &e.VideoID, &e.Season, &e.Number, &e.Title, &e.Description, &e.Still, &e.Playable, &e.SeasonEnd, &e.Seconds, &e.Duration, &e.Completed, &e.WatchedAt, &e.WatchedOrder, &e.SkipSegments)
		return e, err
	})
	return s, err
}

func (r *VideoRepository) ViewerFavorite(ctx context.Context, user, id uuid.UUID, enabled bool) error {
	if !enabled {
		_, err := r.pool.Exec(ctx, "DELETE FROM tv_series_favorites WHERE user_id=$1 AND series_id=$2", user, id)
		return err
	}
	tag, err := r.pool.Exec(ctx, `INSERT INTO tv_series_favorites(user_id,series_id)
 SELECT $1,$2::uuid WHERE EXISTS (`+viewerReady+` AND e.series_id=$2)
 ON CONFLICT(user_id,series_id) DO UPDATE SET user_id=excluded.user_id`, user, id)
	if err == nil && tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

// ViewerStart 使用服务端分配的顺序，跨设备不依赖电视时钟。
func (r *VideoRepository) ViewerStart(ctx context.Context, user, id, episode, video uuid.UUID) (uuid.UUID, error) {
	return r.ViewerStartAtRevision(ctx, user, id, episode, video, 0)
}

// 旧电视没有分集版本。新客户端拒绝在详情读取和开播之间已经换绑或编辑的分集。
func (r *VideoRepository) ViewerStartAtRevision(ctx context.Context, user, id, episode, video uuid.UUID, revision int) (uuid.UUID, error) {
	var session uuid.UUID
	err := r.pool.QueryRow(ctx, `INSERT INTO tv_episode_progress(user_id,episode_id)
 SELECT $1,$3::uuid WHERE EXISTS(`+viewerReady+` AND e.series_id=$2 AND e.id=$3 AND e.video_id=$4 AND ($5::int=0 OR e.revision=$5) FOR SHARE OF e)
 ON CONFLICT(user_id,episode_id) DO UPDATE SET session_id=excluded.session_id,opened_order=excluded.opened_order,sequence=0
 WHERE tv_episode_progress.opened_order < excluded.opened_order
 RETURNING session_id`, user, id, episode, video, revision).Scan(&session)
	return session, err
}

type ViewerReport struct {
	Session   uuid.UUID `json:"session"`
	Sequence  int       `json:"sequence"`
	Seconds   int       `json:"seconds"`
	Duration  int       `json:"duration"`
	Completed bool      `json:"completed"`
}

func (r *VideoRepository) ViewerProgress(ctx context.Context, user, id uuid.UUID, p ViewerReport) error {
	if p.Seconds < 0 || p.Duration < 0 || p.Session == uuid.Nil || p.Sequence <= 0 {
		return ErrSeriesConflict
	}
	if p.Seconds < 30 && !p.Completed {
		return nil
	}
	// 迟到的旧集可以补写自己，但不能改变最近有效集的排序。重复和旧会话静默忽略。
	_, err := r.pool.Exec(ctx, `UPDATE tv_episode_progress p SET sequence=$4,seconds=$5,duration=$6,completed=$7,
 watched_at=now(),watched_order=opened_order
 FROM tv_episodes e WHERE p.user_id=$1 AND e.series_id=$2 AND p.episode_id=e.id AND p.session_id=$3 AND p.sequence<$4`,
		user, id, p.Session, p.Sequence, p.Seconds, p.Duration, p.Completed)
	return err
}
