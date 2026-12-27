package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
	"video-server/internal/utils"
)

// FilmCollectionStore 只由下方两个构造方法绑定表名，外部请求不能指定 SQL 标识符。
type FilmCollectionStore struct {
	repo                       *VideoRepository
	kind, collections, members string
}

// MovieCollections 返回独立的电影合集。
func (r *VideoRepository) MovieCollections() FilmCollectionStore {
	return FilmCollectionStore{repo: r, kind: "movie", collections: "movie_collections", members: "movie_collection_videos"}
}

// AVCollections 返回原有的 AV 合集。
func (r *VideoRepository) AVCollections() FilmCollectionStore {
	return FilmCollectionStore{repo: r, kind: "av", collections: "av_collections", members: "av_collection_videos"}
}

// Kind 返回目录卡片对应的影片类型。
func (r FilmCollectionStore) Kind() string { return r.kind }

// List 按同一可播放条件计算目录、数量与回退海报。
func (r FilmCollectionStore) List(ctx context.Context, tv bool, q, active string, page, size int) (models.PageResult[models.FilmCollection], error) {
	out := models.PageResult[models.FilmCollection]{Items: []models.FilmCollection{}, Page: page, PageSize: size}
	scope := ` FROM ` + r.collections + ` c
 CROSS JOIN LATERAL (
 SELECT count(*) AS members,count(*) FILTER (WHERE v.type=$4 AND v.status='ready') AS playable
 FROM ` + r.members + ` m JOIN videos v ON v.id=m.video_id WHERE m.collection_id=c.id
 ) counts
 WHERE (NOT $1 OR (c.active AND playable>0))
 AND ($2='' OR strpos(lower(c.title),lower($2))>0)
 AND ($3='' OR c.active=($3='1'))`
	args := []any{tv, q, active, r.kind}
	if err := r.repo.pool.QueryRow(ctx, "SELECT count(*)"+scope, args...).Scan(&out.TotalCount); err != nil {
		return out, err
	}
	artQuery := `
 SELECT v.id,trim(v.thumbnail_path) thumb,'' AS cover,NULL::jsonb AS artwork,false AS has_original
 FROM movie_collection_videos m JOIN videos v ON m.video_id=v.id
 WHERE m.collection_id=s.id AND v.type='movie' AND v.status='ready'
 AND coalesce(trim(v.thumbnail_path),'')<>''`
	if r.kind == "av" {
		artQuery = `
 SELECT v.id,trim(v.thumbnail_path) thumb,p.content#>>'{fields,cover}' cover,
 p.content->'artwork' artwork,coalesce(v.metadata->>'poster_original_file_path','')<>'' has_original
 FROM av_collection_videos m JOIN videos v ON m.video_id=v.id
 LEFT JOIN av_bindings b ON b.video_id=v.id LEFT JOIN av_profiles p ON p.id=b.profile_id
 WHERE m.collection_id=s.id AND v.type='av' AND v.status='ready'
 AND (coalesce(trim(v.thumbnail_path),'')<>'' OR coalesce(p.content#>>'{fields,cover}','')<>'')`
	}
	rows, err := r.repo.pool.Query(ctx, `WITH selected AS (
 SELECT c.id,c.title,c.description,c.sort_order,c.active,c.updated_at,c.cover_video_id,
 c.cover_data IS NOT NULL AS uploaded,members,playable`+scope+`
 ORDER BY c.sort_order DESC,c.updated_at DESC,c.id LIMIT $5 OFFSET $6)
 SELECT s.id,s.title,s.description,s.sort_order,s.active,s.members,s.playable,s.uploaded,
 (extract(epoch from s.updated_at)*1000000)::bigint,art.id,coalesce(art.thumb,''),coalesce(art.cover,''),art.artwork,coalesce(art.has_original,false)
 FROM selected s LEFT JOIN LATERAL (
`+artQuery+` ORDER BY (v.id=s.cover_video_id) DESC,v.created_at DESC,v.id LIMIT 1
 ) art ON NOT s.uploaded ORDER BY s.sort_order DESC,s.updated_at DESC,s.id`, append(args, size, (page-1)*size)...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var c models.FilmCollection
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
			c.PosterURL = fmt.Sprintf("/api/v1/%s-collections/%s/cover?v=%d", r.kind, c.ID, revision)
		} else if vid != nil && r.kind == "movie" {
			c.PosterURL = utils.VideoThumbnailURLForPath(*vid, thumb)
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

// Cover 对非管理员执行目录可见性检查。
func (r FilmCollectionStore) Cover(ctx context.Context, id uuid.UUID, admin bool) ([]byte, error) {
	var data []byte
	err := r.repo.pool.QueryRow(ctx, `SELECT cover_data FROM `+r.collections+` c WHERE id=$1 AND cover_data IS NOT NULL
 AND ($2 OR (active AND EXISTS(SELECT 1 FROM `+r.members+` m JOIN videos v ON v.id=m.video_id
 WHERE m.collection_id=c.id AND v.type=$3 AND v.status='ready')))`, id, admin, r.kind).Scan(&data)
	return data, err
}

// Save 新建或更新合集。与成员变更共用合集行锁。
func (r FilmCollectionStore) Save(ctx context.Context, id uuid.UUID, in models.FilmCollectionInput) (uuid.UUID, error) {
	if id == uuid.Nil {
		err := r.repo.pool.QueryRow(ctx, `INSERT INTO `+r.collections+`(title,description,active,sort_order,cover_data)
 VALUES($1,$2,$3,$4,$5) RETURNING id`, in.Title, in.Description, in.Active, in.SortOrder, in.CoverData).Scan(&id)
		return id, err
	}
	err := r.withLock(ctx, id, func(tx pgx.Tx) error {
		if in.CoverVideoID != nil {
			if err := tx.QueryRow(ctx, `SELECT m.video_id FROM `+r.members+` m JOIN videos v ON v.id=m.video_id
 WHERE collection_id=$1 AND m.video_id=$2 AND v.type=$3 AND v.status='ready'`, id, in.CoverVideoID, r.kind).Scan(new(uuid.UUID)); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE `+r.collections+` SET title=$2,description=$3,active=$4,sort_order=$5,
 cover_data=CASE WHEN $6 THEN cover_data ELSE $7 END,
 cover_video_id=CASE WHEN $6 THEN cover_video_id ELSE $8 END,updated_at=now() WHERE id=$1`,
			id, in.Title, in.Description, in.Active, in.SortOrder, in.CoverAction == "", in.CoverData, in.CoverVideoID)
		return err
	})
	return id, err
}

func (r FilmCollectionStore) withLock(ctx context.Context, id uuid.UUID, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, r.repo.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT id FROM `+r.collections+` WHERE id=$1 FOR UPDATE`, id).Scan(&id); err != nil {
			return err
		}
		return fn(tx)
	})
}

// Delete 仅级联删除关联。
func (r FilmCollectionStore) Delete(ctx context.Context, id uuid.UUID) error {
	return r.repo.pool.QueryRow(ctx, `DELETE FROM `+r.collections+` WHERE id=$1 RETURNING id`, id).Scan(&id)
}

// ChangeMembers 整批校验并幂等写入，允许移出已经不可播放的成员。
func (r FilmCollectionStore) ChangeMembers(ctx context.Context, id uuid.UUID, ids []uuid.UUID, add bool) error {
	ids = dedupeCollectionIDs(ids)
	return r.withLock(ctx, id, func(tx pgx.Tx) error {
		if add {
			var count int
			err := tx.QueryRow(ctx, `WITH eligible AS (
 SELECT id FROM videos WHERE id=ANY($2::uuid[]) AND type=$3 FOR SHARE
 ), added AS (INSERT INTO `+r.members+`(collection_id,video_id) SELECT $1,id FROM eligible
 ON CONFLICT DO NOTHING) SELECT count(*) FROM eligible`, id, ids, r.kind).Scan(&count)
			if err != nil {
				return err
			}
			if count != len(ids) {
				return errors.New("所选影片已删除或影片类型不符")
			}
		} else {
			if _, err := tx.Exec(ctx, `DELETE FROM `+r.members+` WHERE collection_id=$1 AND video_id=ANY($2::uuid[])`, id, ids); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE `+r.collections+` SET cover_video_id=NULL,updated_at=now() WHERE id=$1 AND cover_video_id=ANY($2::uuid[])`, id, ids); err != nil {
				return err
			}
		}
		return nil
	})
}

// Candidates 提供已加入和选片两个视图，保留失效成员便于移出。
func (r FilmCollectionStore) Candidates(ctx context.Context, id uuid.UUID, members bool, q, region, tag string, page, size int) (models.PageResult[models.FilmCandidate], error) {
	out := models.PageResult[models.FilmCandidate]{Page: page, PageSize: size, Items: []models.FilmCandidate{}}
	if r.kind == "movie" {
		return r.movieCandidates(ctx, id, members, q, tag, page, size)
	}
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
	if err := r.repo.pool.QueryRow(ctx, scope+"SELECT count(*)"+matches, args...).Scan(&out.TotalCount); err != nil {
		return out, err
	}
	rows, err := r.repo.pool.Query(ctx, scope+`SELECT id,title,code,actors,joined,status,coalesce(thumbnail_path,''),coalesce(cover,''),
 coalesce(duration_seconds,0),CASE WHEN height>=2160 THEN '4K' WHEN height>=1080 THEN '1080P' WHEN height>=720 THEN '720P' ELSE '' END`+matches+`
 ORDER BY created_at DESC,id LIMIT $6 OFFSET $7`, append(args, size, (page-1)*size)...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var v models.FilmCandidate
		var thumb, cover string
		if err = rows.Scan(&v.ID, &v.Title, &v.Code, &v.Actors, &v.Joined, &v.Status, &thumb, &cover, &v.Duration, &v.Quality); err != nil {
			return out, err
		}
		v.PosterURL = avPosterURL(v.ID, thumb, cover)
		out.Items = append(out.Items, v)
	}
	return out, rows.Err()
}
