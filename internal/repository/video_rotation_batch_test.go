package repository

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"video-server/internal/models"
)

func TestRotationBatchPostgresSnapshotAndStop(t *testing.T) {
	pool := cleanupTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	repo := NewVideoRepository(pool)
	insert := func(title string) uuid.UUID {
		t.Helper()
		id := uuid.New()
		if _, err := pool.Exec(ctx, "INSERT INTO videos(id,title,type,status) VALUES($1,$2,'movie','ready')", id, title); err != nil {
			t.Fatal(err)
		}
		return id
	}
	first, second, third := insert("旋转第一条"), insert("旋转第二条"), insert("旋转第三条")
	ids, err := repo.RotationSelectionIDs(ctx, models.AdminVideoFilter{Keyword: "旋转"})
	if err != nil || len(ids) != 3 {
		t.Fatalf("快照 %v: %v", ids, err)
	}
	fourth := insert("旋转稍后入库")
	ids = slices.DeleteFunc(ids, func(id uuid.UUID) bool { return id == third })
	batchID, owner := uuid.New(), uuid.New()
	if err = repo.CreateRotationBatch(ctx, batchID, owner, ids, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	pending, err := repo.PendingRotationBatchPreviews(ctx, 10)
	if err != nil || len(pending) != 2 {
		t.Fatalf("预检 %v: %v", pending, err)
	}
	for _, item := range pending {
		if item.VideoID == third || item.VideoID == fourth {
			t.Fatalf("非快照成员进入预检 %v", item.VideoID)
		}
		if err = repo.SaveRotationBatchPreview(ctx, item, "ready", "版本", "", 100); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err = repo.ConfirmRotationBatch(ctx, batchID, owner, 90); err != nil {
			t.Fatal(err)
		}
	}
	if err = repo.ConfirmRotationBatch(ctx, batchID, owner, 180); !errors.Is(err, ErrRotationBatchState) {
		t.Fatalf("不应更改已确认角度: %v", err)
	}
	claimed, err := repo.ClaimRotationBatchItem(ctx, batchID)
	if err != nil || claimed.ID == uuid.Nil {
		t.Fatalf("领取 %v: %v", claimed, err)
	}
	job := models.VideoRotationJob{ID: claimed.ID, VideoID: claimed.VideoID, RequestedBy: owner, Angle: 90, Mode: "lossless"}
	if _, err = repo.CreateRotationForBatch(ctx, job, batchID); err != nil {
		t.Fatal(err)
	}
	if started, err := repo.StartRotation(ctx, job.ID); err != nil || !started {
		t.Fatalf("开始 %t: %v", started, err)
	}
	if err = repo.StopRotationBatch(ctx, batchID); err != nil {
		t.Fatal(err)
	}
	again, err := repo.ClaimRotationBatchItem(ctx, batchID)
	if err != nil || again.ID != claimed.ID {
		t.Fatalf("停止后必须只继续当前项 %v: %v", again, err)
	}
	if err = repo.CompleteRotationBatchItem(ctx, claimed, "failed", "临时空间不足"); err != nil {
		t.Fatal(err)
	}
	if item, err := repo.ClaimRotationBatchItem(ctx, batchID); err != nil || item.ID != uuid.Nil {
		t.Fatalf("批次仍可领取 %v: %v", item, err)
	}
	recent, err := repo.RecentRotationBatches(ctx)
	if err != nil || len(recent) != 1 || recent[0].FinishedAt == nil || recent[0].Counts.Failed != 1 || recent[0].Counts.Stopped != 1 {
		t.Fatalf("最近批次 %v: %v", recent, err)
	}
	retry := uuid.New()
	if err = repo.CreateRotationBatch(ctx, retry, owner, nil, batchID); err != nil {
		t.Fatal(err)
	}
	pending, err = repo.PendingRotationBatchPreviews(ctx, 10)
	if err != nil || len(pending) != 1 || pending[0].VideoID != claimed.VideoID || pending[0].Version != "版本" {
		t.Fatalf("重试预检 %v: %v", pending, err)
	}
	batch, items, count, err := repo.RotationBatchDetail(ctx, batchID, owner, "", 1, 10)
	if err != nil || batch.Angle != 90 || len(items) != 2 || count != 2 || (claimed.VideoID != first && claimed.VideoID != second) {
		t.Fatalf("批次明细 %v %v %v: %v", batch, items, count, err)
	}
	for _, item := range items {
		if item.Status == "failed" && item.Reason != "临时空间不足" {
			t.Fatalf("未保留失败原因 %v", item)
		}
	}
}

func TestRotationBatchPostgresStopBeforeWorkerStarts(t *testing.T) {
	pool := cleanupTestDB(t)
	ctx := context.Background()
	repo := NewVideoRepository(pool)
	owner := uuid.New()
	for _, admitted := range []bool{false, true} {
		id, video := uuid.New(), uuid.New()
		if _, err := pool.Exec(ctx, "INSERT INTO videos(id,title,type,status) VALUES($1,'等待执行','movie','ready')", video); err != nil {
			t.Fatal(err)
		}
		if err := repo.CreateRotationBatch(ctx, id, owner, []uuid.UUID{video}, uuid.Nil); err != nil {
			t.Fatal(err)
		}
		pending, err := repo.PendingRotationBatchPreviews(ctx, 10)
		if err != nil || len(pending) != 1 {
			t.Fatalf("预检 %v: %v", pending, err)
		}
		if err = repo.SaveRotationBatchPreview(ctx, pending[0], "ready", "版本", "", 100); err != nil {
			t.Fatal(err)
		}
		if err = repo.ConfirmRotationBatch(ctx, id, owner, 90); err != nil {
			t.Fatal(err)
		}
		item, err := repo.ClaimRotationBatchItem(ctx, id)
		if err != nil || item.ID == uuid.Nil {
			t.Fatalf("领取 %v: %v", item, err)
		}
		job := models.VideoRotationJob{ID: item.ID, VideoID: video, RequestedBy: owner, Angle: 90, Mode: "lossless"}
		if admitted {
			if _, err = repo.CreateRotationForBatch(ctx, job, id); err != nil {
				t.Fatal(err)
			}
		}
		if err = repo.StopRotationBatch(ctx, id); err != nil {
			t.Fatal(err)
		}
		if _, err = repo.CreateRotationForBatch(ctx, job, id); !errors.Is(err, ErrRotationBatchState) {
			t.Fatalf("停止后仍能创建作业：%v", err)
		}
		if started, err := repo.StartRotation(ctx, job.ID); err != nil || started {
			t.Fatalf("停止后仍能开始：%t %v", started, err)
		}
		batch, _, _, err := repo.RotationBatchDetail(ctx, id, owner, "", 1, 10)
		if err != nil || batch.FinishedAt == nil || batch.Counts.Stopped != 1 {
			t.Fatalf("停止结果 %v: %v", batch, err)
		}
	}
}
