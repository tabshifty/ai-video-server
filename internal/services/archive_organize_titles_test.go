package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestArchiveOrganizeTitleReview(t *testing.T) {
	files, d := organizeFixture()
	a, b := files[0].ID.String(), files[1].ID.String()
	node := d.Files[a]
	node.Name = "www.98T.la@EP01.mp4"
	d.Files[a] = node
	for _, tc := range []struct{ name, reply, status, first string }{
		{"判断模式", `{"1":"按文件名","2":"统一标题"}`, "used", "filename"},
		{"保留待定", `{"1":"待核对","2":"统一标题"}`, "used", "review"},
		{"遗漏", `{"1":"按文件名"}`, "unavailable", ""},
		{"越界", `{"1":"按文件名","3":"统一标题"}`, "unavailable", ""},
		{"生成标题", `{"1":"编造的新标题","2":"统一标题"}`, "unavailable", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, err := io.ReadAll(r.Body)
				if err != nil || !strings.Contains(string(raw), "EP01") || strings.Contains(string(raw), a) || strings.Contains(string(raw), "98T.la") || strings.Contains(string(raw), ".mp4") {
					t.Error("应只使用已保存的虚拟名称和分组文字，不传内部编号、原路径或扩展名")
				}
				if err := json.NewEncoder(w).Encode(map[string]any{"done": true, "done_reason": "stop", "message": map[string]string{"content": tc.reply}}); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			svc := &ArchiveImportService{}
			svc.SetArchiveOllamaPort(server.Listener.Addr().(*net.TCPAddr).Port)
			result, status, err := svc.organizer.reviewTitles(context.Background(), d, files, nil, []string{a, b})
			if err != nil || status != tc.status {
				t.Fatalf("状态异常 %s %v", status, err)
			}
			if status == "used" {
				if result[b] != "uniform" || result[a] != tc.first {
					t.Fatal(result)
				}
			} else if result != nil {
				t.Fatal("非法回复不能部分生效", result)
			}
		})
	}
}

func TestArchiveOrganizeTitlePostgres(t *testing.T) {
	pool := workspaceIntegrationDB(t)
	ctx := context.Background()
	svc := &ArchiveImportService{db: pool}
	batch := uuid.New()
	if _, err := pool.Exec(ctx, "INSERT INTO archive_import_batches(id,title,original_filename,archive_format,original_path,status,workspace_generation) VALUES($1,'湖边春游','测试.zip','zip','测试.zip','ready',true)", batch); err != nil {
		t.Fatal(err)
	}
	video, image := uuid.NewString(), uuid.NewString()
	for _, f := range []struct{ id, kind, path string }{{video, "video", "春游/林中漫步.mp4"}, {image, "image", "春游/IMG_0001.jpg"}} {
		if _, err := pool.Exec(ctx, "INSERT INTO archive_import_files(id,batch_id,relative_path,file_path,entry_type,media_kind,file_size) VALUES($1,$2,$3,$3,'file',$4,100)", f.id, batch, f.path, f.kind); err != nil {
			t.Fatal(err)
		}
	}
	base, err := svc.GetArchiveWorkspace(ctx, batch)
	if err != nil {
		t.Fatal(err)
	}
	req := ArchiveOrganizationRequest{Version: base.Version, TitleFileIDs: []string{video}}
	if _, err := svc.PreviewArchiveOrganization(ctx, batch, req); !errors.Is(err, ErrArchiveWorkspaceConflict) {
		t.Fatal("复核必须核对作业游标", err)
	}
	req.Cursor = &base.ArchiveCursor
	if result, err := svc.PreviewArchiveOrganization(ctx, batch, req); err != nil || result.ModelStatus != "disabled" || len(result.Items) > 0 {
		t.Fatal("标题复核不应触发分组建议", err, result)
	}
	draft := base.Draft
	draft.Files = maps.Clone(draft.Files)
	for id, mode := range map[string]string{video: "filename", image: "uniform"} {
		node := draft.Files[id]
		node.Config.TitleMode = &mode
		draft.Files[id] = node
	}
	save := ArchiveWorkspaceSave{Version: base.Version, Cursor: req.Cursor, Draft: draft}
	got, err := svc.SaveArchiveWorkspace(ctx, batch, save)
	if err != nil || got.Effective[video].Title != "林中漫步" || got.Effective[image].Title != "湖边春游" || len(got.Jobs) > 0 {
		t.Fatal("混合组逐文件标题生效有误", err, got.Effective)
	}
	if _, err := svc.SaveArchiveWorkspace(ctx, batch, save); !errors.Is(err, ErrArchiveWorkspaceConflict) {
		t.Fatal("旧版本不应覆盖标题", err)
	}
	restored, err := svc.SaveArchiveWorkspace(ctx, batch, ArchiveWorkspaceSave{Version: got.Version, Cursor: &got.ArchiveCursor, Draft: base.Draft})
	if err != nil || restored.Effective[video].Title != "湖边春游" || restored.Effective[image].Title != "IMG_0001" || len(restored.Jobs) > 0 {
		t.Fatal("撤销后应恢复组标题及图片文件名", err, restored.Effective)
	}
}

func TestArchiveOrganizeTitleProtection(t *testing.T) {
	files, d := organizeFixture()
	id := files[0].ID.String()
	var advisor *archiveOrganizer
	if _, status, err := advisor.reviewTitles(context.Background(), d, files, nil, []string{id}); err != nil || status != "disabled" {
		t.Fatal(status, err)
	}
	for _, ids := range [][]string{nil, {"未知编号"}, {id, id}, make([]string, 13)} {
		if _, _, err := advisor.reviewTitles(context.Background(), d, files, nil, ids); err == nil {
			t.Fatal("未拦截非法文件选择", ids)
		}
	}
	if _, _, err := advisor.reviewTitles(context.Background(), d, files, map[string]bool{id: true}, []string{id}); err == nil {
		t.Fatal("未拦截作业锁定")
	}
	node := d.Files[id]
	title := "人工设置"
	node.Config.Title = &title
	d.Files[id] = node
	if _, _, err := advisor.reviewTitles(context.Background(), d, files, nil, []string{id}); err == nil {
		t.Fatal("未保护单独设置的标题")
	}
}
