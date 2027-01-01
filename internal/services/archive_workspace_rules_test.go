package services

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"video-server/internal/models"
)

func TestArchiveWorkspaceIndependentConfiguration(t *testing.T) {
	id := uuid.New()
	groupID := uuid.NewString()
	draft := newArchiveWorkspace(models.ArchiveImportBatch{Title: "批次", DefaultTitlePrefix: "上传标题", DefaultTags: []string{"父标签"}}, []models.ArchiveImportFileListItem{{ID: id, RelativePath: "目录/片段.mp4", EntryType: "file", MediaKind: "video", Status: "pending"}}, nil, true)
	draft.Groups = append(draft.Groups, ArchiveWorkspaceGroup{ID: groupID, Name: "独立组", Config: draft.Template})
	f := draft.Files[id.String()]
	f.GroupID = groupID
	draft.Files[id.String()] = f
	got, err := resolveWorkspaceFile(draft, id.String(), "video")
	if err != nil || got.Title != "上传标题" || len(got.Tags) != 1 {
		t.Fatalf("继承失败: %+v %v", got, err)
	}
	empty := []string{}
	draft.Groups[len(draft.Groups)-1].Config.Tags = &empty
	got, err = resolveWorkspaceFile(draft, id.String(), "video")
	if err != nil || len(got.Tags) != 0 {
		t.Fatalf("显式清空失败: %+v %v", got, err)
	}
	mode := "filename"
	draft.Groups[len(draft.Groups)-1].Config.TitleMode = &mode
	f = draft.Files[id.String()]
	f.Name = "www.98T.la@新名称.mp4"
	draft.Files[id.String()] = f
	got, err = resolveWorkspaceFile(draft, id.String(), "video")
	if err != nil || got.Title != "新名称" {
		t.Fatalf("虚拟名称派生失败: %+v %v", got, err)
	}
}

func TestArchiveWorkspaceDirectImportConfig(t *testing.T) {
	const body = `{"version":7,"direct_import":{"file_ids":["00000000-0000-4000-8000-000000000001"],"config":{"title_mode":"filename","description":"本次说明","tags":["甲"],"video_collection_ids":["00000000-0000-4000-8000-000000000002"]}}}`
	var in ArchiveWorkspaceSubmit
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatal(err)
	}
	if in.Version != 7 || len(in.FileIDs) != 0 || in.DirectImport == nil || len(in.DirectImport.FileIDs) != 1 {
		t.Fatalf("编辑入库应单独提交文件清单: %+v", in)
	}
	node := ArchiveWorkspaceFile{Name: "虚拟名.mp4", GroupID: "原组"}
	config := in.DirectImport.Config
	if v := resolveDirectImport(node, "video", config); v.Title != "虚拟名" || v.Description != "本次说明" || len(v.Tags) != 1 || v.GroupID != "" {
		t.Fatalf("未按本次配置解析: %+v", v)
	}
	title := "单独设置"
	node.Config = ArchiveWorkspaceConfig{Title: &title, Tags: &[]string{}, VideoCollectionIDs: &[]uuid.UUID{uuid.New()}}
	v := resolveDirectImport(node, "video", config)
	if v.Title != title || len(v.Tags) != 0 || !workspaceSameIDs(v.VideoCollectionIDs, *config.VideoCollectionIDs) {
		t.Fatalf("文件可覆盖内容，合集须使用本次目标: %+v", v)
	}
}

func TestArchiveWorkspaceTreeAndFrozenProtection(t *testing.T) {
	id := uuid.New()
	files := []models.ArchiveImportFileListItem{{ID: id, RelativePath: "a.mp4", EntryType: "file", MediaKind: "video", Status: "ready"}}
	base := newArchiveWorkspace(models.ArchiveImportBatch{Title: "标题"}, files, nil, true)
	clone := func() ArchiveWorkspaceDraft {
		d := base
		d.Files = map[string]ArchiveWorkspaceFile{}
		for k, v := range base.Files {
			d.Files[k] = v
		}
		d.Groups = append([]ArchiveWorkspaceGroup{}, base.Groups...)
		return d
	}
	t.Run("允许移动成功文件", func(t *testing.T) {
		d := clone()
		f := d.Files[id.String()]
		f.GroupID = ""
		d.Files[id.String()] = f
		if err := validateWorkspace(d, base, files, nil); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("删除分组必须移出成员", func(t *testing.T) {
		d := clone()
		d.Groups = nil
		if validateWorkspace(d, base, files, nil) == nil {
			t.Fatal("应拒绝")
		}
	})
	t.Run("拒绝分组循环", func(t *testing.T) {
		d := clone()
		a, b := uuid.NewString(), uuid.NewString()
		d.Groups = append(d.Groups, ArchiveWorkspaceGroup{ID: a, ParentID: b, Name: "甲"}, ArchiveWorkspaceGroup{ID: b, ParentID: a, Name: "乙"})
		if validateWorkspace(d, base, files, nil) == nil {
			t.Fatal("应拒绝")
		}
	})
	t.Run("执行中的分组不可编辑", func(t *testing.T) {
		d := clone()
		title := "新默认值"
		d.Groups[0].Config.Title = &title
		if err := validateWorkspace(d, base, files, map[string]bool{id.String(): true}); err == nil {
			t.Fatal("应拒绝执行中的分组编辑")
		}
	})
}

func TestArchiveWorkspaceInitialization(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	oldGroup := uuid.New()
	files := []models.ArchiveImportFileListItem{{ID: a, RelativePath: "根.mp4", EntryType: "file", MediaKind: "video", Status: "pending", Title: "旧文件标题", GroupID: &oldGroup}, {ID: b, RelativePath: "父/子/图.jpg", EntryType: "file", MediaKind: "image", Status: "pending", Title: "图片"}}
	batch := models.ArchiveImportBatch{Title: "批次", DefaultTitlePrefix: "上传标题"}
	fresh := newArchiveWorkspace(batch, files, nil, true)
	if len(fresh.Groups) != 2 || fresh.Files[a.String()].GroupID == "" {
		t.Fatalf("目录层级或根归属错误: %+v", fresh)
	}
	got, err := resolveWorkspaceFile(fresh, a.String(), "video")
	if err != nil || got.Title != "上传标题" {
		t.Fatalf("不应以目录覆盖标题: %+v %v", got, err)
	}
	old := newArchiveWorkspace(batch, files, []models.ArchiveImportGroup{{ID: oldGroup, Name: "旧分组"}}, false)
	got, err = resolveWorkspaceFile(old, a.String(), "video")
	if err != nil || got.Title != "旧文件标题" || old.Files[a.String()].GroupID != oldGroup.String() {
		t.Fatalf("旧配置丢失: %+v %v", got, err)
	}
}

func TestArchiveWorkspaceOldNestedGroupAndImageTitle(t *testing.T) {
	id, groupID := uuid.New(), uuid.New()
	title := "原图组标题"
	files := []models.ArchiveImportFileListItem{{ID: id, GroupID: &groupID, RelativePath: "父/子/图.jpg", MediaKind: "image", EntryType: "file", Status: "pending", Title: title, FieldOverrides: map[string]bool{}}}
	d := newArchiveWorkspace(models.ArchiveImportBatch{Title: "批次"}, files, []models.ArchiveImportGroup{{ID: groupID, Name: "父/子", Title: &title}}, false)
	if err := validateWorkspace(d, d, files, nil); err != nil {
		t.Fatalf("旧路径分组名应可保存: %v", err)
	}
	got, err := resolveWorkspaceFile(d, id.String(), "image")
	if err != nil || got.Title != title {
		t.Fatalf("旧图片标题未保留: %+v %v", got, err)
	}
}

func TestArchiveWorkspaceActiveAncestorCannotMove(t *testing.T) {
	id := uuid.New()
	files := []models.ArchiveImportFileListItem{{ID: id, RelativePath: "父/子/片.mp4", MediaKind: "video", EntryType: "file", Status: "pending"}}
	old := newArchiveWorkspace(models.ArchiveImportBatch{Title: "批次"}, files, nil, true)
	raw, _ := json.Marshal(old)
	var d ArchiveWorkspaceDraft
	_ = json.Unmarshal(raw, &d)
	d.Directories[0].Name = "改名"
	if err := validateWorkspace(d, old, files, map[string]bool{id.String(): true}); err == nil {
		t.Fatal("活动文件祖先不能改名")
	}
}

func TestArchiveWorkspaceFileTitleOverridesFilenameMode(t *testing.T) {
	id := uuid.New()
	files := []models.ArchiveImportFileListItem{{ID: id, RelativePath: "片.mp4", MediaKind: "video", EntryType: "file", Status: "pending"}}
	d := newArchiveWorkspace(models.ArchiveImportBatch{Title: "批次"}, files, nil, true)
	mode, title := "filename", "单独标题"
	d.Groups[0].Config.TitleMode = &mode
	f := d.Files[id.String()]
	f.Config.Title = &title
	d.Files[id.String()] = f
	got, err := resolveWorkspaceFile(d, id.String(), "video")
	if err != nil || got.Title != title {
		t.Fatalf("文件标题优先级错误: %+v %v", got, err)
	}
}

func TestArchiveWorkspaceVirtualNames(t *testing.T) {
	id := uuid.New()
	files := []models.ArchiveImportFileListItem{
		{ID: id, RelativePath: " 相册 /　图 片.webp ", EntryType: "file", MediaKind: "image"},
		{ID: uuid.New(), RelativePath: " 相册 /其他.webp", EntryType: "file", MediaKind: "image"},
	}
	old := newArchiveWorkspace(models.ArchiveImportBatch{}, files, nil, true)
	if old.Directories[0].Name != "相册" || old.Files[id.String()].Name != "图 片.webp" {
		t.Fatal("应仅清理首尾空白")
	}
	for _, tc := range []struct{ name, want string }{
		{"  ", "名称不能为空"}, {" 其他.WEBP ", "重名"}, {"../图.webp", "路径分隔符"}, {"图.webp\n", "换行"}, {strings.Repeat("图", 201), "200 个字符"}, {"", "缺少源文件"},
	} {
		d := newArchiveWorkspace(models.ArchiveImportBatch{}, files, nil, true)
		f := d.Files[id.String()]
		f.Name = tc.name
		d.Files[id.String()] = f
		if tc.name == "" {
			delete(d.Files, id.String())
		}
		normalizeWorkspaceNames(&d)
		err := validateWorkspace(d, old, files, nil)
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), files[0].RelativePath) {
			t.Fatalf("预期指出源文件和%s，得到 %v", tc.want, err)
		}
	}
}

func TestArchiveWorkspaceDeepDirectoryValidation(t *testing.T) {
	d := ArchiveWorkspaceDraft{LayoutVersion: 2}
	parent := ""
	for i := 0; i < 10000; i++ {
		id := strconv.Itoa(i)
		d.Directories = append(d.Directories, ArchiveWorkspaceDirectory{ID: id, ParentID: parent, Name: id})
		parent = id
	}
	if err := validateWorkspace(d, d, nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{parent, "missing"} {
		d.Directories[0].ParentID = invalid
		if err := validateWorkspace(d, d, nil, nil); err == nil {
			t.Fatalf("未识别无效父目录 %s", invalid)
		}
	}
}
