package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/cloud"
	"video-server/internal/models"
)

// SeriesInfo 表示独立于云盘文件的整剧资料。
type SeriesInfo struct {
	ID           uuid.UUID `json:"id"`
	Title        string    `json:"title"`
	Year         int       `json:"year"`
	Description  string    `json:"description"`
	Completed    bool      `json:"completed"`
	Revision     int       `json:"revision"`
	TMDBID       int       `json:"tmdb_id"`
	Poster       string    `json:"poster"`
	Backdrop     string    `json:"backdrop"`
	Rating       float64   `json:"rating"`
	FirstAirDate string    `json:"first_air_date"`
	Actors       []string  `json:"actors"`
	Genres       []string  `json:"genres"`
	Expected     int       `json:"expected"`
	Warnings     []string  `json:"warnings,omitempty"`

	WatchIntervalMinutes int `json:"watch_interval_minutes"`
}

// SeriesSummary 按整剧聚合，空位不计作已关联。
type SeriesSummary struct {
	Covered int `json:"subtitle_covered"`
	SeriesInfo
	Seasons int       `json:"seasons"`
	Total   int       `json:"total"`
	Bound   int       `json:"bound"`
	Missing int       `json:"missing"`
	Pending int       `json:"pending"`
	Repair  int       `json:"repair"`
	Ready   int       `json:"ready"`
	Created time.Time `json:"created_at"`
	Updated time.Time `json:"updated_at"`
}

// EpisodeInput 由管理员选定季、集与标题。
type EpisodeInput struct {
	Season int    `json:"season"`
	Number int    `json:"number"`
	Title  string `json:"title"`
}

// SeriesEpisode 标识稳定分集和当前绑定的播放入口。
type SeriesEpisode struct {
	Subtitles models.AdminSubtitleSummary `json:"subtitles"`
	EpisodeInput
	ID          uuid.UUID  `json:"id"`
	Revision    int        `json:"revision"`
	VideoID     *uuid.UUID `json:"video_id,omitempty"`
	File        string     `json:"file,omitempty"`
	Invalid     bool       `json:"invalid"`
	Still       string     `json:"still"`
	AirDate     string     `json:"air_date"`
	Description string     `json:"description"`
	Missing     bool       `json:"missing"`
	Playable    bool       `json:"playable"`
}

type SeriesSeason struct {
	Season       int    `json:"season"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	Poster       string `json:"poster"`
	EpisodeCount int    `json:"episode_count"`
	Completed    bool   `json:"completed"`
	Synced       bool   `json:"synced"`
}

// SeriesDetail 按季号和集号排序。
type SeriesDetail struct {
	SeriesInfo
	Seasons  []SeriesSeason  `json:"seasons"`
	Episodes []SeriesEpisode `json:"episodes"`
}

// ErrSeriesConflict 标明客户端应刷新或修正输入。
var ErrSeriesConflict = errors.New("剧集或文件关联已变化，请刷新后重试")

func (s SeriesInfo) valid() bool {
	return s.ID != uuid.Nil && strings.TrimSpace(s.Title) != "" && len([]rune(s.Title)) <= 150 && len([]rune(s.Description)) <= 10000 && s.Year >= 0 && s.Year <= 9999
}

// CreateSeries 同一创建请求重试复用编号，允许同名不同剧。
func (r *VideoRepository) CreateSeries(ctx context.Context, s SeriesInfo) error {
	if !s.valid() {
		return ErrSeriesConflict
	}
	tag, err := r.pool.Exec(ctx, `INSERT INTO tv_series(id,title,year,description,completed) VALUES($1,$2,$3,$4,$5)
 ON CONFLICT(id) DO UPDATE SET id=excluded.id WHERE tv_series.title=excluded.title AND tv_series.year=excluded.year`,
		s.ID, strings.TrimSpace(s.Title), s.Year, strings.TrimSpace(s.Description), s.Completed)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrSeriesConflict
	}
	return err
}

const seriesFields = `s.id,s.title,s.year,s.description,s.completed,s.revision,s.tmdb_id,s.poster,s.backdrop,s.rating,s.first_air_date,s.actors,s.genres,s.expected,s.warnings,s.watch_interval_minutes`
const seriesMissing = `(c.video_id IS NULL AND (e.manual OR (e.air_date<>'' AND e.air_date<=to_char(now() AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD'))))`

func (s *SeriesInfo) fields() []any {
	return []any{&s.ID, &s.Title, &s.Year, &s.Description, &s.Completed, &s.Revision, &s.TMDBID, &s.Poster, &s.Backdrop, &s.Rating, &s.FirstAirDate, &s.Actors, &s.Genres, &s.Expected, &s.Warnings, &s.WatchIntervalMinutes}
}

// SeriesList 管理端可查看空剧，观众只看到有播放入口的剧。
func (r *VideoRepository) SeriesList(ctx context.Context, admin bool) ([]SeriesSummary, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+seriesFields+`,
 (SELECT count(*) FROM tv_seasons WHERE series_id=s.id),count(e.id),
 count(c.video_id) FILTER (WHERE v.status='ready' AND NOT e.invalid),
 count(c.video_id),count(e.id) FILTER (WHERE `+seriesMissing+`),count(e.id) FILTER (WHERE e.invalid),
 count(c.video_id) FILTER (WHERE $1 AND v.status='ready' AND NOT e.invalid AND
 (c.subtitle_probe_count>0 OR EXISTS(SELECT FROM video_subtitles t WHERE t.video_id=v.id AND t.status='ready' AND t.stored_path<>''))),
 COALESCE(todo.n,0),s.created_at,s.updated_at FROM tv_series s
 LEFT JOIN (
    SELECT g.series_id,count(*) AS n FROM tv_batch_groups g
    JOIN tv_batch_rows r ON r.group_id=g.id
    WHERE NOT r.published AND NOT r.ignored AND g.series_id IS NOT NULL GROUP BY g.series_id
 ) todo ON todo.series_id=s.id AND $1
 LEFT JOIN tv_episodes e ON e.series_id=s.id
 LEFT JOIN videos v ON v.id=e.video_id AND v.type='episode'
 LEFT JOIN video_cloud_sources c ON c.video_id=v.id AND NOT c.localized
 GROUP BY s.id,todo.n HAVING $1 OR count(c.video_id) FILTER (WHERE v.status='ready' AND NOT e.invalid)>0
 ORDER BY s.updated_at DESC,s.id`, admin)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (SeriesSummary, error) {
		var s SeriesSummary
		err := row.Scan(append(s.fields(), &s.Seasons, &s.Total, &s.Ready, &s.Bound, &s.Missing, &s.Repair, &s.Covered, &s.Pending, &s.Created, &s.Updated)...)
		if !admin {
			s.Warnings = nil
		}
		return s, err
	})
}

// SeriesDetail 只返回文件名和视频编号，云盘凭据始终留在服务端。
func (r *VideoRepository) SeriesDetail(ctx context.Context, id uuid.UUID) (SeriesDetail, error) {
	s := SeriesDetail{}
	if err := r.pool.QueryRow(ctx, "SELECT "+seriesFields+" FROM tv_series s WHERE s.id=$1", id).Scan(s.fields()...); err != nil {
		return s, err
	}
	rows, err := r.pool.Query(ctx, `SELECT season,title,description,poster,episode_count,completed,synced FROM tv_seasons WHERE series_id=$1 ORDER BY season`, id)
	if err != nil {
		return s, err
	}
	s.Seasons, err = pgx.CollectRows(rows, pgx.RowToStructByPos[SeriesSeason])
	if err != nil {
		return s, err
	}
	rows, err = r.pool.Query(ctx, `SELECT e.id,e.season,e.number,e.title,e.revision,e.video_id,COALESCE(c.file_name,''),COALESCE(v.status='ready' AND v.type='episode' AND NOT c.localized AND NOT e.invalid,false),
 e.invalid,e.still,e.air_date,e.description,`+seriesMissing+`,`+adminSubtitleSummarySQL+`
 FROM tv_episodes e LEFT JOIN videos v ON v.id=e.video_id LEFT JOIN video_cloud_sources c ON c.video_id=v.id
 WHERE e.series_id=$1 ORDER BY e.season,e.number`, id)
	if err != nil {
		return s, err
	}
	s.Episodes, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (SeriesEpisode, error) {
		var e SeriesEpisode
		err := row.Scan(&e.ID, &e.Season, &e.Number, &e.Title, &e.Revision, &e.VideoID, &e.File, &e.Playable, &e.Invalid, &e.Still, &e.AirDate, &e.Description, &e.Missing, &e.Subtitles)
		return e, err
	})
	return s, err
}

// SaveEpisode 单次提交可创建空位或补入一个已验证文件，禁止隐式替换。
func (r *VideoRepository) SaveEpisode(ctx context.Context, owner, id uuid.UUID, in EpisodeInput, f *cloud.DriveFile) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error { return saveEpisode(ctx, tx, owner, id, in, f) })
}

func saveEpisode(ctx context.Context, tx pgx.Tx, owner, id uuid.UUID, in EpisodeInput, f *cloud.DriveFile) error {
	if in.Season < 1 || in.Season > 999 || in.Number < 1 || in.Number > 9999 || len([]rune(in.Title)) > 200 || f != nil && !f.Valid() {
		return ErrSeriesConflict
	}
	var name string
	if err := tx.QueryRow(ctx, "SELECT title FROM tv_series WHERE id=$1 FOR UPDATE", id).Scan(&name); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO tv_seasons(series_id,season) VALUES($1,$2) ON CONFLICT DO NOTHING", id, in.Season); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO tv_episodes(series_id,season,number,title,manual_title) VALUES($1,$2,$3,$4,$4<>'') ON CONFLICT DO NOTHING`, id, in.Season, in.Number, strings.TrimSpace(in.Title)); err != nil {
		return err
	}
	var episode uuid.UUID
	var video *uuid.UUID
	var bound bool
	if err := tx.QueryRow(ctx, "SELECT id,video_id,EXISTS(SELECT 1 FROM video_cloud_sources c WHERE c.video_id=e.video_id) FROM tv_episodes e WHERE series_id=$1 AND season=$2 AND number=$3 FOR UPDATE", id, in.Season, in.Number).Scan(&episode, &video, &bound); err != nil {
		return err
	}
	if f == nil {
		if bound {
			return ErrSeriesConflict
		}
		if _, err := tx.Exec(ctx, "UPDATE tv_episodes SET manual=true WHERE id=$1", episode); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE tv_series SET revision=revision+1 WHERE id=$1", id)
		return err
	}
	if err := lockCloudFile(ctx, tx, *f); err != nil {
		return err
	}
	sha := cloudVideoSHA(f.SHA)
	var occupied uuid.UUID
	var oldSHA, oldID, destination string
	err := tx.QueryRow(ctx, `SELECT c.video_id,c.file_id,c.sha1,v.title FROM video_cloud_sources c JOIN videos v ON v.id=c.video_id
 WHERE c.account_id=$1 AND (c.file_id=$2 OR ($3<>'' AND c.sha1=$3)) ORDER BY c.file_id=$2 DESC LIMIT 1`, f.Account, f.ID, sha).Scan(&occupied, &oldID, &oldSHA, &destination)
	if err == nil {
		if video != nil && *video == occupied && oldID == f.ID && (sha == "" || oldSHA == "" || sha == oldSHA) {
			return nil
		}
		return fmt.Errorf("文件已关联到《%s》。%w", destination, ErrSeriesConflict)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if bound {
		return ErrSeriesConflict
	}
	title := fmt.Sprintf("%s · 第 %d 季第 %d 集", name, in.Season, in.Number)
	var vid uuid.UUID
	newVideo := video == nil
	if newVideo {
		vid, err = insertCloudVideo(ctx, tx, &owner, CloudVideoInput{Type: "episode", Title: title}, f.Name, "ready", f.Duration)
	} else {
		vid = *video
		_, err = tx.Exec(ctx, `UPDATE videos SET status='ready',title=$2,duration_seconds=$3,updated_at=now() WHERE id=$1 AND type='episode'`, vid, title, f.Duration)
	}
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO video_cloud_sources(video_id,account_id,file_id,pick_code,file_name,file_size,sha1,subtitle_parent,subtitle_due) VALUES($1,$2,$3,$4,$5,$6,$7,$8,now())`, vid, f.Account, f.ID, f.Pick, f.Name, f.Size, sha, f.Parent); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE tv_episodes SET video_id=$2,revision=revision+1,invalid=false,manual=true,
 title=CASE WHEN manual_title THEN title ELSE COALESCE(NULLIF($3,''),title) END,manual_title=manual_title OR ($3<>'' AND title<>$3) WHERE id=$1`, episode, vid, strings.TrimSpace(in.Title)); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM tv_episode_exclusions WHERE series_id=$1 AND account_id=$2 AND file_id=$3`, id, f.Account, f.ID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE tv_series SET revision=revision+1,updated_at=CASE WHEN $2 THEN now() ELSE updated_at END WHERE id=$1", id, newVideo)
	return err
}
