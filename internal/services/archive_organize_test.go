package services

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"video-server/internal/models"
)

func organizeFixture() ([]models.ArchiveImportFileListItem, ArchiveWorkspaceDraft) {
	var files []models.ArchiveImportFileListItem
	for i, p := range []string{"甲/片.mp4", "甲/www.98t.la@p/a.jpg", "甲/短/b.mp4", "乙/p/c.jpg", "乙/v/d.mp4", "丙/图/e.jpg", "丙/视频/主题/f.mp4", "丁/g.mp4"} {
		k := "video"
		if p[len(p)-3:] == "jpg" {
			k = "image"
		}
		files = append(files, models.ArchiveImportFileListItem{ID: uuid.New(), EntryType: "file", RelativePath: p, MediaKind: k, Status: "pending", FileSize: int64(i + 1)})
	}
	return files, newArchiveWorkspace(models.ArchiveImportBatch{Title: "测试"}, files, nil, true)
}

func TestArchiveOrganizeRules(t *testing.T) {
	files, d := organizeFixture()
	node := d.Files[files[2].ID.String()]
	title := "单独标题"
	node.Config.Title = &title
	d.Files[files[2].ID.String()] = node
	items := organizeItems(d, files, nil)
	if len(items) != 4 {
		t.Fatalf("%+v", items)
	}
	got := map[string]string{}
	var id string
	for _, it := range items {
		got[it.Name] = it.Action
		if it.Name == "甲" {
			id = it.ID
			if it.Videos != 2 || it.Images != 1 || len(it.Groups) != 3 {
				t.Fatal(it)
			}
		}
	}
	if !reflect.DeepEqual(got, map[string]string{"甲": "merge", "乙": "merge", "丙": "review", "丁": "keep"}) {
		t.Fatal(got)
	}
	old := cloneDesktopDraft(t, d)
	changed, err := mergeOrganizeItems(d, items, []string{id})
	if err != nil || len(changed.Groups) != 6 || !reflect.DeepEqual(old, d) {
		t.Fatalf("选择性合并或原稿错误 %v", err)
	}
	for i, f := range files {
		a, b := changed.Files[f.ID.String()], old.Files[f.ID.String()]
		if i < 3 {
			b.GroupID = id
		}
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("意外改动 %d %+v", i, a)
		}
	}
	if err = validateWorkspace(changed, old, files, nil); err != nil {
		t.Fatal(err)
	}
	for _, ids := range [][]string{{}, {id, id}, {id, "缺失"}, {d.Files[files[5].ID.String()].GroupID}} {
		if _, err := mergeOrganizeItems(d, items, ids); err == nil {
			t.Fatal("非法或过期选择被接受", ids)
		}
	}
}

func TestArchiveOrganizeProtectChanges(t *testing.T) {
	for _, name := range []string{"排除", "已入库", "活动作业", "移入其他组", "未分组", "改名", "更改配置", "同大小", "跨来源占用", "介质不符"} {
		t.Run(name, func(t *testing.T) {
			files, d := organizeFixture()
			id := files[0].ID.String()
			f := d.Files[id]
			active := map[string]bool{}
			switch name {
			case "排除":
				f.Excluded = true
			case "已入库":
				files[0].Status = "existing"
			case "活动作业":
				active[id] = true
			case "移入其他组":
				f.GroupID = d.Groups[1].ID
			case "未分组":
				f.GroupID = ""
			case "改名":
				d.Groups[1].Name = "自定义"
			case "更改配置":
				s := "自定义"
				d.Groups[1].Config.Title = &s
			case "同大小":
				files[0].FileSize = files[2].FileSize
			case "介质不符":
				files[1].MediaKind = "video"
			case "跨来源占用":
				other := files[7].ID.String()
				m := d.Files[other]
				m.GroupID = d.Groups[1].ID
				d.Files[other] = m
			}
			d.Files[id] = f
			for _, it := range organizeItems(d, files, active) {
				if it.Name == "甲" {
					if it.Action != "review" {
						t.Fatal(it)
					}
					return
				}
			}
			t.Fatal("缺少来源")
		})
	}
}

func TestArchiveOrganizeRoot(t *testing.T) {
	files, _ := organizeFixture()
	files = files[:3]
	files[0].RelativePath = "片.mp4"
	files[1].RelativePath = "图片/a.jpg"
	files[2].RelativePath = "短/b.mp4"
	d := newArchiveWorkspace(models.ArchiveImportBatch{Title: "www.98t.la@样例"}, files, nil, true)
	items := organizeItems(d, files, nil)
	if len(items) != 1 || items[0].Name != "样例" || items[0].Action != "merge" || items[0].ID != d.Files[files[0].ID.String()].GroupID {
		t.Fatal(items)
	}
}

func TestArchiveOrganizePostgres(t *testing.T) {
	pool := workspaceIntegrationDB(t)
	ctx := context.Background()
	svc := &ArchiveImportService{db: pool}
	id := uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO archive_import_batches(id,title,original_filename,archive_format,original_path,status,workspace_generation) VALUES($1,'测试','测试.zip','zip','测试.zip','ready',true)", id)
	files, _ := organizeFixture()
	for _, f := range files {
		exec("INSERT INTO archive_import_files(id,batch_id,relative_path,file_path,entry_type,media_kind,file_size) VALUES($1,$2,$3,$3,'file',$4,$5)", f.ID, id, f.RelativePath, f.MediaKind, f.FileSize)
	}
	if _, err := svc.PreviewArchiveOrganization(ctx, id, ArchiveOrganizationRequest{Version: 1}); err == nil {
		t.Fatal("预览不得初始化草稿")
	}
	if progress, err := svc.ArchiveProgress(ctx, id, -1); err != nil || progress.Version != 0 {
		t.Fatal(progress.Version, err)
	}
	r, err := svc.GetArchiveWorkspace(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := svc.PreviewArchiveOrganization(ctx, id, ArchiveOrganizationRequest{Version: r.Version})
	if err != nil || plan.Version != 1 || len(plan.Items) != 4 {
		t.Fatal(plan, err)
	}
	var ids []string
	for _, it := range plan.Items {
		if it.Action == "merge" {
			ids = append(ids, it.ID)
		}
	}
	if len(ids) != 2 {
		t.Fatal(plan)
	}
	req := ArchiveWorkspaceSave{Version: plan.Version, MergeIDs: ids, Cursor: &plan.ArchiveCursor}
	wrong := req
	wrong.Cursor = nil
	if _, err = svc.SaveArchiveWorkspace(ctx, id, wrong); !errors.Is(err, ErrArchiveWorkspaceConflict) {
		t.Fatal("必须提供游标", err)
	}
	wrong.Cursor = &ArchiveCursor{Revision: plan.Revision, Attempt: uuid.New()}
	if _, err = svc.SaveArchiveWorkspace(ctx, id, wrong); !errors.Is(err, ErrArchiveWorkspaceConflict) {
		t.Fatal("必须拒绝其他解压批次", err)
	}
	saved, err := svc.SaveArchiveWorkspace(ctx, id, req)
	if err != nil || saved.Version != 2 || len(saved.Draft.Groups) != 5 || len(saved.Jobs) > 0 {
		t.Fatal(err, saved.Version)
	}
	if _, err = svc.SaveArchiveWorkspace(ctx, id, req); !errors.Is(err, ErrArchiveWorkspaceConflict) {
		t.Fatal(err)
	}
	undo := ArchiveWorkspaceSave{Version: saved.Version, Draft: r.Draft, Cursor: &saved.ArchiveCursor}
	restored, err := svc.SaveArchiveWorkspace(ctx, id, undo)
	if err != nil || !reflect.DeepEqual(restored.Draft, r.Draft) {
		t.Fatal("撤销失败", err)
	}
	req.Version = restored.Version
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, e := pool.Exec(ctx, "UPDATE archive_import_batches SET progress_revision=progress_revision+1 WHERE id=$1", id); e != nil {
			t.Error(e)
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	svc.SetArchiveOllamaPort(srv.Listener.Addr().(*net.TCPAddr).Port)
	if _, err = svc.PreviewArchiveOrganization(ctx, id, ArchiveOrganizationRequest{Version: restored.Version}); !errors.Is(err, ErrArchiveWorkspaceConflict) {
		t.Fatal("必须拒绝分析中途发生变化的预览", err)
	}
	if _, err = svc.SaveArchiveWorkspace(ctx, id, req); !errors.Is(err, ErrArchiveWorkspaceConflict) {
		t.Fatal("必须拒绝作业变化", err)
	}
}
