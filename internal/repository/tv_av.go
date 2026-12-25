package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"video-server/internal/models"
	"video-server/internal/utils"
)

// 共享资料、观看进度、收藏均是可选项，不得因缺少其中任一项过滤掉可播放的视频。
const tvAVCards = `
WITH cards AS (
 SELECT v.id, v.created_at, v.title AS original_title,
   p.code AS profile_code, NULLIF(trim(p.content#>>'{fields,title}'),'') AS profile_title,
   COALESCE(NULLIF(trim(p.content->>'original_code'),''), NULLIF(trim(p.code),''), NULLIF(trim(v.metadata->>'code'),''), v.title,'') AS code,
   COALESCE(NULLIF(trim(p.content#>>'{fields,overview}'),''),NULLIF(trim(v.description),''),trim(v.metadata->>'overview'),'') AS overview,
   COALESCE(NULLIF(trim(p.content#>>'{fields,actors}'),''),
     (SELECT string_agg(a.name,'、' ORDER BY a.name) FROM video_actors va JOIN actors a ON a.id=va.actor_id WHERE va.video_id=v.id AND a.active),
     CASE WHEN jsonb_typeof(v.metadata->'actors')='string' THEN v.metadata->>'actors' END,'') AS actors,
   p.content#>>'{fields,tags}' AS tags,
   COALESCE(NULLIF(trim(p.content#>>'{fields,release_date}'),''),trim(v.metadata->>'release_date'),'') AS released,
   COALESCE(trim(v.thumbnail_path),'') AS thumb, COALESCE(p.content#>>'{fields,cover}','') AS cover,
   p.content->'artwork' AS artwork, COALESCE(v.metadata->>'poster_original_file_path','')<>'' AS has_original,
   COALESCE(v.metadata->>'site_category','')='western' OR COALESCE(p.code,'') LIKE 'STASHDB:%'
     OR COALESCE(p.code,'') LIKE 'TPDB:%' AS western,
   COALESCE(v.metadata->>'poster_variant','')='cropped' AS cropped,
   COALESCE(v.duration_seconds,0) AS duration,
   CASE WHEN v.height>=2160 THEN '4K' WHEN v.height>=1080 THEN '1080P' WHEN v.height>=720 THEN '720P' ELSE '' END AS quality,
   fav.video_id IS NOT NULL AS saved,
   CASE WHEN watched.updated_at > COALESCE(done.updated_at,'-infinity') AND watched.watch_seconds>0
       AND (COALESCE(v.duration_seconds,0)<=0 OR watched.watch_seconds<v.duration_seconds)
     THEN watched.watch_seconds ELSE 0 END AS seconds
 FROM videos v
 LEFT JOIN av_bindings b ON b.video_id=v.id
 LEFT JOIN av_profiles p ON p.id=b.profile_id
 LEFT JOIN user_video_actions fav ON fav.video_id=v.id AND fav.user_id=$1 AND fav.action_type='favorite'
 LEFT JOIN user_video_actions watched ON watched.video_id=v.id AND watched.user_id=$1 AND watched.action_type='view'
 LEFT JOIN user_video_actions done ON done.video_id=v.id AND done.user_id=$1 AND done.action_type='completed'
 WHERE v.type='av' AND v.status='ready'`

// 欧美发行的场景编号只参与搜索。旧资料可能只在原番号或视频元数据里保留该编号。
const tvAVMatches = `
), matches AS (
 SELECT *, CASE WHEN western OR code ~* '^(STASHDB|TPDB):' THEN
   COALESCE(CASE WHEN profile_title !~* '^(STASHDB|TPDB):' THEN profile_title END,
            CASE WHEN trim(original_title) !~* '^(STASHDB|TPDB):' THEN NULLIF(trim(original_title),'') END,
            '未知片名')
   ELSE code END AS display_title
 FROM cards
 WHERE ($2='' OR strpos(lower(concat_ws(' ',code,profile_code,profile_title,original_title,actors,overview,tags)),lower($2))>0)
   AND CASE $3 WHEN 'continue' THEN seconds>0 WHEN 'favorites' THEN saved ELSE true END
   AND CASE $4 WHEN '' THEN true WHEN 'no_poster' THEN thumb='' AND cover=''
       WHEN 'no_summary' THEN overview='' ELSE quality=$4 END
)
`

func (r *VideoRepository) TVAVCards(ctx context.Context, user uuid.UUID, f models.TVAVFilter, limit, offset int) ([]models.TvCatalogWallItemDto, int, error) {
	args := []any{user, strings.TrimSpace(f.Query), f.Tab, f.Filter}
	selection := tvAVCards
	if f.CollectionID != nil {
		selection += ` AND EXISTS (SELECT 1 FROM av_collection_videos m JOIN av_collections c ON c.id=m.collection_id
    WHERE c.active AND m.collection_id=$5 AND m.video_id=v.id)`
		args = append(args, *f.CollectionID)
	}
	selection += tvAVMatches
	var total int
	if err := r.pool.QueryRow(ctx, selection+"SELECT count(*) FROM matches", args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	direction := " DESC"
	if f.SortOrder == "asc" {
		direction = " ASC"
	}
	order := "created_at" + direction
	if f.SortBy == "release" {
		// 文本中的未知日期不做强制类型转换，避免一条脏数据导致整页无法加载。
		order = "CASE WHEN released ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$' THEN released END" + direction + " NULLS LAST,created_at DESC"
	}
	rows, err := r.pool.Query(ctx, selection+`SELECT id,display_title,actors,overview,thumb,cover,artwork,has_original,western,cropped,duration,quality,released,saved,seconds
 FROM matches ORDER BY `+order+fmt.Sprintf(",id LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2), append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	result := make([]models.TvCatalogWallItemDto, 0, limit)
	for rows.Next() {
		var item models.TvCatalogWallItemDto
		var id uuid.UUID
		var thumb, cover string
		var artwork []models.AVArtwork
		var opts tvAVCoverOptions
		var seconds int
		if err := rows.Scan(&id, &item.Title, &item.Actors, &item.Overview, &thumb, &cover, &artwork, &opts.hasOriginal, &opts.western, &opts.cropped, &item.Duration, &item.Quality, &item.ReleaseDate, &item.Favorited, &seconds); err != nil {
			return nil, 0, err
		}
		item.ID, item.VideoID, item.Type = id.String(), id.String(), "av"
		item.PosterURL, item.BackdropURL = tvAVCovers(id, thumb, cover, artwork, opts)
		if seconds > 0 {
			item.ProgressPercent = 1
			if item.Duration > 0 {
				item.ProgressPercent = max(1, seconds*100/item.Duration)
			}
		}
		result = append(result, item)
	}
	return result, total, rows.Err()
}

func avPosterURL(id uuid.UUID, thumb, cover string) string {
	if thumb != "" && !isCloudFrame(thumb) {
		return utils.VideoThumbnailURLForPath(id, thumb)
	}
	if art, err := uuid.Parse(cover); err == nil && art != uuid.Nil {
		return "/api/v1/videos/" + id.String() + "/av-images/" + art.String()
	}
	if thumb != "" {
		return utils.VideoThumbnailURLForPath(id, thumb)
	}
	return ""
}

type tvAVCoverOptions struct {
	hasOriginal, western, cropped bool
}

// 详细模式优先使用已配对的正面，海报模式使用完整封面。欧美单张横图不能按日式封套裁切。
func tvAVCovers(id uuid.UUID, thumb, cover string, artwork []models.AVArtwork, opts tvAVCoverOptions) (string, string) {
	poster := avPosterURL(id, thumb, cover)
	if thumb != "" && !isCloudFrame(thumb) {
		if opts.hasOriginal {
			original := utils.VideoThumbnailURLWithVariant(id, "original")
			if opts.western && opts.cropped {
				return original, original
			}
			return poster, original
		}
		return poster, ""
	}
	var main models.AVArtwork
	for _, a := range artwork {
		if a.ID.String() == cover && a.ID != uuid.Nil {
			main = a
			break
		}
	}
	western := opts.western || main.Site == "stashdb" || main.Site == "theporndb"
	switch main.Kind {
	case "cover":
		for _, a := range artwork {
			if a.Kind == "poster" && a.OriginalID == cover && a.ID != uuid.Nil {
				return avPosterURL(id, "", a.ID.String()), poster
			}
		}
		if western {
			return poster, poster
		}
		return poster + "?variant=" + models.AVPortraitVariant, poster
	case "poster":
		// 旧资料未记录配对。优先同站同高的横版，再选当前发行的其他横版。
		var wide models.AVArtwork
		matches := 0
		for _, a := range artwork {
			if a.Kind != "cover" || a.ID == uuid.Nil {
				continue
			}
			if main.OriginalID != "" {
				if main.OriginalID == a.ID.String() {
					return poster, avPosterURL(id, "", main.OriginalID)
				}
				continue
			}
			if a.Site == main.Site && a.Height == main.Height {
				matches++
				wide = a
			} else if wide.ID == uuid.Nil || matches == 0 && a.Site == main.Site {
				wide = a
			}
		}
		if wide.ID != uuid.Nil {
			url := avPosterURL(id, "", wide.ID.String())
			// 同源旧 2:3 裁图在 TV 重新取正面，保留资料页的主图选择。
			if !western && matches == 1 && main.Site != "" && main.Height > 0 && main.Width == main.Height*2/3 {
				poster = url + "?variant=" + models.AVPortraitVariant
			}
			return poster, url
		}
	}
	return poster, ""
}
