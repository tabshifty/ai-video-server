package repository

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"video-server/internal/models"
	"video-server/internal/utils"
)

// 选片只列电影，成员页保留不可播放的条目，便于管理员移出。
func (r FilmCollectionStore) movieCandidates(ctx context.Context, id uuid.UUID, members bool, q, tag string, page, size int) (models.PageResult[models.FilmCandidate], error) {
	out := models.PageResult[models.FilmCandidate]{Page: page, PageSize: size, Items: []models.FilmCandidate{}}
	const scope = ` WITH candidates AS (
 SELECT v.id,coalesce(nullif(trim(v.title),''),'未命名电影') title,v.created_at,v.status,v.duration_seconds,v.height,v.thumbnail_path,
 coalesce(v.metadata->>'release_date','') released,
 coalesce((SELECT string_agg(a.name,'、' ORDER BY a.name) FROM video_actors va JOIN actors a ON a.id=va.actor_id WHERE va.video_id=v.id AND a.active),
 CASE WHEN jsonb_typeof(v.metadata->'actors')='string' THEN v.metadata->>'actors' END,'') actors,
 m.video_id IS NOT NULL AS joined
 FROM videos v LEFT JOIN movie_collection_videos m ON m.video_id=v.id AND m.collection_id=$1
 WHERE v.type='movie' AND (NOT $2 OR m.video_id IS NOT NULL)
 AND ($4='' OR EXISTS(SELECT 1 FROM video_tags t WHERE t.video_id=v.id AND strpos(lower(t.tag),lower($4))>0))
 UNION ALL
 SELECT m.video_id,'已改为其他类型',NULL,'unavailable',NULL,NULL,NULL,'','',true
 FROM movie_collection_videos m JOIN videos v ON v.id=m.video_id
 WHERE $2 AND $4='' AND m.collection_id=$1 AND v.type<>'movie'
 ) `
	const matches = ` FROM candidates WHERE ($3='' OR strpos(lower(concat_ws(' ',title,actors,released)),lower($3))>0)`
	args := []any{id, members, q, tag}
	if err := r.repo.pool.QueryRow(ctx, scope+"SELECT count(*)"+matches, args...).Scan(&out.TotalCount); err != nil {
		return out, err
	}
	rows, err := r.repo.pool.Query(ctx, scope+`SELECT id,title,released,actors,joined,status,coalesce(trim(thumbnail_path),''),
 coalesce(duration_seconds,0),CASE WHEN height>=2160 THEN '4K' WHEN height>=1080 THEN '1080P' WHEN height>=720 THEN '720P' ELSE '' END`+matches+`
 ORDER BY created_at DESC NULLS LAST,id LIMIT $5 OFFSET $6`, append(args, size, (page-1)*size)...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var item models.FilmCandidate
		var thumb string
		if err = rows.Scan(&item.ID, &item.Title, &item.ReleaseDate, &item.Actors, &item.Joined, &item.Status, &thumb, &item.Duration, &item.Quality); err != nil {
			return out, err
		}
		if thumb != "" {
			item.PosterURL = utils.VideoThumbnailURLForPath(item.ID, thumb)
		}
		out.Items = append(out.Items, item)
	}
	return out, rows.Err()
}

// TVMovieMembers 每次翻页都按合集、启用状态和影片类型限定范围。
func (r *VideoRepository) TVMovieMembers(ctx context.Context, id uuid.UUID, sortBy, sortOrder string, page, size int) (models.PageResult[models.TvCatalogWallItemDto], error) {
	out := models.PageResult[models.TvCatalogWallItemDto]{Page: page, PageSize: size, Items: []models.TvCatalogWallItemDto{}}
	const scope = ` FROM movie_collections c JOIN movie_collection_videos m ON m.collection_id=c.id
 JOIN videos v ON v.id=m.video_id
 WHERE c.id=$1 AND c.active AND v.type='movie' AND v.status='ready'`
	if err := r.pool.QueryRow(ctx, "SELECT count(*)"+scope, id).Scan(&out.TotalCount); err != nil {
		return out, err
	}
	direction := " DESC"
	if strings.EqualFold(strings.TrimSpace(sortOrder), "asc") {
		direction = " ASC"
	}
	order := "v.created_at" + direction
	if strings.EqualFold(strings.TrimSpace(sortBy), "release") {
		// 只按 ISO 日期排序，缺失或未知日期放在末尾。
		order = `CASE WHEN v.metadata->>'release_date' ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$' THEN v.metadata->>'release_date' END` + direction + " NULLS LAST,v.created_at DESC"
	}
	rows, err := r.pool.Query(ctx, `SELECT v.id,coalesce(nullif(trim(v.title),''),'未命名电影'),coalesce(trim(v.thumbnail_path),'')`+scope+
		" ORDER BY "+order+",v.id LIMIT $2 OFFSET $3", id, size, (page-1)*size)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var vid uuid.UUID
		var title, thumb string
		if err := rows.Scan(&vid, &title, &thumb); err != nil {
			return out, err
		}
		item := models.TvCatalogWallItemDto{ID: vid.String(), Type: "movie", Title: title}
		if thumb != "" {
			item.PosterURL = utils.VideoThumbnailURLForPath(vid, thumb)
			item.BackdropURL = item.PosterURL
		}
		out.Items = append(out.Items, item)
	}
	return out, rows.Err()
}
