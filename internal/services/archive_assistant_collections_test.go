package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"video-server/internal/repository"
)

// 模拟旧版已确认的工作台，模板只选了视频总合集，组内已推断同名总图集。
func TestArchiveAssistantFillCollectionsPostgres(t *testing.T) {
	ctx := context.Background()
	db := workspaceIntegrationDB(t)
	repo := repository.NewVideoRepository(db)
	svc := &ArchiveImportService{db: db, repo: repo}
	a := NewArchiveAssistant(svc, nil)
	a.client.Transport = adviceTransport(func(*http.Request) (*http.Response, error) { t.Fatal("补齐不得请求模型"); return nil, nil })
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	count := func(n int, q string, args ...any) {
		t.Helper()
		var got int
		if err := db.QueryRow(ctx, q, args...).Scan(&got); err != nil || n != got {
			t.Fatalf("%s got %d want %d %v", q, got, n, err)
		}
	}
	batch, video, image := uuid.New(), uuid.New(), uuid.New()
	exec("INSERT INTO collections(id,name,normalized_name) VALUES ($1,'旅行','旅行')", video)
	exec("INSERT INTO collections_images(id,name,normalized_name) VALUES ($1,'旅行','旅行')", image)
	exec(`INSERT INTO archive_import_batches(id,title,original_filename,archive_format,original_path,status,workspace_generation,default_video_collection_ids)
 VALUES($1,'旅行精选','旅行.zip','zip','/archive.zip','ready',true,$2)`, batch, []uuid.UUID{video})
	exec(`INSERT INTO archive_import_files(id,batch_id,relative_path,file_path,entry_type,media_kind,file_size)
 SELECT gen_random_uuid(),$1,'目录/'||i||CASE WHEN i<=19 THEN '.jpg' ELSE '.mp4' END,'/test/'||i,'file',CASE WHEN i<=19 THEN 'image' ELSE 'video' END,10 FROM generate_series(1,128) i`, batch)
	ws, err := svc.GetArchiveWorkspace(ctx, batch)
	if err != nil {
		t.Fatal(err)
	}
	d := ws.Draft
	d.Groups = nil
	for i, name := range []string{"西湖", "东湖", "南湖", "北湖"} {
		g := ArchiveWorkspaceGroup{ID: uuid.NewString(), Name: name, Config: d.Template}
		if i == 0 {
			g.Config.ImageCollectionIDs = workspaceSlicePointer([]uuid.UUID{image})
		}
		g.Config.Tags = workspaceSlicePointer([]string{"已有标签"})
		d.Groups = append(d.Groups, g)
	}
	videos := 0
	for i, f := range ws.Files {
		row := d.Files[f.ID.String()]
		group := 0
		if f.MediaKind == "video" {
			videos++
			switch {
			case videos > 48:
				group = 3
			case videos > 31:
				group = 2
			case videos > 27:
				group = 1
			}
		}
		row.GroupID = d.Groups[group].ID
		title, mode := fmt.Sprintf("保留手工标题 %03d", i), "uniform"
		row.Config.Title = &title
		row.Config.TitleMode = &mode
		d.Files[f.ID.String()] = row
	}
	ws, err = svc.SaveArchiveWorkspace(ctx, batch, ArchiveWorkspaceSave{Version: ws.Version, Cursor: &ws.ArchiveCursor, Draft: d})
	if err != nil {
		t.Fatal(err)
	}
	preview := func(s ArchiveWorkspaceResponse) (*ArchiveAIPreview, error) {
		return a.PreviewCollections(ctx, batch, ArchiveAIRequest{Version: s.Version, Cursor: s.ArchiveCursor})
	}
	plan, err := preview(ws)
	if err != nil || !plan.CollectionsOnly || len(plan.Groups) != 4 || plan.Skipped != 0 || plan.Usage != nil {
		t.Fatal(plan, err)
	}
	create, keep := 0, 0
	for i, r := range plan.Groups {
		if r.Count != []int{46, 4, 17, 61}[i] || r.Name != ws.Draft.Groups[i].Name || len(r.Suggestions) > 0 {
			t.Fatal(r)
		}
		for _, target := range r.Targets {
			if target.Shared {
				if !target.Reuse || !target.Assigned || target.Name != "旅行" {
					t.Fatal(target)
				}
				keep++
			} else {
				if target.Reuse || target.Assigned || target.Name != r.Name {
					t.Fatal(target)
				}
				create++
			}
		}
	}
	if create != 5 || keep != 5 {
		t.Fatal(create, keep)
	}
	count(1, "SELECT count(*) FROM collections")
	count(1, "SELECT count(*) FROM collections_images")
	if _, err = a.Apply(ctx, batch, plan.ID, []*ArchiveAITitleSelection{{Uniform: "不得修改"}}); err == nil {
		t.Fatal("允许补齐时改标题")
	}
	exec("UPDATE archive_import_batches SET progress_revision=progress_revision+1 WHERE id=$1", batch)
	if _, err = a.Apply(ctx, batch, plan.ID, nil); !errors.Is(err, ErrArchiveWorkspaceConflict) {
		t.Fatal(err)
	}
	ws.Revision++
	plan, err = preview(ws)
	if err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO collections(id,name,normalized_name) VALUES ($1,'北湖','北湖')", uuid.New())
	if _, err = a.Apply(ctx, batch, plan.ID, nil); err == nil {
		t.Fatal("预览后同名冲突应回滚")
	}
	count(2, "SELECT count(*) FROM collections")
	count(1, "SELECT count(*) FROM collections_images")
	count(1, "SELECT count(*) FROM archive_import_workspaces WHERE version=$1", ws.Version)
	plan, err = preview(ws)
	if err != nil || !plan.Groups[3].Targets[1].Reuse || plan.Groups[3].Targets[1].Assigned {
		t.Fatal(plan, err)
	}
	saved, err := a.Apply(ctx, batch, plan.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	count(5, "SELECT count(*) FROM collections")
	count(2, "SELECT count(*) FROM collections_images")
	count(0, "SELECT count(*) FROM archive_import_workspace_jobs")
	count(0, "SELECT count(*) FROM video_collection_image_collections")
	if len(saved.Draft.Groups) != 4 || !reflect.DeepEqual(saved.Draft.Files, ws.Draft.Files) || !reflect.DeepEqual(saved.Draft.Directories, ws.Draft.Directories) || !reflect.DeepEqual(saved.Draft.Template, ws.Draft.Template) {
		t.Fatal("补齐改变了原草稿")
	}
	for i, g := range saved.Draft.Groups {
		old := ws.Draft.Groups[i]
		if g.ID != old.ID || g.Name != old.Name || !g.SeparateCollections || !reflect.DeepEqual(g.Config.Tags, old.Config.Tags) {
			t.Fatal("分组或覆盖变化", g)
		}
		if i > 0 && !reflect.DeepEqual(g.Config.ImageCollectionIDs, old.Config.ImageCollectionIDs) {
			t.Fatal("纯视频组不生成图集", g)
		}
	}
	for id, v := range saved.Effective {
		if v.Title != ws.Effective[id].Title || len(v.VideoCollectionIDs) != 2 || v.VideoCollectionIDs[0] != video {
			t.Fatal(v)
		}
		if v.GroupID != d.Groups[0].ID {
			continue
		}
		if len(v.ImageCollectionIDs) != 2 || v.ImageCollectionIDs[0] != image || !slices.Equal(v.SharedImages, []uuid.UUID{image}) || !slices.Equal(v.SharedVideos, []uuid.UUID{video}) {
			t.Fatal(v)
		}
	}
	if _, err = preview(saved); err == nil || !strings.Contains(err.Error(), "已配齐") {
		t.Fatal("重复补齐", err)
	}
	if _, err = a.Apply(ctx, batch, plan.ID, nil); err == nil {
		t.Fatal("重复应用")
	}
	undo, err := svc.SaveArchiveWorkspace(ctx, batch, ArchiveWorkspaceSave{Version: saved.Version, Cursor: &saved.ArchiveCursor, Draft: ws.Draft})
	if err != nil || !reflect.DeepEqual(undo.Draft, ws.Draft) {
		t.Fatal("撤销未恢复原草稿", err)
	}
	again, err := preview(undo)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range again.Groups {
		for _, x := range r.Targets {
			if !x.Reuse {
				t.Fatal("撤销后未复用已建主题合集", x)
			}
		}
	}
	// 使用快照独立验证正式配对行为。只允许总集对总集、西湖对西湖。
	for _, v := range saved.Effective {
		if v.GroupID != d.Groups[0].ID {
			continue
		}
		if err = repo.ApplyArchiveGroupRelations(ctx, nil, nil, v.VideoCollectionIDs, v.ImageCollectionIDs, v.SharedVideos, v.SharedImages); err != nil {
			t.Fatal(err)
		}
		count(2, "SELECT count(*) FROM video_collection_image_collections")
		count(1, "SELECT count(*) FROM video_collection_image_collections WHERE video_collection_id=$1 AND image_collection_id=$2", video, image)
		count(1, "SELECT count(*) FROM video_collection_image_collections WHERE video_collection_id=$1 AND image_collection_id=$2", v.VideoCollectionIDs[1], v.ImageCollectionIDs[1])
		break
	}
}

func TestArchiveAssistantFillProtected(t *testing.T) {
	d, files := namedFiles("已入库/1.mp4", "排除/1.mp4", "运行/1.mp4", "V/1.mp4", "SP/1.mp4", "P/1.jpg", "TP/1.jpg", "2026-04-01/1.mp4", "长视频/1.mp4", "海边/1.jpg")
	files[0].Status = "ready"
	n := d.Files[files[1].ID.String()]
	n.Excluded = true
	d.Files[files[1].ID.String()] = n
	units, skipped := assistantPlanUnits(d, files, map[string]bool{files[2].ID.String(): true}, true)
	if skipped != 9 || len(units) != 1 || units[0].groupName != "海边" {
		t.Fatal(skipped, units)
	}
}

func TestArchiveAssistantFillDirectoryGroupNames(t *testing.T) {
	d, files := namedFiles("西湖/V/01.mp4", "西湖/P/01.jpg", "东湖/V/01.mp4", "东湖/P/01.jpg")
	units, skipped := assistantPlanUnits(d, files, nil, true)
	rows := assistantSavedGroups(units)
	if skipped != 0 || len(rows) != len(d.Groups) || len(rows) != 4 {
		t.Fatal(skipped, len(rows))
	}
	for i, row := range rows {
		want, _, _ := strings.Cut(d.Groups[i].Name, " / ")
		if row.Name != d.Groups[i].Name || row.fillID != d.Groups[i].ID || row.topic != want {
			t.Fatalf("原分组 %q 应匹配主题 %q，得到 %q", row.Name, want, row.topic)
		}
	}
}

func TestArchiveAssistantReusedTotalDoesNotHideTopic(t *testing.T) {
	d, files := namedFiles("旅行/海边/日出 01.mp4")
	units, _ := assistantUnits(d, files, nil)
	all, plain, scoped := uuid.New(), uuid.New(), uuid.New()
	d.Template.VideoCollectionIDs = workspaceSlicePointer([]uuid.UUID{all})
	catalog := []ArchiveCollectionOption{
		{ID: all, Name: "旅行", Kind: "video", Active: true},
		{ID: plain, Name: "海边", Kind: "video", Active: true},
		{ID: scoped, Name: "旅行 · 海边", Kind: "video", Active: true},
	}
	for _, collection := range []string{"旅行", "海边", ""} {
		rows, err := assistantGroups(units, fmt.Sprintf(`{"groups":[{"name":"海边","collection":%q,"ids":["G1"]}]}`, collection))
		if err != nil {
			t.Fatal(err)
		}
		if err = bindAssistantTargets(rows, d, catalog); err != nil {
			t.Fatal(err)
		}
		targets := rows[0].Targets
		if len(targets) != 2 || targets[0].existing != all || targets[1].existing != scoped {
			t.Errorf("%q: %v", collection, targets)
		}
	}
}

func TestArchiveAssistantPreservesAlreadyAssignedTopic(t *testing.T) {
	d, files := namedFiles("旅行/海边/日出 01.mp4", "旅行/海边/日出 02.jpg")
	all, custom := uuid.New(), uuid.New()
	d.Template.VideoCollectionIDs = workspaceSlicePointer([]uuid.UUID{all})
	d.Groups[0].SeparateCollections = true
	d.Groups[0].Config.VideoCollectionIDs = workspaceSlicePointer([]uuid.UUID{all, custom})
	catalog := []ArchiveCollectionOption{
		{ID: all, Name: "旅行", Kind: "video", Active: true},
		{ID: custom, Name: "海滨日出", Kind: "video", Active: true},
	}
	units, _ := assistantPlanUnits(d, files, nil, true)
	rows := assistantSavedGroups(units)
	if err := bindAssistantTargets(rows, d, catalog); err != nil {
		t.Fatal(err)
	}
	targets := rows[0].Targets
	if len(targets) != 4 || !targets[1].Assigned || targets[1].existing != custom || targets[1].Shared || targets[3].Name != "海边" {
		t.Errorf("不应给已单独配置的主题另建视频合集 %v", targets)
	}
}
