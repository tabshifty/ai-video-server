package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

var ErrAVSubtitleConflict = errors.New("片源或字幕已变化，请刷新后重新提交")

type AVSubtitleJob struct {
	ID        uuid.UUID `json:"id"`
	VideoID   uuid.UUID `json:"video_id"`
	Title     string    `json:"title"`
	State     string    `json:"state"`
	Stage     string    `json:"stage"`
	Message   string    `json:"message"`
	UpdatedAt time.Time `json:"updated_at"`
}
type AVSubtitleWork struct {
	ID, VideoID                                      uuid.UUID
	Path, Stamp, AudioSHA, ResultSHA, State, Cleanup string
	Duration                                         int
	Version                                          time.Time
	ReplaceID                                        *uuid.UUID
	ReplaceVersion                                   *time.Time
}

type AVSubtitleSubmission struct {
	VideoID uuid.UUID  `json:"video_id"`
	JobID   *uuid.UUID `json:"job_id,omitempty"`
	Skipped string     `json:"skipped,omitempty"`
}

const avSourceSQL = `SELECT original_path,updated_at,duration_seconds FROM videos
 WHERE id=$1 AND type='av' AND status='ready' AND pending_delete_at IS NULL
 AND COALESCE(original_path,'')<>'' AND duration_seconds>1
 AND NOT EXISTS (SELECT 1 FROM video_cloud_sources WHERE video_id=videos.id AND NOT localized)`

// 在持有视频行锁时检查。旧版独立脚本的 AI 轨道也有 ai_job 和 sha256 标记。
func avSubtitleTarget(ctx context.Context, tx pgx.Tx, video uuid.UUID, replace *uuid.UUID) (*time.Time, string, error) {
	if replace == nil {
		var exists bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM video_subtitles WHERE video_id=$1)`, video).Scan(&exists)
		if exists {
			return nil, "已有字幕", err
		}
		return nil, "", err
	}
	var version time.Time
	err := tx.QueryRow(ctx, `SELECT updated_at FROM video_subtitles WHERE video_id=$1 AND id=$2
 AND source_type='uploaded' AND status='ready' AND language_code='zh-CN' AND format='srt'
 AND metadata->>'ai_job' ~ '^[0-9a-f-]{36}$' AND metadata->>'sha256' ~ '^[0-9a-f]{64}$' FOR UPDATE`, video, *replace).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "原 AI 字幕已变化，不能替换", nil
	}
	return &version, "", err
}

// 批量共用一个事务，按请求顺序入队。锁按视频 ID 排序，避免两次反向勾选形成死锁。
func (r *VideoRepository) EnqueueAVSubtitles(ctx context.Context, ids []uuid.UUID, replace *uuid.UUID) ([]AVSubtitleSubmission, error) {
	if len(ids) == 0 || len(ids) > 100 || replace != nil && len(ids) != 1 {
		return nil, errors.New("无效的字幕任务范围")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT id FROM videos WHERE id=ANY($1) AND type='av' ORDER BY id FOR UPDATE`, ids); err != nil {
		return nil, err
	}
	out := make([]AVSubtitleSubmission, 0, len(ids))
	for _, id := range ids {
		item := AVSubtitleSubmission{VideoID: id}
		var path string
		var version time.Time
		var duration int
		err = tx.QueryRow(ctx, avSourceSQL, id).Scan(&path, &version, &duration)
		if errors.Is(err, pgx.ErrNoRows) {
			item.Skipped = "仅支持就绪且有本地原片的 AV"
		} else if err != nil {
			return nil, err
		} else {
			rv, why, e := avSubtitleTarget(ctx, tx, id, replace)
			if e != nil {
				return nil, e
			}
			item.Skipped = why
			if why == "" {
				job := uuid.New()
				tag, e := tx.Exec(ctx, `INSERT INTO av_subtitle_jobs (id,video_id,source_path,source_version,duration,replace_id,replace_version)
       VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`, job, id, path, version, duration, replace, rv)
				if e != nil {
					return nil, e
				}
				if tag.RowsAffected() == 1 {
					item.JobID = &job
				} else {
					item.Skipped = "已在队列中"
				}
			}
		}
		out = append(out, item)
	}
	return out, tx.Commit(ctx)
}

func (r *VideoRepository) AVSubtitleJobs(ctx context.Context, video *uuid.UUID) ([]AVSubtitleJob, error) {
	rows, err := r.pool.Query(ctx, `WITH selected AS (
 SELECT j.id,j.video_id,v.title,j.state,j.stage,j.message,j.updated_at,j.seq,
 j.state IN ('queued','running','cancelling') AS active FROM av_subtitle_jobs j
 JOIN videos v ON v.id=j.video_id WHERE v.type='av' AND ($1::uuid IS NULL OR j.video_id=$1)
 ), recent AS (SELECT * FROM selected WHERE NOT active ORDER BY seq DESC LIMIT 30)
 SELECT id,video_id,COALESCE(title,''),state,stage,message,updated_at FROM
 (SELECT * FROM selected WHERE active UNION ALL SELECT * FROM recent) q
 ORDER BY active DESC,CASE WHEN active THEN seq ELSE -seq END`, video)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AVSubtitleJob{}
	for rows.Next() {
		var j AVSubtitleJob
		if err = rows.Scan(&j.ID, &j.VideoID, &j.Title, &j.State, &j.Stage, &j.Message, &j.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (r *VideoRepository) CancelAVSubtitle(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `UPDATE av_subtitle_jobs SET state=CASE WHEN state='queued' THEN 'cancelled' ELSE 'cancelling' END,
 message='',updated_at=now() WHERE id=$1 AND state IN ('queued','running','cancelling')`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrAVSubtitleConflict
	}
	return nil
}

// 同一时间只有一个 M4 调度器执行一次调度。会话锁随连接释放，重启后由任务 ID 恢复。
func (r *VideoRepository) WithAVSubtitleWork(ctx context.Context, fn func(AVSubtitleWork) error) error {
	c, err := r.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer c.Release()
	const key int64 = 0x6176737562746974
	var locked bool
	if err = c.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", key).Scan(&locked); err != nil {
		_ = c.Conn().Close(context.Background())
		return err
	}
	if !locked {
		return nil
	}
	defer func() {
		end, stop := context.WithTimeout(context.Background(), 3*time.Second)
		defer stop()
		var released bool
		if e := c.QueryRow(end, "SELECT pg_advisory_unlock($1)", key).Scan(&released); e != nil || !released {
			_ = c.Conn().Close(end)
		}
	}()
	var w AVSubtitleWork
	err = c.QueryRow(ctx, `UPDATE av_subtitle_jobs SET state=CASE WHEN state='queued' THEN 'running' ELSE state END
 WHERE id=(SELECT id FROM av_subtitle_jobs WHERE state IN ('queued','running','cancelling') OR (cleanup<>'' AND retry_at<=now())
 ORDER BY (state='cancelling') DESC,(cleanup<>'') DESC,(state='running') DESC,seq LIMIT 1 FOR UPDATE)
 RETURNING id,COALESCE(video_id,'00000000-0000-0000-0000-000000000000'::uuid),source_path,source_version,duration,file_stamp,audio_sha,result_sha,state,cleanup,replace_id,replace_version`).
		Scan(&w.ID, &w.VideoID, &w.Path, &w.Version, &w.Duration, &w.Stamp, &w.AudioSHA, &w.ResultSHA, &w.State, &w.Cleanup, &w.ReplaceID, &w.ReplaceVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return fn(w)
}

func (r *VideoRepository) AVSubtitleProgress(ctx context.Context, id uuid.UUID, stage, msg string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE av_subtitle_jobs SET stage=$2,message=$3,updated_at=now() WHERE id=$1 AND state='running'`, id, stage, msg)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrAVSubtitleConflict
	}
	return err
}
func (r *VideoRepository) AVSubtitleRunning(ctx context.Context, id uuid.UUID) (bool, error) {
	var run bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM av_subtitle_jobs WHERE id=$1 AND state='running')`, id).Scan(&run)
	return run, err
}
func (r *VideoRepository) BindAVAudio(ctx context.Context, w AVSubtitleWork) error {
	tag, err := r.pool.Exec(ctx, `UPDATE av_subtitle_jobs SET file_stamp=$2,audio_sha=$3 WHERE id=$1 AND state='running'
 AND (file_stamp='' OR (file_stamp=$2 AND audio_sha=$3))`, w.ID, w.Stamp, w.AudioSHA)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrAVSubtitleConflict
	}
	return err
}
func (r *VideoRepository) StopAVSubtitle(ctx context.Context, id uuid.UUID, msg string) error {
	_, err := r.pool.Exec(ctx, `UPDATE av_subtitle_jobs SET state=CASE WHEN state='cancelling' THEN 'cancelled' ELSE 'failed' END,
 message=CASE WHEN state='cancelling' THEN '' ELSE $2 END,cleanup=CASE WHEN audio_sha='' THEN '' ELSE 'cancel' END,updated_at=now()
 WHERE id=$1 AND state IN ('running','cancelling')`, id, msg)
	return err
}
func (r *VideoRepository) AVSubtitleCleaned(ctx context.Context, id uuid.UUID, success bool) error {
	_, err := r.pool.Exec(ctx, `UPDATE av_subtitle_jobs SET cleanup=CASE WHEN $2 THEN '' ELSE cleanup END,retry_at=now()+interval '1 minute' WHERE id=$1`, id, success)
	return err
}

// 视频、字幕和任务在同一事务完成切换，只有提交成功后才能清掉老文件并向 M6 回执。
func (r *VideoRepository) PublishAVSubtitle(ctx context.Context, w AVSubtitleWork, sub models.VideoSubtitle, sha string) (string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var path, old string
	var version time.Time
	var duration int
	err = tx.QueryRow(ctx, avSourceSQL+" FOR UPDATE", w.VideoID).Scan(&path, &version, &duration)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if err != nil || w.Path != path || !version.Equal(w.Version) || duration != w.Duration || sub.VideoID != w.VideoID {
		return "", ErrAVSubtitleConflict
	}
	rv, why, err := avSubtitleTarget(ctx, tx, w.VideoID, w.ReplaceID)
	if err != nil {
		return "", err
	}
	if why != "" || w.ReplaceID != nil && (rv == nil || w.ReplaceVersion == nil || !rv.Equal(*w.ReplaceVersion)) {
		return "", ErrAVSubtitleConflict
	}
	if w.ReplaceID == nil {
		if err = insertSubtitle(ctx, tx, sub); err != nil {
			return "", err
		}
	} else {
		if err = tx.QueryRow(ctx, "SELECT stored_path FROM video_subtitles WHERE id=$1", *w.ReplaceID).Scan(&old); err != nil {
			return "", err
		}
		_, err = tx.Exec(ctx, `UPDATE video_subtitles SET stored_path=$2,file_size=$3,metadata=$4,updated_at=now() WHERE id=$1`, *w.ReplaceID, sub.StoredPath, sub.FileSize, sub.Metadata)
		if err != nil {
			return "", err
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE av_subtitle_jobs SET state='completed',stage='done',message='',cleanup='ack',result_sha=$2,updated_at=now()
 WHERE id=$1 AND video_id=$3 AND state='running' AND audio_sha=$4 AND file_stamp=$5`, w.ID, sha, w.VideoID, w.AudioSHA, w.Stamp)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", ErrAVSubtitleConflict
	}
	if err = tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit AV subtitle: %w", err)
	}
	return old, nil
}

func (r *VideoRepository) AVSubtitleUnreferenced(ctx context.Context, path string) bool {
	var unused bool
	err := r.pool.QueryRow(ctx, "SELECT NOT EXISTS(SELECT 1 FROM video_subtitles WHERE stored_path=$1)", path).Scan(&unused)
	return err == nil && unused
}
func (r *VideoRepository) AVSourceMatches(ctx context.Context, w AVSubtitleWork) (bool, error) {
	var match bool
	err := r.pool.QueryRow(ctx, "SELECT EXISTS("+avSourceSQL+" AND original_path=$2 AND updated_at=$3 AND duration_seconds=$4)", w.VideoID, w.Path, w.Version, w.Duration).Scan(&match)
	return match, err
}
