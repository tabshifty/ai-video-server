package repository

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/tvskip"
)

type TVSkipSeason struct {
	Season  int             `json:"season"`
	Enabled bool            `json:"enabled"`
	Items   []TVSkipEpisode `json:"items"`
}

type TVSkipEpisode struct {
	EpisodeID  uuid.UUID        `json:"episode_id"`
	Number     int              `json:"number"`
	Revision   int              `json:"revision"`
	DurationMS int64            `json:"duration_ms"`
	Status     string           `json:"status"`
	Bytes      int64            `json:"bytes"`
	ElapsedMS  int64            `json:"elapsed_ms"`
	Error      string           `json:"error,omitempty"`
	Manual     bool             `json:"manual"`
	Segments   []tvskip.Segment `json:"skip_segments,omitempty"`
}

type TVSkipChange struct {
	Season    int              `json:"season"`
	Action    string           `json:"action"`
	EpisodeID uuid.UUID        `json:"episode_id"`
	Revision  int              `json:"revision"`
	Segments  []tvskip.Segment `json:"skip_segments"`
}

// 手动空数组代表明确不跳过。NULL 才使用当前有效的自动匹配。
const tvSkipEffective = `coalesce(s.override_segments,CASE WHEN q.matched THEN s.segments END,'[]'::jsonb)`
const tvSkipJoin = ` LEFT JOIN tv_skip_samples s ON s.episode_id=r.id AND s.video_id=r.video_id
 LEFT JOIN tv_skip_context q ON q.series_id=r.series_id AND q.season=r.season AND q.ticket=s.ticket `

func (r *VideoRepository) TVSkipStatus(ctx context.Context, id uuid.UUID, season int) (TVSkipSeason, error) {
	out := TVSkipSeason{Season: season}
	err := r.pool.QueryRow(ctx, `SELECT coalesce(k.enabled,false) FROM tv_seasons t
 LEFT JOIN tv_skip_seasons k USING(series_id,season) WHERE t.series_id=$1 AND t.season=$2`, id, season).Scan(&out.Enabled)
	if err != nil {
		return out, err
	}
	rows, err := r.pool.Query(ctx, `WITH ready AS (`+viewerReady+` AND e.series_id=$1 AND e.season=$2)
 SELECT r.id,r.number,e.revision,coalesce(nullif(s.duration_ms,0),r.duration_seconds::bigint*1000,0),
 CASE WHEN s.state='ready' AND NOT q.matched THEN 'running'
 WHEN s.state IS NULL OR s.state='idle' OR s.lease_until<=now() THEN CASE WHEN $3 THEN 'queued' ELSE 'idle' END
 ELSE s.state END,coalesce(s.bytes,0),coalesce(s.elapsed_ms,0),coalesce(s.error,''),s.override_segments IS NOT NULL,
 `+tvSkipEffective+` FROM ready r JOIN tv_episodes e ON e.id=r.id `+tvSkipJoin+` AND q.series_id=$1 AND q.season=$2 ORDER BY r.number`, id, season, out.Enabled)
	if err != nil {
		return out, err
	}
	out.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (TVSkipEpisode, error) {
		var item TVSkipEpisode
		err := row.Scan(&item.EpisodeID, &item.Number, &item.Revision, &item.DurationMS, &item.Status, &item.Bytes, &item.ElapsedMS, &item.Error, &item.Manual, &item.Segments)
		return item, err
	})
	return out, err
}

func validTVSkips(items []tvskip.Segment, duration int64) bool {
	if items == nil || len(items) > 3 {
		return false
	}
	slices.SortFunc(items, func(a, b tvskip.Segment) int { return cmp.Compare(a.StartMS, b.StartMS) })
	seen := map[string]bool{}
	var end int64
	for _, s := range items {
		if seen[s.Kind] || seen[tvskip.Credits] || s.StartMS < end || s.StartMS >= s.EndMS || s.EndMS > duration {
			return false
		}
		switch s.Kind {
		case tvskip.Intro, tvskip.Recap:
			if duration-s.EndMS <= 2000 {
				return false
			}
		case tvskip.Credits:
			if s.StartMS == 0 {
				return false
			}
		default:
			return false
		}
		seen[s.Kind] = true
		end = s.EndMS
	}
	return true
}

func (r *VideoRepository) ChangeTVSkip(ctx context.Context, id uuid.UUID, in TVSkipChange) error {
	if in.Season < 1 || in.Season > 999 {
		return ErrSeriesConflict
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		switch in.Action {
		case "enable", "pause":
			tag, err := tx.Exec(ctx, `INSERT INTO tv_skip_seasons(series_id,season,enabled)
 SELECT series_id,season,$3 FROM tv_seasons WHERE series_id=$1 AND season=$2
 ON CONFLICT(series_id,season) DO UPDATE SET enabled=excluded.enabled`, id, in.Season, in.Action == "enable")
			if err == nil && tag.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
			return err
		case "retry":
			tag, err := tx.Exec(ctx, `SELECT 1 FROM tv_skip_seasons WHERE series_id=$1 AND season=$2 AND enabled FOR UPDATE`, id, in.Season)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return ErrSeriesConflict
			}
			_, err = tx.Exec(ctx, `UPDATE tv_skip_samples s SET state='idle',error='' FROM tv_episodes e
 WHERE s.episode_id=e.id AND e.series_id=$1 AND e.season=$2 AND s.state='failed'`, id, in.Season)
			return err
		case "set", "reset":
			var video uuid.UUID
			var duration int64
			err := tx.QueryRow(ctx, `UPDATE tv_episodes e SET revision=e.revision+1 FROM (`+viewerReady+`) r
 LEFT JOIN tv_skip_samples s ON s.episode_id=r.id AND s.video_id=r.video_id
 WHERE e.id=r.id AND e.id=$3 AND e.revision=$4 AND e.series_id=$1 AND e.season=$2
 RETURNING r.video_id,coalesce(nullif(s.duration_ms,0),r.duration_seconds::bigint*1000,0)`,
				id, in.Season, in.EpisodeID, in.Revision).Scan(&video, &duration)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrSeriesConflict
			}
			if err != nil {
				return err
			}
			var manual any
			if in.Action == "set" {
				if !validTVSkips(in.Segments, duration) {
					return ErrSeriesConflict
				}
				manual = in.Segments
			}
			_, err = tx.Exec(ctx, `INSERT INTO tv_skip_samples(episode_id,video_id,override_segments) VALUES($1,$2,$3)
 ON CONFLICT(episode_id) DO UPDATE SET override_segments=excluded.override_segments`, in.EpisodeID, video, manual)
			return err
		default:
			return ErrSeriesConflict
		}
	})
}
