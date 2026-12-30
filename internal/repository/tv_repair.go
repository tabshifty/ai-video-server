package repository

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"video-server/internal/cloud"
)

// EpisodeRepair 按分集版本保护换绑、解绑、失效确认和改号。
type EpisodeRepair struct {
	EpisodeInput
	Action   string `json:"action"`
	Revision int    `json:"revision"`
}

func seriesWriteError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return ErrSeriesConflict
	}
	return err
}

func validSeriesPoster(raw string) bool {
	if raw == "" {
		return true
	}
	if len(raw) > 2048 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return false
	}
	if u.Scheme == "https" && u.Hostname() != "" {
		return true
	}
	return u.Host == "" && u.Scheme == "" && strings.HasPrefix(u.Path, "/api/v1/tv/art/") && !strings.Contains(u.Path, "..")
}

// EditSeries 仅锁定实际修改的字段，后续重刮可继续补全其他字段。
func (r *VideoRepository) EditSeries(ctx context.Context, s SeriesInfo) error {
	s.Title = strings.TrimSpace(s.Title)
	s.Poster = strings.TrimSpace(s.Poster)
	s.Description = strings.TrimSpace(s.Description)
	if !s.valid() || !validSeriesPoster(s.Poster) {
		return ErrSeriesConflict
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := stopTVWatchOnStatusChange(ctx, tx, s, false); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE tv_series SET title=$3,year=$4,description=$5,poster=$6,completed=$7,
 manual_fields=ARRAY(SELECT DISTINCT x FROM unnest(manual_fields || ARRAY[
 CASE WHEN title<>$3 THEN 'title' END,CASE WHEN year<>$4 THEN 'year' END,
 CASE WHEN description<>$5 THEN 'description' END,CASE WHEN poster<>$6 THEN 'poster' END,
 CASE WHEN completed<>$7 THEN 'completed' END]) x WHERE x IS NOT NULL),
 revision=revision+1 WHERE id=$1 AND revision=$2`, s.ID, s.Revision, s.Title, s.Year, s.Description, s.Poster, s.Completed)
		if err == nil && tag.RowsAffected() != 1 {
			return ErrSeriesConflict
		}
		if err != nil {
			return err
		}
		return refreshEpisodeTitles(ctx, tx, s.ID)
	})
}

// 通用文件占用提示展示视频标题，剧名变化时同步更新。
func refreshEpisodeTitles(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE videos v SET title=x.name FROM (
 SELECT e.video_id,format('%s · 第 %s 季第 %s 集',s.title,e.season,e.number) AS name
 FROM tv_series s JOIN tv_episodes e ON e.series_id=s.id WHERE s.id=$1
 ) x WHERE v.id=x.video_id AND v.type='episode' AND v.title IS DISTINCT FROM x.name`, id)
	return err
}

func (r *VideoRepository) SetSeasonEnd(ctx context.Context, id uuid.UUID, revision, season int, completed bool) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE tv_series SET revision=revision+1 WHERE id=$1 AND revision=$2`, id, revision)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrSeriesConflict
		}
		tag, err = tx.Exec(ctx, `UPDATE tv_seasons SET completed=$3,manual_end=true WHERE series_id=$1 AND season=$2`, id, season, completed)
		if err == nil && tag.RowsAffected() != 1 {
			return ErrSeriesConflict
		}
		return err
	})
}

func (r *VideoRepository) RepairEpisode(ctx context.Context, id, episode uuid.UUID, in EpisodeRepair, file *cloud.DriveFile) error {
	return seriesWriteError(pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return repairEpisode(ctx, tx, id, episode, in, file)
	}))
}

// 单集操作与批量换源共用分集版本校验、旧会话失效和原子换绑。
func repairEpisode(ctx context.Context, tx pgx.Tx, id, episode uuid.UUID, in EpisodeRepair, file *cloud.DriveFile) error {
	if (in.Action == "replace") != (file != nil) || file != nil && !file.Valid() {
		return ErrSeriesConflict
	}
	var name string
	if err := tx.QueryRow(ctx, `SELECT title FROM tv_series WHERE id=$1 FOR UPDATE`, id).Scan(&name); err != nil {
		return err
	}
	var pos EpisodeInput
	var video *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT video_id,season,number FROM tv_episodes WHERE series_id=$1 AND id=$2 AND revision=$3 FOR UPDATE`, id, episode, in.Revision).Scan(&video, &pos.Season, &pos.Number)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrSeriesConflict
	}
	if err != nil {
		return err
	}
	switch in.Action {
	case "edit":
		if in.Season < 1 || in.Season > 999 || in.Number < 1 || in.Number > 9999 || len([]rune(in.Title)) > 200 {
			return ErrSeriesConflict
		}
		if _, err = tx.Exec(ctx, `INSERT INTO tv_seasons(series_id,season) VALUES($1,$2) ON CONFLICT DO NOTHING`, id, in.Season); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE tv_episodes SET season=$2,number=$3,title=$4,manual=true,manual_title=true,revision=revision+1 WHERE id=$1`, episode, in.Season, in.Number, strings.TrimSpace(in.Title)); err != nil {
			return err
		}
		if video != nil {
			title := fmt.Sprintf("%s · 第 %d 季第 %d 集", name, in.Season, in.Number)
			if _, err = tx.Exec(ctx, "UPDATE videos SET title=$2 WHERE id=$1 AND type='episode'", video, title); err != nil {
				return err
			}
		}
		if pos.Season != in.Season {
			if _, err = tx.Exec(ctx, `DELETE FROM tv_seasons WHERE series_id=$1 AND season=$2 AND NOT synced AND NOT manual_end
 AND NOT EXISTS(SELECT FROM tv_episodes WHERE series_id=$1 AND season=$2)`, id, pos.Season); err != nil {
				return err
			}
		}
	case "unbind", "replace", "invalid":
		if video == nil {
			return ErrSeriesConflict
		}
		var account, old string
		err = tx.QueryRow(ctx, `SELECT c.account_id,c.file_id FROM video_cloud_sources c JOIN videos v ON v.id=c.video_id
 WHERE c.video_id=$1 AND NOT c.localized AND v.type='episode' FOR UPDATE`, video).Scan(&account, &old)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSeriesConflict
		}
		if err != nil {
			return err
		}
		// 旧文件的播放器可能稍后才退出。保留已经落库的进度，拒绝该来源的迟到回报。
		if _, err = tx.Exec(ctx, "UPDATE tv_episode_progress SET session_id=gen_random_uuid() WHERE episode_id=$1", episode); err != nil {
			return err
		}
		// 人工确认失效时保留引用，临时取源失败不走此分支。
		invalid := in.Action == "invalid"
		if !invalid {
			if _, err = tx.Exec(ctx, `INSERT INTO tv_episode_exclusions(series_id,account_id,file_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, id, account, old); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "UPDATE video_subtitles SET status='failed',is_default=false WHERE video_id=$1 AND metadata ? 'sidecar_key'", video); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "DELETE FROM video_cloud_sources WHERE video_id=$1", video); err != nil {
				return err
			}
			if file != nil {
				// 复用补集的回收锁、内容查重与文件写入，事务失败时旧来源同时恢复。
				return saveEpisode(ctx, tx, uuid.Nil, id, pos, file)
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE videos SET status=CASE WHEN $2 THEN 'failed' ELSE 'tv_pending' END WHERE id=$1`, video, invalid); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE tv_episodes SET invalid=$2,manual=true,revision=revision+1 WHERE id=$1`, episode, invalid); err != nil {
			return err
		}
	default:
		return ErrSeriesConflict
	}
	_, err = tx.Exec(ctx, `UPDATE tv_series SET revision=revision+1 WHERE id=$1`, id)
	return err
}

// DeleteSeries 只移除本剧和关联的服务端记录，不向网盘发送删除请求。
func (r *VideoRepository) DeleteSeries(ctx context.Context, id uuid.UUID, revision int) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `SELECT 1 FROM tv_series WHERE id=$1 AND revision=$2 FOR UPDATE`, id, revision)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrSeriesConflict
		}
		rows, err := tx.Query(ctx, `SELECT e.video_id FROM tv_episodes e JOIN videos v ON v.id=e.video_id WHERE e.series_id=$1 AND v.type='episode' ORDER BY v.id`, id)
		if err != nil {
			return err
		}
		videos, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "DELETE FROM tv_series WHERE id=$1", id); err != nil {
			return err
		}
		for _, video := range videos {
			if err = deleteVideoDependencies(ctx, tx, video); err != nil {
				return err
			}
		}
		return nil
	})
}
