package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// LinkedSeries 让候选列表能直接指向已经匹配的本地剧。
func (r *VideoRepository) LinkedSeries(ctx context.Context, ids []int) (map[int]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, `SELECT tmdb_id,id FROM tv_series WHERE tmdb_id>0 AND tmdb_id=ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		var key int
		if err = rows.Scan(&key, &id); err != nil {
			return nil, err
		}
		out[key] = id
	}
	return out, rows.Err()
}

func (r *VideoRepository) HasTVArtwork(ctx context.Context, path string) bool {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tv_series WHERE poster=$1 OR backdrop=$1)
 OR EXISTS(SELECT FROM tv_seasons WHERE poster=$1)
 OR EXISTS(SELECT FROM tv_episodes WHERE still=$1)`, path).Scan(&ok)
	return err == nil && ok
}

// SaveTVMetadata 只合并资料。网络请求已在事务外完成，保留分集、来源与历史的身份。
func (r *VideoRepository) SaveTVMetadata(ctx context.Context, d SeriesDetail) error {
	if d.TMDBID <= 0 || !d.valid() {
		return ErrSeriesConflict
	}
	return seriesWriteError(pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := stopTVWatchOnStatusChange(ctx, tx, d.SeriesInfo, true); err != nil {
			return err
		}
		var prev int
		err := tx.QueryRow(ctx, "SELECT tmdb_id FROM tv_series WHERE id=$1 AND revision=$2 FOR UPDATE", d.ID, d.Revision).Scan(&prev)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSeriesConflict
		}
		if err != nil {
			return err
		}
		rematch := prev != 0 && prev != d.TMDBID
		if rematch {
			// 纠正错误匹配时，仅清理旧资料创建的空位。
			for _, stmt := range []string{
				`DELETE FROM tv_episodes WHERE series_id=$1 AND NOT manual AND video_id IS NULL`,
				`UPDATE tv_episodes SET title=CASE WHEN manual_title THEN title ELSE '' END,air_date='',description='',still='',revision=revision+1 WHERE series_id=$1`,
				`DELETE FROM tv_seasons t WHERE t.series_id=$1 AND NOT t.manual_end AND NOT EXISTS(SELECT FROM tv_episodes e WHERE e.series_id=t.series_id AND e.season=t.season)`,
				`UPDATE tv_seasons SET synced=false,poster='',title='',description='',episode_count=0,completed=manual_end AND completed WHERE series_id=$1`,
			} {
				if _, err := tx.Exec(ctx, stmt, d.ID); err != nil {
					return err
				}
			}
		}
		if len(d.Seasons) > 0 {
			if err = syncTVSeasons(ctx, tx, &d); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE tv_series SET
 tmdb_id=$2,revision=revision+1,
 title=CASE WHEN 'title'=ANY(manual_fields) THEN title ELSE $3 END,
 description=CASE WHEN 'description'=ANY(manual_fields) OR ($4='' AND NOT $15) THEN description ELSE $4 END,
 year=CASE WHEN 'year'=ANY(manual_fields) OR ($5=0 AND NOT $15) THEN year ELSE $5 END,
 poster=CASE WHEN 'poster'=ANY(manual_fields) OR ($6='' AND NOT $15) THEN poster ELSE $6 END,
 backdrop=CASE WHEN $7='' AND NOT $15 THEN backdrop ELSE $7 END,
 completed=CASE WHEN 'completed'=ANY(manual_fields) THEN completed ELSE $8 END,
 rating=$9,first_air_date=$10,expected=$11,
 actors=CASE WHEN cardinality($12::text[])>0 OR $15 THEN COALESCE($12,'{}') ELSE actors END,
 genres=CASE WHEN cardinality($13::text[])>0 OR $15 THEN COALESCE($13,'{}') ELSE genres END,
 warnings=COALESCE($14::text[],'{}') WHERE id=$1`, d.ID, d.TMDBID, d.Title, d.Description, d.Year, d.Poster, d.Backdrop, d.Completed, d.Rating, d.FirstAirDate, d.Expected, d.Actors, d.Genres, d.Warnings, rematch)
		if err != nil {
			return err
		}
		return refreshEpisodeTitles(ctx, tx, d.ID)
	}))
}

func syncTVSeasons(ctx context.Context, tx pgx.Tx, d *SeriesDetail) error {
	known := make([]int, 0, len(d.Seasons))
	for _, s := range d.Seasons {
		known = append(known, s.Season)
		if _, err := tx.Exec(ctx, `INSERT INTO tv_seasons AS t(series_id,season,title,description,poster,episode_count,completed,synced)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(series_id,season) DO UPDATE SET
 title=COALESCE(NULLIF($3,''),t.title),description=COALESCE(NULLIF($4,''),t.description),
 poster=COALESCE(NULLIF($5,''),t.poster),episode_count=$6,completed=CASE WHEN t.manual_end THEN t.completed ELSE $7 END,synced=$8`,
			d.ID, s.Season, s.Title, s.Description, s.Poster, s.EpisodeCount, s.Completed, s.Synced); err != nil {
			return err
		}
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM tv_episodes e JOIN tv_seasons t USING(series_id,season) WHERE e.series_id=$1
 AND (e.season<>ALL($2) OR (t.episode_count>0 AND e.number>t.episode_count))`, d.ID, known).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		d.Warnings = append(d.Warnings, fmt.Sprintf("有 %d 集不在最新季集范围内，已保留，请人工核对", count))
	}
	b := &pgx.Batch{}
	for _, e := range d.Episodes {
		b.Queue(`INSERT INTO tv_episodes AS old(series_id,season,number,title,description,still,air_date,manual)
 VALUES($1,$2,$3,$4,$5,$6,$7,false)
 ON CONFLICT(series_id,season,number) DO UPDATE SET
 title=CASE WHEN old.manual_title THEN old.title ELSE COALESCE(NULLIF($4,''),old.title) END,
 description=COALESCE(NULLIF($5,''),old.description),still=COALESCE(NULLIF($6,''),old.still),
 air_date=COALESCE(NULLIF($7,''),old.air_date),revision=old.revision+1`,
			d.ID, e.Season, e.Number, e.Title, e.Description, e.Still, e.AirDate)
	}
	return tx.SendBatch(ctx, b).Close()
}
