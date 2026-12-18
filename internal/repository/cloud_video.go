package repository

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

type CloudVideoInput struct {
	AVScrape    bool        `json:"av_scrape"`
	Type        string      `json:"type"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Site        string      `json:"site_category"`
	Tags        []string    `json:"tags"`
	Collections []uuid.UUID `json:"collection_ids"`
	Albums      []uuid.UUID `json:"album_ids"`
	Images      []uuid.UUID `json:"image_ids"`
	Actors      []string    `json:"actor_names"`
	ActorIDs    []uuid.UUID `json:"actor_ids"`
}

func (r *VideoRepository) CloudSource(ctx context.Context, id uuid.UUID) (cloud.DriveFile, error) {
	var f cloud.DriveFile
	err := r.pool.QueryRow(ctx, `SELECT account_id,file_id,pick_code,file_name,file_size,sha1 FROM video_cloud_sources s JOIN videos v ON v.id=s.video_id WHERE video_id=$1 AND NOT localized AND v.status='ready' AND v.type IN ('movie','av')`, id).Scan(&f.Account, &f.ID, &f.Pick, &f.Name, &f.Size, &f.SHA)
	return f, err
}

func (r *VideoRepository) AddCloudVideo(ctx context.Context, owner *uuid.UUID, f cloud.DriveFile, in CloudVideoInput, taskID int64) (uuid.UUID, bool, error) {
	if !f.Valid() || (in.Type != "av" && in.Type != "movie") {
		return uuid.Nil, false, errors.New("仅支持电影和 AV 单视频")
	}
	if in.Type == "movie" {
		in.Site = ""
	} else if in.Site != "western" && in.Site != "fc2" {
		in.Site = "japanese"
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = strings.TrimSuffix(f.Name, filepath.Ext(f.Name))
	}
	if len([]rune(title)) > 200 {
		title = string([]rune(title)[:200])
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, false, err
	}
	defer tx.Rollback(ctx)
	// 与回收站删除前的检查串行，先认领删除的文件不得新增引用。
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, f.ID); err != nil {
		return uuid.Nil, false, err
	}
	var deleting bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cloud_download_file_deletions WHERE file_id=$1 AND status IN ('deleting','deleted'))`, f.ID).Scan(&deleting); err != nil || deleting {
		return uuid.Nil, false, errors.New("云盘文件已清理或正在清理")
	}
	sha := strings.ToLower(strings.TrimSpace(f.SHA))
	if len(sha) != 40 {
		sha = ""
	}
	var id uuid.UUID
	var existingType string
	err = tx.QueryRow(ctx, `SELECT s.video_id,v.type FROM video_cloud_sources s JOIN videos v ON v.id=s.video_id
 WHERE account_id=$1 AND (file_id=$2 OR ($3<>'' AND sha1=$3)) FOR UPDATE OF v`, f.Account, f.ID, sha).Scan(&id, &existingType)
	duplicate := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, err
	}
	if duplicate && existingType != in.Type {
		return uuid.Nil, false, errors.New("已有不同类型的视频")
	}
	if !duplicate {
		id = uuid.New()
		meta, _ := json.Marshal(map[string]any{"source": "cloud_drive", "site_category": in.Site})
		var album *uuid.UUID
		if len(in.Albums) > 0 {
			album = &in.Albums[0]
		}
		_, err = tx.Exec(ctx, `INSERT INTO videos(id,user_id,type,title,description,status,original_path,transcoded_path,thumbnail_path,duration_seconds,width,height,metadata,image_collection_id)
 VALUES($1,$2,$3,$4,$5,'ready','','','',$6,0,0,$7,$8)`, id, owner, in.Type, title, in.Description, f.Duration, meta, album)
		if err != nil {
			return uuid.Nil, false, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO video_cloud_sources(video_id,account_id,file_id,pick_code,file_name,file_size,sha1) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, f.Account, f.ID, f.Pick, f.Name, f.Size, sha)
		if err != nil {
			return uuid.Nil, false, err
		}
		if err = attachCloudMetadata(ctx, tx, id, in); err != nil {
			return uuid.Nil, false, err
		}
	}
	if taskID > 0 {
		status := "imported"
		if duplicate {
			status = "skipped_existing"
		}
		_, err = tx.Exec(ctx, `INSERT INTO cloud_download_imports(task_id,kind,status,video_id,created_by,imported_at)
 VALUES($1,'video',$2,$3,$4,now()) ON CONFLICT(task_id) DO NOTHING`, taskID, status, id, owner)
		if err != nil {
			return uuid.Nil, false, err
		}
		tag, e := tx.Exec(ctx, `UPDATE cloud_download_tasks SET status='completed',finished_at=now(),updated_at=now() WHERE id=$1 AND cloud_only AND status='ready' AND cloud_file_id=$2 AND cloud_user_id=$3`, taskID, f.ID, f.Account)
		if e != nil || tag.RowsAffected() != 1 {
			return uuid.Nil, false, errors.New("云端任务已变化")
		}
	}
	if in.AVScrape && in.Type == "av" && !duplicate {
		// 保存点隔离任务写入失败，云端播放发布不依赖任务成功。
		sub, e := tx.Begin(ctx)
		if e != nil {
			return id, duplicate, e
		}
		if _, e = sub.Exec(ctx, `INSERT INTO av_jobs(video_id,batch,mode) VALUES($1,$2,'missing')`, id, uuid.New()); e != nil {
			if err = sub.Rollback(ctx); err != nil {
				return id, duplicate, err
			}
			if _, err = tx.Exec(ctx, `UPDATE videos SET metadata=metadata||'{"av_queue_error":true}'::jsonb WHERE id=$1`, id); err != nil {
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
	var used bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM video_cloud_sources WHERE account_id=$1 AND file_id=$2 AND NOT localized)`, account, file).Scan(&used)
	return used, err
}

func (r *CloudIngestBatchRepository) FinishCloud(ctx context.Context, t models.CloudDownloadTask, f cloud.DriveFile) error {
	if t.IngestBatchID == nil {
		return errors.New("缺少入库批")
	}
	b, err := r.GetByID(ctx, *t.IngestBatchID)
	if err != nil {
		return err
	}
	in := CloudVideoInput{AVScrape: b.AVScrape, Type: b.VideoType, Title: t.IngestTitle, Description: b.Description, Tags: b.Tags, Collections: b.CollectionIDs, Actors: b.ActorNames, ActorIDs: b.ActorIDs, Site: b.SiteCategory}
	if b.TitleMode == models.CloudIngestTitleUniform {
		in.Title = b.UniformTitle
	}
	if b.ImageCollectionID != nil {
		in.Albums = []uuid.UUID{*b.ImageCollectionID}
	}
	_, _, err = NewVideoRepository(r.pool).AddCloudVideo(ctx, t.CreatedBy, f, in, t.ID)
	return err
}

func (r *VideoRepository) QueueCloudCopy(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `UPDATE video_cloud_sources SET local_state='queued',touched_at=now()
 WHERE video_id=$1 AND NOT localized AND local_state IN ('idle','failed') AND EXISTS(SELECT 1 FROM videos WHERE id=$1 AND status='ready')`, id)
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
