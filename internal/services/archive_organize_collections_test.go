package services

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"video-server/internal/models"
	"video-server/internal/repository"
)

func TestArchiveOrganizeCollectionsPostgres(t *testing.T) {
	pool := workspaceIntegrationDB(t)
	ctx := context.Background()
	repo := repository.NewVideoRepository(pool)
	svc := &ArchiveImportService{db: pool, repo: repo}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	count := func(want int, q string, args ...any) {
		t.Helper()
		var n int
		if e := pool.QueryRow(ctx, q, args...).Scan(&n); e != nil || n != want {
			t.Fatal(q, n, want, e)
		}
	}
	batch, vc, ic, existing, video := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec("INSERT INTO collections(id,name,normalized_name) VALUES ($1,'整包','整包'),($2,'春游','春游')", vc, existing)
	exec("INSERT INTO collections_images(id,name,normalized_name) VALUES ($1,'整包','整包')", ic)
	exec("INSERT INTO videos(id,type,status) VALUES($1,'short','ready')", video)
	exec("INSERT INTO video_tags(video_id,tag) VALUES($1,'春游')", video)
	exec("INSERT INTO archive_import_batches(id,title,original_filename,archive_format,original_path,status,workspace_generation) VALUES($1,'样例','样例.zip','zip','样例.zip','ready',true)", batch)
	files, d := organizeFixture()
	for _, f := range files {
		exec("INSERT INTO archive_import_files(id,batch_id,relative_path,file_path,entry_type,media_kind,file_size) VALUES($1,$2,$3,$3,'file',$4,$5)", f.ID, batch, f.RelativePath, f.MediaKind, f.FileSize)
	}
	r, err := svc.GetArchiveWorkspace(ctx, batch)
	if err != nil {
		t.Fatal(err)
	}
	d = r.Draft
	// 旧草稿中原有的配置和单文件覆盖都应保留。
	d.Template.VideoCollectionIDs = &[]uuid.UUID{vc}
	d.Template.ImageCollectionIDs = &[]uuid.UUID{ic}
	d.Template.Tags = &[]string{"默认"}
	for i := range d.Groups {
		d.Groups[i].Config = d.Template
	}
	file := files[0].ID.String()
	node := d.Files[file]
	node.Config.Tags = &[]string{"单独"}
	d.Files[file] = node
	exec("UPDATE archive_import_workspaces SET draft=$2 WHERE batch_id=$1", batch, d)
	id := node.GroupID
	keep := d.Files[files[7].ID.String()].GroupID
	req := ArchiveOrganizationRequest{Version: r.Version, Cursor: &r.ArchiveCursor, Collections: true, MergeIDs: []string{id}}
	p, err := svc.PreviewArchiveOrganization(ctx, batch, req)
	if err != nil || len(p.Targets) != 6 {
		t.Fatal(err, len(p.Targets))
	}
	count(1, "SELECT count(*) FROM collections_images")
	save := ArchiveWorkspaceSave{Version: r.Version, Cursor: &r.ArchiveCursor, MergeIDs: req.MergeIDs, GroupAdditions: []ArchiveGroupAddition{
		{GroupID: id, Video: &ArchiveCollectionPick{ID: existing}, Image: &ArchiveCollectionPick{Name: "春游"}, Tags: []string{"春游", "春游"}},
		{GroupID: keep, Video: &ArchiveCollectionPick{Name: "秋游"}},
	}}
	bad := save
	bad.GroupAdditions = append([]ArchiveGroupAddition{}, save.GroupAdditions...)
	bad.GroupAdditions[1].Video = &ArchiveCollectionPick{Name: "春游"}
	if _, err = svc.SaveArchiveWorkspace(ctx, batch, bad); err == nil {
		t.Fatal("同名创建未被阻止")
	}
	count(1, "SELECT count(*) FROM collections_images")
	bad.GroupAdditions[1] = ArchiveGroupAddition{GroupID: keep, Tags: []string{"杜撰标签"}}
	if _, err = svc.SaveArchiveWorkspace(ctx, batch, bad); err == nil {
		t.Fatal("错误标签未被拒绝")
	}
	bad.GroupAdditions[1] = ArchiveGroupAddition{GroupID: keep, Image: &ArchiveCollectionPick{Name: "多余图集"}}
	if _, err = svc.SaveArchiveWorkspace(ctx, batch, bad); err == nil {
		t.Fatal("纯视频组不应自动建图集")
	}
	for _, pick := range []uuid.UUID{vc, ic, existing} {
		bad.GroupAdditions[1] = ArchiveGroupAddition{GroupID: keep, Video: &ArchiveCollectionPick{ID: pick}}
		if _, err = svc.SaveArchiveWorkspace(ctx, batch, bad); err == nil {
			t.Fatal("未拦截共用、类型错误或重复分配的专属合集")
		}
	}
	s, err := svc.SaveArchiveWorkspace(ctx, batch, save)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Jobs) > 0 || s.Version != 2 {
		t.Fatal("不应入库或多次写草稿")
	}
	if len(s.Catalog) != 5 || len(p.Catalog) != 2 {
		t.Fatal("草稿未回显全部共用与专属合集", s.Catalog, p.Catalog)
	}
	got := s.Effective[file]
	if !reflect.DeepEqual(got.Tags, []string{"单独"}) || !reflect.DeepEqual(got.VideoCollectionIDs, []uuid.UUID{vc, existing}) || len(got.ImageCollectionIDs) != 2 || got.ImageCollectionIDs[0] != ic {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(*workspaceGroupsByID(s.Draft)[id].Config.Tags, []string{"默认", "春游"}) {
		t.Fatal("丢失标签或未去重")
	}
	count(1, "SELECT count(*) FROM collections_images WHERE active AND name='春游'")
	count(1, "SELECT count(*) FROM collections WHERE active AND name='秋游'")
	if _, err = svc.SaveArchiveWorkspace(ctx, batch, save); !errors.Is(err, ErrArchiveWorkspaceConflict) {
		t.Fatal("旧请求必须失败", err)
	}
	if err = repo.ApplyArchiveGroupRelations(ctx, nil, nil, got.VideoCollectionIDs, got.ImageCollectionIDs, got.SharedVideos, got.SharedImages); err != nil {
		t.Fatal(err)
	}
	count(2, "SELECT count(*) FROM video_collection_image_collections")
	count(1, "SELECT count(*) FROM video_collection_image_collections WHERE video_collection_id=$1 AND image_collection_id=$2", existing, got.ImageCollectionIDs[1])
	count(1, "SELECT count(*) FROM video_collection_image_collections WHERE video_collection_id=$1 AND image_collection_id=$2", vc, ic)
	undone, err := svc.SaveArchiveWorkspace(ctx, batch, ArchiveWorkspaceSave{Version: s.Version, Cursor: &s.ArchiveCursor, Draft: d})
	if err != nil || len(undone.Draft.Groups) != len(d.Groups) {
		t.Fatal("撤销失败", err)
	}
	count(2, "SELECT count(*) FROM collections_images")
	// 保留原分组时也可单独为一个组配置，不接受客户端替换草稿。
	save.GroupAdditions = save.GroupAdditions[1:]
	save.GroupAdditions[0].Video = &ArchiveCollectionPick{ID: existing}
	save.MergeIDs = []string{}
	save.Version = undone.Version
	save.Draft = ArchiveWorkspaceDraft{}
	again, err := svc.SaveArchiveWorkspace(ctx, batch, save)
	if err != nil || len(again.Draft.Groups) != len(d.Groups) || len(again.Jobs) != 0 || !workspaceGroupsByID(again.Draft)[keep].SeparateCollections {
		t.Fatal("独立配置失败", err)
	}
}

func TestArchiveOrganizeCollectionEvidence(t *testing.T) {
	files, _ := organizeFixture()
	files = files[:3]
	files[0].RelativePath = "www.98t.la@春游/第一期/v/www.98t.la@湖边.mp4"
	files[1].RelativePath = "www.98t.la@春游/第一期/p/湖边落日.jpg"
	files[2].RelativePath = "秋游/第一期/v/湖边.mp4"
	d := newArchiveWorkspace(models.ArchiveImportBatch{Title: "年度相册"}, files, nil, true)
	id := d.Files[files[0].ID.String()].GroupID
	imgID := files[1].ID.String()
	img := d.Files[imgID]
	img.GroupID = id
	d.Files[imgID] = img
	dirs, loc := organizeLocations(d)
	members := configurableMembers(d, files, nil)
	groups := workspaceGroupsByID(d)
	a := targetEvidence(d, dirs, loc, groups[id], members[id])
	other := d.Files[files[2].ID.String()].GroupID
	b := targetEvidence(d, dirs, loc, groups[other], members[other])
	if a.SuggestedName != "春游 · 第一期" || b.SuggestedName != "秋游 · 第一期" || len(a.owners) != 2 || a.Videos != 1 || a.Images != 1 {
		t.Fatal(a, b)
	}
	if len(configurableMembers(d, files, map[string]bool{imgID: true})[id]) != 0 {
		t.Fatal("活动成员不能配置")
	}
	img.Excluded = true
	d.Files[imgID] = img
	if len(configurableMembers(d, files, nil)[id]) != 0 {
		t.Fatal("排除成员不能配置")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) != 2 {
			t.Error("请求结构无效")
			return
		}
		raw := req.Messages[1].Content
		for _, s := range []string{"春游 / 第一期 / v", "春游 / 第一期 / p", "湖边落日", "视频名", "图片名", "秋游", "已有标签"} {
			if !strings.Contains(raw, s) {
				t.Error("缺少名称线索", s)
			}
		}
		for _, s := range []string{"www.98t.la@", ".mp4", ".jpg", id, imgID, "年度相册"} {
			if strings.Contains(raw, s) {
				t.Error("发送了无关信息", s)
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"done": true, "done_reason": "stop", "message": map[string]string{"content": `{"1":{"owner":0,"name":"第一期","tags":[1,99]},"2":{"owner":0,"name":"秋游","tags":[]},"3":{"owner":4,"name":"湖边","tags":[]},"4":{"owner":0,"name":"杜撰","tags":[]}}`}})
	}))
	defer srv.Close()
	svc := ArchiveImportService{}
	svc.SetArchiveOllamaPort(srv.Listener.Addr().(*net.TCPAddr).Port)
	ts := []ArchiveCollectionTarget{a, b, a, a}
	status := svc.organizer.suggestCollections(context.Background(), ts, []models.VideoTagStat{{Tag: "湖边"}})
	if status != "partial" || ts[0].Owner != "春游" || ts[0].SuggestedName != a.RuleName || ts[1].SuggestedName != b.RuleName || !reflect.DeepEqual(ts[0].Tags, []string{"湖边"}) || ts[2].Modeled || ts[3].Modeled {
		t.Fatal(status, ts)
	}
}

func TestArchiveOrganizeFilenameSamples(t *testing.T) {
	var sample archiveNameSamples
	for _, name := range []string{"001.jpg", "002.jpg", "003.jpg", "封面.jpg", "登山01.jpg", "登山02.jpg", "湖边01.jpg", "湖边02.jpg", "湖边03.jpg"} {
		sample.add(name)
	}
	if got := sample.examples(); !reflect.DeepEqual(got, []string{"湖边01", "登山01"}) {
		t.Fatal(got)
	}
}

func TestArchiveOrganizePreservesMiddleDirectory(t *testing.T) {
	files, _ := organizeFixture()
	files = files[:2]
	files[0].RelativePath = "年度/春游/第一期/视频/散步.mp4"
	files[1].RelativePath = "年度/秋游/第一期/图片/散步.jpg"
	d := newArchiveWorkspace(models.ArchiveImportBatch{Title: "活动"}, files, nil, true)
	dirs, loc := organizeLocations(d)
	members := configurableMembers(d, files, nil)
	for _, g := range d.Groups {
		target := targetEvidence(d, dirs, loc, g, members[g.ID])
		if target.Owner != "年度" || target.RuleName != "年度 · "+target.owners[1]+" · 第一期" {
			t.Fatal(target)
		}
	}
}
