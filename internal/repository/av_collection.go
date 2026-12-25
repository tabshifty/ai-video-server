package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

// AVCollections 按同一可播放条件计算目录、数量与回退海报。
func (r *VideoRepository) AVCollections(ctx context.Context, tv bool, q, active string, page, size int) (models.PageResult[models.AVCollection], error) {
	out := models.PageResult[models.AVCollection]{Items: []models.AVCollection{}, Page: page, PageSize: size}
	const scope = ` FROM av_collections c
 CROSS JOIN LATERAL (
 SELECT count(*) AS members,count(*) FILTER (WHERE v.type='av' AND v.status='ready') AS playable
 FROM av_collection_videos m JOIN videos v ON v.id=m.video_id WHERE m.collection_id=c.id
 ) counts
 WHERE (NOT $1 OR (c.active AND playable>0))
 AND ($2='' OR strpos(lower(c.title),lower($2))>0)
 AND ($3='' OR c.active=($3='1'))`
	args := []any{tv, q, active}
	if err := r.pool.QueryRow(ctx, "SELECT count(*)"+scope, args...).Scan(&out.TotalCount); err != nil {
		return out, err
	}
	rows, err := r.pool.Query(ctx, `WITH selected AS (
 SELECT c.id,c.title,c.description,c.sort_order,c.active,c.updated_at,c.cover_video_id,
 c.cover_data IS NOT NULL AS uploaded,members,playable`+scope+`
 ORDER BY c.sort_order DESC,c.updated_at DESC,c.id LIMIT $4 OFFSET $5)
 SELECT s.id,s.title,s.description,s.sort_order,s.active,s.members,s.playable,s.uploaded,
 (extract(epoch from s.updated_at)*1000000)::bigint,art.id,coalesce(art.thumb,''),coalesce(art.cover,''),art.artwork,coalesce(art.has_original,false)
 FROM selected s LEFT JOIN LATERAL (
 SELECT v.id,trim(v.thumbnail_path) thumb,p.content#>>'{fields,cover}' cover,
 p.content->'artwork' artwork,coalesce(v.metadata->>'poster_original_file_path','')<>'' has_original
 FROM av_collection_videos m JOIN videos v ON m.video_id=v.id
 LEFT JOIN av_bindings b ON b.video_id=v.id LEFT JOIN av_profiles p ON p.id=b.profile_id
 WHERE m.collection_id=s.id AND v.type='av' AND v.status='ready'
 AND (coalesce(trim(v.thumbnail_path),'')<>'' OR coalesce(p.content#>>'{fields,cover}','')<>'')
 ORDER BY (v.id=s.cover_video_id) DESC,v.created_at DESC,v.id LIMIT 1
 ) art ON NOT s.uploaded ORDER BY s.sort_order DESC,s.updated_at DESC,s.id`, append(args, size, (page-1)*size)...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var c models.AVCollection
		var uploaded bool
		var revision int64
		var vid *uuid.UUID
		var thumb, cover string
		var artwork []models.AVArtwork
		var hasOriginal bool
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.SortOrder, &c.Active, &c.MemberCount, &c.VideoCount, &uploaded, &revision, &vid, &thumb, &cover, &artwork, &hasOriginal); err != nil {
			return out, err
		}
		if uploaded {
			c.PosterURL = fmt.Sprintf("/api/v1/av-collections/%s/cover?v=%d", c.ID, revision)
		} else if vid != nil {
			c.PosterURL = avPosterURL(*vid, thumb, cover)
			if tv {
				if _, wide := tvAVCovers(*vid, thumb, cover, artwork, tvAVCoverOptions{hasOriginal: hasOriginal}); wide != "" {
					c.PosterURL = wide
				}
			}
		}
		out.Items = append(out.Items, c)
	}
	return out, rows.Err()
}

// AVCollectionCover 对非管理员执行目录可见性检查。
func (r *VideoRepository) AVCollectionCover(ctx context.Context, id uuid.UUID, admin bool) ([]byte, error) {
	var data []byte
	err := r.pool.QueryRow(ctx, `SELECT cover_data FROM av_collections c WHERE id=$1 AND cover_data IS NOT NULL
 AND ($2 OR (active AND EXISTS(SELECT 1 FROM av_collection_videos m JOIN videos v ON v.id=m.video_id
 WHERE m.collection_id=c.id AND v.type='av' AND v.status='ready')))`, id, admin).Scan(&data)
	return data, err
}

// SaveAVCollection 新建或更新合集。与成员变更共用合集行锁。
func (r *VideoRepository) SaveAVCollection(ctx context.Context, id uuid.UUID, in models.AVCollectionInput) (uuid.UUID, error) {
	if id == uuid.Nil {
		err := r.pool.QueryRow(ctx, `INSERT INTO av_collections(title,description,active,sort_order,cover_data)
 VALUES($1,$2,$3,$4,$5) RETURNING id`, in.Title, in.Description, in.Active, in.SortOrder, in.CoverData).Scan(&id)
		return id, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return id, err
	}
	defer tx.Rollback(ctx)
	if err = lockAVCollection(ctx, tx, id); err != nil {
		return id, err
	}
	if in.CoverVideoID != nil {
		if err = tx.QueryRow(ctx, `SELECT m.video_id FROM av_collection_videos m JOIN videos v ON v.id=m.video_id
 WHERE collection_id=$1 AND m.video_id=$2 AND v.type='av' AND v.status='ready'`, id, in.CoverVideoID).Scan(new(uuid.UUID)); err != nil {
			return id, err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE av_collections SET title=$2,description=$3,active=$4,sort_order=$5,
 cover_data=CASE WHEN $6 THEN cover_data ELSE $7 END,
 cover_video_id=CASE WHEN $6 THEN cover_video_id ELSE $8 END,updated_at=now() WHERE id=$1`,
		id, in.Title, in.Description, in.Active, in.SortOrder, in.CoverAction == "", in.CoverData, in.CoverVideoID)
	if err != nil {
		return id, err
	}
	return id, tx.Commit(ctx)
}

func lockAVCollection(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return tx.QueryRow(ctx, "SELECT id FROM av_collections WHERE id=$1 FOR UPDATE", id).Scan(&id)
}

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

// DeleteAVCollection 仅级联删除关联。
func (r *VideoRepository) DeleteAVCollection(ctx context.Context, id uuid.UUID) error {
	return r.pool.QueryRow(ctx, "DELETE FROM av_collections WHERE id=$1 RETURNING id", id).Scan(&id)
}

// ChangeAVMembers 整批校验并幂等写入，允许移出已经不可播放的成员。
func (r *VideoRepository) ChangeAVMembers(ctx context.Context, id uuid.UUID, ids []uuid.UUID, add bool) error {
	ids = dedupeCollectionIDs(ids)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockAVCollection(ctx, tx, id); err != nil {
		return err
	}
	if add {
		var count int
		err = tx.QueryRow(ctx, `WITH eligible AS (
 SELECT id FROM videos WHERE id=ANY($2::uuid[]) AND type='av' FOR SHARE
 ), added AS (INSERT INTO av_collection_videos(collection_id,video_id) SELECT $1,id FROM eligible
 ON CONFLICT DO NOTHING) SELECT count(*) FROM eligible`, id, ids).Scan(&count)
		if err != nil {
			return err
		}
		if count != len(ids) {
			return errors.New("所选影片已删除或不是 AV")
		}
	} else {
		if _, err = tx.Exec(ctx, "DELETE FROM av_collection_videos WHERE collection_id=$1 AND video_id=ANY($2::uuid[])", id, ids); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE av_collections SET cover_video_id=NULL,updated_at=now() WHERE id=$1 AND cover_video_id=ANY($2::uuid[])", id, ids); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// AVCandidates 提供已加入和选片两个视图，保留失效成员便于移出。
func (r *VideoRepository) AVCandidates(ctx context.Context, id uuid.UUID, members bool, q, region, tag string, page, size int) (models.PageResult[models.AVCandidate], error) {
	out := models.PageResult[models.AVCandidate]{Page: page, PageSize: size, Items: []models.AVCandidate{}}
	const scope = `WITH candidates AS (
 SELECT v.id,coalesce(nullif(trim(v.title),''),'未命名影片') title,v.created_at,v.status,v.duration_seconds,v.height,v.thumbnail_path,p.content#>>'{fields,cover}' AS cover,
 coalesce(nullif(trim(p.content->>'original_code'),''),nullif(trim(p.code),''),v.metadata->>'code','') AS code,
 coalesce(nullif(p.content#>>'{fields,actors}',''),
 (SELECT string_agg(a.name,'、' ORDER BY a.name) FROM video_actors va JOIN actors a ON a.id=va.actor_id WHERE va.video_id=v.id AND a.active),
 v.metadata->>'actors','') AS actors,m.video_id IS NOT NULL AS joined
 FROM videos v LEFT JOIN av_collection_videos m ON v.id=m.video_id AND m.collection_id=$1
 LEFT JOIN av_bindings b ON b.video_id=v.id LEFT JOIN av_profiles p ON p.id=b.profile_id
 WHERE CASE WHEN $2 THEN m.video_id IS NOT NULL ELSE v.type='av' END
 AND ($4='' OR v.metadata->>'site_category'=$4)
 AND ($5='' OR strpos(lower(p.content#>>'{fields,tags}'),lower($5))>0
 OR EXISTS(SELECT 1 FROM video_tags t WHERE t.video_id=v.id AND strpos(lower(t.tag),lower($5))>0))
 ) `
	const matches = ` FROM candidates WHERE ($3='' OR strpos(lower(concat_ws(' ',title,code,actors)),lower($3))>0)`
	args := []any{id, members, q, region, tag}
	if err := r.pool.QueryRow(ctx, scope+"SELECT count(*)"+matches, args...).Scan(&out.TotalCount); err != nil {
		return out, err
	}
	rows, err := r.pool.Query(ctx, scope+`SELECT id,title,code,actors,joined,status,coalesce(thumbnail_path,''),coalesce(cover,''),
 coalesce(duration_seconds,0),CASE WHEN height>=2160 THEN '4K' WHEN height>=1080 THEN '1080P' WHEN height>=720 THEN '720P' ELSE '' END`+matches+`
 ORDER BY created_at DESC,id LIMIT $6 OFFSET $7`, append(args, size, (page-1)*size)...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var v models.AVCandidate
		var thumb, cover string
		if err = rows.Scan(&v.ID, &v.Title, &v.Code, &v.Actors, &v.Joined, &v.Status, &thumb, &cover, &v.Duration, &v.Quality); err != nil {
			return out, err
		}
		v.PosterURL = avPosterURL(v.ID, thumb, cover)
		out.Items = append(out.Items, v)
	}
	return out, rows.Err()
}
