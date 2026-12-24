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
)

// SeriesInfo 表示独立于云盘文件的整剧资料。
type SeriesInfo struct {
	ID          uuid.UUID `json:"id"`
	Title       string    `json:"title"`
	Year        int       `json:"year"`
	Description string    `json:"description"`
	Completed   bool      `json:"completed"`
}

// SeriesSummary 按整剧聚合，空位不计作已关联。
type SeriesSummary struct {
	SeriesInfo
	Seasons int       `json:"seasons"`
	Total   int       `json:"total"`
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
	EpisodeInput
	ID       uuid.UUID  `json:"id"`
	Revision int        `json:"revision"`
	VideoID  *uuid.UUID `json:"video_id,omitempty"`
	File     string     `json:"file,omitempty"`
	Playable bool       `json:"playable"`
}

// SeriesDetail 按季号和集号排序。
type SeriesDetail struct {
	SeriesInfo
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

// SeriesList 管理端可查看空剧，观众只看到有播放入口的剧。
func (r *VideoRepository) SeriesList(ctx context.Context, admin bool) ([]SeriesSummary, error) {
	rows, err := r.pool.Query(ctx, `SELECT s.id,s.title,s.year,s.description,s.completed,
 count(DISTINCT e.season),count(e.id),count(c.video_id),s.created_at,s.updated_at FROM tv_series s
 LEFT JOIN tv_episodes e ON e.series_id=s.id
 LEFT JOIN videos v ON v.id=e.video_id AND v.status='ready' AND v.type='episode'
 LEFT JOIN video_cloud_sources c ON c.video_id=v.id AND NOT c.localized
 GROUP BY s.id HAVING $1 OR count(c.video_id)>0 ORDER BY s.updated_at DESC,s.id`, admin)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (SeriesSummary, error) {
		var s SeriesSummary
		err := row.Scan(&s.ID, &s.Title, &s.Year, &s.Description, &s.Completed, &s.Seasons, &s.Total, &s.Ready, &s.Created, &s.Updated)
		return s, err
	})
}

// SeriesDetail 只返回文件名和视频编号，云盘凭据始终留在服务端。
func (r *VideoRepository) SeriesDetail(ctx context.Context, id uuid.UUID) (SeriesDetail, error) {
	s := SeriesDetail{}
	if err := r.pool.QueryRow(ctx, "SELECT id,title,year,description,completed FROM tv_series WHERE id=$1", id).Scan(&s.ID, &s.Title, &s.Year, &s.Description, &s.Completed); err != nil {
		return s, err
	}
	rows, err := r.pool.Query(ctx, `SELECT e.id,e.season,e.number,e.title,e.revision,e.video_id,COALESCE(c.file_name,''),COALESCE(v.status='ready' AND v.type='episode' AND NOT c.localized,false)
 FROM tv_episodes e LEFT JOIN videos v ON v.id=e.video_id LEFT JOIN video_cloud_sources c ON c.video_id=v.id
 WHERE e.series_id=$1 ORDER BY e.season,e.number`, id)
	if err != nil {
		return s, err
	}
	s.Episodes, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (SeriesEpisode, error) {
		var e SeriesEpisode
		err := row.Scan(&e.ID, &e.Season, &e.Number, &e.Title, &e.Revision, &e.VideoID, &e.File, &e.Playable)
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
	if _, err := tx.Exec(ctx, `INSERT INTO tv_episodes(series_id,season,number,title) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, id, in.Season, in.Number, strings.TrimSpace(in.Title)); err != nil {
		return err
	}
	var episode uuid.UUID
	var video *uuid.UUID
	if err := tx.QueryRow(ctx, "SELECT id,video_id FROM tv_episodes WHERE series_id=$1 AND season=$2 AND number=$3 FOR UPDATE", id, in.Season, in.Number).Scan(&episode, &video); err != nil {
		return err
	}
	if f == nil {
		if video != nil {
			return ErrSeriesConflict
		}
		return nil
	}
	if err := lockCloudFile(ctx, tx, *f); err != nil {
		return err
	}
	sha := cloudVideoSHA(f.SHA)
	var occupied uuid.UUID
	var oldSHA, oldID string
	err := tx.QueryRow(ctx, `SELECT video_id,file_id,sha1 FROM video_cloud_sources WHERE account_id=$1 AND (file_id=$2 OR ($3<>'' AND sha1=$3)) ORDER BY file_id=$2 DESC LIMIT 1`, f.Account, f.ID, sha).Scan(&occupied, &oldID, &oldSHA)
	if err == nil {
		if video != nil && *video == occupied && oldID == f.ID && (sha == "" || oldSHA == "" || sha == oldSHA) {
			return nil
		}
		return ErrSeriesConflict
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if video != nil {
		return ErrSeriesConflict
	}
	title := fmt.Sprintf("%s · 第 %d 季第 %d 集", name, in.Season, in.Number)
	vid, err := insertCloudVideo(ctx, tx, &owner, CloudVideoInput{Type: "episode", Title: title}, f.Name, "ready", f.Duration)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO video_cloud_sources(video_id,account_id,file_id,pick_code,file_name,file_size,sha1) VALUES($1,$2,$3,$4,$5,$6,$7)`, vid, f.Account, f.ID, f.Pick, f.Name, f.Size, sha); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE tv_episodes SET video_id=$2,revision=revision+1,title=COALESCE(NULLIF($3,''),title) WHERE id=$1`, episode, vid, strings.TrimSpace(in.Title)); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE tv_series SET updated_at=now() WHERE id=$1", id)
	return err
}
