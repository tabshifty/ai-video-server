package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

func TestCloudVideoLifecycle(t *testing.T) {
	dsn := os.Getenv("CLOUD_VIDEO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("需要隔离 PostgreSQL 测试库")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(err)
	schema := "drive_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	check(err)
	defer pool.Close()
	exec := func(sql string, args ...any) { t.Helper(); _, err := pool.Exec(ctx, sql, args...); check(err) }
	exec("CREATE SCHEMA " + schema)
	defer exec("DROP SCHEMA " + schema + " CASCADE")
	paths, err := filepath.Glob("../../migrations/*.up.sql")
	check(err)
	for _, path := range paths {
		b, err := os.ReadFile(path)
		check(err)
		exec(strings.TrimPrefix(string(b), "\uFEFF"))
	}
	r := NewVideoRepository(pool)
	c := NewCloudDownloadRepository(pool)
	b := NewCloudIngestBatchRepository(pool)
	g := NewCloudDownloadFileDeletionRepository(pool)
	img, album, group := uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO images(id,title,original_path,stored_path) VALUES($1,'配图','','')`, img)
	exec(`INSERT INTO collections_images(id,name,normalized_name) VALUES($1,'图集','图集')`, album)
	exec(`INSERT INTO image_collections(image_id,collection_id) VALUES($1,$2)`, img, album)
	exec(`INSERT INTO collections(id,name,normalized_name) VALUES($1,'合集','合集')`, group)
	f := cloud.DriveFile{Account: "123", ID: "1234567890987654321", Name: "样片.mp4", Pick: "private", Size: 12345}
	in := CloudVideoInput{Type: "av", Tags: []string{"标签"}, Collections: []uuid.UUID{group}, Images: []uuid.UUID{img}, Albums: []uuid.UUID{album}, Actors: []string{"演员"}}
	id, dup, err := r.AddCloudVideo(ctx, nil, f, in, 0)
	check(err)
	again, skipped, err := r.AddCloudVideo(ctx, nil, f, in, 0)
	check(err)
	if dup || !skipped || again != id {
		t.Fatal("重复入库")
	}
	detail, err := r.GetVideoDetail(ctx, id, uuid.New())
	check(err)
	if !detail.CloudOnly || detail.Title != "样片" || len(detail.Tags) != 1 || len(detail.Actors) != 1 || detail.ImageCollection == nil || len(detail.Collections) != 1 {
		t.Fatalf("媒体关系丢失 %+v", detail)
	}
	release, err := r.LinkAV(ctx, id, "ABC-123", uuid.Nil, false)
	check(err)
	profile, err := r.AVProfile(ctx, id)
	check(err)
	if profile.Code != "ABC-123" || profile.ID != release {
		t.Fatal(profile)
	}
	profile.Fields = map[string]string{"overview": "共享简介"}
	check(r.SaveAV(ctx, profile))
	if r.SaveAV(ctx, profile) == nil {
		t.Fatal("没有拒绝过期修改")
	}
	check(r.EnqueueAV(ctx, id, uuid.New(), "missing", ""))
	check(r.EnqueueAV(ctx, id, uuid.New(), "missing", ""))
	job, err := r.ClaimAV(ctx)
	check(err)
	if job.Video != id {
		t.Fatal("任务未关联")
	}
	check(r.FinishAV(ctx, job, "成功", ""))
	detail, err = r.GetVideoDetail(ctx, id, uuid.New())
	check(err)
	if detail.Description != "共享简介" || detail.Title != "样片" || !detail.CloudOnly {
		t.Fatal(detail)
	}
	_, err = r.LinkAV(ctx, id, "", uuid.Nil, false)
	check(err)
	// 模拟队列表不可写。资料保存失败不能撤销视频发布。
	exec("ALTER TABLE av_jobs ADD CONSTRAINT fail_queue CHECK (state <> '等待') NOT VALID")
	failedFile := f
	failedFile.ID = "987654321"
	failedFile.Name = "ABC-123.mp4"
	queuedID, _, err := r.AddCloudVideo(ctx, nil, failedFile, CloudVideoInput{Type: "av", AVScrape: true}, 0)
	check(err)
	failedVideo, err := r.GetVideoByID(ctx, queuedID)
	check(err)
	if failedVideo.Status != "ready" || !strings.Contains(string(failedVideo.Metadata), "av_queue_error") {
		t.Fatal("入队失败时云视频状态异常")
	}
	exec("ALTER TABLE av_jobs DROP CONSTRAINT fail_queue")
	exec("DELETE FROM videos WHERE id=$1", queuedID)
	check(r.SetCloudCover(ctx, id, "cover.jpg"))
	admin, err := r.AdminVideoDetail(ctx, id)
	check(err)
	if !admin.CloudOnly || admin.ThumbnailPath != "cover.jpg" || len(admin.Collections) != 1 {
		t.Fatal("管理端未返回云端绑定、封面和合集")
	}
	var count int
	check(pool.QueryRow(ctx, "SELECT count(*) FROM video_images WHERE video_id=$1", id).Scan(&count))
	if count != 1 {
		t.Fatal("配图丢失")
	}
	used, err := g.Referenced(ctx, f.Account, f.ID)
	check(err)
	if !used {
		t.Fatal("未保护源文件")
	}
	check(r.QueueCloudCopy(ctx, id))
	rows, _, err := r.AdminListVideos(ctx, models.AdminVideoFilter{Page: 1, PageSize: 10})
	check(err)
	if len(rows) != 1 || !rows[0].CloudOnly || !rows[0].Localizing || rows[0].FileSize != f.Size {
		t.Fatal(rows)
	}
	claimed, attempt, err := r.ClaimCloudCopy(ctx)
	check(err)
	if claimed != id {
		t.Fatal("错误认领")
	}
	if r.PublishCloudCopy(ctx, id, uuid.New(), "wrong", 1, 1, 1, 1) == nil {
		t.Fatal("旧尝试覆盖")
	}
	check(r.TouchCloudCopy(ctx, id, attempt, true))
	_, err = r.CloudSource(ctx, id)
	check(err)
	check(r.QueueCloudCopy(ctx, id))
	_, attempt, err = r.ClaimCloudCopy(ctx)
	check(err)
	check(r.PublishCloudCopy(ctx, id, attempt, "saved.mp4", 12, 11, 640, 360))
	_, err = r.CloudSource(ctx, id)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("未切换到本地")
	}
	detail, err = r.GetVideoDetail(ctx, id, uuid.New())
	check(err)
	if detail.CloudOnly || detail.TranscodedPath != "saved.mp4" || len(detail.Tags) != 1 {
		t.Fatal("转本地破坏媒体资料")
	}
	batch, err := b.Create(ctx, models.CloudIngestBatch{VideoType: "movie", TitleMode: "filename", CloudOnly: true})
	check(err)
	task, created, err := c.CreateOrGet(ctx, models.CloudDownloadTask{CloudOnly: true, IngestBatchID: &batch.ID, InfoHash: strings.Repeat("a", 32), SourceURL: "ed2k://test", Protocol: "ed2k", Status: "pending", Source: "toolbox"})
	check(err)
	if !created || !task.CloudOnly || !batch.CloudOnly || task.IngestBatchID == nil {
		t.Fatal("存储模式未随任务提交")
	}
	f.ID = "234"
	f.Pick = "other"
	check(c.SetReady(ctx, task.ID, f.Pick, f.ID, "1", f.Account, 1))
	check(b.FinishCloud(ctx, task, f))
	task, err = c.GetByID(ctx, task.ID)
	check(err)
	if task.Status != "completed" || task.LocalPath != "" || task.DownloadTriggeredAt != nil {
		t.Fatal("未免落盘")
	}
	batches, err := b.ListSummaries(ctx, 10)
	check(err)
	if len(batches) != 1 || batches[0].Counts.Imported != 1 {
		t.Fatal(batches)
	}
}
