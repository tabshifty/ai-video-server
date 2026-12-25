package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"video-server/internal/models"
)

func manifestFixture(t *testing.T) (*ArchiveImportService, models.ArchiveImportBatch) {
	t.Helper()
	pool := localMigratedTestDB(t, "ARCHIVE_WORKSPACE_TEST_DSN", "archive_manifest_")
	svc := &ArchiveImportService{db: pool}
	ctx := context.Background()
	id := uuid.New()
	dir := t.TempDir()
	_, err := pool.Exec(ctx, `INSERT INTO archive_import_batches(id,title,original_filename,archive_format,original_path,extracted_dir,status,workspace_generation) VALUES($1,'测试','demo.zip','zip','demo.zip',$2,'extracting',TRUE)`, id, dir)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := svc.GetBatch(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return svc, batch
}

func TestArchiveManifestLargeAtomic(t *testing.T) {
	svc, b := manifestFixture(t)
	ctx := context.Background()
	for i := 0; i < 3450; i++ {
		if err := os.Mkdir(filepath.Join(b.ExtractedDir, fmt.Sprintf("目录%04d", i)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.db.Exec(ctx, `ALTER TABLE archive_import_batches ADD CONSTRAINT fail_stats CHECK(total_entries=0)`); err != nil {
		t.Fatal(err)
	}
	if err := svc.recordArchiveEntries(ctx, b.ID, b); err == nil {
		t.Fatal("应触发统计失败")
	}
	var count int
	if err := svc.db.QueryRow(ctx, `SELECT count(*) FROM archive_import_files WHERE batch_id=$1`, b.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("统计失败后遗留 %d 条清单: %v", count, err)
	}
	if _, err := svc.db.Exec(ctx, `ALTER TABLE archive_import_batches DROP CONSTRAINT fail_stats`); err != nil {
		t.Fatal(err)
	}
	if err := svc.recordArchiveEntries(ctx, b.ID, b); err != nil {
		t.Fatal(err)
	}
	refreshed, err := svc.GetBatch(ctx, b.ID)
	if err != nil || refreshed.TotalEntries != 3450 || refreshed.SkippedEntries != 3450 || refreshed.Status != "ready" {
		t.Fatalf("大清单统计不完整: %+v %v", refreshed, err)
	}
}

func TestArchiveManifestNestedDraft(t *testing.T) {
	svc, b := manifestFixture(t)
	ctx := context.Background()
	if err := writeTestZipArchive(filepath.Join(b.ExtractedDir, "子包.zip"), []testZipArchiveEntry{{Name: "内层/新视频.mp4", Body: "new"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b.ExtractedDir, "旧视频.mp4"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := svc.recordArchiveEntries(ctx, b.ID, b); err != nil {
		t.Fatal(err)
	}
	r, err := svc.GetArchiveWorkspace(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	var oldID, zipID uuid.UUID
	for _, f := range r.Files {
		if f.MediaKind == "video" {
			oldID = f.ID
		} else if f.MediaKind == "archive" {
			zipID = f.ID
		}
	}
	before := r.Draft.Files[oldID.String()]
	before.Name = "已修改.mp4"
	r.Draft.Files[oldID.String()] = before
	r.Draft.Groups[0].Name = "自定义分组"
	r, err = svc.SaveArchiveWorkspace(ctx, b.ID, ArchiveWorkspaceSave{Version: r.Version, Draft: r.Draft})
	if err != nil {
		t.Fatal(err)
	}
	linked := uuid.New()
	if _, err := svc.db.Exec(ctx, `UPDATE archive_import_files SET linked_video_id=$1,status='ready' WHERE id=$2`, linked, oldID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.Exec(ctx, `INSERT INTO archive_import_workspace_jobs(batch_id,file_id,snapshot) VALUES ($1,$2,'{}')`, b.ID, oldID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ExpandNestedArchives(ctx, b.ID, ""); !errors.Is(err, ErrArchiveBatchBusy) {
		t.Fatalf("活动作业未拦截: %v", err)
	}
	if _, err := svc.db.Exec(ctx, `DELETE FROM archive_import_workspace_jobs WHERE batch_id=$1`, b.ID); err != nil {
		t.Fatal(err)
	}
	// 外盘已补解、数据库写入失败时，原清单和原草稿均须保留；再次执行靠磁盘清单恢复。
	if _, err := svc.db.Exec(ctx, `ALTER TABLE archive_import_workspaces ADD CONSTRAINT block_merge CHECK (version<=2)`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ExpandNestedArchives(ctx, b.ID, ""); err == nil {
		t.Fatal("未触发草稿更新失败")
	}
	old, err := svc.GetArchiveWorkspace(ctx, b.ID)
	if err != nil || old.Version != r.Version || old.Draft.Files[zipID.String()].Name == "" {
		t.Fatalf("补解失败未回滚: %+v %v", old, err)
	}
	if _, err := svc.db.Exec(ctx, `ALTER TABLE archive_import_workspaces DROP CONSTRAINT block_merge`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ExpandNestedArchives(ctx, b.ID, ""); err != nil {
		t.Fatal(err)
	}
	var version int64
	if err := svc.db.QueryRow(ctx, `SELECT version FROM archive_import_workspaces WHERE batch_id=$1`, b.ID).Scan(&version); err != nil || version != r.Version+1 {
		t.Fatalf("补解未在同一事务更新草稿版本 %d: %v", version, err)
	}
	after, err := svc.GetArchiveWorkspace(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Version != r.Version+1 || len(after.Draft.Files) != 2 || after.Batch.ProcessableEntries != 2 || after.Batch.ProcessedEntries != 1 || after.Draft.Groups[0].Name != "自定义分组" {
		t.Fatalf("补解后分组与文件清单失配: %+v", after)
	}
	if _, exists := after.Draft.Files[zipID.String()]; exists {
		t.Fatal("已替换子包仍在草稿中")
	}
	if f := after.Draft.Files[oldID.String()]; f.Name != before.Name || f.GroupID != before.GroupID {
		t.Fatalf("原草稿被覆盖: %+v", f)
	}
	for _, f := range after.Files {
		if f.ID == oldID && (f.LinkedVideoID == nil || *f.LinkedVideoID != linked) {
			t.Fatal("原视频关联丢失")
		}
		if f.ID != oldID && f.MediaKind == "video" && after.Draft.Files[f.ID.String()].GroupID == "" {
			t.Fatal("新增媒体未按目录建组")
		}
	}
	if _, err := svc.GenerateArchiveWorkspaceGroups(ctx, b.ID, after.Version); err != nil {
		t.Fatal(err)
	}
}

func TestArchiveManifestRestoresOldDraft(t *testing.T) {
	svc, b := manifestFixture(t)
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(b.ExtractedDir, "旧视频.mp4"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := svc.recordArchiveEntries(ctx, b.ID, b); err != nil {
		t.Fatal(err)
	}
	r, err := svc.GetArchiveWorkspace(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	oldID := r.Files[0].ID.String()
	node := r.Draft.Files[oldID]
	node.Name = "补充"
	r.Draft.Files[oldID] = node
	r, err = svc.SaveArchiveWorkspace(ctx, b.ID, ArchiveWorkspaceSave{Version: r.Version, Draft: r.Draft})
	if err != nil {
		t.Fatal(err)
	}
	// 旧版本可能只向底层清单插入新增节点，草稿仍保持原有文件集合。
	if _, err = svc.db.Exec(ctx, `INSERT INTO archive_import_files(batch_id,relative_path,file_path,entry_type,media_kind) VALUES ($1,'补充/新.mp4','新.mp4','file','video')`, b.ID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		current, err := svc.GetArchiveWorkspace(ctx, b.ID)
		if err != nil {
			t.Fatal(err)
		}
		if current.Version != r.Version+1 || len(current.Draft.Files) != 2 || current.Draft.Files[oldID].Name != "补充" {
			t.Fatalf("未按增量修复草稿: %+v", current)
		}
		if err = validateWorkspace(current.Draft, current.Draft, current.Files, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func TestArchiveManifestJobFailureStats(t *testing.T) {
	svc, b := manifestFixture(t)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if err := os.WriteFile(filepath.Join(b.ExtractedDir, fmt.Sprintf("%d.mp4", i)), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.recordArchiveEntries(ctx, b.ID, b); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.Exec(ctx, `INSERT INTO archive_import_workspace_jobs(batch_id,file_id,snapshot) SELECT batch_id,id,'{}' FROM archive_import_files WHERE batch_id=$1`, b.ID); err != nil {
		t.Fatal(err)
	}
	// 提交后解压文件缺失，所有作业应按文件记录错误，最后一项完成立即汇总。
	if err := os.RemoveAll(b.ExtractedDir); err != nil {
		t.Fatal(err)
	}
	if err := svc.ProcessArchiveWorkspace(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	batch, err := svc.GetBatch(ctx, b.ID)
	if err != nil || batch.FailedEntries != 5 || batch.Status != "partial" {
		t.Fatalf("失败统计错误: %+v %v", batch, err)
	}
	var count int
	if err := svc.db.QueryRow(ctx, `SELECT COUNT(*) FROM archive_import_workspace_jobs j JOIN archive_import_files f ON j.file_id=f.id WHERE j.batch_id=$1 AND j.state='failed' AND f.status='failed' AND j.last_error<>''`, b.ID).Scan(&count); err != nil || count != 5 {
		t.Fatalf("失败作业状态不一致: %d %v", count, err)
	}
}
