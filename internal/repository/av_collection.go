package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

func (r *VideoRepository) avCollectionOptions(ctx context.Context, videoID uuid.UUID) ([]models.AVCollectionOption, error) {
	rows, err := r.pool.Query(ctx, `SELECT c.id,c.title,c.active,m.video_id IS NOT NULL
 FROM av_collections c LEFT JOIN av_collection_videos m ON m.collection_id=c.id AND m.video_id=$1
 ORDER BY c.sort_order DESC,c.updated_at DESC,c.id`, videoID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[models.AVCollectionOption])
}

// 与合集选片页使用相同的加锁顺序，先按编号锁合集，再锁视频。
func lockAVCollectionChanges(ctx context.Context, tx pgx.Tx, changes models.AVCollectionChanges) error {
	add, remove := dedupeCollectionIDs(changes.Add), dedupeCollectionIDs(changes.Remove)
	ids := append(add, remove...)
	var count int
	if err := tx.QueryRow(ctx, `WITH locked AS (
 SELECT id FROM av_collections WHERE id=ANY($1::uuid[]) ORDER BY id FOR UPDATE
 ) SELECT count(*) FROM locked`, ids).Scan(&count); err != nil {
		return err
	}
	if count != len(ids) {
		return errors.New("AV 合集已删除或选择冲突，请刷新详情后重试")
	}
	return nil
}

func applyAVCollectionChanges(ctx context.Context, tx pgx.Tx, videoID uuid.UUID, changes models.AVCollectionChanges) error {
	if len(changes.Remove) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM av_collection_videos WHERE video_id=$1 AND collection_id=ANY($2::uuid[])`, videoID, changes.Remove); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE av_collections SET cover_video_id=NULL,updated_at=now()
 WHERE cover_video_id=$1 AND id=ANY($2::uuid[])`, videoID, changes.Remove); err != nil {
			return err
		}
	}
	if len(changes.Add) > 0 {
		_, err := tx.Exec(ctx, `INSERT INTO av_collection_videos(collection_id,video_id)
 SELECT unnest($2::uuid[]),$1 ON CONFLICT DO NOTHING`, videoID, changes.Add)
		return err
	}
	return nil
}
