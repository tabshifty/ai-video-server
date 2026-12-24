package repository

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
)

var ErrPreIngestSourceExists = errors.New("该文件已关联其他视频，请选择其他文件")

// CreatePreIngest creates the video only for the winner of the info_hash
// conflict. The worker must never observe the task before its video exists.
func (r *CloudIngestBatchRepository) CreatePreIngest(ctx context.Context, b models.CloudIngestBatch, t models.CloudDownloadTask) (models.CloudDownloadTask, bool, error) {
	if !b.PreIngest || !b.CloudOnly || t.IngestBatchID == nil || *t.IngestBatchID != b.ID || !t.CloudOnly || t.Protocol != "ed2k" {
		return t, false, errors.New("无效的预入库任务")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return t, false, err
	}
	defer tx.Rollback(ctx)
	task, created, err := NewCloudDownloadRepositoryWithTx(tx).CreateOrGet(ctx, t)
	if err != nil || !created {
		return task, false, err
	}
	id, err := insertCloudVideo(ctx, tx, task.CreatedBy, cloudBatchVideoInput(b, task), task.DeclaredName, "cloud_pending", 0)
	if err != nil {
		return task, false, err
	}
	if _, err = tx.Exec(ctx, `UPDATE cloud_download_tasks SET pre_video_id=$2 WHERE id=$1`, task.ID, id); err != nil {
		return task, false, err
	}
	task.PreVideoID = &id
	return task, true, tx.Commit(ctx)
}

func cloudBatchVideoInput(b models.CloudIngestBatch, t models.CloudDownloadTask) CloudVideoInput {
	in := CloudVideoInput{
		SkipMovieScrape: b.SkipMovieScrape, AVScrape: b.AVScrape, Type: b.VideoType, Title: t.IngestTitle, Description: b.Description,
		Tags: b.Tags, Collections: b.CollectionIDs, Actors: b.ActorNames, ActorIDs: b.ActorIDs, Site: b.SiteCategory,
	}
	if b.TitleMode == models.CloudIngestTitleUniform {
		in.Title = b.UniformTitle
	}
	if b.ImageCollectionID != nil {
		in.Albums = []uuid.UUID{*b.ImageCollectionID}
	}

	return in
}

func insertCloudVideo(ctx context.Context, tx pgx.Tx, owner *uuid.UUID, in CloudVideoInput, name, status string, duration int) (uuid.UUID, error) {
	if in.Type == "movie" || in.Type == "episode" {
		in.Site = ""
	} else if in.Site != "western" && in.Site != "fc2" {
		in.Site = "japanese"
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = strings.TrimSuffix(name, filepath.Ext(name))
	}
	if len([]rune(title)) > 200 {
		title = string([]rune(title)[:200])
	}

	id := uuid.New()
	meta, _ := json.Marshal(map[string]any{"source": "cloud_drive", "site_category": in.Site})
	var album *uuid.UUID
	if len(in.Albums) > 0 {
		album = &in.Albums[0]
	}
	_, err := tx.Exec(ctx, `INSERT INTO videos(id,user_id,type,title,description,status,original_path,transcoded_path,thumbnail_path,duration_seconds,width,height,metadata,image_collection_id)
 VALUES($1,$2,$3,$4,$5,$6,'','','',$7,0,0,$8,$9)`, id, owner, in.Type, title, in.Description, status, duration, meta, album)
	if err != nil {
		return uuid.Nil, err
	}

	return id, attachCloudMetadata(ctx, tx, id, in)
}
