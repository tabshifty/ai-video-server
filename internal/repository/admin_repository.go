package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
)

type AdminVideoTagsMode string

const (
	AdminVideoTagsModeReplace AdminVideoTagsMode = "replace"
	AdminVideoTagsModeAppend  AdminVideoTagsMode = "append"
	AdminVideoTagsModeRemove  AdminVideoTagsMode = "remove"
)

var ErrAdminVideoTagsModeInvalid = errors.New("invalid admin video tags mode")
var ErrPendingDeleteOnlyForShort = errors.New("pending delete only supports short videos")
var ErrPendingDeleteRequiresReady = errors.New("pending delete requires ready short video")
var ErrPendingDeleteNotPending = errors.New("short video is not pending delete")
var ErrAdminPendingDeleteStatusEdit = errors.New("pending delete status cannot be edited manually")
var ErrDramaTypeImmutable = errors.New("drama episode type cannot be changed")

func (r *VideoRepository) CountVideosByType(ctx context.Context) (shorts, movies, avs int64, err error) {
	err = r.pool.QueryRow(ctx, `
SELECT
  COUNT(*) FILTER (WHERE type='short') AS shorts,
  COUNT(*) FILTER (WHERE type='movie') AS movies,
  COUNT(*) FILTER (WHERE type='av') AS avs
FROM videos
`).Scan(&shorts, &movies, &avs)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("count videos by type: %w", err)
	}
	return shorts, movies, avs, nil
}

func (r *VideoRepository) CountUsers(ctx context.Context) (int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&total); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return total, nil
}

func (r *VideoRepository) CountTodayUploads(ctx context.Context) (int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx, `
SELECT COUNT(*)
FROM videos
WHERE created_at >= date_trunc('day', NOW())
`).Scan(&total); err != nil {
		return 0, fmt.Errorf("count today uploads: %w", err)
	}
	return total, nil
}

func (r *VideoRepository) WeeklyUploadTrend(ctx context.Context) ([]models.DailyUploads, error) {
	rows, err := r.pool.Query(ctx, `
SELECT to_char(day, 'YYYY-MM-DD') AS day, COALESCE(v.cnt, 0) AS cnt
FROM generate_series(current_date - interval '6 day', current_date, interval '1 day') day
LEFT JOIN (
  SELECT date_trunc('day', created_at)::date AS d, COUNT(*) AS cnt
  FROM videos
  GROUP BY d
) v ON v.d = day::date
ORDER BY day ASC
`)
	if err != nil {
		return nil, fmt.Errorf("weekly upload trend: %w", err)
	}
	defer rows.Close()

	out := make([]models.DailyUploads, 0, 7)
	for rows.Next() {
		var item models.DailyUploads
		if err := rows.Scan(&item.Day, &item.Count); err != nil {
			return nil, fmt.Errorf("scan weekly trend: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func adminVideoOrderClause(sortBy, sortOrder string) string {
	if sortBy == "storage" && sortOrder == "desc" {
		// 仅以已记录的主文件大小排序，缺失值留待按需探测，不能用上传源大小估算。
		return `CASE WHEN v.status='ready' AND v.duration_seconds >= 1800 THEN
            CASE WHEN v.transcoded_file_size >= 1073741824 AND v.transcoded_file_size >= v.duration_seconds::bigint * 500000 THEN 0 ELSE 1 END
            ELSE 2 END, v.transcoded_file_size DESC NULLS LAST, v.id ASC`
	}
	if strings.TrimSpace(strings.ToLower(sortBy)) == "duration" {
		switch strings.TrimSpace(strings.ToLower(sortOrder)) {
		case "asc":
			return "NULLIF(v.duration_seconds, 0) ASC NULLS LAST, v.created_at DESC, v.id ASC"
		case "desc":
			return "NULLIF(v.duration_seconds, 0) DESC NULLS LAST, v.created_at DESC, v.id ASC"
		}
	}
	return "v.created_at DESC"
}

func adminVideoWhereClause(f models.AdminVideoFilter) (string, []any) {
	// 短剧集只在短剧管理页维护，不混入视频列表。
	where := []string{"v.type <> 'drama' AND v.type <> 'episode'"}
	args := make([]any, 0, 10)
	next := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if t := strings.TrimSpace(strings.ToLower(f.Type)); t != "" {
		where = append(where, "v.type = "+next(t))
	}
	if s := strings.TrimSpace(strings.ToLower(f.Status)); s != "" {
		where = append(where, "v.status = "+next(s))
	}
	if q := strings.TrimSpace(strings.ToLower(f.Keyword)); q != "" {
		like := "%" + q + "%"
		p := next(like)
		where = append(where, "(LOWER(v.title) LIKE "+p+" OR LOWER(COALESCE(v.description,'')) LIKE "+p+" OR EXISTS (SELECT 1 FROM video_tags vt WHERE vt.video_id=v.id AND LOWER(vt.tag) LIKE "+p+"))")
	}
	if u := strings.TrimSpace(strings.ToLower(f.User)); u != "" {
		p := next("%" + u + "%")
		where = append(where, "(LOWER(COALESCE(us.username,'')) LIKE "+p+" OR LOWER(COALESCE(us.email,'')) LIKE "+p+")")
	}
	if tag := strings.TrimSpace(strings.ToLower(f.Tag)); tag != "" {
		p := next("%" + tag + "%")
		where = append(where, "EXISTS (SELECT 1 FROM video_tags vt WHERE vt.video_id=v.id AND LOWER(vt.tag) LIKE "+p+")")
	}
	if f.StartTime != nil {
		where = append(where, "v.created_at >= "+next(*f.StartTime))
	}
	if f.EndTime != nil {
		where = append(where, "v.created_at <= "+next(*f.EndTime))
	}
	if f.CollectionID != nil {
		where = append(where, "EXISTS (SELECT 1 FROM video_collections vc WHERE vc.video_id=v.id AND vc.collection_id="+next(*f.CollectionID)+")")
	}
	return strings.Join(where, " AND "), args
}

func (r *VideoRepository) AdminListVideos(ctx context.Context, f models.AdminVideoFilter) ([]models.AdminVideoListItem, int, error) {
	baseWhere, args := adminVideoWhereClause(f)
	var total int
	countSQL := "SELECT COUNT(*) FROM videos v LEFT JOIN users us ON us.id = v.user_id WHERE " + baseWhere
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("admin count videos: %w", err)
	}

	limit := f.PageSize
	offset := (f.Page - 1) * f.PageSize
	args = append(args, limit, offset)
	// 列表大小口径：优先 transcoded_file_size（转码后大小），缺失时回落
	// file_hashes.file_size（上传原始大小），两者都无则为 0，前端显示 --。
	listSQL := "SELECT v.id, v.title, v.type, v.status, COALESCE(v.thumbnail_path,''), v.user_id, COALESCE(us.username,''), CASE WHEN NOT c.localized THEN c.file_size ELSE COALESCE(v.transcoded_file_size, (SELECT MAX(fh.file_size) FROM file_hashes fh WHERE fh.video_id = v.id), 0) END, COALESCE(v.duration_seconds, 0), v.created_at, v.updated_at, COALESCE(NOT c.localized,false),c.video_id IS NOT NULL,COALESCE(c.local_state IN ('queued','running'),false),COALESCE(c.local_state='failed',false), CASE WHEN v.type IN ('movie','av') THEN " + adminSubtitleSummarySQL + " END FROM videos v LEFT JOIN video_cloud_sources c ON c.video_id=v.id LEFT JOIN users us ON us.id = v.user_id WHERE " + baseWhere + " ORDER BY " + adminVideoOrderClause(f.SortBy, f.SortOrder) + " LIMIT $" + fmt.Sprintf("%d", len(args)-1) + " OFFSET $" + fmt.Sprintf("%d", len(args))
	rows, err := r.pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("admin list videos: %w", err)
	}
	defer rows.Close()

	items := make([]models.AdminVideoListItem, 0, limit)
	for rows.Next() {
		var item models.AdminVideoListItem
		if err := rows.Scan(&item.ID, &item.Title, &item.Type, &item.Status, &item.Thumbnail, &item.UploadUserID, &item.UploadUser, &item.FileSize, &item.DurationSeconds, &item.CreatedAt, &item.UpdatedAt, &item.CloudOnly, &item.CloudLinked, &item.Localizing, &item.LocalizeFailed, &item.Subtitles); err != nil {
			return nil, 0, fmt.Errorf("scan admin video: %w", err)
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (r *VideoRepository) AdminListPendingDeleteShortVideos(ctx context.Context, page, pageSize int) ([]models.AdminVideoListItem, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM videos WHERE type='short' AND status='pending_delete'`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("admin count pending delete shorts: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
SELECT v.id, v.title, v.type, v.status, COALESCE(v.thumbnail_path,''), v.user_id, COALESCE(us.username,''), v.created_at, v.updated_at
FROM videos v
LEFT JOIN users us ON us.id = v.user_id
WHERE v.type='short' AND v.status='pending_delete'
ORDER BY v.pending_delete_at DESC NULLS LAST, v.updated_at DESC, v.created_at DESC
LIMIT $1 OFFSET $2
`, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("admin list pending delete shorts: %w", err)
	}
	defer rows.Close()

	items := make([]models.AdminVideoListItem, 0, pageSize)
	for rows.Next() {
		var item models.AdminVideoListItem
		if err := rows.Scan(&item.ID, &item.Title, &item.Type, &item.Status, &item.Thumbnail, &item.UploadUserID, &item.UploadUser, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan pending delete short: %w", err)
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (r *VideoRepository) AdminVideoDetail(ctx context.Context, videoID uuid.UUID) (models.AdminVideoDetail, error) {
	var out models.AdminVideoDetail
	var metadata []byte
	var imageCollectionID string
	err := r.pool.QueryRow(ctx, `
SELECT
  id,
  user_id,
  COALESCE(image_collection_id::text, ''),
  COALESCE(title, ''),
  COALESCE(description, ''),
  type,
  status,
  COALESCE(duration_seconds, 0),
  COALESCE(width, 0),
  COALESCE(height, 0),
  COALESCE(original_path, ''),
  COALESCE(transcoded_path, ''),
  transcoded_file_size,
  COALESCE(thumbnail_path, ''),
  COALESCE(metadata, '{}'::jsonb),
  created_at,
  updated_at,EXISTS(SELECT 1 FROM video_cloud_sources WHERE video_id=videos.id AND NOT localized)
FROM videos
WHERE id=$1
`, videoID).Scan(
		&out.ID, &out.UserID, &imageCollectionID, &out.Title, &out.Description, &out.Type, &out.Status, &out.DurationSeconds,
		&out.Width, &out.Height, &out.OriginalPath, &out.TranscodedPath, &out.TranscodedFileSize, &out.ThumbnailPath, &metadata, &out.CreatedAt, &out.UpdatedAt, &out.CloudOnly,
	)
	if err != nil {
		return models.AdminVideoDetail{}, fmt.Errorf("admin video detail: %w", err)
	}
	if len(metadata) == 0 {
		metadata = []byte(`{}`)
	}
	out.Metadata = metadata
	out.ImageCollectionID = parseNullableUUIDText(imageCollectionID)

	rows, err := r.pool.Query(ctx, `SELECT tag FROM video_tags WHERE video_id=$1 ORDER BY tag`, videoID)
	if err != nil {
		return models.AdminVideoDetail{}, fmt.Errorf("admin video tags: %w", err)
	}
	defer rows.Close()
	tags := make([]string, 0, 8)
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return models.AdminVideoDetail{}, fmt.Errorf("scan admin tag: %w", err)
		}
		tags = append(tags, tag)
	}
	out.Tags = tags
	if err := rows.Err(); err != nil {
		return models.AdminVideoDetail{}, err
	}

	actors, err := r.ListVideoActors(ctx, videoID)
	if err != nil {
		return models.AdminVideoDetail{}, fmt.Errorf("admin video actors: %w", err)
	}
	out.Actors = actors
	collections, err := r.ListVideoCollectionsForAdmin(ctx, videoID)
	if err != nil {
		return models.AdminVideoDetail{}, fmt.Errorf("admin video collections: %w", err)
	}
	out.Collections = collections
	if out.Type == "av" {
		out.AVOptions, err = r.avCollectionOptions(ctx, videoID)
		if err != nil {
			return models.AdminVideoDetail{}, fmt.Errorf("读取 AV 合集失败: %w", err)
		}
	}
	if out.ImageCollectionID != nil {
		row := r.pool.QueryRow(ctx, `
SELECT id, name, COALESCE(description,''), COALESCE(cover_url,''), COALESCE(cover_image_id::text,''), sort_order, active, created_at, updated_at
FROM collections_images
WHERE id=$1
`, *out.ImageCollectionID)
		imageCollection, imageCollectionErr := scanAdminImageCollection(row)
		if imageCollectionErr != nil && !IsNotFound(imageCollectionErr) {
			return models.AdminVideoDetail{}, fmt.Errorf("admin video image collection: %w", imageCollectionErr)
		}
		if imageCollectionErr == nil {
			out.ImageCollection = &imageCollection
		}
	}
	return out, nil
}

func (r *VideoRepository) AdminUpdateVideo(ctx context.Context, videoID uuid.UUID, title, description, thumbnail string, tags []string, metadata map[string]any, targetType string, actorIDs []uuid.UUID, actorNames []string, updateActors bool, collectionIDs []uuid.UUID, updateCollections bool, imageCollectionID *uuid.UUID, updateImageCollection bool, requestedStatus string, avChanges *models.AVCollectionChanges) error {
	if updateImageCollection {
		rawIDs := make([]uuid.UUID, 0, 1)
		if imageCollectionID != nil {
			rawIDs = append(rawIDs, *imageCollectionID)
		}
		resolvedImageCollectionID, resolveErr := r.ResolveVideoImageCollectionID(ctx, rawIDs)
		if resolveErr != nil {
			return resolveErr
		}
		imageCollectionID = resolvedImageCollectionID
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if avChanges != nil {
		if err := lockAVCollectionChanges(ctx, tx, *avChanges); err != nil {
			return err
		}
	}
	video, err := lockVideoForAdminUpdate(ctx, tx, videoID)
	if err != nil {
		return err
	}
	var currentMetadata map[string]any
	if err := json.Unmarshal(video.Metadata, &currentMetadata); err != nil {
		return fmt.Errorf("读取现有视频元数据失败: %w", err)
	}
	if metadata == nil {
		metadata = map[string]any{}
	}
	for _, key := range []string{"compression", "transcode_cleanup"} {
		delete(metadata, key)
		if value, ok := currentMetadata[key]; ok {
			metadata[key] = value
		}
	}
	if revision, ok := currentMetadata["playback_file_revision"].(string); ok && revision != "" {
		if metadata["playback_file_revision"] != revision {
			return fmt.Errorf("播放文件已更新，请刷新详情后再保存")
		}
		// File-owned metadata cannot be rolled back by an older open admin form.
		for _, key := range []string{"playback_path", "playback_codec", "codec", "playback_compat", "direction_rotation", "thumbnail_source"} {
			if value, exists := currentMetadata[key]; exists {
				metadata[key] = value
			}
		}
	}
	raw, err := json.Marshal(metadata)
	if err != nil {
		return err
	}

	nextType := strings.ToLower(strings.TrimSpace(targetType))
	if nextType == "" {
		nextType = video.Type
	}
	if avChanges != nil && (video.Type != "av" || nextType != "av") {
		return errors.New("仅 AV 视频可编辑 AV 合集")
	}
	if nextType != video.Type && nextType != "movie" && nextType != "av" {
		var cloudOnly bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM video_cloud_sources WHERE video_id=$1 AND NOT localized)`, videoID).Scan(&cloudOnly); err != nil {
			return err
		}
		if cloudOnly {
			return errors.New("云端视频仅支持电影或 AV")
		}
	}
	if video.Status == "cloud_pending" && nextType != video.Type {
		return errors.New("待关联视频不能修改类型")
	}
	if video.Status == "pending_delete" && nextType != "short" {
		return ErrAdminPendingDeleteStatusEdit
	}
	if video.Type == "episode" || nextType == "episode" {
		return errors.New("请在电视剧管理中编辑分集")
	}
	if (video.Type == "drama" || nextType == "drama") && nextType != video.Type {
		return ErrDramaTypeImmutable
	}
	requestedStatus = strings.ToLower(strings.TrimSpace(requestedStatus))
	if requestedStatus != "" {
		if err := validateAdminVideoStatusEdit(video, requestedStatus); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `
	UPDATE videos
	SET title=$2, description=$3, thumbnail_path=$4, metadata=$5, type=$6, updated_at=NOW()
	WHERE id=$1
	`, videoID, title, description, thumbnail, raw, nextType); err != nil {
		return fmt.Errorf("admin update video: %w", err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM video_tags WHERE video_id=$1`, videoID); err != nil {
		return fmt.Errorf("clear tags: %w", err)
	}
	for _, t := range tags {
		tag := strings.TrimSpace(strings.ToLower(t))
		if tag == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO video_tags(video_id, tag, weight) VALUES ($1,$2,1.0)`, videoID, tag); err != nil {
			return fmt.Errorf("insert admin tag: %w", err)
		}
	}
	if updateImageCollection {
		if _, err := tx.Exec(ctx, `
	UPDATE videos
	SET image_collection_id=$2, updated_at=NOW()
	WHERE id=$1
	`, videoID, imageCollectionID); err != nil {
			return fmt.Errorf("update video image collection: %w", err)
		}
	}
	if requestedStatus != "" {
		if _, err := tx.Exec(ctx, `UPDATE videos SET status=$2, pending_delete_at=NULL, updated_at=NOW() WHERE id=$1`, videoID, requestedStatus); err != nil {
			return fmt.Errorf("admin update video status: %w", err)
		}
	}
	if avChanges != nil {
		if err := applyAVCollectionChanges(ctx, tx, videoID, *avChanges); err != nil {
			return fmt.Errorf("更新 AV 合集失败: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit admin update video: %w", err)
	}
	if updateActors {
		if err := r.ReplaceVideoActorsByInput(ctx, videoID, actorIDs, actorNames, "admin_edit"); err != nil {
			return fmt.Errorf("replace video actors: %w", err)
		}
	}
	if updateCollections {
		if err := r.ReplaceVideoCollectionsByIDs(ctx, videoID, nextType, collectionIDs); err != nil {
			return fmt.Errorf("replace video collections: %w", err)
		}
	}
	return nil
}

func (r *VideoRepository) AdminBatchUpdateVideo(ctx context.Context, videoID uuid.UUID, patch models.AdminBatchVideoPatch) error {
	video, err := r.GetVideoByID(ctx, videoID)
	if err != nil {
		return fmt.Errorf("get video for admin batch update: %w", err)
	}
	if video.Type == "episode" {
		return ErrSeriesConflict
	}

	title := video.Title
	if patch.UpdateTitle {
		title = patch.Title
	}

	updateCollections := patch.UpdateCollectionIDs
	collectionIDs := dedupeCollectionIDs(patch.CollectionIDs)
	nextType := strings.ToLower(strings.TrimSpace(video.Type))
	if updateCollections && nextType != "short" {
		return ErrCollectionsOnlyForShort
	}
	if updateCollections {
		collectionIDs, err = r.ResolveCollectionIDs(ctx, collectionIDs)
		if err != nil {
			return err
		}
	}

	if patch.UpdateImageCollectionID {
		rawIDs := make([]uuid.UUID, 0, 1)
		if patch.ImageCollectionID != nil {
			rawIDs = append(rawIDs, *patch.ImageCollectionID)
		}
		resolvedImageCollectionID, resolveErr := r.ResolveVideoImageCollectionID(ctx, rawIDs)
		if resolveErr != nil {
			return resolveErr
		}
		patch.ImageCollectionID = resolvedImageCollectionID
	}

	tags, err := r.resolveAdminBatchVideoTags(ctx, videoID, patch)
	if err != nil {
		return err
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx admin batch update video: %w", err)
	}
	defer tx.Rollback(ctx)

	if patch.UpdateTitle {
		if _, err := tx.Exec(ctx, `
UPDATE videos
SET title=$2, updated_at=NOW()
WHERE id=$1
`, videoID, title); err != nil {
			return fmt.Errorf("admin batch update title: %w", err)
		}
	}

	if patch.UpdateTags {
		if err := replaceVideoTagsTx(ctx, tx, videoID, tags); err != nil {
			return err
		}
	}

	if patch.UpdateImageCollectionID {
		if _, err := tx.Exec(ctx, `
UPDATE videos
SET image_collection_id=$2, updated_at=NOW()
WHERE id=$1
`, videoID, patch.ImageCollectionID); err != nil {
			return fmt.Errorf("admin batch update image collection: %w", err)
		}
	}

	if updateCollections {
		if err := replaceVideoCollectionsTx(ctx, tx, videoID, collectionIDs); err != nil {
			return err
		}
	}

	if patch.UpdateTitle || patch.UpdateTags || patch.UpdateCollectionIDs || patch.UpdateImageCollectionID {
		if _, err := tx.Exec(ctx, `UPDATE videos SET updated_at=NOW() WHERE id=$1`, videoID); err != nil {
			return fmt.Errorf("touch admin batch update video: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit admin batch update video: %w", err)
	}
	return nil
}

func (r *VideoRepository) resolveAdminBatchVideoTags(ctx context.Context, videoID uuid.UUID, patch models.AdminBatchVideoPatch) ([]string, error) {
	if !patch.UpdateTags {
		return nil, nil
	}
	mode := AdminVideoTagsMode(patch.TagsMode)
	switch mode {
	case AdminVideoTagsModeReplace:
		return normalizeAdminVideoTags(patch.Tags), nil
	case AdminVideoTagsModeAppend, AdminVideoTagsModeRemove:
		currentTags, err := r.listVideoTags(ctx, videoID)
		if err != nil {
			return nil, err
		}
		return mergeAdminVideoTags(currentTags, patch.Tags, mode)
	default:
		return nil, ErrAdminVideoTagsModeInvalid
	}
}

func (r *VideoRepository) listVideoTags(ctx context.Context, videoID uuid.UUID) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT tag FROM video_tags WHERE video_id=$1 ORDER BY tag`, videoID)
	if err != nil {
		return nil, fmt.Errorf("admin video tags: %w", err)
	}
	defer rows.Close()

	tags := make([]string, 0, 8)
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, fmt.Errorf("scan admin tag: %w", err)
		}
		tags = append(tags, tag)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return tags, nil
}

func replaceVideoTagsTx(ctx context.Context, tx pgx.Tx, videoID uuid.UUID, tags []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM video_tags WHERE video_id=$1`, videoID); err != nil {
		return fmt.Errorf("clear tags: %w", err)
	}
	for _, t := range normalizeAdminVideoTags(tags) {
		if _, err := tx.Exec(ctx, `INSERT INTO video_tags(video_id, tag, weight) VALUES ($1,$2,1.0)`, videoID, t); err != nil {
			return fmt.Errorf("insert admin tag: %w", err)
		}
	}
	return nil
}

func replaceVideoCollectionsTx(ctx context.Context, tx pgx.Tx, videoID uuid.UUID, collectionIDs []uuid.UUID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM video_collections WHERE video_id=$1`, videoID); err != nil {
		return fmt.Errorf("clear video collections: %w", err)
	}
	for _, collectionID := range collectionIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO video_collections(video_id, collection_id) VALUES ($1,$2)`, videoID, collectionID); err != nil {
			return fmt.Errorf("insert video collection: %w", err)
		}
	}
	return nil
}

func mergeAdminVideoTags(current, incoming []string, mode AdminVideoTagsMode) ([]string, error) {
	existing := normalizeAdminVideoTags(current)
	target := normalizeAdminVideoTags(incoming)
	switch mode {
	case AdminVideoTagsModeAppend:
		out := append([]string{}, existing...)
		seen := map[string]struct{}{}
		for _, item := range out {
			seen[item] = struct{}{}
		}
		for _, item := range target {
			if _, ok := seen[item]; ok {
				continue
			}
			seen[item] = struct{}{}
			out = append(out, item)
		}
		return out, nil
	case AdminVideoTagsModeRemove:
		if len(target) == 0 {
			return existing, nil
		}
		removeSet := map[string]struct{}{}
		for _, item := range target {
			removeSet[item] = struct{}{}
		}
		out := make([]string, 0, len(existing))
		for _, item := range existing {
			if _, ok := removeSet[item]; ok {
				continue
			}
			out = append(out, item)
		}
		return out, nil
	default:
		return nil, ErrAdminVideoTagsModeInvalid
	}
}

func normalizeAdminVideoTags(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, len(raw))
	seen := map[string]struct{}{}
	for _, item := range raw {
		tag := strings.TrimSpace(strings.ToLower(item))
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	return out
}

func (r *VideoRepository) AdminUpdateVideoStatus(ctx context.Context, videoID uuid.UUID, status string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx admin status update: %w", err)
	}
	defer tx.Rollback(ctx)

	video, err := lockVideoForAdminUpdate(ctx, tx, videoID)
	if err != nil {
		return err
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if err := validateAdminVideoStatusEdit(video, status); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE videos SET status=$2, pending_delete_at=NULL, updated_at=NOW() WHERE id=$1`, videoID, status); err != nil {
		return fmt.Errorf("admin update video status: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit admin status update: %w", err)
	}
	return nil
}

func validateAdminVideoStatusEdit(video models.Video, status string) error {
	status = strings.ToLower(strings.TrimSpace(status))
	if video.Status == "cloud_pending" || status == "cloud_pending" {
		return errors.New("待关联状态由 115 播放源绑定管理")
	}
	if status == "pending_delete" {
		return ErrAdminPendingDeleteStatusEdit
	}
	if video.Status == "pending_delete" {
		return ErrAdminPendingDeleteStatusEdit
	}
	return nil
}

func lockVideoForAdminUpdate(ctx context.Context, tx pgx.Tx, videoID uuid.UUID) (models.Video, error) {
	var video models.Video
	if err := tx.QueryRow(ctx, `
SELECT type, status, COALESCE(metadata,'{}'::jsonb)
FROM videos
WHERE id=$1
FOR UPDATE
`, videoID).Scan(&video.Type, &video.Status, &video.Metadata); err != nil {
		return models.Video{}, fmt.Errorf("lock video for admin update: %w", err)
	}
	if video.Type == "episode" {
		return models.Video{}, ErrSeriesConflict
	}
	return video, nil
}

func (r *VideoRepository) AdminUpdateVideoThumbnail(ctx context.Context, videoID uuid.UUID, thumbnailPath string) error {
	_, err := r.pool.Exec(ctx, `
UPDATE videos
SET thumbnail_path=$2, metadata=COALESCE(metadata,'{}'::jsonb)||'{"thumbnail_source":"manual"}'::jsonb, updated_at=NOW()
WHERE id=$1
`, videoID, strings.TrimSpace(thumbnailPath))
	if err != nil {
		return fmt.Errorf("admin update video thumbnail: %w", err)
	}
	return nil
}

func (r *VideoRepository) AdminListVideoSubtitles(ctx context.Context, videoID uuid.UUID) ([]models.AdminVideoSubtitle, error) {
	subtitles, err := r.ListVideoSubtitles(ctx, videoID)
	if err != nil {
		return nil, err
	}
	out := make([]models.AdminVideoSubtitle, 0, len(subtitles))
	for _, subtitle := range subtitles {
		item := models.AdminVideoSubtitle{
			ID:           subtitle.ID,
			VideoID:      subtitle.VideoID,
			SourceType:   subtitle.SourceType,
			Status:       subtitle.Status,
			LanguageCode: subtitle.LanguageCode,
			Label:        subtitle.Label,
			Format:       subtitle.Format,
			MIMEType:     subtitle.MIMEType,
			StoredPath:   subtitle.StoredPath,
			FileSize:     subtitle.FileSize,
			IsDefault:    subtitle.IsDefault,
			SortOrder:    subtitle.SortOrder,
			Metadata:     subtitle.Metadata,
			CreatedAt:    subtitle.CreatedAt,
			UpdatedAt:    subtitle.UpdatedAt,
		}
		if len(subtitle.Metadata) > 0 {
			var meta map[string]any
			if err := json.Unmarshal(subtitle.Metadata, &meta); err == nil {
				if value, ok := meta["embedded_index"].(float64); ok {
					item.EmbeddedIndex = int(value)
				}
			}
		}
		out = append(out, item)
	}
	return out, nil
}

func (r *VideoRepository) AdminListUsers(ctx context.Context, page, pageSize int) ([]models.AdminUserListItem, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("admin count users: %w", err)
	}
	rows, err := r.pool.Query(ctx, `
SELECT id, username, email, role, created_at
FROM users
ORDER BY created_at DESC
LIMIT $1 OFFSET $2
`, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("admin list users: %w", err)
	}
	defer rows.Close()

	out := make([]models.AdminUserListItem, 0, pageSize)
	for rows.Next() {
		var item models.AdminUserListItem
		if err := rows.Scan(&item.ID, &item.Username, &item.Email, &item.Role, &item.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan admin user: %w", err)
		}
		out = append(out, item)
	}
	return out, total, rows.Err()
}

func (r *VideoRepository) AdminUpdateUserRole(ctx context.Context, userID uuid.UUID, role string) error {
	_, err := r.pool.Exec(ctx, `UPDATE users SET role=$2, updated_at=NOW() WHERE id=$1`, userID, role)
	if err != nil {
		return fmt.Errorf("admin update user role: %w", err)
	}
	return nil
}

// 重试只适用于仍然失败、有本地来源的最新作业。读取列表不触发外盘文件探测。
const retryableTranscodeSQL = `t.status = 'failed' AND v.status = 'failed' AND v.type <> 'episode'
  AND (COALESCE(v.original_path, '') <> '' OR COALESCE(v.transcoded_path, '') <> '')
  AND COALESCE(v.metadata#>>'{playback_compat,source_playback_path}', '') = ''
  AND NOT EXISTS (SELECT 1 FROM transcoding_jobs newer WHERE newer.video_id = t.video_id AND newer.id > t.id)`

// 当前未恢复仅计算视频和最新作业同时失败的情况，与重试资格分开判断。
const unresolvedTranscodeSQL = `EXISTS (SELECT 1 FROM videos current_video WHERE current_video.id=t.video_id AND current_video.status='failed')
  AND NOT EXISTS (SELECT 1 FROM transcoding_jobs later WHERE later.video_id=t.video_id AND later.id>t.id)`

// AdminTranscodeFailures 返回全量或指定视频的失败统计和队列计数。
func (r *VideoRepository) AdminTranscodeFailures(ctx context.Context, videoID string) (models.TranscodeFailureSummary, error) {
	var summary models.TranscodeFailureSummary
	err := r.pool.QueryRow(ctx, `
SELECT COUNT(*) FILTER (WHERE t.status='failed'),
 COUNT(DISTINCT t.video_id) FILTER (WHERE t.status='failed'),
 COUNT(*) FILTER (WHERE t.status='failed' AND `+unresolvedTranscodeSQL+`),
 COUNT(*) FILTER (WHERE t.status='pending'), COUNT(*) FILTER (WHERE t.status='running')
FROM transcoding_jobs t
WHERE t.status IN ('failed','pending','running') AND ($1::text='' OR t.video_id=NULLIF($1::text,'')::uuid)`, videoID).
		Scan(&summary.Attempts, &summary.Videos, &summary.Unresolved, &summary.Pending, &summary.Running)
	return summary, err
}

func buildAdminListTranscodingTasksSQL(status, videoID string, page, pageSize int) (string, []any, string, []any) {
	where := []string{"1=1"}
	args := make([]any, 0, 3)
	next := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if s := strings.TrimSpace(strings.ToLower(status)); s == "unresolved" {
		where = append(where, "t.status = 'failed'", unresolvedTranscodeSQL)
	} else if s != "" {
		where = append(where, "t.status = "+next(s))
	}

	if videoID != "" {
		where = append(where, "t.video_id = "+next(videoID))
	}
	baseWhere := strings.Join(where, " AND ")
	countSQL := "SELECT COUNT(*) FROM transcoding_jobs t WHERE " + baseWhere
	listSQL := fmt.Sprintf(`
SELECT
  t.id,
  t.video_id,
  COALESCE(v.title, '') AS video_title,
  COALESCE(v.status, ''),
  COALESCE(`+retryableTranscodeSQL+`, false),
  t.user_id,
  t.status,
  COALESCE(t.retry_count, 0),
  (SELECT COUNT(*) FROM transcoding_jobs same_video WHERE same_video.video_id=t.video_id AND same_video.status='failed'),
  COALESCE(t.failure_kind, ''),
  CASE WHEN octet_length(t.error_message)>16384
       THEN LEFT(t.error_message, 512) || ' …（历史日志已截短）… ' || RIGHT(t.error_message, 1536)
       ELSE COALESCE(t.error_message, '') END,
  t.started_at,
  t.finished_at,
  t.source_duration_seconds,
  t.processed_seconds,
  t.remaining_seconds,
  t.progress_percent,
  t.progress_updated_at,
  CASE WHEN t.status='success' AND v.metadata#>>'{compression,job_id}'=t.id::text
       THEN v.metadata->'compression' END
FROM transcoding_jobs t
LEFT JOIN videos v ON v.id = t.video_id
WHERE %s
ORDER BY t.id DESC
LIMIT $%d OFFSET $%d
`, baseWhere, len(args)+1, len(args)+2)
	listArgs := append(append(make([]any, 0, len(args)+2), args...), pageSize, (page-1)*pageSize)
	return countSQL, args, listSQL, listArgs
}

func (r *VideoRepository) AdminListTranscodingTasks(ctx context.Context, status, videoID string, page, pageSize int) ([]models.AdminTaskListItem, int, error) {
	countSQL, countArgs, listSQL, listArgs := buildAdminListTranscodingTasksSQL(status, videoID, page, pageSize)
	var total int
	if err := r.pool.QueryRow(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count tasks: %w", err)
	}
	rows, err := r.pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list tasks: %w", err)
	}
	defer rows.Close()

	out := make([]models.AdminTaskListItem, 0, pageSize)
	for rows.Next() {
		var item models.AdminTaskListItem
		var sourceDuration sql.NullInt32
		var processed sql.NullInt32
		var remaining sql.NullInt32
		var progress sql.NullFloat64
		var progressUpdatedAt sql.NullTime
		if err := rows.Scan(
			&item.ID,
			&item.VideoID,
			&item.VideoTitle,
			&item.VideoStatus,
			&item.CanRetry,
			&item.UserID,
			&item.Status,
			&item.RetryCount,
			&item.VideoFailureCount,
			&item.FailureKind,
			&item.Error,
			&item.StartedAt,
			&item.FinishedAt,
			&sourceDuration,
			&processed,
			&remaining,
			&progress,
			&progressUpdatedAt,
			&item.Compression,
		); err != nil {
			return nil, 0, fmt.Errorf("scan task: %w", err)
		}
		item.SourceDurationSeconds = nullInt32Ptr(sourceDuration)
		item.ProcessedSeconds = nullInt32Ptr(processed)
		item.RemainingSeconds = nullInt32Ptr(remaining)
		item.ProgressPercent = nullFloat64Ptr(progress)
		item.ProgressUpdatedAt = nullTimePtr(progressUpdatedAt)
		out = append(out, item)
	}
	return out, total, rows.Err()
}

func (r *VideoRepository) HealStaleRunningTranscodingJobs(ctx context.Context, startedBefore, progressBefore time.Time, limit int, reason string) (int64, error) {
	if limit <= 0 {
		limit = 20
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "转码任务长时间无进度，系统已自动标记失败"
	}
	var healed int64
	err := r.pool.QueryRow(ctx, `
WITH stale_jobs AS (
    SELECT id, video_id
    FROM transcoding_jobs
    WHERE status = 'running'
      AND started_at IS NOT NULL
      AND started_at <= $1
      AND (progress_updated_at IS NULL OR progress_updated_at <= $2)
    ORDER BY started_at ASC
    LIMIT $3
),
updated_jobs AS (
    UPDATE transcoding_jobs t
    SET status = 'failed',
        error_message = CASE WHEN COALESCE(t.error_message, '') = '' THEN $4 ELSE t.error_message END,
        failure_kind = COALESCE(t.failure_kind,'stalled'),
        finished_at = NOW(),
        progress_percent = COALESCE(t.progress_percent, 0),
        progress_updated_at = NOW()
    FROM stale_jobs s
    WHERE t.id = s.id AND t.status = 'running'
      AND (t.progress_updated_at IS NULL OR t.progress_updated_at <= $2)
      AND (t.video_id IS NULL OR pg_try_advisory_xact_lock(hashtextextended(t.video_id::text, $5)))
    RETURNING t.id, t.video_id
),
updated_videos AS (
    UPDATE videos v
    SET status = 'failed',
        metadata = COALESCE(v.metadata, '{}'::jsonb) || jsonb_build_object('error', $4),
        updated_at = NOW()
    FROM updated_jobs j
    WHERE v.id = j.video_id AND v.status = 'processing'
      AND NOT EXISTS (SELECT 1 FROM transcoding_jobs newer WHERE newer.video_id = v.id AND newer.id > j.id)
)
SELECT COUNT(*) FROM updated_jobs
`, startedBefore, progressBefore, limit, reason, videoFileLockNamespace).Scan(&healed)
	if err != nil {
		return 0, fmt.Errorf("heal stale running tasks: %w", err)
	}
	return healed, nil
}

// ClaimFailedTranscode 在视频文件锁内再次检查作业、视频状态和归属。保留原失败记录供排障。
func (r *VideoRepository) ClaimFailedTranscode(ctx context.Context, videoID uuid.UUID, jobID int64) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE videos v SET status='uploaded', updated_at=NOW()
FROM transcoding_jobs t
WHERE v.id=$1 AND t.video_id=v.id AND t.id=$2 AND `+retryableTranscodeSQL, videoID, jobID)
	if err != nil {
		return false, fmt.Errorf("claim failed transcode: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func nullInt32Ptr(v sql.NullInt32) *int {
	if !v.Valid {
		return nil
	}
	out := int(v.Int32)
	return &out
}

func nullFloat64Ptr(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	out := v.Float64
	return &out
}

func nullTimePtr(v sql.NullTime) *time.Time {
	if !v.Valid {
		return nil
	}
	out := v.Time
	return &out
}
