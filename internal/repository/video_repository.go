package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"video-server/internal/models"
	"video-server/internal/utils"
)

// VideoRepository handles video persistence and feed queries.
type VideoRepository struct {
	pool *pgxpool.Pool
}

type ImportedReadyVideo struct {
	ID                 uuid.UUID
	Title              string
	Description        string
	Type               string
	Status             string
	OriginalPath       string
	TranscodedPath     string
	TranscodedFileSize int64
	ThumbnailPath      string
	DurationSeconds    int
	Width              int
	Height             int
	Hash               string
	FileSize           int64
	Tags               []string
	Metadata           map[string]any
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// TranscodedVideoFile identifies a persisted primary playback path for size reconciliation.
type TranscodedVideoFile struct {
	ID             uuid.UUID
	TranscodedPath string
}

func NewVideoRepository(pool *pgxpool.Pool) *VideoRepository {
	return &VideoRepository{pool: pool}
}

func (r *VideoRepository) CreateVideo(ctx context.Context, v models.Video) error {
	_, err := r.pool.Exec(ctx, `
INSERT INTO videos (id, user_id, tmdb_id, title, description, type, status, original_path, os_hash, metadata, image_collection_id)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
`, v.ID, v.UserID, v.TMDBID, v.Title, v.Description, v.Type, v.Status, v.OriginalPath, nullStringToAny(v.OSHash), v.Metadata, v.ImageCollectionID)
	if err != nil {
		return fmt.Errorf("insert video: %w", err)
	}
	return nil
}

func nullStringToAny(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return strings.TrimSpace(value)
}

func (r *VideoRepository) AddTags(ctx context.Context, videoID uuid.UUID, tags []string) error {
	if len(tags) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, tag := range tags {
		t := strings.TrimSpace(strings.ToLower(tag))
		if t == "" {
			continue
		}
		batch.Queue("INSERT INTO video_tags(video_id, tag, weight) VALUES ($1,$2,1.0) ON CONFLICT(video_id, tag) DO NOTHING", videoID, t)
	}
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	for i := 0; i < batch.Len(); i++ {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("insert tag: %w", err)
		}
	}
	return nil
}

func normalizeVideoTagStats(stats []models.VideoTagStat, limit int) []models.VideoTagStat {
	if len(stats) == 0 || limit <= 0 {
		return nil
	}
	normalized := make([]models.VideoTagStat, 0, len(stats))
	for _, stat := range stats {
		tag := strings.TrimSpace(strings.ToLower(stat.Tag))
		if tag == "" || stat.UsedCount <= 0 {
			continue
		}
		normalized = append(normalized, models.VideoTagStat{
			Tag:       tag,
			UsedCount: stat.UsedCount,
		})
	}
	sort.SliceStable(normalized, func(i, j int) bool {
		if normalized[i].UsedCount == normalized[j].UsedCount {
			return normalized[i].Tag < normalized[j].Tag
		}
		return normalized[i].UsedCount > normalized[j].UsedCount
	})
	if len(normalized) > limit {
		normalized = normalized[:limit]
	}
	return normalized
}

func normalizePopularVideoTags(stats []models.VideoTagStat, limit int) []models.VideoTagStat {
	return normalizeVideoTagStats(stats, limit)
}

func (r *VideoRepository) ListPopularVideoTags(ctx context.Context, limit int) ([]models.VideoTagStat, error) {
	if limit <= 0 {
		limit = 5
	}
	rows, err := r.pool.Query(ctx, `
SELECT tag, COUNT(*) AS used_count
FROM video_tags
GROUP BY tag
ORDER BY used_count DESC, tag ASC
LIMIT $1
`, limit)
	if err != nil {
		return nil, fmt.Errorf("list popular video tags: %w", err)
	}
	defer rows.Close()

	out := make([]models.VideoTagStat, 0, limit)
	for rows.Next() {
		var item models.VideoTagStat
		if err := rows.Scan(&item.Tag, &item.UsedCount); err != nil {
			return nil, fmt.Errorf("scan popular video tag: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return normalizePopularVideoTags(out, limit), nil
}

func (r *VideoRepository) SearchVideoTags(ctx context.Context, q string, limit int) ([]models.VideoTagStat, error) {
	if limit <= 0 {
		limit = 10
	}
	keyword := strings.ToLower(strings.TrimSpace(q))
	args := []any{limit}
	sql := `
SELECT tag, COUNT(*) AS used_count
FROM video_tags
`
	if keyword != "" {
		sql += "WHERE LOWER(tag) LIKE $2\n"
		args = append(args, "%"+keyword+"%")
	}
	sql += "GROUP BY tag\nORDER BY used_count DESC, tag ASC\nLIMIT $1"

	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("search video tags: %w", err)
	}
	defer rows.Close()

	out := make([]models.VideoTagStat, 0, limit)
	for rows.Next() {
		var item models.VideoTagStat
		if err := rows.Scan(&item.Tag, &item.UsedCount); err != nil {
			return nil, fmt.Errorf("scan searched video tag: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return normalizeVideoTagStats(out, limit), nil
}

func (r *VideoRepository) FindVideoByHash(ctx context.Context, hash string, fileSize int64) (uuid.UUID, bool, error) {
	var videoID uuid.UUID
	err := r.pool.QueryRow(ctx, `
SELECT video_id
FROM file_hashes
WHERE hash = $1 AND file_size = $2
`, hash, fileSize).Scan(&videoID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, false, nil
		}
		return uuid.Nil, false, fmt.Errorf("find video by hash: %w", err)
	}
	return videoID, true, nil
}

func (r *VideoRepository) InsertFileHash(ctx context.Context, hash string, videoID uuid.UUID, fileSize int64) error {
	_, err := r.pool.Exec(ctx, `
INSERT INTO file_hashes(hash, video_id, file_size)
VALUES ($1,$2,$3)
`, hash, videoID, fileSize)
	if err != nil {
		return fmt.Errorf("insert file hash: %w", err)
	}
	return nil
}

func (r *VideoRepository) GetVideoIDByHash(ctx context.Context, hash string) (uuid.UUID, error) {
	var videoID uuid.UUID
	err := r.pool.QueryRow(ctx, `
SELECT video_id
FROM file_hashes
WHERE hash = $1
`, hash).Scan(&videoID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("get video id by hash: %w", err)
	}
	return videoID, nil
}

func (r *VideoRepository) CreateImportedReadyVideo(ctx context.Context, spec ImportedReadyVideo) error {
	if spec.ID == uuid.Nil {
		return fmt.Errorf("create imported ready video: missing video id")
	}
	if spec.TranscodedFileSize <= 0 {
		return fmt.Errorf("create imported ready video: transcoded file size must be positive")
	}
	if spec.Type == "" {
		spec.Type = "short"
	}
	if spec.Status == "" {
		spec.Status = "ready"
	}
	if spec.CreatedAt.IsZero() {
		spec.CreatedAt = time.Now().UTC()
	}
	if spec.UpdatedAt.IsZero() || spec.UpdatedAt.Before(spec.CreatedAt) {
		spec.UpdatedAt = spec.CreatedAt
	}
	if spec.Metadata == nil {
		spec.Metadata = map[string]any{}
	}

	metaRaw, err := json.Marshal(spec.Metadata)
	if err != nil {
		return fmt.Errorf("marshal imported ready video metadata: %w", err)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx for imported ready video: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
INSERT INTO videos (
  id, user_id, tmdb_id, title, description, type, status,
  duration_seconds, width, height, original_path, transcoded_path,
  transcoded_file_size, thumbnail_path, metadata, created_at, updated_at
)
VALUES ($1,NULL,NULL,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
`, spec.ID, spec.Title, spec.Description, spec.Type, spec.Status, spec.DurationSeconds, spec.Width, spec.Height, spec.OriginalPath, spec.TranscodedPath, spec.TranscodedFileSize, spec.ThumbnailPath, metaRaw, spec.CreatedAt, spec.UpdatedAt); err != nil {
		return fmt.Errorf("insert imported ready video: %w", err)
	}

	for _, tag := range spec.Tags {
		normalized := strings.TrimSpace(strings.ToLower(tag))
		if normalized == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO video_tags(video_id, tag, weight)
VALUES ($1,$2,1.0)
ON CONFLICT(video_id, tag) DO NOTHING
`, spec.ID, normalized); err != nil {
			return fmt.Errorf("insert imported ready video tag: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO file_hashes(hash, video_id, file_size)
VALUES ($1,$2,$3)
`, spec.Hash, spec.ID, spec.FileSize); err != nil {
		return fmt.Errorf("insert imported ready video hash: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit imported ready video tx: %w", err)
	}
	return nil
}

func (r *VideoRepository) DeleteVideoByID(ctx context.Context, videoID uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx for delete video: %w", err)
	}
	defer tx.Rollback(ctx)

	var typ string
	if err := tx.QueryRow(ctx, "SELECT type FROM videos WHERE id=$1 FOR UPDATE", videoID).Scan(&typ); err != nil {
		return err
	}
	if typ == "episode" {
		return ErrSeriesConflict
	}
	if err := deleteVideoDependencies(ctx, tx, videoID); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit delete video tx: %w", err)
	}
	return nil
}

type execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

func deleteVideoDependencies(ctx context.Context, db execer, videoID uuid.UUID) error {
	if _, err := db.Exec(ctx, "SELECT 1 FROM videos WHERE id = $1 FOR UPDATE", videoID); err != nil {
		return fmt.Errorf("lock video row for delete: %w", err)
	}
	if _, err := db.Exec(ctx, "DELETE FROM transcoding_jobs WHERE video_id = $1", videoID); err != nil {
		return fmt.Errorf("delete transcoding jobs by video id: %w", err)
	}
	if _, err := db.Exec(ctx, "DELETE FROM user_video_actions WHERE video_id = $1", videoID); err != nil {
		return fmt.Errorf("delete user actions by video id: %w", err)
	}
	if _, err := db.Exec(ctx, "DELETE FROM video_subtitles WHERE video_id = $1", videoID); err != nil {
		return fmt.Errorf("delete video subtitles by video id: %w", err)
	}
	if _, err := db.Exec(ctx, "DELETE FROM videos WHERE id = $1", videoID); err != nil {
		return fmt.Errorf("delete video by id: %w", err)
	}
	return nil
}

func (r *VideoRepository) RandomShorts(ctx context.Context, limit int, excludeIDs []uuid.UUID) ([]models.RecommendedVideo, error) {
	out, err := r.queryRandomShorts(ctx, limit, excludeIDs)
	if err != nil {
		return nil, err
	}
	if len(out) < limit && len(excludeIDs) > 0 {
		fallback, err := r.queryRandomShorts(ctx, limit-len(out), nil)
		if err != nil {
			return nil, err
		}
		out = mergeRecommendedVideos(out, fallback, limit)
	}
	if err := r.attachCollectionsToRecommendedVideos(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *VideoRepository) queryRandomShorts(ctx context.Context, limit int, excludeIDs []uuid.UUID) ([]models.RecommendedVideo, error) {
	if limit <= 0 {
		return nil, nil
	}
	var (
		rows pgx.Rows
		err  error
	)
	if len(excludeIDs) > 0 {
		rows, err = r.pool.Query(ctx, `
SELECT id, title, type, thumbnail_path, transcoded_path, duration_seconds
FROM videos
WHERE type = 'short' AND status = 'ready' AND NOT (id = ANY($2::uuid[]))
ORDER BY random()
LIMIT $1`, limit, excludeIDs)
	} else {
		rows, err = r.pool.Query(ctx, `
SELECT id, title, type, thumbnail_path, transcoded_path, duration_seconds
FROM videos
WHERE type = 'short' AND status = 'ready'
ORDER BY random()
LIMIT $1`, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("query random shorts: %w", err)
	}
	defer rows.Close()

	out := make([]models.RecommendedVideo, 0, limit)
	for rows.Next() {
		var v models.RecommendedVideo
		if err := rows.Scan(&v.ID, &v.Title, &v.Type, &v.ThumbnailPath, &v.TranscodedPath, &v.Duration); err != nil {
			return nil, fmt.Errorf("scan random short: %w", err)
		}
		if strings.TrimSpace(v.ThumbnailPath) != "" {
			v.ThumbnailPath = utils.VideoThumbnailURLForPath(v.ID, v.ThumbnailPath)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func mergeRecommendedVideos(primary, fallback []models.RecommendedVideo, limit int) []models.RecommendedVideo {
	if limit <= 0 {
		return nil
	}
	out := make([]models.RecommendedVideo, 0, minIntForFeed(limit, len(primary)+len(fallback)))
	seen := make(map[uuid.UUID]struct{}, len(primary)+len(fallback))
	appendUnique := func(items []models.RecommendedVideo) {
		for _, item := range items {
			if len(out) >= limit {
				return
			}
			if _, ok := seen[item.ID]; ok {
				continue
			}
			seen[item.ID] = struct{}{}
			out = append(out, item)
		}
	}
	appendUnique(primary)
	appendUnique(fallback)
	return out
}

func minIntForFeed(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (r *VideoRepository) UpsertAction(ctx context.Context, userID, videoID uuid.UUID, action string, watchSeconds int) error {
	_, err := r.pool.Exec(ctx, `
INSERT INTO user_video_actions(user_id, video_id, action_type, watch_seconds)
VALUES ($1,$2,$3,$4)
ON CONFLICT(user_id, video_id, action_type)
DO UPDATE SET watch_seconds = EXCLUDED.watch_seconds, updated_at = NOW()
`, userID, videoID, action, watchSeconds)
	if err != nil {
		return fmt.Errorf("upsert user action: %w", err)
	}
	return nil
}

func (r *VideoRepository) UpdateTranscodeResult(ctx context.Context, videoID uuid.UUID, transcodedPath, thumbPath string, transcodedFileSize int64, duration, width, height int, metadata map[string]any) error {
	return r.PublishTranscode(ctx, videoID, 0, transcodedPath, thumbPath, transcodedFileSize, duration, width, height, metadata)
}

// PublishTranscode 将播放切换与任务成功置于同一事务，失败时保留旧路径。
func (r *VideoRepository) PublishTranscode(ctx context.Context, videoID uuid.UUID, jobID int64, transcodedPath, thumbPath string, transcodedFileSize int64, duration, width, height int, metadata map[string]any) error {
	if transcodedFileSize <= 0 {
		return fmt.Errorf("transcoded file size must be positive")
	}
	metaRaw, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("marshal metadata: %w", err)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	tag, err := tx.Exec(ctx, `
UPDATE videos
SET transcoded_path=$2, thumbnail_path=$3, transcoded_file_size=$4, duration_seconds=$5, width=$6, height=$7, metadata=$8, status='ready', updated_at=NOW(),
 original_path=CASE WHEN $9::bigint>0 THEN '' ELSE original_path END
WHERE id=$1 AND status<>'pending_delete'`, videoID, transcodedPath, thumbPath, transcodedFileSize, duration, width, height, metaRaw, jobID)
	if err != nil {
		return fmt.Errorf("更新播放文件失败: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("视频已删除或待删除")
	}
	return commitTranscode(ctx, tx, jobID, videoID)
}

// PublishStorageOptimization 保持视频可播放，只合并本次处理结果，保留封面及同期编辑的信息。
func (r *VideoRepository) PublishStorageOptimization(ctx context.Context, v models.Video, jobID int64, path string, size int64, patch map[string]any) error {
	raw, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	tag, err := tx.Exec(ctx, `
UPDATE videos SET transcoded_path=$2, transcoded_file_size=$3,
    metadata=COALESCE(metadata,'{}'::jsonb) || $4::jsonb, updated_at=NOW(),
    original_path=CASE WHEN original_path=$5 AND $2<>$5 THEN '' ELSE original_path END
WHERE id=$1 AND status='ready' AND transcoded_path=$5 AND type=$6 AND $3::bigint>0`, v.ID, path, size, raw, v.TranscodedPath, v.Type)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("播放文件或状态已改变，取消优化")
	}
	if path != v.TranscodedPath {
		// 在事务内按切换后的引用复查。旧文件仍被使用时发布新文件只会增加占用。
		var used bool
		if err = tx.QueryRow(ctx, transcodeReferencedSQL, v.TranscodedPath, v.ID).Scan(&used); err != nil {
			return err
		}
		if used {
			return ErrSharedPlayback
		}
	}
	return commitTranscode(ctx, tx, jobID, v.ID)
}

var ErrSharedPlayback = errors.New("旧主文件仍有其他引用，已取消空间优化")

func commitTranscode(ctx context.Context, tx pgx.Tx, jobID int64, videoID uuid.UUID) error {
	if jobID > 0 {
		tag, err := tx.Exec(ctx, finishJobSQL+" AND video_id=$5 AND status='running'", jobID, "success", "", "", videoID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return fmt.Errorf("转码任务已结束")
		}
	}
	return tx.Commit(ctx)
}

func (r *VideoRepository) ClearTranscodeCleanup(ctx context.Context, id uuid.UUID, playback string, elapsed int64) error {
	_, err := r.pool.Exec(ctx, `UPDATE videos SET metadata=CASE WHEN $3::bigint>0 THEN
 jsonb_set(metadata-'transcode_cleanup','{compression,elapsed_ms}',to_jsonb($3::bigint))
 ELSE metadata-'transcode_cleanup' END WHERE id=$1 AND transcoded_path=$2`, id, playback, elapsed)
	return err
}

const transcodeReferencedSQL = `SELECT EXISTS (SELECT 1 FROM videos WHERE original_path=$1 OR transcoded_path=$1 OR thumbnail_path=$1 OR
  strpos((CASE WHEN id=$2 THEN metadata-'transcode_cleanup' ELSE metadata END)::text,$1)>0)
 OR EXISTS (SELECT 1 FROM video_subtitles WHERE stored_path=$1)
 OR EXISTS (SELECT 1 FROM images WHERE original_path=$1 OR stored_path=$1)`

func (r *VideoRepository) TranscodeReferenced(ctx context.Context, id uuid.UUID, path string) (bool, error) {
	var used bool
	err := r.pool.QueryRow(ctx, transcodeReferencedSQL, path, id).Scan(&used)
	return used, err
}

func (r *VideoRepository) ListTranscodedVideoFiles(ctx context.Context, afterID uuid.UUID, limit int) ([]TranscodedVideoFile, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := r.pool.Query(ctx, `
SELECT id, transcoded_path
FROM videos
WHERE id > $1
  AND transcoded_path IS NOT NULL
  AND BTRIM(transcoded_path) <> ''
ORDER BY id ASC
LIMIT $2
`, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("list transcoded video files: %w", err)
	}
	defer rows.Close()

	items := make([]TranscodedVideoFile, 0, limit)
	for rows.Next() {
		var item TranscodedVideoFile
		if err := rows.Scan(&item.ID, &item.TranscodedPath); err != nil {
			return nil, fmt.Errorf("scan transcoded video file: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate transcoded video files: %w", err)
	}
	return items, nil
}

func (r *VideoRepository) UpdateVideoTranscodedFileSize(ctx context.Context, videoID uuid.UUID, size int64) error {
	if size <= 0 {
		return fmt.Errorf("transcoded file size must be positive")
	}
	result, err := r.pool.Exec(ctx, `
UPDATE videos
SET transcoded_file_size = $2
WHERE id = $1
`, videoID, size)
	if err != nil {
		return fmt.Errorf("update transcoded video file size: %w", err)
	}
	if result.RowsAffected() != 1 {
		return fmt.Errorf("update transcoded video file size: video %s not found", videoID)
	}
	return nil
}

func (r *VideoRepository) MarkVideoFailed(ctx context.Context, videoID uuid.UUID, reason string) error {
	tag, err := r.pool.Exec(ctx, `
UPDATE videos
SET status = 'failed',
    metadata = COALESCE(metadata, '{}'::jsonb) || jsonb_build_object('error', $2::text),
    updated_at = NOW()
WHERE id = $1`, videoID, reason)
	if err != nil {
		return fmt.Errorf("mark video failed: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("mark video %s failed: %w", videoID, pgx.ErrNoRows)
	}
	return nil
}

func (r *VideoRepository) UpdateVideoStatus(ctx context.Context, videoID uuid.UUID, status string) error {
	status = strings.ToLower(strings.TrimSpace(status))
	if status == "pending_delete" {
		return ErrAdminPendingDeleteStatusEdit
	}
	_, err := r.pool.Exec(ctx, "UPDATE videos SET status=$2, pending_delete_at=NULL, updated_at=NOW() WHERE id=$1", videoID, status)
	if err != nil {
		return fmt.Errorf("update video status: %w", err)
	}
	return nil
}

func (r *VideoRepository) MarkShortVideoPendingDelete(ctx context.Context, videoID uuid.UUID) (models.Video, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.Video{}, false, fmt.Errorf("begin mark pending delete tx: %w", err)
	}
	defer tx.Rollback(ctx)

	video, err := scanVideoRecord(tx.QueryRow(ctx, `
SELECT
  id,
  user_id,
  tmdb_id,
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
  COALESCE(thumbnail_path, ''),
  COALESCE(os_hash, ''),
  COALESCE(metadata, '{}'::jsonb),
  pending_delete_at,
  created_at,
  updated_at
FROM videos
WHERE id=$1
FOR UPDATE`, videoID))
	if err != nil {
		return models.Video{}, false, fmt.Errorf("get video for pending delete: %w", err)
	}
	if strings.ToLower(strings.TrimSpace(video.Type)) != "short" {
		return models.Video{}, false, ErrPendingDeleteOnlyForShort
	}
	if video.Status == "pending_delete" {
		if err := tx.Commit(ctx); err != nil {
			return models.Video{}, false, fmt.Errorf("commit idempotent pending delete tx: %w", err)
		}
		return video, true, nil
	}
	if video.Status != "ready" {
		return models.Video{}, false, ErrPendingDeleteRequiresReady
	}

	updated, err := scanVideoRecord(tx.QueryRow(ctx, `
UPDATE videos
SET status='pending_delete',
    pending_delete_at=NOW(),
    updated_at=NOW()
WHERE id=$1
RETURNING
  id,
  user_id,
  tmdb_id,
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
  COALESCE(thumbnail_path, ''),
  COALESCE(os_hash, ''),
  COALESCE(metadata, '{}'::jsonb),
  pending_delete_at,
  created_at,
  updated_at`, videoID))
	if err != nil {
		return models.Video{}, false, fmt.Errorf("mark short video pending delete: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return models.Video{}, false, fmt.Errorf("commit pending delete tx: %w", err)
	}
	return updated, false, nil
}

func (r *VideoRepository) KeepPendingDeleteShortVideo(ctx context.Context, videoID uuid.UUID) (models.Video, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.Video{}, fmt.Errorf("begin keep pending delete tx: %w", err)
	}
	defer tx.Rollback(ctx)

	video, err := scanVideoRecord(tx.QueryRow(ctx, `
SELECT
  id,
  user_id,
  tmdb_id,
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
  COALESCE(thumbnail_path, ''),
  COALESCE(os_hash, ''),
  COALESCE(metadata, '{}'::jsonb),
  pending_delete_at,
  created_at,
  updated_at
FROM videos
WHERE id=$1
FOR UPDATE`, videoID))
	if err != nil {
		return models.Video{}, fmt.Errorf("get video for keep pending delete: %w", err)
	}
	if strings.ToLower(strings.TrimSpace(video.Type)) != "short" {
		return models.Video{}, ErrPendingDeleteOnlyForShort
	}
	if video.Status != "pending_delete" {
		return models.Video{}, ErrPendingDeleteNotPending
	}

	updated, err := scanVideoRecord(tx.QueryRow(ctx, `
UPDATE videos
SET status='ready',
    pending_delete_at=NULL,
    updated_at=NOW()
WHERE id=$1
RETURNING
  id,
  user_id,
  tmdb_id,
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
  COALESCE(thumbnail_path, ''),
  COALESCE(os_hash, ''),
  COALESCE(metadata, '{}'::jsonb),
  pending_delete_at,
  created_at,
  updated_at`, videoID))
	if err != nil {
		return models.Video{}, fmt.Errorf("keep pending delete short video: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return models.Video{}, fmt.Errorf("commit keep pending delete tx: %w", err)
	}
	return updated, nil
}

func (r *VideoRepository) UpdateVideoOriginalPath(ctx context.Context, videoID uuid.UUID, originalPath string) error {
	var value any
	if trimmed := strings.TrimSpace(originalPath); trimmed != "" {
		value = trimmed
	}
	_, err := r.pool.Exec(ctx, `
UPDATE videos
SET original_path = $2,
    updated_at = NOW()
WHERE id = $1`, videoID, value)
	if err != nil {
		return fmt.Errorf("update video original path: %w", err)
	}
	return nil
}

// FillVideoImageCollectionIfEmpty 只在视频还没有图片合集时补写，并返回是否真的写入了一行。
// 合集不存在、视频已有图集或并发下被先到者写入都会返回 false（依赖 READ COMMITTED 的
// UPDATE 重新求值 WHERE 语义）。
func (r *VideoRepository) FillVideoImageCollectionIfEmpty(ctx context.Context, videoID uuid.UUID, imageCollectionID uuid.UUID) (bool, error) {
	if imageCollectionID == uuid.Nil {
		return false, nil
	}
	resolvedImageCollectionID, err := r.ResolveVideoImageCollectionID(ctx, []uuid.UUID{imageCollectionID})
	if err != nil {
		return false, err
	}
	if resolvedImageCollectionID == nil {
		return false, nil
	}
	tag, err := r.pool.Exec(ctx, `
UPDATE videos
SET image_collection_id=$2, updated_at=NOW()
WHERE id=$1 AND image_collection_id IS NULL
`, videoID, resolvedImageCollectionID)
	if err != nil {
		return false, fmt.Errorf("set video image collection if empty: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *VideoRepository) GetVideoByID(ctx context.Context, videoID uuid.UUID) (models.Video, error) {
	row := r.pool.QueryRow(ctx, `
SELECT
  id,
  user_id,
  tmdb_id,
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
  COALESCE(thumbnail_path, ''),
  COALESCE(os_hash, ''),
  COALESCE(metadata, '{}'::jsonb),
  pending_delete_at,
  created_at,
  updated_at
FROM videos WHERE id=$1`, videoID)
	v, err := scanVideoRecord(row)
	if err != nil {
		return models.Video{}, fmt.Errorf("get video by id: %w", err)
	}
	return v, nil
}

func (r *VideoRepository) ListActiveOriginalPaths(ctx context.Context) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
SELECT original_path
FROM videos
WHERE status IN ('uploaded','scraping','tv_pending','processing','pending_delete','failed') AND original_path IS NOT NULL AND original_path <> ''
`)
	if err != nil {
		return nil, fmt.Errorf("list active original paths: %w", err)
	}
	defer rows.Close()

	var paths []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, fmt.Errorf("scan active original path: %w", err)
		}
		paths = append(paths, path)
	}
	return paths, rows.Err()
}

func (r *VideoRepository) GetVideoByOriginalPath(ctx context.Context, originalPath string) (models.Video, error) {
	row := r.pool.QueryRow(ctx, `
SELECT
  id,
  user_id,
  tmdb_id,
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
  COALESCE(thumbnail_path, ''),
  COALESCE(os_hash, ''),
  COALESCE(metadata, '{}'::jsonb),
  pending_delete_at,
  created_at,
  updated_at
FROM videos WHERE original_path=$1`, originalPath)
	v, err := scanVideoRecord(row)
	if err != nil {
		return models.Video{}, fmt.Errorf("get video by original path: %w", err)
	}
	return v, nil
}

type videoOSHashQueryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (r *VideoRepository) UpdateVideoOSHash(ctx context.Context, videoID uuid.UUID, hash string) error {
	return updateVideoOSHash(ctx, r.pool, videoID, hash)
}

func updateVideoOSHash(ctx context.Context, db execer, videoID uuid.UUID, hash string) error {
	var value any
	if trimmed := strings.TrimSpace(hash); trimmed != "" {
		value = trimmed
	}
	_, err := db.Exec(ctx, `
UPDATE videos
SET os_hash = $2,
    updated_at = NOW()
WHERE id = $1`, videoID, value)
	if err != nil {
		return fmt.Errorf("update video os hash: %w", err)
	}
	return nil
}

func (r *VideoRepository) GetVideoOSHash(ctx context.Context, videoID uuid.UUID) (string, error) {
	return getVideoOSHash(ctx, r.pool, videoID)
}

func getVideoOSHash(ctx context.Context, db videoOSHashQueryer, videoID uuid.UUID) (string, error) {
	var osHash sql.NullString
	if err := db.QueryRow(ctx, `
SELECT os_hash
FROM videos
WHERE id = $1`, videoID).Scan(&osHash); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("get video os hash: %w", err)
	}
	return strings.TrimSpace(osHash.String), nil
}

func scanVideoRecord(rows rowScanner) (models.Video, error) {
	var v models.Video
	var durationSeconds sql.NullInt32
	var width sql.NullInt32
	var height sql.NullInt32
	var imageCollectionID string
	var osHash sql.NullString
	var pendingDeleteAt sql.NullTime
	if err := rows.Scan(
		&v.ID,
		&v.UserID,
		&v.TMDBID,
		&imageCollectionID,
		&v.Title,
		&v.Description,
		&v.Type,
		&v.Status,
		&durationSeconds,
		&width,
		&height,
		&v.OriginalPath,
		&v.TranscodedPath,
		&v.ThumbnailPath,
		&osHash,
		&v.Metadata,
		&pendingDeleteAt,
		&v.CreatedAt,
		&v.UpdatedAt,
	); err != nil {
		return models.Video{}, err
	}
	v.DurationSeconds = nullInt32ToInt(durationSeconds)
	v.Width = nullInt32ToInt(width)
	v.Height = nullInt32ToInt(height)
	v.ImageCollectionID = parseNullableUUIDText(imageCollectionID)
	v.OSHash = strings.TrimSpace(osHash.String)
	if pendingDeleteAt.Valid {
		v.PendingDeleteAt = &pendingDeleteAt.Time
	}
	return v, nil
}

func nullInt32ToInt(v sql.NullInt32) int {
	if !v.Valid {
		return 0
	}
	return int(v.Int32)
}

func parseNullableUUIDText(raw string) *uuid.UUID {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil
	}
	id, err := uuid.Parse(value)
	if err != nil {
		return nil
	}
	return &id
}

func (r *VideoRepository) UpdateVideoMetadata(ctx context.Context, videoID uuid.UUID, title, description string, metadata map[string]any) error {
	metaRaw, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("marshal metadata: %w", err)
	}
	_, err = r.pool.Exec(ctx, `
UPDATE videos
SET title=$2, description=$3, metadata=$4, updated_at=NOW()
WHERE id=$1`, videoID, title, description, metaRaw)
	if err != nil {
		return fmt.Errorf("update video metadata: %w", err)
	}
	return nil
}

func (r *VideoRepository) UpdateVideoScrapeResult(ctx context.Context, videoID uuid.UUID, tmdbID *int, title, description, thumbnailPath string, metadata map[string]any, status string) error {
	metaRaw, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("marshal scrape metadata: %w", err)
	}
	_, err = r.pool.Exec(ctx, `
UPDATE videos
SET tmdb_id=$2, title=$3, description=$4, thumbnail_path=$5, metadata=$6, status=$7, updated_at=NOW()
WHERE id=$1
`, videoID, tmdbID, title, description, thumbnailPath, metaRaw, status)
	if err != nil {
		return fmt.Errorf("update scrape result: %w", err)
	}
	return nil
}

func (r *VideoRepository) AppendVideoMetadata(ctx context.Context, videoID uuid.UUID, key string, value any) error {
	_, err := r.pool.Exec(ctx, `
UPDATE videos
SET metadata = coalesce(metadata, '{}'::jsonb) || jsonb_build_object($2, to_jsonb($3)),
    updated_at = NOW()
WHERE id=$1
`, videoID, key, value)
	if err != nil {
		return fmt.Errorf("append video metadata: %w", err)
	}
	return nil
}

func (r *VideoRepository) MergeVideoMetadata(ctx context.Context, videoID uuid.UUID, patch map[string]any) error {
	if len(patch) == 0 {
		return nil
	}
	raw, err := json.Marshal(patch)
	if err != nil {
		return fmt.Errorf("marshal metadata patch: %w", err)
	}
	_, err = r.pool.Exec(ctx, `
UPDATE videos
SET metadata = coalesce(metadata, '{}'::jsonb) || $2::jsonb,
    updated_at = NOW()
WHERE id=$1
`, videoID, raw)
	if err != nil {
		return fmt.Errorf("merge video metadata: %w", err)
	}
	return nil
}

func (r *VideoRepository) FindVideoByTypeTMDB(ctx context.Context, typ string, tmdbID int, excludeVideoID uuid.UUID) (uuid.UUID, bool, error) {
	var id uuid.UUID
	err := r.pool.QueryRow(ctx, `
SELECT id
FROM videos
WHERE type=$1 AND tmdb_id=$2 AND id <> $3
LIMIT 1
`, typ, tmdbID, excludeVideoID).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, false, nil
		}
		return uuid.Nil, false, fmt.Errorf("find video by tmdb: %w", err)
	}
	return id, true, nil
}

func (r *VideoRepository) FetchUserTagAffinity(ctx context.Context, userID uuid.UUID, since time.Time, limit int) (map[string]float64, error) {
	rows, err := r.pool.Query(ctx, `
SELECT vt.tag,
       SUM(CASE
            WHEN uva.action_type IN ('like','favorite','view') THEN vt.weight * GREATEST(uva.watch_seconds, 1)
            WHEN uva.action_type IN ('dislike','skip') THEN -vt.weight * GREATEST(uva.watch_seconds, 1)
            ELSE 0 END) AS score
FROM user_video_actions uva
JOIN video_tags vt ON vt.video_id = uva.video_id
WHERE uva.user_id = $1 AND uva.created_at >= $2
GROUP BY vt.tag
ORDER BY score DESC
LIMIT $3`, userID, since, limit)
	if err != nil {
		return nil, fmt.Errorf("fetch user tag affinity: %w", err)
	}
	defer rows.Close()

	result := map[string]float64{}
	for rows.Next() {
		var tag string
		var score float64
		if err := rows.Scan(&tag, &score); err != nil {
			return nil, fmt.Errorf("scan affinity: %w", err)
		}
		result[tag] = score
	}
	return result, rows.Err()
}

func (r *VideoRepository) FetchCandidateVideos(ctx context.Context, userID uuid.UUID, tags []string, limit int) ([]models.RecommendedVideo, error) {
	if len(tags) == 0 {
		return r.FetchHotVideos(ctx, limit)
	}
	rows, err := r.pool.Query(ctx, `
WITH excluded AS (
	SELECT DISTINCT video_id FROM user_video_actions WHERE user_id = $1 AND action_type IN ('view','dislike','skip')
)
SELECT DISTINCT v.id, v.title, v.type, v.transcoded_path, v.duration_seconds
               , v.thumbnail_path
FROM videos v
JOIN video_tags vt ON vt.video_id = v.id
WHERE v.status = 'ready'
  AND v.type <> 'drama' AND v.type <> 'episode'
  AND vt.tag = ANY($2)
  AND NOT EXISTS (SELECT 1 FROM excluded e WHERE e.video_id = v.id)
ORDER BY v.created_at DESC
LIMIT $3`, userID, tags, limit)
	if err != nil {
		return nil, fmt.Errorf("fetch candidate videos: %w", err)
	}
	defer rows.Close()

	out := make([]models.RecommendedVideo, 0, limit)
	for rows.Next() {
		var v models.RecommendedVideo
		if err := rows.Scan(&v.ID, &v.Title, &v.Type, &v.TranscodedPath, &v.Duration, &v.ThumbnailPath); err != nil {
			return nil, fmt.Errorf("scan candidate: %w", err)
		}
		if strings.TrimSpace(v.ThumbnailPath) != "" {
			v.ThumbnailPath = utils.VideoThumbnailURLForPath(v.ID, v.ThumbnailPath)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := r.attachCollectionsToRecommendedVideos(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *VideoRepository) FetchHotVideos(ctx context.Context, limit int) ([]models.RecommendedVideo, error) {
	rows, err := r.pool.Query(ctx, `
SELECT v.id, v.title, v.type, v.transcoded_path, v.duration_seconds, v.thumbnail_path
FROM videos v
LEFT JOIN LATERAL (
	SELECT COUNT(*)::int AS views
	FROM user_video_actions uva
	WHERE uva.video_id = v.id AND uva.action_type = 'view' AND uva.created_at >= NOW() - INTERVAL '30 days'
) s ON true
WHERE v.status = 'ready'
  AND v.type <> 'drama' AND v.type <> 'episode'
ORDER BY COALESCE(s.views,0) DESC, v.created_at DESC
LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("fetch hot videos: %w", err)
	}
	defer rows.Close()

	out := make([]models.RecommendedVideo, 0, limit)
	for rows.Next() {
		var v models.RecommendedVideo
		if err := rows.Scan(&v.ID, &v.Title, &v.Type, &v.TranscodedPath, &v.Duration, &v.ThumbnailPath); err != nil {
			return nil, fmt.Errorf("scan hot video: %w", err)
		}
		if strings.TrimSpace(v.ThumbnailPath) != "" {
			v.ThumbnailPath = utils.VideoThumbnailURLForPath(v.ID, v.ThumbnailPath)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := r.attachCollectionsToRecommendedVideos(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *VideoRepository) attachCollectionsToRecommendedVideos(ctx context.Context, videos []models.RecommendedVideo) error {
	if len(videos) == 0 {
		return nil
	}
	videoIDs := make([]uuid.UUID, 0, len(videos))
	for _, item := range videos {
		videoIDs = append(videoIDs, item.ID)
	}
	collectionMap, err := r.ListCollectionsByVideoIDs(ctx, videoIDs)
	if err != nil {
		return fmt.Errorf("load recommended collections: %w", err)
	}
	for i := range videos {
		videos[i].Collections = collectionMap[videos[i].ID]
	}
	return nil
}

func (r *VideoRepository) InsertTranscodingJob(ctx context.Context, videoID uuid.UUID, userID *uuid.UUID, status string, retries int) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
INSERT INTO transcoding_jobs(video_id, user_id, status, retry_count, started_at)
VALUES ($1,$2,$3,$4,NOW()) RETURNING id`, videoID, userID, status, retries).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert transcoding job: %w", err)
	}
	return id, nil
}

func (r *VideoRepository) UpdateTranscodingJobProgress(ctx context.Context, jobID int64, sourceDurationSeconds, processedSeconds, remainingSeconds *int, progressPercent *float64) error {
	_, err := r.pool.Exec(ctx, `
UPDATE transcoding_jobs
SET source_duration_seconds = COALESCE($2, source_duration_seconds),
    processed_seconds = $3,
    remaining_seconds = $4,
    progress_percent = $5,
    progress_updated_at = NOW()
WHERE id = $1
`, jobID, sourceDurationSeconds, processedSeconds, remainingSeconds, progressPercent)
	if err != nil {
		return fmt.Errorf("update transcoding job progress: %w", err)
	}
	return nil
}

const finishJobSQL = `
UPDATE transcoding_jobs
SET status = $2::text,
    error_message = $3::text,
    failure_kind = NULLIF($4::text, ''),
    finished_at = NOW(),
    processed_seconds = CASE
        WHEN $2::text = 'success' THEN COALESCE(source_duration_seconds, processed_seconds)
        ELSE processed_seconds
    END,
    remaining_seconds = CASE
        WHEN $2::text = 'success' THEN 0
        ELSE remaining_seconds
    END,
    progress_percent = CASE
        WHEN $2::text = 'success' THEN 100
        WHEN progress_percent IS NULL AND $2::text = 'failed' THEN 0
        ELSE progress_percent
    END,
    progress_updated_at = NOW()
WHERE id = $1`

func (r *VideoRepository) FinishTranscodingJob(ctx context.Context, jobID int64, status, errMsg, kind string) error {
	tag, err := r.pool.Exec(ctx, finishJobSQL, jobID, status, errMsg, kind)
	if err != nil {
		return fmt.Errorf("finish transcoding job: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("finish transcoding job %d: %w", jobID, pgx.ErrNoRows)
	}
	return nil
}

func IsNotFound(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}
