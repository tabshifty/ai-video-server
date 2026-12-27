package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/services"
)

type shortIngestQueue struct {
	downloads  []int64
	importID   int64
	attempt    int
	input      models.CloudDownloadImportInput
	transcodes int
}

func (q *shortIngestQueue) EnqueueCloudDownload(id int64, retry int) error {
	q.downloads = append(q.downloads, id)
	return nil
}
func (q *shortIngestQueue) EnqueueCloudIngest(id int64, attempt int, input models.CloudDownloadImportInput) error {
	q.importID, q.attempt, q.input = id, attempt, input
	return nil
}
func (q *shortIngestQueue) EnqueueTranscode(_, path, _, _ string, _ bool) error {
	q.transcodes++
	_, err := os.Stat(path)
	return err
}
func (*shortIngestQueue) EnqueueScrapeMovie(string, string, string) error {
	return errors.New("不应刮削电影")
}
func (*shortIngestQueue) EnqueueScrapeAV(string, string, string) error {
	return errors.New("不应刮削 AV")
}

// 复用网盘浏览器桩，走真实选择令牌、PostgreSQL、文件探测、视频保存及转码投递。
func TestDriveIngestHTTP(t *testing.T) {
	db := tvHTTPTestPool(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	owner, group := uuid.New(), uuid.New()
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'admin','admin@test','secret')", owner)
	must(err)
	_, err = db.Exec(ctx, "INSERT INTO collections(id,name,normalized_name) VALUES($1,'旅途','旅途')", group)
	must(err)
	var writes atomic.Int32
	queue := &shortIngestQueue{}
	downloads, root := t.TempDir(), t.TempDir()
	tasks := repository.NewCloudDownloadRepository(db)
	batches := repository.NewCloudIngestBatchRepository(db)
	svc := services.NewCloudDownloadService(tasks, nil, downloads, queue, nil)
	svc.SetIngestBatchRepository(batches)
	api := &API{repo: repository.NewVideoRepository(db), drive: tvImportBrowser(t, &writes), driveTasks: tasks, cloudDownload: svc}
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("auth_user_id", owner) })
	r.GET("/files", api.driveBrowse)
	r.POST("/short-ingest-batches", api.driveShortIngest)
	call := func(method, path string, body any, want int) json.RawMessage {
		t.Helper()
		raw, err := json.Marshal(body)
		must(err)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var reply struct {
			Code int
			Msg  string
			Data json.RawMessage
		}
		must(json.Unmarshal(rec.Body.Bytes(), &reply))
		if reply.Code != want || strings.Contains(rec.Body.String(), "pc81") {
			t.Fatalf("响应异常 %d %s", reply.Code, reply.Msg)
		}
		return reply.Data
	}
	var page struct{ Items []cloud.DriveFile }
	must(json.Unmarshal(call("GET", "/files?dir=53&q=S02E08", nil, 0), &page))
	if len(page.Items) != 1 || page.Items[0].Token == "" {
		t.Fatal("未获得搜索结果")
	}
	file := gin.H{"token": page.Items[0].Token, "title": "山间", "file_id": "88", "pick_code": "wrong"}
	payload := gin.H{"video_type": "short", "title_mode": "filename", "tags": []string{"旅行"}, "collection_ids": []uuid.UUID{group}, "files": []gin.H{file, file, {"token": "expired"}}}
	submit := func() models.CloudDownloadBatchResult {
		t.Helper()
		body := call("POST", "/short-ingest-batches", payload, 0)
		if bytes.Contains(body, []byte(page.Items[0].Token)) {
			t.Fatal("响应泄露选择令牌")
		}
		var result models.CloudDownloadBatchResult
		must(json.Unmarshal(body, &result))
		return result
	}
	original := owner
	owner = uuid.New()
	if submit().Summary.Invalid != 3 {
		t.Fatal("跨管理员令牌被接受")
	}
	owner = original
	payload["video_type"] = "movie"
	call("POST", "/short-ingest-batches", payload, 1)
	payload["video_type"] = "short"
	if result := submit(); result.Summary.Submitted != 1 || result.Summary.Duplicate != 1 || result.Summary.Invalid != 1 || len(queue.downloads) != 1 || writes.Load() != 0 {
		t.Fatalf("错误地接收了文件或操作了云端 %+v", result.Summary)
	}
	if submit().Summary.SkippedActive != 1 || len(queue.downloads) != 1 {
		t.Fatal("重复选择导致重复下载")
	}
	task, err := tasks.GetByID(ctx, queue.downloads[0])
	must(err)
	if task.CloudFileID != "81" || task.PickCode != "pc81" || task.CloudUserID != "17" || task.IngestTitle != "山间" {
		t.Fatal("未使用服务端文件身份")
	}
	must(tasks.SetStatus(ctx, task.ID, models.CloudDownloadFailed, "", "网络中断"))
	file["title"] = "新批次标题"
	if submit().Summary.Retried != 1 || len(queue.downloads) != 2 || queue.downloads[1] != task.ID {
		t.Fatal("重新选择失败文件未复用原任务")
	}
	retried, err := tasks.GetByID(ctx, task.ID)
	must(err)
	if retried.IngestBatchID == nil || task.IngestBatchID == nil || *retried.IngestBatchID != *task.IngestBatchID || retried.IngestTitle != "山间" {
		t.Fatal("重试覆盖了原有预设")
	}
	summaries, err := batches.ListSummaries(ctx, 10)
	must(err)
	if len(summaries) != 1 || summaries[0].Counts.Members != 1 {
		t.Fatal("产生了空批次")
	}

	t.Run("自动入库", func(t *testing.T) {
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, tool := range []string{"ffmpeg", "ffprobe"} {
			if _, err := exec.LookPath(tool); err != nil {
				t.Skip("缺少 " + tool)
			}
		}
		path := filepath.Join(downloads, "115-1-片段.mkv")
		must(exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=s=160x90:d=1", "-c:v", "mpeg4", path).Run())
		must(tasks.SetLocalPath(ctx, task.ID, path))
		records := repository.NewCloudDownloadImportRepository(db)
		imp := services.NewCloudDownloadImportService(tasks, records, api.repo, services.NewUploadService(api.repo, downloads, root, nil), nil, queue, downloads, root, nil)
		imp.SetIngestBatchRepository(batches)
		if _, err := imp.Create(ctx, task.ID, models.CloudDownloadImportInput{Kind: "video", Type: "av"}, &owner); !errors.Is(err, models.ErrCloudImportInvalidInput) {
			t.Fatal("错误地允许以 AV 重试")
		}
		must(imp.AutoImportFromBatch(ctx, task.ID))
		if queue.input.Type != "short" || queue.input.Title != "山间" {
			t.Fatal("自动入库预设错误")
		}
		must(imp.Process(ctx, queue.importID, queue.attempt, queue.input))
		record, err := records.GetByTaskID(ctx, task.ID)
		must(err)
		if record.Status != "imported" || record.VideoID == nil || queue.transcodes != 1 {
			t.Fatalf("未触发入库或转码 %s %s", record.Status, record.ErrorMessage)
		}
		detail, err := api.repo.AdminVideoDetail(ctx, *record.VideoID)
		must(err)
		if !bytes.Contains(detail.Metadata, []byte(task.DeclaredName)) {
			t.Error("原始文件名被暂存名替换")
		}
		if detail.Type != "short" || detail.Title != "山间" || detail.CloudOnly || len(detail.Tags) != 1 || len(detail.Collections) != 1 {
			t.Fatal("视频或资料错误")
		}
	})
	if queue.transcodes > 0 && (submit().Summary.SkippedCompleted != 1 || len(queue.downloads) != 2 || queue.transcodes != 1) {
		t.Fatal("已完成的任务被重复下载或入库")
	}
}
