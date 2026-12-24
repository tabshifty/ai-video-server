package repository

import (
	"context"
	"math/rand/v2"

	"github.com/google/uuid"

	"video-server/internal/models"
	"video-server/internal/utils"
)

// 只抽取编号，候选重叠时在配额分配阶段去重。每组最多返回一页，避免把全库资料读入服务。
const smartShortCandidates = `
WITH eligible AS MATERIALIZED (
    SELECT v.id, v.created_at, h.updated_at AS watched
    FROM videos v
    LEFT JOIN user_video_actions h ON h.video_id=v.id AND h.user_id=$1 AND h.action_type='view'
    WHERE v.type='short' AND v.status='ready' AND NOT (v.id=ANY($2::uuid[]))
      AND NOT EXISTS (SELECT 1 FROM user_video_actions d
                      WHERE d.user_id=$1 AND d.video_id=v.id AND d.action_type='dislike')
), interests AS MATERIALIZED (
    SELECT t.tag
    FROM user_video_actions a
    JOIN videos v ON v.id=a.video_id AND v.type='short' AND v.status='ready'
    JOIN video_tags t ON t.video_id=a.video_id
    WHERE a.user_id=$1 AND a.action_type IN ('like','favorite','completed')
      AND a.updated_at >= now()-interval '30 days'
      AND NOT EXISTS (SELECT 1 FROM user_video_actions d
                      WHERE d.user_id=$1 AND d.video_id=a.video_id AND d.action_type='dislike')
    GROUP BY t.tag
    ORDER BY sum(CASE a.action_type WHEN 'favorite' THEN 3 WHEN 'like' THEN 2 ELSE 1 END) DESC, t.tag
    LIMIT 20
), matches AS MATERIALIZED (
    -- 先集中匹配标签，避免 PostgreSQL 对每个未看候选重复计算账号兴趣。
    SELECT DISTINCT t.video_id FROM video_tags t JOIN interests i USING(tag)
)
(SELECT 'interest', id FROM eligible e JOIN matches m ON m.video_id=e.id
 WHERE watched IS NULL ORDER BY random() LIMIT $3)
UNION ALL
(SELECT 'fresh', id FROM eligible WHERE watched IS NULL AND created_at >= now()-interval '7 days'
 ORDER BY random() LIMIT $3)
UNION ALL
(SELECT 'unseen', id FROM eligible WHERE watched IS NULL ORDER BY random() LIMIT $3)
UNION ALL
(SELECT 'old', id FROM eligible WHERE watched < now()-interval '7 days' ORDER BY random() LIMIT $3)
UNION ALL
(SELECT 'recent', id FROM eligible WHERE watched >= now()-interval '7 days' ORDER BY watched, id LIMIT $3)`

const randomShortCandidates = `
SELECT 'unseen', v.id FROM videos v
WHERE v.type='short' AND v.status='ready' AND NOT (v.id=ANY($2::uuid[]))
  AND NOT EXISTS (SELECT 1 FROM user_video_actions d
                  WHERE d.user_id=$1 AND d.video_id=v.id AND d.action_type='dislike')
ORDER BY random() LIMIT $3`

// ShortFeed 只供已登录的新版短视频流使用。排除列表按播放队列从旧到新排列。
func (r *VideoRepository) ShortFeed(ctx context.Context, user uuid.UUID, smart bool, limit int, exclude []uuid.UUID) ([]models.RecommendedVideo, error) {
	if limit <= 0 {
		return []models.RecommendedVideo{}, nil
	}
	ids, err := r.shortFeedCandidates(ctx, user, smart, limit, exclude)
	if err != nil {
		return nil, err
	}
	// 窗口外没有可选项时才复用窗口内的内容。回退同样需要校验可见性与点踩。
	exhausted := len(ids) == 0 && len(exclude) > 0
	if exhausted {
		ids = exclude
	}
	if len(ids) == 0 {
		return []models.RecommendedVideo{}, nil
	}
	items, err := r.shortFeedVideos(ctx, user, ids, limit, exhausted, smart)
	if err != nil {
		return nil, err
	}
	var tail models.RecommendedVideo
	if len(exclude) > 0 {
		tail.ID = exclude[len(exclude)-1]
	}
	videoIDs := make([]uuid.UUID, 0, len(items)+1)
	for _, item := range items {
		videoIDs = append(videoIDs, item.ID)
	}
	if smart && tail.ID != uuid.Nil {
		videoIDs = append(videoIDs, tail.ID)
	}
	collections, err := r.ListCollectionsByVideoIDs(ctx, videoIDs)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Collections = collections[items[i].ID]
	}
	if smart {
		tail.Collections = collections[tail.ID]
		spreadShortCollections(items, tail)
	} else if len(items) > 1 && items[0].ID == tail.ID {
		items[0], items[1] = items[1], items[0]
	}
	return items, nil
}

func (r *VideoRepository) shortFeedCandidates(ctx context.Context, user uuid.UUID, smart bool, limit int, exclude []uuid.UUID) ([]uuid.UUID, error) {
	if exclude == nil {
		exclude = []uuid.UUID{}
	}
	query := randomShortCandidates
	if smart {
		query = smartShortCandidates
	}
	rows, err := r.pool.Query(ctx, query, user, exclude, limit)
	if err != nil {
		return nil, err
	}
	groups := make(map[string][]uuid.UUID)
	for rows.Next() {
		var kind string
		var id uuid.UUID
		if err := rows.Scan(&kind, &id); err != nil {
			rows.Close()
			return nil, err
		}
		groups[kind] = append(groups[kind], id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if smart {
		return mixShortFeed(groups, limit), nil
	}
	return groups["unseen"], nil
}

func (r *VideoRepository) shortFeedVideos(ctx context.Context, user uuid.UUID, ids []uuid.UUID, limit int, exhausted, smart bool) ([]models.RecommendedVideo, error) {
	// 两端都在队尾剩五条时预取，复用队列时把这几条留到最后。
	rows, err := r.pool.Query(ctx, `
SELECT v.id, COALESCE(v.title,''), v.type, COALESCE(v.thumbnail_path,''), COALESCE(v.transcoded_path,''), COALESCE(v.duration_seconds,0)
FROM unnest($1::uuid[]) WITH ORDINALITY AS pick(id,pos)
JOIN videos v ON v.id=pick.id
LEFT JOIN user_video_actions h ON $3 AND $4 AND h.user_id=$2 AND h.video_id=v.id AND h.action_type='view'
WHERE v.type='short' AND v.status='ready' AND NOT EXISTS (
    SELECT 1 FROM user_video_actions d WHERE d.user_id=$2 AND d.video_id=v.id AND d.action_type='dislike'
)
ORDER BY CASE WHEN $3 AND $4 THEN pick.pos > cardinality($1::uuid[])-5 END,
         h.updated_at NULLS FIRST, CASE WHEN $3 AND NOT $4 THEN random() END, pick.pos
LIMIT $5`, ids, user, exhausted, smart, limit)
	if err != nil {
		return nil, err
	}
	out := make([]models.RecommendedVideo, 0, limit)
	for rows.Next() {
		var v models.RecommendedVideo
		if err := rows.Scan(&v.ID, &v.Title, &v.Type, &v.ThumbnailPath, &v.TranscodedPath, &v.Duration); err != nil {
			rows.Close()
			return nil, err
		}
		if v.ThumbnailPath != "" {
			v.ThumbnailPath = utils.VideoThumbnailURLForPath(v.ID, v.ThumbnailPath)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func mixShortFeed(groups map[string][]uuid.UUID, limit int) []uuid.UUID {
	picked := make([]uuid.UUID, 0, limit)
	seen := make(map[uuid.UUID]bool, limit)
	take := func(kind string, n int) {
		for _, id := range groups[kind] {
			if len(picked) == limit || n == 0 {
				break
			}
			if !seen[id] {
				picked = append(picked, id)
				seen[id] = true
				n--
			}
		}
	}
	// 先给较小的候选集留位。兴趣与新片都可能属于未看，重复的名额由其他未看补上。
	take("interest", limit/5)
	take("fresh", limit/5)
	take("old", limit/10)
	for _, kind := range []string{"unseen", "fresh", "interest", "old"} {
		take(kind, limit)
	}
	rand.Shuffle(len(picked), func(i, j int) { picked[i], picked[j] = picked[j], picked[i] })
	take("recent", limit)
	return picked
}

// 有多种选择时优先消耗余量较大的合集，避免最后只剩同一个合集。
func spreadShortCollections(items []models.RecommendedVideo, prev models.RecommendedVideo) {
	remaining := make(map[uuid.UUID]int)
	for _, v := range items {
		for _, c := range v.Collections {
			remaining[c.ID]++
		}
	}
	for i := range items {
		blocked := make(map[uuid.UUID]bool, len(prev.Collections))
		for _, c := range prev.Collections {
			blocked[c.ID] = true
		}
		best, score := i, -1
		for j := i; j < len(items); j++ {
			v := items[j]
			if v.ID == prev.ID {
				continue
			}
			priority := 0
			for _, c := range v.Collections {
				if blocked[c.ID] {
					priority = -1
					break
				}
				// 只有同合集还需出现多次时才优先打散，其他条目保留抽取次序。
				priority = max(priority, remaining[c.ID]-1)
			}
			if priority > score {
				best, score = j, priority
			}
		}
		if score < 0 && items[i].ID == prev.ID && i+1 < len(items) {
			best = i + 1
		}
		items[i], items[best] = items[best], items[i]
		prev = items[i]
		for _, c := range prev.Collections {
			remaining[c.ID]--
		}
	}
}
