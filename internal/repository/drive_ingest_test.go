package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

func TestDriveIngestIdentityAndRecycle(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	batches := NewCloudIngestBatchRepository(pool)
	tasks := NewCloudDownloadRepository(pool)
	videos := NewVideoRepository(pool)
	owner := uuid.New()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, direction := range []string{"down", "up"} {
		_, err := pool.Exec(ctx, readMigrationForTest(t, "0085_drive_short_ingest."+direction+".sql"))
		must(err)
	}
	b, err := batches.Create(ctx, models.CloudIngestBatch{TitleMode: "filename", VideoType: "short", CreatedBy: &owner})
	must(err)
	f := cloud.DriveFile{Account: "17", ID: "81", Pick: "private", Parent: "53", SHA: strings.Repeat("a", 40), Name: "片段.mp4", Size: 500, SeenAt: time.Now()}
	first, fresh, err := batches.CreateDriveTask(ctx, b, f, "片段")
	must(err)
	if !fresh || first.ID <= 0 {
		t.Fatal("没有创建任务")
	}
	task, err := tasks.GetByID(ctx, first.ID)
	must(err)
	if task.Protocol != "drive" || task.SourceURL != "" || task.CloudOnly || task.IngestBatchID == nil || *task.IngestBatchID != b.ID || task.IngestTitle != "片段" || task.Status != "pending" ||
		task.PickCode != f.Pick || task.CloudUserID != f.Account || task.CloudFileID != f.ID || task.CloudParentID != f.Parent || task.DriveSHA1 != f.SHA || task.DeclaredSize == nil || *task.DeclaredSize != 500 {
		t.Fatal("未持久化原账号、文件和入库批")
	}
	raw, err := json.Marshal(task)
	must(err)
	if strings.Contains(string(raw), f.Pick) || strings.Contains(string(raw), f.SHA) {
		t.Fatal("下载凭据或文件摘要泄漏")
	}
	if err = videos.ClaimDriveRecycle(ctx, owner, f); !errors.Is(err, ErrDriveRecycleBlocked) {
		t.Fatalf("待下载文件可被回收 %v", err)
	}
	if used, err := NewCloudDownloadFileDeletionRepository(pool).Referenced(ctx, f.Account, f.ID); err != nil || !used {
		t.Fatalf("其他任务仍可回收 %v", err)
	}
	again, fresh, err := batches.CreateDriveTask(ctx, b, f, "重复")
	must(err)
	if fresh || again.ID != first.ID || again.IngestTitle != "片段" {
		t.Fatal("重复请求覆盖了原任务")
	}
	second := f
	second.Account = "18"
	if other, fresh, err := batches.CreateDriveTask(ctx, b, second, "其他账号"); err != nil || !fresh || other.ID == first.ID {
		t.Fatalf("账号间文件互相覆盖 %v", err)
	}
	must(tasks.SetLocalPath(ctx, task.ID, "115-1-片段.mp4"))
	must(videos.ClaimDriveRecycle(ctx, owner, f))
	if _, _, err := batches.CreateDriveTask(ctx, b, f, "回收中"); err == nil {
		t.Fatal("接受了回收中的文件")
	}
	f.ID = "82"
	_, _, err = videos.AddCloudVideo(ctx, nil, f, CloudVideoInput{Type: "movie"}, 0)
	must(err)
	for _, id := range []string{"82", "83"} {
		f.ID = id
		if _, _, err := batches.CreateDriveTask(ctx, b, f, "重复"); err == nil {
			t.Fatal("接受了已关联文件或副本")
		}
	}
	if _, err = pool.Exec(ctx, readMigrationForTest(t, "0085_drive_short_ingest.down.sql")); err == nil {
		t.Fatal("已有任务时不应丢弃其文件身份")
	}
}
