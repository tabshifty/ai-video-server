package services

import (
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"video-server/internal/models"
	"video-server/internal/repository"
)

func TestArchiveFolderTitles(t *testing.T) {
	for input, want := range map[string]string{
		"www.98T.la@【专题】第105弹  夏日   旅行": "夏日 旅行",
		"【专题】第150  海边":                  "海边",
		"第１２弹夜景":                        "夜景",
		"【旅行】春日 2025.05":                "【旅行】春日 2025.05",
		"第2季 旅途":                        "第2季 旅途",
		"【专题】第1弹":                       "",
	} {
		if got := cleanArchiveFolderTitle(input); got != want {
			t.Errorf("%s 得到 %q，预期 %q", input, got, want)
		}
	}
}

func TestArchiveFolderScope(t *testing.T) {
	d := ArchiveWorkspaceDraft{Directories: []ArchiveWorkspaceDirectory{
		{ID: "child", ParentID: "root", Name: "相册"}, {ID: "root", Name: "第1弹 春日"}, {ID: "other", Name: "其他"},
	}, Files: map[string]ArchiveWorkspaceFile{}}
	var files []models.ArchiveImportFileListItem
	add := func(dir, kind, state string, excluded bool) uuid.UUID {
		id := uuid.New()
		d.Files[id.String()] = ArchiveWorkspaceFile{DirectoryID: dir, Excluded: excluded}
		files = append(files, models.ArchiveImportFileListItem{ID: id, EntryType: "file", MediaKind: kind, Status: state})
		return id
	}
	add("root", "video", "ready", false)
	add("child", "video", "pending", false)
	add("root", "video", "failed", false)
	add("child", "image", "pending", false)
	add("child", "image", "pending", true)
	busy := add("child", "video", "pending", false)
	add("other", "image", "pending", false)
	add("root", "other", "skipped", false)
	roots := []ArchiveFolderChoice{{DirectoryID: "child"}, {DirectoryID: "root"}}
	rows, err := archiveFolderRows(d, files, map[string]bool{busy.String(): true}, roots)
	if err != nil || len(rows) != 1 || rows[0].Title != "春日" || rows[0].Videos != 3 || rows[0].Images != 1 || rows[0].Imported != 1 || rows[0].Skipped != 2 || len(rows[0].members) != 4 {
		t.Fatalf("递归范围、嵌套去重或排除错误: %+v %v", rows, err)
	}
	if _, err = archiveFolderRows(d, files, nil, []ArchiveFolderChoice{{DirectoryID: "missing"}}); err == nil {
		t.Fatal("不能处理其他批次的目录")
	}
}

func TestArchiveFolderBatchPostgres(t *testing.T) {
	pool := localMigratedTestDB(t, "ARCHIVE_WORKSPACE_TEST_DSN", "archive_folder_test_")
	ctx := context.Background()
	root := t.TempDir()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := repository.NewVideoRepository(pool)
	svc := NewArchiveImportService(pool, NewUploadService(repo, root, root, logger), NewImageService(repo, root, root, logger), repo, &workspaceIntegrationQueue{}, root, root, logger)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want int, sql string, args ...any) {
		t.Helper()
		var got int
		if err := pool.QueryRow(ctx, sql, args...).Scan(&got); err != nil || got != want {
			t.Fatalf("%s 预期 %d, 得到 %d, %v", sql, want, got, err)
		}
	}
	batch, vc, ic, old := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO users(id,username,email,password_hash) VALUES($1,'archive-test','archive-test@localhost','unused')`, uuid.Nil)
	exec(`INSERT INTO collections(id,name,normalized_name) VALUES($1,'公共','公共')`, vc)
	exec(`INSERT INTO collections_images(id,name,normalized_name) VALUES($1,'公共','公共'),($2,'旧图集','旧图集')`, ic, old)
	exec(`INSERT INTO video_collection_image_collections(video_collection_id,image_collection_id) VALUES($1,$2)`, vc, old)
	exec(`INSERT INTO archive_import_batches(id,title,original_filename,archive_format,original_path,extracted_dir,status,workspace_generation) VALUES($1,'素材','素材.zip','zip',$2,$3,'ready',true)`, batch, filepath.Join(root, "素材.zip"), root)
	gif, err := base64.StdEncoding.DecodeString("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7")
	if err != nil {
		t.Fatal(err)
	}
	add := func(name, kind string, body []byte) {
		t.Helper()
		id := uuid.New()
		path := filepath.Join(root, id.String()+filepath.Ext(name))
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO archive_import_files(id,batch_id,relative_path,file_path,entry_type,media_kind,file_size) VALUES($1,$2,$3,$4,'file',$5,$6)`, id, batch, name, path, kind, len(body))
	}
	for _, name := range []string{"第1弹 春日/一.mp4", "第1弹 春日/子/二.mp4", "第1弹 春日/子/三.mp4", "夏日/四.mp4", "夏日/五.mp4", "秋日/六.mp4", "秋日/七.mp4", "秋日/八.mp4"} {
		add(name, "video", []byte("archive-video-"+name))
	}
	add("第1弹 春日/子/日出.gif", "image", gif)
	add("夏日/海边.gif", "image", append(gif, 1))
	r, err := svc.GetArchiveWorkspace(ctx, batch)
	if err != nil {
		t.Fatal(err)
	}
	dirs := map[string]string{}
	for _, dir := range r.Draft.Directories {
		dirs[dir.Name] = dir.ID
	}
	token := uuid.New()
	b := &ArchiveFolderBatch{Cursor: r.ArchiveCursor, Config: ArchiveWorkspaceConfig{
		Tags: &[]string{"风景"}, VideoCollectionIDs: &[]uuid.UUID{vc}, ImageCollectionIDs: &[]uuid.UUID{ic},
	}, Folders: []ArchiveFolderChoice{{DirectoryID: dirs["第1弹 春日"]}, {DirectoryID: dirs["夏日"]}, {DirectoryID: dirs["秋日"]}}}
	in := ArchiveWorkspaceSubmit{Version: r.Version, SubmissionID: &token, BatchImport: b}
	preview, err := svc.PreviewArchiveFolders(ctx, batch, in)
	if err != nil || len(preview.Folders) != 3 || preview.Folders[0].Title != "春日" || preview.Folders[0].Videos != 3 || preview.Folders[1].Videos != 2 || preview.Folders[2].Images != 0 {
		t.Fatalf("目录预览不符 %+v %v", preview, err)
	}
	for i := range b.Folders {
		b.Folders[i].Title = &preview.Folders[i].Title
	}
	reject := func() {
		t.Helper()
		if _, err := svc.SubmitArchiveWorkspace(ctx, batch, in); err == nil {
			t.Fatal("应拒绝提交")
		}
		check(1, "SELECT count(*) FROM collections")
		check(2, "SELECT count(*) FROM collections_images")
		check(0, "SELECT count(*) FROM archive_import_workspace_jobs")
	}
	b.Cursor.Revision++
	reject()
	b.Cursor = r.ArchiveCursor
	in.DirectImport = &ArchiveWorkspaceDirectImport{}
	reject()
	in.DirectImport = nil
	b.Config.VideoCollectionIDs = nil
	reject() // 第二行缺少公共合集，第一行新建的两个合集也要回滚。
	b.Config.VideoCollectionIDs = &[]uuid.UUID{vc}
	b.Folders[1].Title = b.Folders[0].Title
	reject()
	b.Folders[0].Reuse, b.Folders[1].Reuse = true, true
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, shared, err := prepareFolderImport(ctx, tx, batch, in, r.Draft, r.Files, nil)
	_ = tx.Rollback(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sharedImage := map[uuid.UUID]bool{}
	for _, v := range shared {
		if len(v.ImageCollectionIDs) == 2 {
			sharedImage[v.ImageCollectionIDs[1]] = true
		}
	}
	if len(sharedImage) != 1 {
		t.Fatal("批内同名未复用")
	}
	b.Folders[0].Reuse, b.Folders[1].Reuse = false, false
	b.Folders[1].Title = &preview.Folders[1].Title
	renamed := "秋日远行"
	b.Folders[2].Title = &renamed
	exec(`INSERT INTO collections(id,name,normalized_name) VALUES($1,'秋日远行','秋日远行')`, uuid.New())
	updated, err := svc.PreviewArchiveFolders(ctx, batch, in)
	if err != nil || updated.Folders[2].Video == nil {
		t.Fatalf("未识别已有合集: %v", err)
	}
	if _, err = svc.SubmitArchiveWorkspace(ctx, batch, in); err == nil {
		t.Fatal("不能自动复用已有合集")
	}
	b.Folders[2].Reuse = true
	b.Folders[2].VideoID = &updated.Folders[2].Video.ID
	// 其他文件夹的进度更新不影响本次已确认的范围。
	exec(`UPDATE archive_import_batches SET progress_revision=progress_revision+1 WHERE id=$1`, batch)
	ack, err := svc.SubmitArchiveWorkspace(ctx, batch, in)
	if err != nil || ack.Receipt == nil || ack.Receipt.Accepted != 10 {
		t.Fatalf("回执错误: %+v %v", ack.Receipt, err)
	}
	if _, err = svc.SubmitArchiveWorkspace(ctx, batch, in); err == nil {
		t.Fatal("拒绝过期预览")
	}
	check(3, "SELECT count(*) FROM collections")
	check(4, "SELECT count(*) FROM collections_images")
	check(10, `SELECT count(*) FROM archive_import_workspace_jobs WHERE snapshot->>'submission_id'=$1 AND snapshot ? 'folder_id' AND snapshot->'tags'='["风景"]' AND NOT(snapshot ? 'group_id')`, token.String())
	if err = svc.ProcessArchiveWorkspace(ctx, batch); err != nil {
		t.Fatal(err)
	}
	final, err := svc.GetArchiveWorkspace(ctx, batch)
	if err != nil || r.Version != final.Version || !reflect.DeepEqual(r.Draft, final.Draft) {
		t.Fatal("不应更改原有草稿或分组", err)
	}
	for _, j := range final.Jobs {
		if j.State != "completed" {
			t.Fatalf("入库失败 %+v", j)
		}
	}
	check(3, "SELECT count(*) FROM videos WHERE title='春日'")
	check(2, "SELECT count(*) FROM videos WHERE title='夏日'")
	check(3, "SELECT count(*) FROM videos WHERE title='秋日远行'")
	check(2, "SELECT count(*) FROM images WHERE title IN ('日出','海边')")
	check(8, "SELECT count(*) FROM video_collections WHERE collection_id=$1", vc)
	check(2, "SELECT count(*) FROM image_collections WHERE collection_id=$1", ic)
	check(0, "SELECT count(*) FROM video_image_collections WHERE image_collection_id=$1", old)
	check(3, "SELECT count(*) FROM video_collection_image_collections")
	check(1, `SELECT count(*) FROM video_collection_image_collections x JOIN collections v ON v.id=x.video_collection_id JOIN collections_images i ON i.id=x.image_collection_id WHERE v.name=i.name AND i.name='春日'`)
	check(0, `SELECT count(*) FROM video_image_collections x JOIN videos v ON v.id=x.video_id JOIN collections_images i ON i.id=x.image_collection_id WHERE i.name NOT IN ('公共',v.title)`)
}
