package repository

import (
	"context"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

type CloudVideoInput struct {
	SkipMovieScrape bool        `json:"-"`
	AVScrape        bool        `json:"av_scrape"`
	Type            string      `json:"type"`
	Title           string      `json:"title"`
	Description     string      `json:"description"`
	Site            string      `json:"site_category"`
	Tags            []string    `json:"tags"`
	Collections     []uuid.UUID `json:"collection_ids"`
	Albums          []uuid.UUID `json:"album_ids"`
	Images          []uuid.UUID `json:"image_ids"`
	Actors          []string    `json:"actor_names"`
	ActorIDs        []uuid.UUID `json:"actor_ids"`
}

// CloudVideoEntry 在网盘文件上附加已有媒体库记录，目录和未关联视频的 link 为空。
type CloudVideoEntry struct {
	cloud.DriveFile
	Link *CloudVideoLink `json:"link"`
}

// CloudVideoLink 标明是原文件关联还是同账号下的同内容副本。
type CloudVideoLink struct {
	VideoID uuid.UUID `json:"video_id"`
	Title   string    `json:"title"`
	Match   string    `json:"match"`
}

func cloudVideoSHA(value string) string {
	sha := strings.ToLower(strings.TrimSpace(value))
	if len(sha) != 40 {
		return ""
	}
	if _, err := hex.DecodeString(sha); err != nil {
		return ""
	}
	return sha
}

// CloudVideoEntries 一次匹配一页网盘文件，保留上游顺序、选择令牌和分页。
func (r *VideoRepository) CloudVideoEntries(ctx context.Context, files []cloud.DriveFile) ([]CloudVideoEntry, error) {
	entries := make([]CloudVideoEntry, len(files))
	accounts := make([]string, len(files))
	ids := make([]string, len(files))
	hashes := make([]string, len(files))
	hasVideo := false
	for i, f := range files {
		entries[i].DriveFile = f
		if !f.Folder {
			hasVideo = true
			accounts[i], ids[i], hashes[i] = f.Account, f.ID, cloudVideoSHA(f.SHA)
		}
	}
	if !hasVideo {
		return entries, nil
	}

	// 与入库判重一致，转本地后仍保留来源身份。原文件命中优先于同内容副本。
	rows, err := r.pool.Query(ctx, `
SELECT f.pos, v.id, COALESCE(v.title, ''),
       CASE WHEN direct.video_id IS NOT NULL THEN 'file_id' ELSE 'sha1' END
FROM unnest($1::text[], $2::text[], $3::text[]) WITH ORDINALITY AS f(account_id, file_id, sha1, pos)
LEFT JOIN video_cloud_sources direct
  ON direct.account_id=f.account_id AND direct.file_id=f.file_id
LEFT JOIN video_cloud_sources same_content
  ON same_content.account_id=f.account_id AND same_content.sha1=f.sha1 AND same_content.sha1<>''
JOIN videos v ON v.id=COALESCE(direct.video_id, same_content.video_id)
WHERE f.file_id<>''`, accounts, ids, hashes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pos int
		var link CloudVideoLink
		if err := rows.Scan(&pos, &link.VideoID, &link.Title, &link.Match); err != nil {
			return nil, err
		}
		entries[pos-1].Link = &link
	}
	return entries, rows.Err()
}

func (r *VideoRepository) CloudSource(ctx context.Context, id uuid.UUID) (cloud.DriveFile, error) {
	var f cloud.DriveFile
	err := r.pool.QueryRow(ctx, `SELECT account_id,file_id,pick_code,file_name,file_size,sha1,subtitle_parent FROM video_cloud_sources s JOIN videos v ON v.id=s.video_id WHERE video_id=$1 AND NOT localized AND v.status='ready' AND v.type IN ('movie','av','episode')`, id).Scan(&f.Account, &f.ID, &f.Pick, &f.Name, &f.Size, &f.SHA, &f.Parent)
	return f, err
}

func (r *VideoRepository) AddCloudVideo(ctx context.Context, owner *uuid.UUID, f cloud.DriveFile, in CloudVideoInput, taskID int64) (uuid.UUID, bool, error) {
	return r.publishCloudVideo(ctx, owner, f, in, taskID, false)
}

// BindPreIngest uses the saved video and preset. A manual selection cannot
// override an active worker, a previous binding, or the video's metadata.
func (r *VideoRepository) BindPreIngest(ctx context.Context, owner uuid.UUID, taskID int64, f cloud.DriveFile) (uuid.UUID, error) {
	if taskID <= 0 {
		return uuid.Nil, errors.New("请选择预入库任务")
	}
	id, _, err := r.publishCloudVideo(ctx, &owner, f, CloudVideoInput{}, taskID, true)
	return id, err
}

func (r *VideoRepository) publishCloudVideo(ctx context.Context, owner *uuid.UUID, f cloud.DriveFile, in CloudVideoInput, taskID int64, manual bool) (uuid.UUID, bool, error) {
	if !f.Valid() {
		return uuid.Nil, false, errors.New("请选择单个视频")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, false, err
	}
	defer tx.Rollback(ctx)
	if err = lockCloudFile(ctx, tx, f); err != nil {
		return uuid.Nil, false, err
	}
	// 先认领任务。视频、播放源和回执全部写入成功后才提交完成状态。
	var pending *uuid.UUID
	if taskID > 0 {
		var preIngest bool
		err = tx.QueryRow(ctx, `UPDATE cloud_download_tasks t
 SET status='completed',blocked_reason=NULL,error_message=NULL,progress_percent=100,finished_at=now(),updated_at=now(),
     cloud_file_id=$3,cloud_user_id=$4,pick_code=$5,cloud_file_category=1,
     cloud_parent_id=CASE WHEN $2 THEN NULL ELSE t.cloud_parent_id END
 FROM cloud_ingest_batches b
 WHERE t.id=$1 AND t.cloud_only AND b.id=t.ingest_batch_id AND b.cloud_only
   AND ((NOT $2 AND t.status='ready' AND t.cloud_file_id=$3 AND t.cloud_user_id=$4)
     OR ($2 AND b.pre_ingest AND t.status IN ('failed','blocked')))
 RETURNING t.pre_video_id,b.pre_ingest,b.video_type,b.av_scrape`, taskID, manual, f.ID, f.Account, f.Pick).Scan(&pending, &preIngest, &in.Type, &in.AVScrape)
		if err != nil || preIngest != (pending != nil) {
			return uuid.Nil, false, errors.New("任务状态已变化或预入库视频已删除")
		}
	}
	if in.Type != "av" && in.Type != "movie" {
		return uuid.Nil, false, errors.New("仅支持电影和 AV 单视频")
	}
	sha := cloudVideoSHA(f.SHA)
	var id uuid.UUID
	var existingType string
	err = tx.QueryRow(ctx, `SELECT s.video_id,v.type FROM video_cloud_sources s JOIN videos v ON v.id=s.video_id
 WHERE account_id=$1 AND (file_id=$2 OR ($3<>'' AND sha1=$3)) ORDER BY (file_id=$2) DESC LIMIT 1 FOR UPDATE OF v`, f.Account, f.ID, sha).Scan(&id, &existingType)
	duplicate := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, err
	}
	if pending != nil && duplicate {
		return uuid.Nil, false, ErrPreIngestSourceExists
	}
	if duplicate && existingType != in.Type {
		return uuid.Nil, false, errors.New("已有不同类型的视频")
	}
	if !duplicate {
		if pending != nil {
			id = *pending
			tag, e := tx.Exec(ctx, `UPDATE videos SET status='ready',duration_seconds=$2,updated_at=now()
 WHERE id=$1 AND status='cloud_pending' AND type=$3`, id, f.Duration, in.Type)
			if e != nil || tag.RowsAffected() != 1 {
				return uuid.Nil, false, errors.New("预入库视频已变化")
			}
		} else {
			id, err = insertCloudVideo(ctx, tx, owner, in, f.Name, "ready", f.Duration)
			if err != nil {
				return uuid.Nil, false, err
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO video_cloud_sources(video_id,account_id,file_id,pick_code,file_name,file_size,sha1,subtitle_parent,subtitle_due) VALUES($1,$2,$3,$4,$5,$6,$7,$8,CASE WHEN $9 THEN now() END)`, id, f.Account, f.ID, f.Pick, f.Name, f.Size, sha, f.Parent, in.Type == "movie")
		if err != nil {
			return uuid.Nil, false, err
		}
	}
	if taskID > 0 {
		status := "imported"
		if duplicate {
			status = "skipped_existing"
		}
		_, err = tx.Exec(ctx, `INSERT INTO cloud_download_imports(task_id,kind,status,video_id,created_by,imported_at)
 VALUES($1,'video',$2,$3,$4,now())`, taskID, status, id, owner)
		if err != nil {
			return uuid.Nil, false, err
		}
	}
	if !duplicate && (in.Type == "movie" && !in.SkipMovieScrape || in.AVScrape && in.Type == "av") {
		// 保存点隔离任务写入失败，云端播放发布不依赖任务成功。
		sub, e := tx.Begin(ctx)
		if e != nil {
			return id, duplicate, e
		}
		errorKey := "av_queue_error"
		if in.Type == "movie" {
			errorKey = "movie_queue_error"
			_, e = sub.Exec(ctx, `INSERT INTO movie_jobs(video_id,kind,input) VALUES($1,'match',$2)`, id, f.Name)
		} else {
			_, e = sub.Exec(ctx, `INSERT INTO av_jobs(video_id,batch,mode) VALUES($1,$2,'missing')`, id, uuid.New())
		}
		if e != nil {
			if err = sub.Rollback(ctx); err != nil {
				return id, duplicate, err
			}
			if _, err = tx.Exec(ctx, `UPDATE videos SET metadata=COALESCE(metadata,'{}'::jsonb)||jsonb_build_object($2::text,true) WHERE id=$1`, id, errorKey); err != nil {
				return id, duplicate, err
			}
		} else if err = sub.Commit(ctx); err != nil {
			return id, duplicate, err
		}
	}
	return id, duplicate, tx.Commit(ctx)
}

func attachCloudMetadata(ctx context.Context, tx pgx.Tx, id uuid.UUID, in CloudVideoInput) error {
	for _, tag := range in.Tags {
		if tag = strings.TrimSpace(strings.ToLower(tag)); tag != "" {
			if _, err := tx.Exec(ctx, `INSERT INTO video_tags(video_id,tag) VALUES($1,$2) ON CONFLICT DO NOTHING`, id, tag); err != nil {
				return err
			}
		}
	}
	for _, name := range in.Actors {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		var actor uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO actors(name,normalized_name,source) VALUES($1,$2,'manual') ON CONFLICT(normalized_name) DO UPDATE SET normalized_name=EXCLUDED.normalized_name RETURNING id`, name, normalizeActorName(name)).Scan(&actor); err != nil {
			return err
		}
		in.ActorIDs = append(in.ActorIDs, actor)
	}
	for _, q := range []struct {
		sql string
		ids []uuid.UUID
	}{
		{`INSERT INTO video_actors(video_id,actor_id) SELECT $1,unnest($2::uuid[]) ON CONFLICT DO NOTHING`, in.ActorIDs},
		{`INSERT INTO video_collections(video_id,collection_id) SELECT $1,unnest($2::uuid[]) ON CONFLICT DO NOTHING`, in.Collections},
		{`INSERT INTO video_images(video_id,image_id,source) SELECT $1,unnest($2::uuid[]),'manual' ON CONFLICT DO NOTHING`, in.Images},
		{`INSERT INTO video_image_collections(video_id,image_collection_id,source) SELECT $1,unnest($2::uuid[]),'direct' ON CONFLICT DO NOTHING`, in.Albums},
		{`INSERT INTO video_image_collections(video_id,image_collection_id,source) SELECT $1,image_collection_id,'video_collection' FROM video_collection_image_collections WHERE video_collection_id=ANY($2::uuid[]) ON CONFLICT DO NOTHING`, in.Collections},
	} {
		if len(q.ids) > 0 {
			if _, err := tx.Exec(ctx, q.sql, id, q.ids); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *CloudDownloadFileDeletionRepository) Referenced(ctx context.Context, account, file string) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, file); err != nil {
		return false, err
	}
	// 转本地后不再依赖云盘播放，但视频管理可能已为同一文件提交回收。
	var used, recycling bool
	err = tx.QueryRow(ctx, `SELECT
 EXISTS(SELECT FROM video_cloud_sources WHERE account_id=$1 AND file_id=$2 AND NOT localized)
 OR EXISTS(SELECT FROM cloud_download_tasks WHERE protocol='drive' AND cloud_user_id=$1
           AND cloud_file_id=$2 AND status NOT IN ('completed','failed','blocked')),
 EXISTS(SELECT FROM cloud_drive_recycle WHERE account_id=$1 AND file_id=$2
        AND status<>'failed' AND requested_at > now()-interval '5 minutes')`, account, file).Scan(&used, &recycling)
	if err != nil {
		return false, err
	}
	if recycling {
		return false, models.ErrCloudFileDeleteInProgress
	}
	return used, nil
}

func (r *CloudIngestBatchRepository) FinishCloud(ctx context.Context, t models.CloudDownloadTask, f cloud.DriveFile) error {
	if t.IngestBatchID == nil {
		return errors.New("缺少入库批")
	}
	b, err := r.GetByID(ctx, *t.IngestBatchID)
	if err != nil {
		return err
	}
	in := cloudBatchVideoInput(b, t)
	_, _, err = NewVideoRepository(r.pool).AddCloudVideo(ctx, t.CreatedBy, f, in, t.ID)
	return err
}

func (r *VideoRepository) QueueCloudCopy(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `UPDATE video_cloud_sources SET local_state='queued',touched_at=now()
 WHERE video_id=$1 AND NOT localized AND local_state IN ('idle','failed') AND EXISTS(SELECT 1 FROM videos WHERE id=$1 AND status='ready' AND type IN ('movie','av'))`, id)
	if err != nil || tag.RowsAffected() != 1 {
		return errors.New("无法提交，请检查视频状态或等待正在执行的任务完成")
	}
	return nil
}

func (r *VideoRepository) ClaimCloudCopy(ctx context.Context) (id, attempt uuid.UUID, err error) {
	err = r.pool.QueryRow(ctx, `UPDATE video_cloud_sources SET local_state='running',local_attempt=gen_random_uuid(),touched_at=now()
 WHERE video_id=(SELECT video_id FROM video_cloud_sources WHERE NOT localized AND
 (local_state='queued' OR (local_state='running' AND touched_at<now()-interval '10 minutes'))
 ORDER BY touched_at LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING video_id,local_attempt`).Scan(&id, &attempt)
	return
}

func (r *VideoRepository) TouchCloudCopy(ctx context.Context, id, attempt uuid.UUID, failed bool) error {
	tag, err := r.pool.Exec(ctx, `UPDATE video_cloud_sources SET touched_at=now(),local_state=CASE WHEN $3 THEN 'failed' ELSE 'running' END
 WHERE video_id=$1 AND local_attempt=$2 AND local_state='running'`, id, attempt, failed)
	if err != nil || tag.RowsAffected() != 1 {
		return errors.New("转本地任务已失效")
	}
	return nil
}

func (r *VideoRepository) PublishCloudCopy(ctx context.Context, id, attempt uuid.UUID, path string, size int64, duration, width, height int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE videos SET transcoded_path=$2,transcoded_file_size=$3,duration_seconds=$4,width=$5,height=$6,
 metadata=metadata||jsonb_build_object('playback_file_revision',$7::text),updated_at=now()
 WHERE id=$1 AND status='ready' AND COALESCE(transcoded_path,'')=''`, id, path, size, duration, width, height, attempt.String())
	if err != nil || tag.RowsAffected() != 1 {
		return errors.New("视频状态变化，保留云端来源")
	}
	tag, err = tx.Exec(ctx, `UPDATE video_cloud_sources SET localized=true,local_state='idle',touched_at=now()
 WHERE video_id=$1 AND local_attempt=$2 AND local_state='running' AND NOT localized`, id, attempt)
	if err != nil || tag.RowsAffected() != 1 {
		return errors.New("转本地任务已失效")
	}
	if err := tx.Commit(ctx); err != nil {
		return errors.Join(ErrCloudPublishUncertain, err)
	}
	return nil
}

var ErrCloudPublishUncertain = errors.New("无法确认本地视频是否已发布")

func (r *VideoRepository) SetCloudCover(ctx context.Context, id uuid.UUID, path string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE videos SET thumbnail_path=$2,updated_at=now() WHERE id=$1 AND EXISTS(SELECT 1 FROM video_cloud_sources WHERE video_id=$1 AND NOT localized)`, id, path)
	if err != nil || tag.RowsAffected() != 1 {
		return errors.New("云端视频不存在")
	}
	return nil
}

var ErrCloudFrameBlocked = errors.New("已有封面或云端状态已变化，未替换封面")

func isCloudFrame(path string) bool {
	return strings.HasPrefix(filepath.Base(path), "cloud-frame-")
}

// SetCloudFrame 只允许补空或重新选帧。海报可能在预览期间由资料任务或其他管理员补齐。
func (r *VideoRepository) SetCloudFrame(ctx context.Context, id uuid.UUID, path string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE videos v SET thumbnail_path=$2,updated_at=now()
 WHERE v.id=$1 AND v.status='ready'
 AND EXISTS(SELECT FROM video_cloud_sources s WHERE s.video_id=v.id AND NOT s.localized)
 AND (coalesce(trim(v.thumbnail_path),'')='' OR starts_with(v.thumbnail_path,$3))
 AND (v.type<>'av' OR (
   coalesce(v.metadata->>'poster_original_file_path','')=''
   AND coalesce(v.metadata->>'poster_thumb_file_path','')=''
   AND coalesce(v.metadata->>'poster_cropped_file_path','')=''
   AND NOT EXISTS(SELECT FROM av_bindings b JOIN av_profiles p ON p.id=b.profile_id
     WHERE b.video_id=v.id AND coalesce(p.content#>>'{fields,cover}','')<>'')
 ))`, id, path, filepath.Join(filepath.Dir(path), "cloud-frame-"))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrCloudFrameBlocked
	}
	return nil
}

func lockCloudFile(ctx context.Context, tx pgx.Tx, f cloud.DriveFile) error {
	// 与回收站删除前的检查串行，先认领删除的文件不得新增引用。
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, f.ID); err != nil {
		return err
	}
	var deleting bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cloud_download_file_deletions WHERE file_id=$1 AND status IN ('deleting','deleted'))
 OR EXISTS(SELECT FROM cloud_drive_recycle WHERE file_id=$1 AND account_id=$2 AND status<>'failed'
    AND LEAST($3::timestamptz,now()) <= COALESCE(finished_at,requested_at+interval '5 minutes'))`, f.ID, f.Account, f.SeenAt).Scan(&deleting); err != nil || deleting {
		return errors.New("云盘文件已清理或正在清理")
	}
	return nil
}
