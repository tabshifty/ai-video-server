package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

// IsLTXVideo 仅标记由 LTX 实际发布的影片，复用的已有影片沿用原来的站点策略。
func (r *VideoRepository) IsLTXVideo(ctx context.Context, video uuid.UUID) (bool, error) {
	var owned bool
	err := r.pool.QueryRow(ctx, "SELECT EXISTS(SELECT FROM ltx_entries WHERE video_id=$1 AND state='linked')", video).Scan(&owned)
	return owned, err
}

const ltxAVCurrent = `SELECT e.resource_id FROM ltx_entries e JOIN av_jobs j ON j.id=e.av_job_id
 JOIN av_bindings b ON b.video_id=e.video_id AND b.profile_id=e.profile_id JOIN videos v ON v.id=b.video_id
 WHERE e.state='linked' AND j.id=$1 AND j.attempt=$2 AND j.state='执行中' AND j.mode='ltx'
 AND j.site='javstash' AND e.video_id=$3 AND e.profile_id=$4 AND e.normalized=$5 AND e.effective_code=$6
 AND v.status='ready' AND v.type='av'`

// LTXAVCurrent 在向站点发出检索前核实原号和执行权。
func (r *VideoRepository) LTXAVCurrent(ctx context.Context, j models.AVJob, p models.AVProfile) bool {
	var id int64
	return r.pool.QueryRow(ctx, ltxAVCurrent, j.ID, j.Attempt, j.Video, p.ID, p.Code, p.OriginalCode).Scan(&id) == nil
}

// SaveLTXAV 在提交时再检查，防止过期执行者覆盖新发行。
func (r *VideoRepository) SaveLTXAV(ctx context.Context, j models.AVJob, p models.AVProfile) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, ltxAVCurrent+" FOR UPDATE", j.ID, j.Attempt, j.Video, p.ID, p.Code, p.OriginalCode).Scan(&id); err != nil {
			return err
		}
		return saveAVContent(ctx, tx, p)
	})
}

// LTXTranslation 保存领取时的绑定和字段范围，不携带播放或下载凭据。
type LTXTranslation struct {
	ID, Revision          int64
	Lease, Video, Profile uuid.UUID
	Field, Code, Original string
	Fields                map[string]models.LTXText
}

// ClaimLTXTranslation 自动任务只跟随已成功落库的 LTX 任务。site 保留原队列标识，字段来源记录在发行资料中。
func (r *VideoRepository) ClaimLTXTranslation(ctx context.Context) (*LTXTranslation, error) {
	j := &LTXTranslation{Lease: uuid.New()}
	err := r.pool.QueryRow(ctx, `UPDATE ltx_entries e SET translate_lease=$1,translate_until=now()+interval '8 minutes'
 WHERE resource_id=(SELECT l.resource_id FROM ltx_entries l JOIN av_jobs j ON l.av_job_id=j.id
 JOIN av_bindings b ON b.video_id=l.video_id AND b.profile_id=l.profile_id
 JOIN av_profiles p ON p.id=b.profile_id JOIN videos v ON v.id=b.video_id CROSS JOIN ltx_settings s
 WHERE l.state='linked' AND v.type='av' AND v.status='ready' AND p.code=l.normalized AND p.content->>'original_code'=l.effective_code
 AND j.mode='ltx' AND j.site='javstash' AND j.state IN ('成功','部分成功')
 AND (l.translation_state='待补译' OR (l.translation_state='' AND s.auto_translate))
 AND (l.translate_lease IS NULL OR l.translate_until<now())
 AND NOT EXISTS(SELECT FROM av_jobs x WHERE x.profile_id=p.id AND x.state IN ('等待','执行中'))
 ORDER BY l.translation_state='待补译' DESC,l.updated_at,l.resource_id LIMIT 1 FOR UPDATE OF l SKIP LOCKED)
 RETURNING resource_id,revision,video_id,profile_id,translation_field,normalized,effective_code,fields`, j.Lease).
		Scan(&j.ID, &j.Revision, &j.Video, &j.Profile, &j.Field, &j.Code, &j.Original, &j.Fields)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return j, err
}

// FinishLTXTranslation 外部请求期间不持锁。只接受同一修订、绑定和租约，编辑后重新读取再判断。
func (r *VideoRepository) FinishLTXTranslation(ctx context.Context, j *LTXTranslation, p models.AVProfile, fields map[string]models.LTXText, state, note string) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var manual, enabled bool
		err := tx.QueryRow(ctx, `SELECT e.translation_state='待补译',s.auto_translate FROM ltx_entries e CROSS JOIN ltx_settings s
 WHERE resource_id=$1 AND e.revision=$2 AND e.translate_lease=$3 AND translate_until>now() AND state='linked' FOR UPDATE OF e`, j.ID, j.Revision, j.Lease).Scan(&manual, &enabled)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		release := func(msg string) error {
			_, err := tx.Exec(ctx, "UPDATE ltx_entries SET translate_lease=NULL,translate_until=NULL,updated_at=now(),translation_note=$2 WHERE resource_id=$1", j.ID, msg)
			return err
		}
		if !manual && !enabled {
			return release("自动翻译已关闭")
		}
		var current int64
		err = tx.QueryRow(ctx, `SELECT p.revision FROM av_bindings b JOIN av_profiles p ON p.id=b.profile_id JOIN videos v ON v.id=b.video_id
 WHERE b.video_id=$1 AND b.profile_id=$2 AND p.code=$3 AND p.content->>'original_code'=$4
 AND v.type='av' AND v.status='ready' FOR UPDATE`, j.Video, j.Profile, j.Code, j.Original).Scan(&current)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if errors.Is(err, pgx.ErrNoRows) || p.ID != j.Profile || current != p.Revision {
			return release("发行或资料已变更，重新核对")
		}
		if fields == nil {
			return release("未取得可用资料")
		}
		if err = saveAVContent(ctx, tx, p); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE ltx_entries SET translate_lease=NULL,translate_until=NULL,translation_field='',translation_state=$2,
 translation_note=$3,fields=$4,revision=revision+1,updated_at=now() WHERE resource_id=$1`, j.ID, state, note, fields)
		return err
	})
}
