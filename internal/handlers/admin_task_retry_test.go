package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"video-server/internal/models"
	"video-server/internal/queue"
	"video-server/internal/repository"
	"video-server/internal/services"
)

type retryQueue struct {
	taskEnqueuer
	calls   int
	err     error
	payload queue.TranscodePayload
}

func (q *retryQueue) EnqueueTranscode(p queue.TranscodePayload) error {
	q.calls++
	q.payload = p
	return q.err
}

func TestAdminTranscodeDiagnostics(t *testing.T) {
	db := adminMediaTestDB(t)
	ctx := context.Background()
	repo := repository.NewVideoRepository(db)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id, other := uuid.New(), uuid.New()
	_, err := db.Exec(ctx, "INSERT INTO videos(id,title,type,status) VALUES ($1,'测试一','short','failed'),($2,'测试二','short','failed')", id, other)
	check(err)
	job, err := repo.InsertTranscodingJob(ctx, id, nil, "running", 2)
	check(err)
	raw := "开头" + strings.Repeat("错误", 4096) + "末尾"
	check(repo.FinishTranscodingJob(ctx, job, "failed", raw, "validation"))
	_, err = repo.InsertTranscodingJob(ctx, other, nil, "failed", 0)
	check(err)
	_, err = repo.InsertTranscodingJob(ctx, other, nil, "running", 1)
	check(err)
	summary, err := repo.AdminTranscodeFailures(ctx, "")
	check(err)
	items, total, err := repo.AdminListTranscodingTasks(ctx, "unresolved", "", 1, 20)
	check(err)
	if summary != (models.TranscodeFailureSummary{Attempts: 2, Videos: 2, Unresolved: 1, Running: 1}) ||
		total != 1 || len(items) != 1 || items[0].ID != job || items[0].RetryCount != 2 || items[0].FailureKind != "validation" {
		t.Fatalf("失败统计或重试序号不符，%+v，%d", summary, total)
	}
	if s := items[0].Error; !strings.HasPrefix(s, "开头") || !strings.HasSuffix(s, "末尾") || !strings.Contains(s, "截短") || len(s) > 8192 {
		t.Fatal("未正确保留长日志首尾")
	}
	if _, err := repo.InsertTranscodingJob(ctx, other, nil, "pending", 0); err != nil {
		t.Fatal(err)
	}
	single, err := repo.AdminTranscodeFailures(ctx, other.String())
	check(err)
	if single.Pending != 1 || single.Running != 1 || single.Unresolved != 0 || single.Attempts != 1 {
		t.Fatalf("单片统计口径错误 %+v", single)
	}
	// 回滚和再次迁移不改历史内容，旧数据仍可查询。
	for _, direction := range []string{"down", "up"} {
		sql, err := os.ReadFile("../../migrations/0090_transcoding_diagnostics." + direction + ".sql")
		check(err)
		_, err = db.Exec(ctx, string(sql))
		check(err)
	}
	var saved string
	check(db.QueryRow(ctx, "SELECT error_message FROM transcoding_jobs WHERE id=$1 AND failure_kind IS NULL", job).Scan(&saved))
	if saved != raw {
		t.Fatal("历史报错被修改")
	}
}

func TestAdminRetryTranscode(t *testing.T) {
	db := adminMediaTestDB(t)
	ctx := context.Background()
	repo := repository.NewVideoRepository(db)
	q := &retryQueue{}
	api := &API{repo: repo, enqueuer: q, storageRoot: t.TempDir(), logger: slog.Default()}
	src := filepath.Join(api.storageRoot, "sample.mp4")
	id, other := uuid.New(), uuid.New()
	if _, err := db.Exec(ctx, "INSERT INTO videos(id,title,type,status,original_path) VALUES ($1,'失败样本','short','failed',$3),($2,'另一个样本','short','failed',$3)", id, other, src); err != nil {
		t.Fatal(err)
	}
	job := func(video uuid.UUID, state string) int64 {
		t.Helper()
		n, err := repo.InsertTranscodingJob(ctx, video, nil, state, 0)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	old, latest := job(id, "failed"), job(id, "failed")
	job(other, "failed")
	checkFailures := func(want int) {
		t.Helper()
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("GET", "/admin/tasks?video_id="+id.String()+"&status=unresolved&page_size=1", nil)
		api.AdminTasks(c)
		var payload struct {
			Data struct {
				Items []struct {
					ID    int64
					Count int `json:"video_failure_count"`
				}
				Total   int                                        `json:"total_count"`
				Summary struct{ Attempts, Videos, Unresolved int } `json:"failure_summary"`
			}
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		d := payload.Data
		if d.Total != want || len(d.Items) != want || d.Summary.Attempts != 2 || d.Summary.Videos != 1 || d.Summary.Unresolved != want || want == 1 && (d.Items[0].ID != latest || d.Items[0].Count != 2) {
			t.Fatal("同片失败统计或去重不符", rec.Body)
		}
	}
	checkFailures(1)
	list := func() []models.AdminTaskListItem {
		t.Helper()
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("GET", "/admin/tasks?video_id="+id.String()+"&status=failed", nil)
		api.AdminTasks(c)
		var resp struct {
			Data struct {
				Items []models.AdminTaskListItem
				Total int `json:"total_count"`
			}
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Data.Total != 2 || len(resp.Data.Items) != 2 {
			t.Fatalf("同片任务筛选错误 %s", rec.Body)
		}
		return resp.Data.Items
	}
	retry := func(n int64, video uuid.UUID, want bool) {
		t.Helper()
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(n)}}
		c.Request = httptest.NewRequest("POST", "/", strings.NewReader(`{"video_id":"`+video.String()+`"}`))
		api.AdminRetryTranscode(c)
		var resp struct {
			Code int
			Data struct{ Enqueued bool }
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || (resp.Code == 0) != want || resp.Data.Enqueued != want {
			t.Fatal(rec.Body)
		}
	}
	if rows := list(); !rows[0].CanRetry || rows[1].CanRetry {
		t.Fatal("仅当前失败作业可申请重试")
	}
	retry(latest, id, false) // 源文件缺失
	if err := os.WriteFile(src, []byte("测试样本"), 0600); err != nil {
		t.Fatal(err)
	}
	retry(old, id, false)
	retry(latest, other, false)
	if q.calls != 0 {
		t.Fatal("错误目标进入队列")
	}
	q.err = errors.New("模拟队列不可用")
	retry(latest, id, false)
	if !list()[0].CanRetry {
		t.Fatal("入队失败未回退")
	}
	q.err = nil
	retry(latest, id, true)
	checkFailures(0)
	retry(latest, id, false)
	if list()[0].CanRetry || q.calls != 2 || q.payload.VideoID != id.String() || q.payload.InputPath != src {
		t.Fatal("重复入队或目标错误")
	}
	t.Run("工作进程恢复并保留历史失败", func(t *testing.T) {
		if _, err := exec.LookPath("ffmpeg"); err != nil {
			t.Skip(err)
		}
		if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25:duration=2", "-c:v", "libx264", "-movflags", "+faststart", src).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		body, err := json.Marshal(q.payload)
		if err != nil {
			t.Fatal(err)
		}
		p := queue.NewProcessor(repo, services.NewTranscodeService(api.storageRoot), nil, nil, nil, api.logger, api.storageRoot)
		if err = p.HandleTranscode(ctx, asynq.NewTask(queue.TypeVideoTranscode, body)); err != nil {
			t.Fatal(err)
		}
		rows, total, err := repo.AdminListTranscodingTasks(ctx, "", id.String(), 1, 20)
		checkFailures(0)
		if err != nil || total != 3 || len(rows) != 3 || rows[0].ID <= latest || rows[0].Status != "success" || rows[0].VideoStatus != "ready" || rows[1].ID != latest || rows[1].Status != "failed" || rows[1].CanRetry {
			t.Fatalf("重试结果与历史记录不符 %v %v", rows, err)
		}
	})
}
