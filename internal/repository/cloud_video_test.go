package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

func cloudVideoTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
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
	t.Cleanup(pool.Close)
	exec := func(sql string, args ...any) { t.Helper(); _, err := pool.Exec(ctx, sql, args...); check(err) }
	exec("CREATE SCHEMA " + schema)
	t.Cleanup(func() { exec("DROP SCHEMA " + schema + " CASCADE") })
	paths, err := filepath.Glob("../../migrations/*.up.sql")
	check(err)
	for _, path := range paths {
		b, err := os.ReadFile(path)
		check(err)
		exec(strings.TrimPrefix(string(b), "\uFEFF"))
	}
	return pool
}

func TestCloudVideoLifecycle(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) { t.Helper(); _, err := pool.Exec(ctx, sql, args...); check(err) }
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
	frame := "/videos/" + id.String() + "/cloud-frame-" + uuid.NewString() + ".jpg"
	check(r.SetCloudFrame(ctx, id, frame))
	check(r.SetCloudFrame(ctx, id, frame))
	art := uuid.New()
	_, err = r.LinkAV(ctx, id, "ABC-123", release, false)
	check(err)
	profile, err = r.AVProfile(ctx, id)
	check(err)
	profile.Fields["cover"] = art.String()
	profile.Artwork = []models.AVArtwork{{ID: art, Kind: "poster"}}
	check(r.SaveAV(ctx, profile))
	if err := r.SetCloudFrame(ctx, id, frame); !errors.Is(err, ErrCloudFrameBlocked) {
		t.Fatal("不能覆盖独立资料海报", err)
	}
	detail, err = r.GetVideoDetail(ctx, id, uuid.New())
	check(err)
	want := "/api/v1/videos/" + id.String() + "/av-images/" + art.String()
	if detail.AV["cover"] != want || avPosterURL(id, frame, art.String()) != want {
		t.Fatal("后刮削的海报应优先于截图")
	}
	exec("DELETE FROM av_bindings WHERE video_id=$1", id)
	check(r.SetCloudCover(ctx, id, "cover.jpg"))
	if err := r.SetCloudFrame(ctx, id, frame); !errors.Is(err, ErrCloudFrameBlocked) {
		t.Fatal("不能覆盖已上传或刮削的封面", err)
	}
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
	// 普通下载任务也能从网盘单独入库，任务本身没有云端导入回执。
	exec(`INSERT INTO cloud_download_tasks (source,protocol,info_hash,source_url,status,cloud_user_id,cloud_file_id)
 VALUES ('toolbox','ed2k','local','ed2k://local','completed',$1,$2),
        ('toolbox','ed2k','other','ed2k://other','completed','456',$2)`, f.Account, f.ID)
	checkPlayback := func(linked bool) {
		t.Helper()
		tasks, _, err := c.List(ctx, models.CloudDownloadFilter{Status: "completed"}, 1, 10)
		check(err)
		if len(tasks) != 2 || tasks[0].CloudPlaybackLinked || tasks[1].CloudPlaybackLinked != linked {
			t.Fatalf("云盘播放关联应区分账号和转本地状态，期望关联=%t，实际任务=%+v", linked, tasks)
		}
	}
	checkPlayback(true)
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
	checkPlayback(false)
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
	if !task.CloudPlaybackLinked {
		t.Fatal("免落盘任务未标记云盘播放关联")
	}
	if task.Status != "completed" || task.LocalPath != "" || task.DownloadTriggeredAt != nil {
		t.Fatal("未免落盘")
	}
	batches, err := b.ListSummaries(ctx, 10)
	check(err)
	if len(batches) != 1 || batches[0].Counts.Imported != 1 {
		t.Fatal(batches)
	}
}

func TestCloudPreIngestLifecycle(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	videos := NewVideoRepository(pool)
	tasks := NewCloudDownloadRepository(pool)
	batches := NewCloudIngestBatchRepository(pool)
	batch, err := batches.Create(ctx, models.CloudIngestBatch{CloudOnly: true, PreIngest: true, AVScrape: true, VideoType: "av", TitleMode: "filename", Tags: []string{"标签"}, ActorNames: []string{"演员"}})
	check(err)
	uploader := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users(id,username,email,password_hash,role) VALUES($1,'pre-ingest','pre-ingest@localhost','unused','admin')`, uploader)
	check(err)
	newTask := func(hash string) models.CloudDownloadTask {
		return models.CloudDownloadTask{CloudOnly: true, IngestBatchID: &batch.ID, InfoHash: strings.Repeat(hash, 32), SourceURL: "ed2k://test", DeclaredName: "原文件.mp4", CreatedBy: &uploader, IngestTitle: "标题", Protocol: "ed2k", Status: "pending", Source: "toolbox"}
	}
	count := func(query string, want int, args ...any) {
		t.Helper()
		var got int
		check(pool.QueryRow(ctx, query, args...).Scan(&got))
		if got != want {
			t.Fatalf("%s 返回 %d，预期 %d", query, got, want)
		}
	}
	// 关联失败时不能留下没有视频的任务或不完整的视频。
	invalid := batch
	invalid.ActorIDs = []uuid.UUID{uuid.New()}
	if _, _, e := batches.CreatePreIngest(ctx, invalid, newTask("b")); e == nil {
		t.Fatal("失效演员应回滚")
	}
	count("SELECT count(*) FROM cloud_download_tasks", 0)
	count("SELECT count(*) FROM videos", 0)
	task, created, err := batches.CreatePreIngest(ctx, batch, newTask("b"))
	check(err)
	if !created || task.PreVideoID == nil {
		t.Fatal("未预建视频")
	}
	id := *task.PreVideoID
	again, created, err := batches.CreatePreIngest(ctx, batch, newTask("b"))
	check(err)
	if created || again.ID != task.ID || again.PreVideoID == nil || *again.PreVideoID != id {
		t.Fatal("重复任务未复用")
	}
	count("SELECT count(*) FROM videos", 1)
	count("SELECT count(*) FROM av_jobs", 0)
	count("SELECT count(*) FROM video_cloud_sources", 0)
	count("SELECT count(*) FROM cloud_download_imports", 0)
	admin, err := videos.AdminVideoDetail(ctx, id)
	check(err)
	if admin.Status != "cloud_pending" || admin.Title != "标题" || len(admin.Tags) != 1 || len(admin.Actors) != 1 {
		t.Fatal(admin)
	}
	if _, e := videos.GetVideoDetail(ctx, id, uuid.New()); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatalf("过早发布 %v", e)
	}
	uploads, total, err := videos.GetUploadedVideos(ctx, uploader, 10, 0)
	check(err)
	if total != 0 || len(uploads) != 0 {
		t.Fatal("待关联记录出现在我的上传")
	}
	if e := videos.AdminUpdateVideoStatus(ctx, id, "ready"); e == nil {
		t.Fatal("允许提前发布")
	}
	check(videos.AdminUpdateVideo(ctx, id, "修改后", "简介", "", []string{"编辑后"}, nil, "", nil, nil, false, nil, false, nil, false, "", nil))
	f := cloud.DriveFile{Account: "123", ID: "500", Pick: "pick", Name: "视频.mp4", Duration: 123}
	if _, e := videos.BindPreIngest(ctx, uuid.New(), task.ID, f); e == nil {
		t.Fatal("进行中允许手动抢占")
	}
	check(tasks.SetStatus(ctx, task.ID, "failed", "", "下载失败"))
	won, err := tasks.BumpRetry(ctx, task.ID)
	check(err)
	if !won {
		t.Fatal("重试失败")
	}
	check(tasks.SetReady(ctx, task.ID, f.Pick, f.ID, "1", f.Account, 1))
	check(batches.FinishCloud(ctx, task, f))
	detail, err := videos.GetVideoDetail(ctx, id, uuid.New())
	check(err)
	if !detail.CloudOnly || detail.Title != "修改后" || detail.Duration != 123 || len(detail.Tags) != 1 || detail.Tags[0] != "编辑后" {
		t.Fatal(detail)
	}
	count("SELECT count(*) FROM videos", 1)
	count("SELECT count(*) FROM av_jobs WHERE video_id=$1", 1, id)
	count("SELECT count(*) FROM cloud_download_imports WHERE video_id=$1 AND task_id=$2", 1, id, task.ID)

	batch, err = batches.Create(ctx, models.CloudIngestBatch{CloudOnly: true, PreIngest: true, VideoType: "movie", TitleMode: "uniform", UniformTitle: "电影"})
	check(err)
	second, _, err := batches.CreatePreIngest(ctx, batch, newTask("c"))
	check(err)
	check(tasks.SetStatus(ctx, second.ID, "blocked", "login_required", "未登录"))
	if _, e := videos.BindPreIngest(ctx, uuid.New(), second.ID, f); !errors.Is(e, ErrPreIngestSourceExists) {
		t.Fatalf("重复文件未拒绝 %v", e)
	}
	count("SELECT count(*) FROM videos WHERE status='cloud_pending' AND title='电影'", 1)
	f.ID = "501"
	owner := uuid.New()
	bound, err := videos.BindPreIngest(ctx, owner, second.ID, f)
	check(err)
	if bound != *second.PreVideoID {
		t.Fatal("手动关联改变视频 ID")
	}
	check(tasks.SetReady(ctx, second.ID, "late", "502", "1", f.Account, 1))
	check(tasks.SetStatus(ctx, second.ID, "failed", "", "迟到的失败"))
	if _, e := videos.BindPreIngest(ctx, owner, second.ID, f); e == nil {
		t.Fatal("重复手动关联成功")
	}
	count("SELECT count(*) FROM cloud_download_tasks WHERE id=$1 AND status='completed' AND blocked_reason IS NULL AND error_message IS NULL AND cloud_file_id='501' AND cloud_parent_id IS NULL", 1, second.ID)
	count("SELECT count(*) FROM video_cloud_sources WHERE video_id=$1 AND file_id='501'", 1, bound)
	count("SELECT count(*) FROM av_jobs", 1)

	third, _, err := batches.CreatePreIngest(ctx, batch, newTask("d"))
	check(err)
	_, err = pool.Exec(ctx, "DELETE FROM videos WHERE id=$1", third.PreVideoID)
	check(err)
	f.ID = "502"
	check(tasks.SetReady(ctx, third.ID, f.Pick, f.ID, "1", f.Account, 1))
	if e := batches.FinishCloud(ctx, third, f); e == nil {
		t.Fatal("已删除的视频被重新创建")
	}
	count("SELECT count(*) FROM videos", 2)
}

func TestCloudPreIngestConcurrentBindingAndRollback(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	videos := NewVideoRepository(pool)
	tasks := NewCloudDownloadRepository(pool)
	batches := NewCloudIngestBatchRepository(pool)
	b, err := batches.Create(ctx, models.CloudIngestBatch{CloudOnly: true, PreIngest: true, VideoType: "av", TitleMode: "filename"})
	check(err)
	task, _, err := batches.CreatePreIngest(ctx, b, models.CloudDownloadTask{CloudOnly: true, IngestBatchID: &b.ID, InfoHash: strings.Repeat("e", 32), SourceURL: "ed2k://test", DeclaredName: "样片.mp4", Protocol: "ed2k", Status: "pending", Source: "toolbox"})
	check(err)
	down, err := os.ReadFile("../../migrations/0063_cloud_pre_ingest.down.sql")
	check(err)
	if _, err = pool.Exec(ctx, string(down)); err == nil {
		t.Fatal("仍有待关联视频时允许回滚")
	}
	check(tasks.SetStatus(ctx, task.ID, "failed", "", "失败"))
	results := make(chan error, 2)
	for _, file := range []string{"601", "602"} {
		go func() {
			_, err := videos.BindPreIngest(ctx, uuid.New(), task.ID, cloud.DriveFile{ID: file, Account: "12", Pick: "pick", Name: "样片.mp4"})
			results <- err
		}()
	}
	if first, second := <-results, <-results; (first == nil) == (second == nil) {
		t.Fatalf("两次关联应只有一次成功 %v %v", first, second)
	}
	var ok bool
	check(pool.QueryRow(ctx, `SELECT v.status='ready' AND v.title='样片' AND t.cloud_file_id=s.file_id
 AND NOT EXISTS(SELECT 1 FROM av_jobs WHERE video_id=v.id)
 FROM videos v JOIN cloud_download_tasks t ON t.pre_video_id=v.id
 JOIN video_cloud_sources s ON s.video_id=v.id
 JOIN cloud_download_imports i ON i.task_id=t.id AND i.video_id=v.id WHERE t.id=$1`, task.ID).Scan(&ok))
	if !ok {
		t.Fatal("手动关联未保留原视频、未同步文件或意外刮削")
	}
	_, err = pool.Exec(ctx, string(down))
	check(err)
	if _, err = videos.CloudSource(ctx, *task.PreVideoID); err != nil {
		t.Fatal("回滚后已发布视频不可用", err)
	}
}

func TestCloudVideoEntries(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	repo := NewVideoRepository(pool)
	sha := strings.Repeat("ab", 20)
	first := cloud.DriveFile{Account: "account-private", ID: "101", Pick: "pick-private", Name: "影片.mp4", SHA: sha}
	id, _, err := repo.AddCloudVideo(ctx, nil, first, CloudVideoInput{Type: "av"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	second := first
	second.ID, second.SHA = "102", ""
	secondID, _, err := repo.AddCloudVideo(ctx, nil, second, CloudVideoInput{Type: "movie"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "UPDATE video_cloud_sources SET localized=true WHERE video_id=$1", secondID); err != nil {
		t.Fatal(err)
	}

	conflict := second
	conflict.SHA = sha
	existing, skipped, err := repo.AddCloudVideo(ctx, nil, conflict, CloudVideoInput{Type: "movie"}, 0)
	if err != nil || !skipped || existing != secondID {
		t.Fatalf("入库未优先复用同文件记录 %v %v %v", existing, skipped, err)
	}

	cases := []struct {
		name  string
		file  cloud.DriveFile
		match string
		want  uuid.UUID
	}{
		{"同文件改名", cloud.DriveFile{ID: "101", Account: first.Account, Name: "已改名.mkv", Token: "preview-token"}, "file_id", id},
		{"同内容", cloud.DriveFile{ID: "103", Account: first.Account, SHA: " " + strings.ToUpper(sha) + " "}, "sha1", id},
		{"同名无哈希", cloud.DriveFile{ID: "104", Account: first.Account, Name: first.Name}, "", uuid.Nil},
		{"不同账号", cloud.DriveFile{ID: "101", Account: "other", SHA: sha}, "", uuid.Nil},
		{"目录", cloud.DriveFile{ID: "101", Account: first.Account, Folder: true}, "", uuid.Nil},
		{"已转本地", second, "file_id", secondID},
		{"文件标识优先", conflict, "file_id", secondID},
		{"原文件", first, "file_id", id},
	}
	files := make([]cloud.DriveFile, len(cases))
	for i, c := range cases {
		files[i] = c.file
	}
	rows, err := repo.CloudVideoEntries(ctx, files)
	if err != nil || len(rows) != len(files) {
		t.Fatalf("查询选片列表 %v %v", rows, err)
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			row := rows[i]
			if row.DriveFile != c.file {
				t.Fatal("文件顺序或原始字段发生改变")
			}
			if c.match == "" {
				if row.Link != nil {
					t.Fatalf("误关联 %+v", row.Link)
				}
			} else if row.Link == nil || row.Link.Match != c.match || row.Link.VideoID != c.want || row.Link.Title != "影片" {
				t.Fatalf("关联不符 %+v", row.Link)
			}
		})
	}
	b, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{first.Account, first.Pick, sha, strings.ToUpper(sha)} {
		if strings.Contains(string(b), private) {
			t.Fatal("列表泄露网盘内部标识")
		}
	}
	if !strings.Contains(string(b), `"token":"preview-token"`) || !strings.Contains(string(b), `"link":null`) || !strings.Contains(string(b), `"video_id":"`+id.String()+`"`) {
		t.Fatal("选片返回值不完整")
	}
}

func TestCloudDriveRecycle(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	owner := uuid.New()
	f := cloud.DriveFile{Account: "25", ID: "100", Name: "视频.mp4", Pick: "x", SHA: strings.Repeat("a", 40), Parent: "0"}
	in := CloudVideoInput{Type: "movie"}
	if _, _, err := r.AddCloudVideo(ctx, nil, f, in, 0); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"100", "101"} {
		f.ID = id
		if err := r.ClaimDriveRecycle(ctx, owner, f); err == nil {
			t.Fatal("未保护已关联视频或同内容文件")
		}
	}
	f.SHA = ""
	if err := r.ClaimDriveRecycle(ctx, owner, f); err != nil {
		t.Fatal(err)
	}
	if err := r.ClaimDriveRecycle(ctx, owner, f); err == nil {
		t.Fatal("重复回收")
	}
	if _, _, err := r.AddCloudVideo(ctx, nil, f, in, 0); err == nil {
		t.Fatal("删除中仍能关联")
	}
	if err := r.FinishDriveRecycle(ctx, f, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.AddCloudVideo(ctx, nil, f, in, 0); err == nil {
		t.Fatal("已回收仍能关联")
	}
	f.SeenAt = time.Now()
	if _, _, err := r.AddCloudVideo(ctx, nil, f, in, 0); err != nil {
		t.Fatal("恢复后重新选取失败", err)
	}
	f.ID = "102"
	if err := r.ClaimDriveRecycle(ctx, owner, f); err != nil {
		t.Fatal(err)
	}
	if err := r.FinishDriveRecycle(ctx, f, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.AddCloudVideo(ctx, nil, f, in, 0); err != nil {
		t.Fatal(err)
	}
}

func TestVideoRecycleOnlyOwnSource(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	downloads := NewCloudDownloadFileDeletionRepository(pool)
	owner := uuid.New()
	f := cloud.DriveFile{Account: "25", ID: "32", Parent: "0", Pick: "pick", Name: "影片.mp4", SHA: strings.Repeat("a", 40)}
	id, _, err := r.AddCloudVideo(ctx, nil, f, CloudVideoInput{Type: "av"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE video_cloud_sources SET localized=true WHERE video_id=$1", id); err != nil {
		t.Fatal(err)
	}
	copyFile := f
	copyFile.ID = "33"
	if !errors.Is(r.ClaimVideoRecycle(ctx, owner, id, copyFile), ErrDriveRecycleBlocked) ||
		!errors.Is(r.ClaimVideoRecycle(ctx, owner, uuid.New(), f), ErrDriveRecycleBlocked) ||
		!errors.Is(r.ClaimDriveRecycle(ctx, owner, f), ErrDriveRecycleBlocked) {
		t.Fatal("同内容副本、其他视频或选择器绕过了来源保护")
	}
	if err := r.ClaimVideoRecycle(ctx, owner, id, f); err != nil {
		t.Fatal(err)
	}
	if _, err := downloads.Referenced(ctx, f.Account, f.ID); !errors.Is(err, models.ErrCloudFileDeleteInProgress) {
		t.Fatalf("转本地后云下载入口仍可并发回收同一个文件 %v", err)
	}
	if err := r.FinishDriveRecycle(ctx, f, false); err != nil {
		t.Fatal(err)
	}
	if used, err := downloads.Referenced(ctx, f.Account, f.ID); used || err != nil {
		t.Fatalf("明确失败后应恢复原清理规则 %v", err)
	}
}

func TestDriveMagnetCompletion(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewCloudDownloadRepository(pool)
	hash := strings.Repeat("a", 40)
	task, created, err := r.CreateOrGet(ctx, models.CloudDownloadTask{
		CloudOnly: true, Source: "manual", Protocol: "magnet", InfoHash: hash,
		SourceURL: "magnet:?xt=urn:btih:" + hash, Status: "pending", DeclaredName: "误导.mp4",
	})
	if err != nil || !created {
		t.Fatal(err)
	}
	result := models.CloudDownloadTask{CloudFileID: "5123456789123456789", CloudParentID: "1", CloudUserID: "18", DeclaredName: "合集"}
	if err = r.CompleteMagnet(ctx, task.ID, result); err != nil {
		t.Fatal(err)
	}
	if err = r.CompleteMagnet(ctx, task.ID, models.CloudDownloadTask{}); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetByID(ctx, task.ID)
	if err != nil || !got.DriveMagnet() || got.Status != "completed" || got.DeclaredName != "合集" || got.CloudFileID != result.CloudFileID || got.CloudUserID != "18" || got.LocalPath != "" || got.FinishedAt == nil {
		t.Fatal(got, err)
	}
}

func TestDriveRecycleConcurrentPublish(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	for i := 1; i <= 8; i++ {
		f := cloud.DriveFile{Account: "5", ID: strconv.Itoa(i), Name: "影片.mp4", Pick: "p", Parent: "0", SeenAt: time.Now()}
		start := make(chan struct{})
		done := make(chan error, 1)
		go func() {
			<-start
			done <- r.ClaimDriveRecycle(ctx, uuid.New(), f)
		}()
		close(start)
		_, _, pubErr := r.AddCloudVideo(ctx, nil, f, CloudVideoInput{Type: "movie"}, 0)
		recycleErr := <-done
		if (pubErr == nil) == (recycleErr == nil) {
			t.Fatalf("回收和关联必须只有一个成功：%v / %v", pubErr, recycleErr)
		}
	}
}
