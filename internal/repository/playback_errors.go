package repository

import (
	"context"

	"github.com/google/uuid"

	"video-server/internal/models"
)

// RecordPlaybackError 按账号分别限制客户端和服务端每分钟的写入量。
func (r *VideoRepository) RecordPlaybackError(ctx context.Context, user uuid.UUID, e models.PlaybackError) (bool, error) {
	tag, err := r.pool.Exec(ctx, `WITH expired AS (
 DELETE FROM playback_errors WHERE id IN (SELECT id FROM playback_errors WHERE created_at < now()-interval '30 days' LIMIT 500)
 )
 INSERT INTO playback_errors(user_id,video_id,entry,device,version,position_ms,retries,code,cause,http_status,diagnostics)
 SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11
 WHERE EXISTS (SELECT FROM videos WHERE id=$2)
 AND NOT EXISTS (SELECT FROM playback_errors WHERE user_id=$1 AND (entry='cloud')=($3::text='cloud')
 AND created_at > now()-interval '1 minute' OFFSET 59)`,
		user, e.VideoID, e.Entry, e.Device, e.Version, e.PositionMS, e.Retries, e.Code, e.Cause, e.HTTPStatus, e.Diagnostics)
	return tag.RowsAffected() > 0, err
}

// PlaybackErrors 支持片名、视频编号及设备型号的字面搜索。
func (r *VideoRepository) PlaybackErrors(ctx context.Context, f models.PlaybackErrorFilter, limit int) ([]models.PlaybackError, error) {
	rows, err := r.pool.Query(ctx, `SELECT e.id,e.created_at,e.video_id,COALESCE(v.title,''),e.entry,e.device,e.version,e.position_ms,e.retries,e.code,e.cause,e.http_status,e.diagnostics
 FROM playback_errors e LEFT JOIN videos v ON v.id=e.video_id
 WHERE e.created_at>=now()-interval '30 days'
 AND ($1::timestamptz IS NULL OR e.created_at >= $1)
 AND ($2::timestamptz IS NULL OR e.created_at < $2)
 AND ($3='' OR strpos(lower(e.device),lower($3))>0)
 AND ($4='' OR strpos(lower(v.title),lower($4))>0 OR strpos(e.video_id::text,lower($4))>0)
 AND ($5='' OR e.entry=$5) AND ($6::bigint=0 OR e.id<$6)
 ORDER BY e.id DESC LIMIT $7`, f.From, f.To, f.Device, f.Video, f.Entry, f.Before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.PlaybackError, 0, limit)
	for rows.Next() {
		var e models.PlaybackError
		if err = rows.Scan(&e.ID, &e.CreatedAt, &e.VideoID, &e.Title, &e.Entry, &e.Device, &e.Version, &e.PositionMS, &e.Retries, &e.Code, &e.Cause, &e.HTTPStatus, &e.Diagnostics); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
