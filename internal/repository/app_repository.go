package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"video-server/internal/models"
	"video-server/internal/utils"
)

func (r *VideoRepository) GetVideoDetail(ctx context.Context, videoID, userID uuid.UUID) (models.VideoDetail, error) {
	var detail models.VideoDetail
	var imageCollectionID string
	err := r.pool.QueryRow(ctx, `
SELECT id, title, description, transcoded_path, thumbnail_path, duration_seconds, views_count, likes_count, favorites_count, metadata, COALESCE(image_collection_id::text, ''), EXISTS(SELECT 1 FROM video_cloud_sources WHERE video_id=videos.id AND NOT localized)
FROM videos
WHERE id=$1 AND status='ready'
`, videoID).Scan(
		&detail.ID,
		&detail.Title,
		&detail.Description,
		&detail.TranscodedPath,
		&detail.ThumbnailPath,
		&detail.Duration,
		&detail.ViewsCount,
		&detail.LikesCount,
		&detail.FavoritesCount,
		&detail.Metadata,
		&imageCollectionID, &detail.CloudOnly,
	)
	if err != nil {
		return models.VideoDetail{}, fmt.Errorf("get video detail: %w", err)
	}

	tagsRows, err := r.pool.Query(ctx, `SELECT tag FROM video_tags WHERE video_id=$1 ORDER BY tag`, videoID)
	if err != nil {
		return models.VideoDetail{}, fmt.Errorf("query tags: %w", err)
	}
	defer tagsRows.Close()
	tags := make([]string, 0)
	for tagsRows.Next() {
		var tag string
		if err := tagsRows.Scan(&tag); err != nil {
			return models.VideoDetail{}, fmt.Errorf("scan tag: %w", err)
		}
		tags = append(tags, tag)
	}
	detail.Tags = tags
	collections, err := r.ListVideoCollections(ctx, videoID)
	if err != nil {
		return models.VideoDetail{}, fmt.Errorf("query collections: %w", err)
	}
	detail.Collections = collections
	videoActors, err := r.ListVideoActors(ctx, videoID)
	if err != nil {
		return models.VideoDetail{}, fmt.Errorf("query actors: %w", err)
	}
	detail.Actors = make([]models.VideoActor, 0, len(videoActors))
	for _, actor := range videoActors {
		if actor.BindSource == "scrape_tmdb" {
			actor.Name, _ = utils.MovieActorName(actor.Name, actor.Aliases)
		}
		detail.Actors = append(detail.Actors, models.VideoActor{
			ID:        actor.ID,
			Name:      actor.Name,
			AvatarURL: actor.AvatarURL,
		})
	}
	if collectionID := parseNullableUUIDText(imageCollectionID); collectionID != nil {
		imageCollection, imageCollectionErr := r.GetAppVideoImageCollection(ctx, *collectionID)
		if imageCollectionErr != nil {
			if !errors.Is(imageCollectionErr, pgx.ErrNoRows) && !strings.Contains(strings.ToLower(imageCollectionErr.Error()), "no rows") {
				return models.VideoDetail{}, fmt.Errorf("query image collection: %w", imageCollectionErr)
			}
		} else {
			detail.ImageCollection = imageCollection
		}
	}
	subtitles, err := r.ListVideoSubtitles(ctx, videoID)
	if err != nil {
		return models.VideoDetail{}, fmt.Errorf("query subtitles: %w", err)
	}
	detail.SubtitleTracks = make([]models.SubtitleTrack, 0, len(subtitles))
	for _, subtitle := range subtitles {
		detail.SubtitleTracks = append(detail.SubtitleTracks, BuildAppSubtitleTrack(subtitle))
	}

	rows, err := r.pool.Query(ctx, `
SELECT action_type, watch_seconds
FROM user_video_actions
WHERE user_id=$1 AND video_id=$2 AND action_type IN ('like','favorite','dislike','view','completed')
`, userID, videoID)
	if err != nil {
		return models.VideoDetail{}, fmt.Errorf("query user states: %w", err)
	}
	defer rows.Close()

	state := models.VideoUserState{}
	for rows.Next() {
		var action string
		var watch int
		if err := rows.Scan(&action, &watch); err != nil {
			return models.VideoDetail{}, fmt.Errorf("scan user state: %w", err)
		}
		switch action {
		case "like":
			state.IsLiked = true
		case "favorite":
			state.IsFavorited = true
		case "dislike":
			state.IsDisliked = true
		case "view":
			state.WatchSeconds = watch
		case "completed":
			state.IsCompleted = true
		}
	}
	detail.UserState = state

	if len(detail.Metadata) == 0 {
		detail.Metadata = []byte(`{}`)
	}
	r.applyAVDetail(ctx, &detail)
	if strings.TrimSpace(detail.ThumbnailPath) != "" {
		detail.ThumbnailPath = utils.VideoThumbnailURLForPath(detail.ID, detail.ThumbnailPath)
	}
	return detail, nil
}

func (r *VideoRepository) UpsertViewHistory(ctx context.Context, userID, videoID uuid.UUID, watchSeconds int, completed bool) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var existed bool
	err = tx.QueryRow(ctx, `
SELECT EXISTS(
	SELECT 1 FROM user_video_actions
	WHERE user_id=$1 AND video_id=$2 AND action_type='view'
)`, userID, videoID).Scan(&existed)
	if err != nil {
		return fmt.Errorf("check existing view: %w", err)
	}

	_, err = tx.Exec(ctx, `
INSERT INTO user_video_actions(user_id, video_id, action_type, watch_seconds)
VALUES ($1,$2,'view',$3)
ON CONFLICT(user_id, video_id, action_type)
DO UPDATE SET watch_seconds=EXCLUDED.watch_seconds, updated_at=NOW()
`, userID, videoID, watchSeconds)
	if err != nil {
		return fmt.Errorf("upsert view history: %w", err)
	}

	if !existed {
		if _, err := tx.Exec(ctx, `UPDATE videos SET views_count = views_count + 1 WHERE id=$1`, videoID); err != nil {
			return fmt.Errorf("increment views_count: %w", err)
		}
	}

	if completed {
		if _, err := tx.Exec(ctx, `
INSERT INTO user_video_actions(user_id, video_id, action_type, watch_seconds)
VALUES ($1,$2,'completed',$3)
ON CONFLICT(user_id, video_id, action_type)
DO UPDATE SET watch_seconds=EXCLUDED.watch_seconds, updated_at=NOW()
`, userID, videoID, watchSeconds); err != nil {
			return fmt.Errorf("upsert completed: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit history tx: %w", err)
	}
	return nil
}

func (r *VideoRepository) ContinueWatching(ctx context.Context, userID uuid.UUID, limit, offset int) ([]models.HistoryItem, int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `
SELECT COUNT(*)
FROM user_video_actions a
JOIN videos v ON v.id = a.video_id
WHERE a.user_id=$1
  AND a.action_type='view'
  AND a.watch_seconds > 0
  AND v.status='ready'
  AND v.type <> 'drama' AND v.type <> 'episode'
`, userID).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count continue watching: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
SELECT v.id, v.title, v.type, v.thumbnail_path, v.duration_seconds, a.watch_seconds, a.updated_at
FROM user_video_actions a
JOIN videos v ON v.id = a.video_id
WHERE a.user_id=$1
  AND a.action_type='view'
  AND a.watch_seconds > 0
  AND v.status='ready'
  AND v.type <> 'drama' AND v.type <> 'episode'
ORDER BY a.updated_at DESC
LIMIT $2 OFFSET $3
`, userID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query continue watching: %w", err)
	}
	defer rows.Close()

	items := make([]models.HistoryItem, 0, limit)
	for rows.Next() {
		var item models.HistoryItem
		if err := rows.Scan(&item.VideoID, &item.Title, &item.Type, &item.ThumbnailPath, &item.Duration, &item.WatchSeconds, &item.LastWatchedAt); err != nil {
			return nil, 0, fmt.Errorf("scan continue item: %w", err)
		}
		if strings.TrimSpace(item.ThumbnailPath) != "" {
			item.ThumbnailPath = utils.VideoThumbnailURL(item.VideoID)
		}
		if item.Duration > 0 {
			item.Progress = float64(item.WatchSeconds) / float64(item.Duration)
			if item.Progress > 1 {
				item.Progress = 1
			}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate continue rows: %w", err)
	}
	return items, total, nil
}

func (r *VideoRepository) DeleteHistory(ctx context.Context, userID, videoID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `
DELETE FROM user_video_actions
WHERE user_id=$1 AND video_id=$2 AND action_type IN ('view','completed')
`, userID, videoID)
	if err != nil {
		return fmt.Errorf("delete history: %w", err)
	}
	return nil
}

func (r *VideoRepository) ToggleAction(ctx context.Context, userID, videoID uuid.UUID, action string) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var existed bool
	err = tx.QueryRow(ctx, `
SELECT EXISTS(
	SELECT 1 FROM user_video_actions
	WHERE user_id=$1 AND video_id=$2 AND action_type=$3
)`, userID, videoID, action).Scan(&existed)
	if err != nil {
		return false, fmt.Errorf("check action exists: %w", err)
	}

	if action == "dislike" {
		var removedLikes int64
		var removedFavorites int64
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM user_video_actions WHERE user_id=$1 AND video_id=$2 AND action_type='like'`, userID, videoID).Scan(&removedLikes); err != nil {
			return false, fmt.Errorf("count removed likes: %w", err)
		}
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM user_video_actions WHERE user_id=$1 AND video_id=$2 AND action_type='favorite'`, userID, videoID).Scan(&removedFavorites); err != nil {
			return false, fmt.Errorf("count removed favorites: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM user_video_actions WHERE user_id=$1 AND video_id=$2 AND action_type IN ('like','favorite')`, userID, videoID); err != nil {
			return false, fmt.Errorf("delete opposite actions: %w", err)
		}
		if removedLikes > 0 {
			if _, err := tx.Exec(ctx, `UPDATE videos SET likes_count = GREATEST(likes_count - $2, 0) WHERE id=$1`, videoID, removedLikes); err != nil {
				return false, fmt.Errorf("decrement likes_count by opposite delete: %w", err)
			}
		}
		if removedFavorites > 0 {
			if _, err := tx.Exec(ctx, `UPDATE videos SET favorites_count = GREATEST(favorites_count - $2, 0) WHERE id=$1`, videoID, removedFavorites); err != nil {
				return false, fmt.Errorf("decrement favorites_count by opposite delete: %w", err)
			}
		}
	}

	if existed {
		if _, err := tx.Exec(ctx, `DELETE FROM user_video_actions WHERE user_id=$1 AND video_id=$2 AND action_type=$3`, userID, videoID, action); err != nil {
			return false, fmt.Errorf("delete action: %w", err)
		}
		if action == "like" {
			_, err = tx.Exec(ctx, `UPDATE videos SET likes_count = GREATEST(likes_count - 1, 0) WHERE id=$1`, videoID)
		} else if action == "favorite" {
			_, err = tx.Exec(ctx, `UPDATE videos SET favorites_count = GREATEST(favorites_count - 1, 0) WHERE id=$1`, videoID)
		}
		if err != nil {
			return false, fmt.Errorf("decrement counters: %w", err)
		}
	} else {
		if _, err := tx.Exec(ctx, `
INSERT INTO user_video_actions(user_id, video_id, action_type, watch_seconds)
VALUES ($1,$2,$3,0)
ON CONFLICT(user_id, video_id, action_type)
DO UPDATE SET updated_at=NOW()
`, userID, videoID, action); err != nil {
			return false, fmt.Errorf("insert action: %w", err)
		}
		if action == "like" {
			_, err = tx.Exec(ctx, `UPDATE videos SET likes_count = likes_count + 1 WHERE id=$1`, videoID)
		} else if action == "favorite" {
			_, err = tx.Exec(ctx, `UPDATE videos SET favorites_count = favorites_count + 1 WHERE id=$1`, videoID)
		}
		if err != nil {
			return false, fmt.Errorf("increment counters: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit toggle tx: %w", err)
	}
	return !existed, nil
}

func (r *VideoRepository) SearchVideos(ctx context.Context, q, typ string, collectionID *uuid.UUID, limit, offset int) ([]models.VideoListItem, int, error) {
	return r.SearchVideosOrdered(ctx, q, typ, "v.created_at DESC", collectionID, limit, offset)
}

const searchVideosCountSQL = `
SELECT COUNT(*)
FROM videos v
WHERE v.status='ready'
  AND v.type <> 'drama' AND v.type <> 'episode'
  AND ($1 = 'all' OR v.type = $1)
  AND (
    LOWER(v.title) LIKE $2 OR
    LOWER(COALESCE(v.description,'')) LIKE $2 OR
    EXISTS (SELECT 1 FROM video_tags vt WHERE vt.video_id = v.id AND LOWER(COALESCE(vt.tag,'')) LIKE $2)
  )`

func searchVideosSelectSQL(orderClause string) string {
	return `
SELECT v.id, v.title, v.type, v.thumbnail_path, v.transcoded_path, v.duration_seconds, v.created_at, COALESCE(v.metadata, '{}'::jsonb)
FROM videos v
WHERE v.status='ready'
  AND v.type <> 'drama' AND v.type <> 'episode'
  AND ($1 = 'all' OR v.type = $1)
  AND (
    LOWER(v.title) LIKE $2 OR
    LOWER(COALESCE(v.description,'')) LIKE $2 OR
    EXISTS (SELECT 1 FROM video_tags vt WHERE vt.video_id = v.id AND LOWER(COALESCE(vt.tag,'')) LIKE $2)
  )
ORDER BY ` + orderClause + `
LIMIT $3 OFFSET $4`
}

func (r *VideoRepository) SearchVideosOrdered(ctx context.Context, q, typ string, orderClause string, collectionID *uuid.UUID, limit, offset int) ([]models.VideoListItem, int, error) {
	// 合集维度：collection_id 非空时走合集专属查询，与 DiscoverShortVideos(mode=collection)
	// 共享同一份过滤/排序构造（见 ADR-0016），忽略关键词与排序覆盖，避免两段 SQL 漂移。
	if collectionID != nil && *collectionID != uuid.Nil {
		return r.queryShortVideosByCollection(ctx, collectionID, limit, offset)
	}

	keyword := "%" + strings.ToLower(strings.TrimSpace(q)) + "%"
	if keyword == "%%" {
		keyword = "%"
	}
	if strings.TrimSpace(orderClause) == "" {
		orderClause = "v.created_at DESC"
	}

	var total int
	if err := r.pool.QueryRow(ctx, searchVideosCountSQL, typ, keyword).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count search videos: %w", err)
	}

	rows, err := r.pool.Query(ctx, searchVideosSelectSQL(orderClause), typ, keyword, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query search videos: %w", err)
	}
	defer rows.Close()

	items := make([]models.VideoListItem, 0, limit)
	for rows.Next() {
		var item models.VideoListItem
		var rawMetadata []byte
		if err := rows.Scan(&item.ID, &item.Title, &item.Type, &item.ThumbnailPath, &item.TranscodedPath, &item.Duration, &item.CreatedAt, &rawMetadata); err != nil {
			return nil, 0, fmt.Errorf("scan search item: %w", err)
		}
		finalizeVideoListItem(&item, rawMetadata)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := r.attachCollectionsToVideoListItems(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// shortVideosByCollectionColumns matches the select list used by the keyword search
// path so collection-scoped results expose the same fields.
const shortVideosByCollectionSelectColumns = `v.id, v.title, v.type, v.thumbnail_path, v.transcoded_path, v.duration_seconds, v.created_at, COALESCE(v.metadata, '{}'::jsonb)`

// queryShortVideosByCollection is the single source of truth for listing ready short
// videos that belong to a given collection, ordered by created_at DESC. Both the
// DiscoverShortVideos(mode=collection) data source and the SearchVideos(collectionID)
// TV remote resume path funnel through here so the two cannot drift apart. See
// ADR-0016.
func (r *VideoRepository) queryShortVideosByCollection(ctx context.Context, collectionID *uuid.UUID, limit, offset int) ([]models.VideoListItem, int, error) {
	if collectionID == nil || *collectionID == uuid.Nil {
		return nil, 0, fmt.Errorf("collection_id is required")
	}
	id := *collectionID

	var total int
	if err := r.pool.QueryRow(ctx, `
SELECT COUNT(*)
FROM videos v
JOIN video_collections vc ON vc.video_id = v.id
WHERE v.status='ready'
  AND v.type='short'
  AND vc.collection_id = $1
`, id).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count short discover by collection: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
SELECT `+shortVideosByCollectionSelectColumns+`
FROM videos v
JOIN video_collections vc ON vc.video_id = v.id
WHERE v.status='ready'
  AND v.type='short'
  AND vc.collection_id = $1
ORDER BY v.created_at DESC
LIMIT $2 OFFSET $3
`, id, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query short discover by collection: %w", err)
	}
	defer rows.Close()

	items := make([]models.VideoListItem, 0, limit)
	for rows.Next() {
		var item models.VideoListItem
		var rawMetadata []byte
		if err := rows.Scan(&item.ID, &item.Title, &item.Type, &item.ThumbnailPath, &item.TranscodedPath, &item.Duration, &item.CreatedAt, &rawMetadata); err != nil {
			return nil, 0, fmt.Errorf("scan short discover item: %w", err)
		}
		finalizeVideoListItem(&item, rawMetadata)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := r.attachCollectionsToVideoListItems(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *VideoRepository) DiscoverShortVideos(
	ctx context.Context,
	mode string,
	tag string,
	collectionID *uuid.UUID,
	limit,
	offset int,
) ([]models.VideoListItem, int, error) {
	var (
		total int
		rows  pgx.Rows
		err   error
	)

	switch mode {
	case "tag":
		if tag == "" {
			return nil, 0, fmt.Errorf("tag is required")
		}
		if err := r.pool.QueryRow(ctx, `
SELECT COUNT(*)
FROM videos v
JOIN video_tags vt ON vt.video_id = v.id
WHERE v.status='ready'
  AND v.type='short'
  AND vt.tag = $1
`, tag).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("count short discover by tag: %w", err)
		}
		rows, err = r.pool.Query(ctx, `
SELECT v.id, v.title, v.type, v.thumbnail_path, v.transcoded_path, v.duration_seconds, v.created_at, COALESCE(v.metadata, '{}'::jsonb)
FROM videos v
JOIN video_tags vt ON vt.video_id = v.id
WHERE v.status='ready'
  AND v.type='short'
  AND vt.tag = $1
ORDER BY v.created_at DESC
LIMIT $2 OFFSET $3
`, tag, limit, offset)
		if err != nil {
			return nil, 0, fmt.Errorf("query short discover by tag: %w", err)
		}
	case "collection":
		// 复用合集专属查询，避免与 SearchVideos(collectionID) / TV 投屏补页路径的 SQL 漂移（见 ADR-0016）。
		return r.queryShortVideosByCollection(ctx, collectionID, limit, offset)
	default:
		return nil, 0, fmt.Errorf("invalid mode: %s", mode)
	}
	defer rows.Close()

	items := make([]models.VideoListItem, 0, limit)
	for rows.Next() {
		var item models.VideoListItem
		var rawMetadata []byte
		if err := rows.Scan(&item.ID, &item.Title, &item.Type, &item.ThumbnailPath, &item.TranscodedPath, &item.Duration, &item.CreatedAt, &rawMetadata); err != nil {
			return nil, 0, fmt.Errorf("scan short discover item: %w", err)
		}
		finalizeVideoListItem(&item, rawMetadata)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := r.attachCollectionsToVideoListItems(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *VideoRepository) GetUploadedVideos(ctx context.Context, userID uuid.UUID, limit, offset int) ([]models.VideoListItem, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM videos WHERE user_id=$1 AND status<>'pending_delete' AND status<>'cloud_pending' AND type<>'drama' AND type<>'episode'`, userID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count uploaded videos: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
SELECT id, title, type, thumbnail_path, transcoded_path, duration_seconds, created_at, COALESCE(metadata, '{}'::jsonb)
FROM videos
WHERE user_id=$1 AND status<>'pending_delete' AND status<>'cloud_pending' AND type<>'drama' AND type<>'episode'
ORDER BY created_at DESC
LIMIT $2 OFFSET $3
`, userID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query uploaded videos: %w", err)
	}
	defer rows.Close()

	items := make([]models.VideoListItem, 0, limit)
	for rows.Next() {
		var item models.VideoListItem
		var rawMetadata []byte
		if err := rows.Scan(&item.ID, &item.Title, &item.Type, &item.ThumbnailPath, &item.TranscodedPath, &item.Duration, &item.CreatedAt, &rawMetadata); err != nil {
			return nil, 0, fmt.Errorf("scan uploaded item: %w", err)
		}
		finalizeVideoListItem(&item, rawMetadata)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := r.attachCollectionsToVideoListItems(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *VideoRepository) GetActionVideos(ctx context.Context, userID uuid.UUID, action string, limit, offset int) ([]models.VideoListItem, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `
SELECT COUNT(*)
FROM user_video_actions a
JOIN videos v ON v.id = a.video_id
WHERE a.user_id=$1 AND a.action_type=$2 AND v.status='ready'
  AND v.type <> 'drama' AND v.type <> 'episode'
`, userID, action).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count action videos: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
SELECT v.id, v.title, v.type, v.thumbnail_path, v.transcoded_path, v.duration_seconds, a.updated_at, COALESCE(v.metadata, '{}'::jsonb)
FROM user_video_actions a
JOIN videos v ON v.id = a.video_id
WHERE a.user_id=$1 AND a.action_type=$2 AND v.status='ready'
  AND v.type <> 'drama' AND v.type <> 'episode'
ORDER BY a.updated_at DESC
LIMIT $3 OFFSET $4
`, userID, action, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query action videos: %w", err)
	}
	defer rows.Close()

	items := make([]models.VideoListItem, 0, limit)
	for rows.Next() {
		var item models.VideoListItem
		var rawMetadata []byte
		if err := rows.Scan(&item.ID, &item.Title, &item.Type, &item.ThumbnailPath, &item.TranscodedPath, &item.Duration, &item.CreatedAt, &rawMetadata); err != nil {
			return nil, 0, fmt.Errorf("scan action item: %w", err)
		}
		finalizeVideoListItem(&item, rawMetadata)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := r.attachCollectionsToVideoListItems(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *VideoRepository) attachCollectionsToVideoListItems(ctx context.Context, items []models.VideoListItem) error {
	if len(items) == 0 {
		return nil
	}
	videoIDs := make([]uuid.UUID, 0, len(items))
	for _, item := range items {
		videoIDs = append(videoIDs, item.ID)
	}
	collectionMap, err := r.ListCollectionsByVideoIDs(ctx, videoIDs)
	if err != nil {
		return fmt.Errorf("load list collections: %w", err)
	}
	for i := range items {
		items[i].Collections = collectionMap[items[i].ID]
	}
	return nil
}

func finalizeVideoListItem(item *models.VideoListItem, rawMetadata []byte) {
	if strings.TrimSpace(item.ThumbnailPath) != "" {
		item.ThumbnailPath = utils.VideoThumbnailURLForPath(item.ID, item.ThumbnailPath)
	}
	item.Metadata = normalizeVideoListItemMetadata(rawMetadata)
}

func normalizeVideoListItemMetadata(raw []byte) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return json.RawMessage(`{}`)
	}
	return append(json.RawMessage(nil), trimmed...)
}

func (r *VideoRepository) UpdateUserProfile(ctx context.Context, userID uuid.UUID, oldPassword, newEmail, newPassword string) error {
	user, err := r.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)); err != nil {
		return fmt.Errorf("invalid old password")
	}

	nextEmail := strings.ToLower(strings.TrimSpace(user.Email))
	if strings.TrimSpace(newEmail) != "" {
		nextEmail = strings.ToLower(strings.TrimSpace(newEmail))
	}
	nextHash := user.PasswordHash
	if strings.TrimSpace(newPassword) != "" {
		if len(newPassword) < 6 {
			return fmt.Errorf("new password length must be >= 6")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("hash new password: %w", err)
		}
		nextHash = string(hash)
	}

	_, err = r.pool.Exec(ctx, `
UPDATE users
SET email=$2, password_hash=$3, updated_at=NOW()
WHERE id=$1
`, userID, nextEmail, nextHash)
	if err != nil {
		return fmt.Errorf("update user profile: %w", err)
	}
	return nil
}
