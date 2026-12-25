package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"video-server/internal/models"
	"video-server/internal/repository"
)

func TestCloudArchiveReimportAfterDeletion(t *testing.T) {
	pool := localMigratedTestDB(t, "ARCHIVE_WORKSPACE_TEST_DSN", "cloud_reimport_")
	ctx := context.Background()
	root := t.TempDir()
	source := filepath.Join(root, "demo.zip")
	restore := func() {
		t.Helper()
		if err := writeTestZipArchive(source, []testZipArchiveEntry{{Name: "demo.mp4", Body: "zip-body"}}); err != nil {
			t.Fatal(err)
		}
	}
	restore()
	if _, err := pool.Exec(ctx, `INSERT INTO users(id,username,email,password_hash) VALUES($1,'archive-test','archive-test@localhost','unused')`, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	var taskID int64
	if err := pool.QueryRow(ctx, `INSERT INTO cloud_download_tasks(protocol,info_hash,source_url,status,local_path) VALUES('ed2k','test','test','completed',$1) RETURNING id`, source).Scan(&taskID); err != nil {
		t.Fatal(err)
	}
	archive := NewArchiveImportService(pool, nil, nil, repository.NewVideoRepository(pool), &workspaceIntegrationQueue{}, root, root, nil)
	queue := &fakeCloudImportEnqueuer{}
	imports := repository.NewCloudDownloadImportRepository(pool)
	svc := NewCloudDownloadImportService(repository.NewCloudDownloadRepository(pool), imports, nil, nil, archive, queue, root, root, nil)
	input := models.CloudDownloadImportInput{Kind: models.CloudImportKindArchive, Title: "测试"}
	create := func() models.CloudDownloadImport {
		t.Helper()
		record, err := svc.Create(ctx, taskID, input, nil)
		if err != nil {
			t.Fatal(err)
		}
		return record
	}
	extract := func(record models.CloudDownloadImport) models.ArchiveImportBatch {
		t.Helper()
		if err := svc.Process(ctx, record.ID, record.Attempt, input); err != nil {
			t.Fatal(err)
		}
		item, err := imports.GetByID(ctx, record.ID)
		if err != nil || item.ArchiveBatchID == nil {
			t.Fatalf("无新批次 %v %v", item, err)
		}
		batch, err := archive.GetBatch(ctx, *item.ArchiveBatchID)
		if err != nil || batch.Status != "extracting" {
			t.Fatalf("未进入解压 %v %v", batch, err)
		}
		var attempt uuid.UUID
		if e := pool.QueryRow(ctx, `SELECT extract_attempt FROM archive_import_batches WHERE id=$1`, batch.ID).Scan(&attempt); e != nil {
			t.Fatal(e)
		}
		if err := archive.ProcessExtractTask(ctx, batch.ID, "", attempt); err != nil {
			t.Fatal(err)
		}
		if body, err := os.ReadFile(filepath.Join(batch.ExtractedDir, "demo.mp4")); err != nil || string(body) != "zip-body" {
			t.Fatalf("解压内容异常 %v", err)
		}
		return batch
	}
	first := create()
	old := extract(first)
	if err := archive.DeleteBatch(ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	input.ReimportArchiveAttempt = &first.Attempt
	if _, err := svc.Create(ctx, taskID, input, nil); !errors.Is(err, models.ErrCloudImportFileMissing) {
		t.Fatalf("源文件未补回时应拒绝: %v", err)
	}
	input.ReimportArchiveAttempt = nil
	restore()
	if got := create(); got.Status != models.CloudImportImported || got.ArchiveBatchID != nil {
		t.Fatal("普通请求不得重复导入")
	}
	input.ReimportArchiveAttempt = &first.Attempt
	second := create()
	if got := create(); got.Attempt != second.Attempt || len(queue.ingestCalls) != 2 {
		t.Fatal("重复提交不应多建任务")
	}
	if second.Status != models.CloudImportQueued || second.Attempt != first.Attempt+1 {
		t.Fatalf("没有重新入队 %+v", second)
	}
	if err := svc.Process(ctx, first.ID, first.Attempt, input); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatal("旧作业消费了补下载文件")
	}
	next := extract(second)
	if old.ID == next.ID || len(queue.ingestCalls) != 2 {
		t.Fatal("新批次或队列次数不正确")
	}

	restore()
	input.ReimportArchiveAttempt = &second.Attempt
	if _, err := svc.Create(ctx, taskID, input, nil); !errors.Is(err, models.ErrCloudImportInvalidInput) {
		t.Fatalf("原包仍在时不得重建: %v", err)
	}
	if err := os.Remove(next.OriginalPath); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE archive_import_batches SET status='processing' WHERE id=$1`, next.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, taskID, input, nil); !errors.Is(err, models.ErrCloudImportInvalidInput) {
		t.Fatalf("处理中不应重建: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE archive_import_batches SET status='ready' WHERE id=$1`, next.ID); err != nil {
		t.Fatal(err)
	}
	third := create()
	if third.ArchiveBatchID != nil || third.Attempt != second.Attempt+1 || len(queue.ingestCalls) != 3 {
		t.Fatalf("原包丢失未创建新尝试: %+v", third)
	}
	newBatch := extract(third)
	if next.ID == newBatch.ID {
		t.Fatal("未分配新批次")
	}
	if _, err := archive.GetBatch(ctx, next.ID); err != nil {
		t.Fatal("原批次丢失")
	}
	if _, err := os.Stat(filepath.Join(next.ExtractedDir, "demo.mp4")); err != nil {
		t.Fatal("原工作台内容丢失")
	}
	if got := create(); got.Attempt != third.Attempt || len(queue.ingestCalls) != 3 {
		t.Fatal("迟到的旧提交覆盖新记录")
	}
}
