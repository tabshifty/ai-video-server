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
		n, err := repo.InsertTranscodingJob(ctx, video, nil, state)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	old, latest := job(id, "failed"), job(id, "failed")
	job(other, "failed")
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
		if err != nil || total != 3 || len(rows) != 3 || rows[0].ID <= latest || rows[0].Status != "success" || rows[0].VideoStatus != "ready" || rows[1].ID != latest || rows[1].Status != "failed" || rows[1].CanRetry {
			t.Fatalf("重试结果与历史记录不符 %v %v", rows, err)
		}
	})
}
