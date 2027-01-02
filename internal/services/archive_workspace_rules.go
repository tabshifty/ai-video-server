package services

import (
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"video-server/internal/models"
)

const archiveWorkspaceMain = "main"

// ArchiveWorkspaceConfig uses nil for inheritance and non-nil empty values for explicit clearing.
type ArchiveWorkspaceConfig struct {
	TitleMode          *string      `json:"title_mode,omitempty"`
	Title              *string      `json:"title,omitempty"`
	Description        *string      `json:"description,omitempty"`
	Tags               *[]string    `json:"tags,omitempty"`
	VideoType          *string      `json:"video_type,omitempty"`
	VideoCollectionIDs *[]uuid.UUID `json:"video_collection_ids,omitempty"`
	ImageCollectionIDs *[]uuid.UUID `json:"image_collection_ids,omitempty"`
}

// ArchiveWorkspaceDirectory describes a logical directory, never a disk path.
type ArchiveWorkspaceDirectory struct {
	ID       string `json:"id"`
	ParentID string `json:"parent_id"`
	Name     string `json:"name"`
}

// ArchiveWorkspaceGroup describes one node in the independently maintained import group tree.
type ArchiveWorkspaceGroup struct {
	SeparateCollections bool `json:"separate_collections,omitempty"`
	// 记录从对侧或标题推断的总合集。上传模板不可修改，旧分组仍从模板取得共用范围。
	SharedVideos []uuid.UUID            `json:"shared_videos,omitempty"`
	SharedImages []uuid.UUID            `json:"shared_images,omitempty"`
	ID           string                 `json:"id"`
	ParentID     string                 `json:"parent_id"`
	Name         string                 `json:"name"`
	DirectoryID  string                 `json:"directory_id,omitempty"`
	Config       ArchiveWorkspaceConfig `json:"config"`
}

// ArchiveWorkspaceFile holds editable metadata for a stable source-file identifier.
type ArchiveWorkspaceFile struct {
	DirectoryID string                 `json:"directory_id"`
	Name        string                 `json:"name"`
	GroupID     string                 `json:"group_id"`
	Excluded    bool                   `json:"excluded"`
	Config      ArchiveWorkspaceConfig `json:"config"`
}

// ArchiveWorkspaceDraft is persisted independently of extracted file locations.
type ArchiveWorkspaceDraft struct {
	LayoutVersion int                             `json:"layout_version,omitempty"`
	Template      ArchiveWorkspaceConfig          `json:"template"`
	Directories   []ArchiveWorkspaceDirectory     `json:"directories"`
	Groups        []ArchiveWorkspaceGroup         `json:"groups"`
	Files         map[string]ArchiveWorkspaceFile `json:"files"`
}

// ArchiveWorkspaceValues is the resolved, immutable configuration of a submitted file.
type ArchiveWorkspaceValues struct {
	FolderID           string      `json:"folder_id,omitempty"`
	SubmissionID       *uuid.UUID  `json:"submission_id,omitempty"`
	SharedVideos       []uuid.UUID `json:"shared_videos,omitempty"`
	SharedImages       []uuid.UUID `json:"shared_images,omitempty"`
	GroupID            string      `json:"group_id,omitempty"`
	GroupRelations     bool        `json:"group_relations,omitempty"`
	TitleMode          string      `json:"title_mode"`
	Title              string      `json:"title"`
	Description        string      `json:"description"`
	Tags               []string    `json:"tags"`
	VideoType          string      `json:"video_type"`
	VideoCollectionIDs []uuid.UUID `json:"video_collection_ids"`
	ImageCollectionIDs []uuid.UUID `json:"image_collection_ids"`
}

func applyWorkspaceConfig(v *ArchiveWorkspaceValues, c ArchiveWorkspaceConfig) {
	if c.TitleMode != nil {
		v.TitleMode = *c.TitleMode
	}
	if c.Title != nil {
		v.Title = *c.Title
	}
	if c.Description != nil {
		v.Description = *c.Description
	}
	if c.Tags != nil {
		v.Tags = normalizeArchiveTags(*c.Tags)
	}
	if c.VideoType != nil {
		v.VideoType = *c.VideoType
	}
	if c.VideoCollectionIDs != nil {
		v.VideoCollectionIDs = dedupeArchiveUUIDs(*c.VideoCollectionIDs)
	}
	if c.ImageCollectionIDs != nil {
		v.ImageCollectionIDs = dedupeArchiveUUIDs(*c.ImageCollectionIDs)
	}
}

func workspaceGroupsByID(d ArchiveWorkspaceDraft) map[string]ArchiveWorkspaceGroup {
	groups := make(map[string]ArchiveWorkspaceGroup, len(d.Groups))
	for _, g := range d.Groups {
		groups[g.ID] = g
	}
	return groups
}

func resolveWorkspaceFile(d ArchiveWorkspaceDraft, id, kind string) (ArchiveWorkspaceValues, error) {
	return resolveWorkspaceFileWithGroups(d, workspaceGroupsByID(d), id, kind)
}

func defaultWorkspaceValues() ArchiveWorkspaceValues {
	return ArchiveWorkspaceValues{TitleMode: "uniform", VideoType: "short", Tags: []string{}, VideoCollectionIDs: []uuid.UUID{}, ImageCollectionIDs: []uuid.UUID{}}
}

// 编辑入库使用一次性配置，不读取原分组的目标、配对方式或标识。
func resolveDirectImport(f ArchiveWorkspaceFile, kind string, config ArchiveWorkspaceConfig) ArchiveWorkspaceValues {
	v := defaultWorkspaceValues()
	applyWorkspaceConfig(&v, config)
	v.GroupRelations = true
	applyWorkspaceFileConfig(&v, f, kind)
	return v
}

func resolveWorkspaceFileWithGroups(d ArchiveWorkspaceDraft, groups map[string]ArchiveWorkspaceGroup, id, kind string) (ArchiveWorkspaceValues, error) {
	f, ok := d.Files[id]
	if !ok {
		return ArchiveWorkspaceValues{}, fmt.Errorf("文件不在当前工作区")
	}
	groupID := f.GroupID
	if groupID == "" && d.LayoutVersion < 2 {
		groupID = archiveWorkspaceMain
	}
	chain := []ArchiveWorkspaceGroup{}
	seen := map[string]bool{}
	for groupID != "" {
		g, ok := groups[groupID]
		if !ok || seen[groupID] {
			return ArchiveWorkspaceValues{}, fmt.Errorf("分组层级无效")
		}
		seen[groupID] = true
		chain = append(chain, g)
		groupID = g.ParentID
	}
	v := defaultWorkspaceValues()
	for i := len(chain) - 1; i >= 0; i-- {
		applyWorkspaceConfig(&v, chain[i].Config)
	}
	if group := groups[f.GroupID]; group.SeparateCollections {
		if d.Template.VideoCollectionIDs != nil {
			v.SharedVideos = *d.Template.VideoCollectionIDs
		}
		if d.Template.ImageCollectionIDs != nil {
			v.SharedImages = *d.Template.ImageCollectionIDs
		}
		if len(group.SharedVideos) > 0 {
			v.SharedVideos = dedupeArchiveUUIDs(append(slices.Clone(v.SharedVideos), group.SharedVideos...))
		}
		if len(group.SharedImages) > 0 {
			v.SharedImages = dedupeArchiveUUIDs(append(slices.Clone(v.SharedImages), group.SharedImages...))
		}
	}
	v.GroupID = f.GroupID
	v.GroupRelations = d.LayoutVersion >= 2
	applyWorkspaceFileConfig(&v, f, kind)
	return v, nil
}

func applyWorkspaceFileConfig(v *ArchiveWorkspaceValues, f ArchiveWorkspaceFile, kind string) {
	if kind == "image" {
		v.TitleMode = "filename"
	}
	fileConfig := f.Config
	if v.GroupRelations {
		fileConfig.VideoCollectionIDs = nil
		fileConfig.ImageCollectionIDs = nil
	}
	applyWorkspaceConfig(v, fileConfig)
	if f.Config.Title != nil && f.Config.TitleMode == nil {
		v.TitleMode = "uniform"
	}
	if v.TitleMode == "filename" {
		v.Title = deriveArchiveFilenameTitle(f.Name)
	}
	v.Title = strings.TrimSpace(v.Title)
}

func newArchiveWorkspace(b models.ArchiveImportBatch, files []models.ArchiveImportFileListItem, oldGroups []models.ArchiveImportGroup, fresh bool) ArchiveWorkspaceDraft {
	title := strings.TrimSpace(b.DefaultTitlePrefix)
	if title == "" {
		title = b.Title
	}
	mode, videoType := "uniform", "short"
	tags := append([]string{}, b.DefaultTags...)
	vc := append([]uuid.UUID{}, b.DefaultVideoCollectionIDs...)
	ic := append([]uuid.UUID{}, b.DefaultImageCollectionIDs...)
	d := ArchiveWorkspaceDraft{Directories: []ArchiveWorkspaceDirectory{}, Groups: []ArchiveWorkspaceGroup{{ID: archiveWorkspaceMain, Name: "主分组", Config: ArchiveWorkspaceConfig{TitleMode: &mode, Title: &title, Description: &b.DefaultDescription, Tags: &tags, VideoType: &videoType, VideoCollectionIDs: &vc, ImageCollectionIDs: &ic}}}, Files: map[string]ArchiveWorkspaceFile{}}
	dirs := map[string]string{"": ""}
	var ensureDir func(string) string
	ensureDir = func(p string) string {
		if p == "." || p == "" {
			return ""
		}
		if id, ok := dirs[p]; ok {
			return id
		}
		parent := ensureDir(path.Dir(p))
		id := uuid.NewString()
		dirs[p] = id
		d.Directories = append(d.Directories, ArchiveWorkspaceDirectory{ID: id, ParentID: parent, Name: path.Base(p)})
		return id
	}
	for _, f := range files {
		if f.EntryType == "directory" {
			ensureDir(f.RelativePath)
			continue
		}
		dir := ensureDir(path.Dir(f.RelativePath))
		node := ArchiveWorkspaceFile{DirectoryID: dir, Name: path.Base(f.RelativePath)}
		if !fresh {
			var group *models.ArchiveImportGroup
			for i := range oldGroups {
				if f.GroupID != nil && oldGroups[i].ID == *f.GroupID {
					group = &oldGroups[i]
					node.GroupID = f.GroupID.String()
					break
				}
			}
			o := archiveImportFieldOverridesForFile(f, b, group)
			title, desc, typ := f.Title, f.Description, f.VideoType
			if o.Title || f.MediaKind == "image" {
				node.Config.Title = &title
			}
			if o.Description {
				node.Config.Description = &desc
			}
			if o.Tags {
				node.Config.Tags = workspaceSlicePointer(append([]string{}, f.Tags...))
			}
			if o.VideoType && f.MediaKind == "video" {
				node.Config.VideoType = &typ
			}
			if o.VideoCollectionIDs {
				node.Config.VideoCollectionIDs = workspaceSlicePointer(append([]uuid.UUID{}, f.VideoCollectionIDs...))
			}
			if o.ImageCollectionIDs {
				node.Config.ImageCollectionIDs = workspaceSlicePointer(append([]uuid.UUID{}, f.ImageCollectionIDs...))
			}
		}
		d.Files[f.ID.String()] = node
	}
	normalizeWorkspaceNames(&d)
	if fresh {
		return freshDesktopWorkspace(d, files)
	}
	for _, g := range oldGroups {
		d.Groups = append(d.Groups, ArchiveWorkspaceGroup{ID: g.ID.String(), ParentID: archiveWorkspaceMain, Name: g.Name, Config: ArchiveWorkspaceConfig{Title: g.Title, Description: g.Description, Tags: workspaceSlicePointer(g.Tags), VideoType: g.VideoType, VideoCollectionIDs: workspaceSlicePointer(g.VideoCollectionIDs), ImageCollectionIDs: workspaceSlicePointer(g.ImageCollectionIDs)}})
	}
	return flattenWorkspace(d, files)
}

func workspaceSlicePointer[T any](v []T) *[]T {
	if v == nil {
		return nil
	}
	out := append([]T{}, v...)
	return &out
}

func generateWorkspaceDirectoryGroups(d *ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem, initial bool) {
	if d.LayoutVersion >= 2 {
		generateDesktopGroups(d, files, initial)
		return
	}
	dirMap := map[string]ArchiveWorkspaceDirectory{}
	for _, dir := range d.Directories {
		dirMap[dir.ID] = dir
	}
	groupForDir := map[string]string{"": archiveWorkspaceMain}
	for _, g := range d.Groups {
		if g.DirectoryID != "" {
			groupForDir[g.DirectoryID] = g.ID
		}
	}
	var ensureGroup func(string) string
	ensureGroup = func(id string) string {
		if g, ok := groupForDir[id]; ok {
			return g
		}
		dir, ok := dirMap[id]
		if !ok {
			return archiveWorkspaceMain
		}
		parent := ensureGroup(dir.ParentID)
		name := dir.Name
		for n := 2; ; n++ {
			found := false
			for _, g := range d.Groups {
				if g.ParentID == parent && strings.EqualFold(g.Name, name) {
					found = true
					break
				}
			}
			if !found {
				break
			}
			name = fmt.Sprintf("%s（%d）", dir.Name, n)
		}
		gid := uuid.NewString()
		d.Groups = append(d.Groups, ArchiveWorkspaceGroup{ID: gid, ParentID: parent, Name: name, DirectoryID: id})
		groupForDir[id] = gid
		return gid
	}
	for _, file := range files {
		if !workspaceMedia(file) {
			continue
		}
		f, ok := d.Files[file.ID.String()]
		if !ok {
			continue
		}
		g := ensureGroup(f.DirectoryID)
		if initial {
			f.GroupID = g
			d.Files[file.ID.String()] = f
		}
	}
}

func workspaceMedia(f models.ArchiveImportFileListItem) bool {
	return f.EntryType == "file" && (f.MediaKind == "video" || f.MediaKind == "image")
}
func workspaceSuccess(f models.ArchiveImportFileListItem) bool {
	return f.Status == "ready" || f.Status == "existing"
}

// 只清理虚拟名称，保留源路径、目录标识和成员关系。换行仍交给校验拒绝。
func normalizeWorkspaceNames(d *ArchiveWorkspaceDraft) {
	trim := func(name string) string {
		if strings.ContainsAny(name, "\r\n") {
			return name
		}
		return strings.TrimSpace(name)
	}
	for i := range d.Directories {
		d.Directories[i].Name = trim(d.Directories[i].Name)
	}
	for id, f := range d.Files {
		if name := trim(f.Name); name != f.Name {
			f.Name = name
			d.Files[id] = f
		}
	}
}

func workspaceNameError(name string) string {
	switch {
	case strings.TrimSpace(name) == "":
		return "名称不能为空"
	case name == "." || name == "..":
		return "名称不能是 . 或 .."
	case strings.ContainsAny(name, "/\\\x00\r\n"):
		return "名称不能包含路径分隔符、空字符或换行"
	case name != strings.TrimSpace(name):
		return "名称首尾不能有空白"
	case utf8.RuneCountInString(name) > 200:
		return "名称不能超过 200 个字符"
	}
	return ""
}

func validateWorkspaceConfig(c ArchiveWorkspaceConfig) error {
	if c.TitleMode != nil && *c.TitleMode != "uniform" && *c.TitleMode != "filename" {
		return fmt.Errorf("标题模式无效")
	}
	if c.VideoType != nil && *c.VideoType != "short" && *c.VideoType != "movie" && *c.VideoType != "av" {
		return fmt.Errorf("视频类型无效")
	}
	if c.Title != nil && utf8.RuneCountInString(*c.Title) > 200 {
		return fmt.Errorf("标题不能超过200字")
	}
	for _, ids := range []*[]uuid.UUID{c.VideoCollectionIDs, c.ImageCollectionIDs} {
		if ids != nil {
			for _, id := range *ids {
				if id == uuid.Nil {
					return fmt.Errorf("合集标识无效")
				}
			}
		}
	}
	return nil
}

func validateWorkspace(d, old ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem, active map[string]bool) error {
	if (d.LayoutVersion < 2 && len(d.Groups) == 0) || len(d.Groups) > 10000 || len(d.Directories) > 100000 {
		return fmt.Errorf("工作区层级数量无效")
	}
	groups := map[string]ArchiveWorkspaceGroup{}
	names := map[string]bool{}
	for _, g := range d.Groups {
		if g.ID == "" || !workspaceValidGroupName(g.Name) {
			return fmt.Errorf("分组名称或标识无效")
		}
		if _, ok := groups[g.ID]; ok {
			return fmt.Errorf("分组标识重复")
		}
		key := g.ParentID + "/" + strings.ToLower(g.Name)
		if names[key] {
			return fmt.Errorf("同级分组不能重名")
		}
		names[key] = true
		groups[g.ID] = g
		if err := validateWorkspaceConfig(g.Config); err != nil {
			return err
		}
	}
	if d.LayoutVersion < 2 {
		main, ok := groups[archiveWorkspaceMain]
		if !ok || main.ParentID != "" {
			return fmt.Errorf("主分组不可删除或移动")
		}
		for id := range groups {
			seen := map[string]bool{}
			cur := id
			for cur != "" {
				g, ok := groups[cur]
				if !ok || seen[cur] {
					return fmt.Errorf("分组层级无效或存在循环")
				}
				seen[cur] = true
				if cur != archiveWorkspaceMain && g.ParentID == "" {
					return fmt.Errorf("普通分组必须继承主分组")
				}
				cur = g.ParentID
			}
		}
	} else {
		for _, g := range d.Groups {
			if g.ParentID != "" {
				return fmt.Errorf("分组必须为平级")
			}
		}
	}
	dirs := map[string]ArchiveWorkspaceDirectory{}
	entries := map[string]string{}
	for _, dir := range d.Directories {
		if dir.ID == "" {
			return fmt.Errorf("目录标识不能为空")
		}
		if reason := workspaceNameError(dir.Name); reason != "" {
			return fmt.Errorf("目录「%s」的%s", dir.Name, reason)
		}
		if _, ok := dirs[dir.ID]; ok {
			return fmt.Errorf("目录标识重复")
		}
		key := dir.ParentID + "/" + strings.ToLower(dir.Name)
		if _, exists := entries[key]; exists {
			return fmt.Errorf("同目录名称重复，请修改目录「%s」", dir.Name)
		}
		entries[key] = dir.Name
		dirs[dir.ID] = dir
	}
	// 同一次遍历遇到已访问的目录表示环，其他遍历访问过的路径已校验到根目录。
	visited := make(map[string]string, len(dirs))
	for start := range dirs {
		for id := start; id != ""; {
			dir, ok := dirs[id]
			if !ok || visited[id] == start {
				return fmt.Errorf("目录层级无效或存在循环")
			}
			if visited[id] != "" {
				break
			}
			visited[id] = start
			id = dir.ParentID
		}
	}
	lockedGroups := workspaceLockedGroups(old, active)
	var oldDirs map[string]ArchiveWorkspaceDirectory
	expected := 0
	for _, file := range files {
		if file.EntryType == "directory" {
			continue
		}
		expected++
		id := file.ID.String()
		f, ok := d.Files[id]
		if !ok {
			return fmt.Errorf("工作区缺少源文件「%s」，请刷新后重试", file.RelativePath)
		}
		if reason := workspaceNameError(f.Name); reason != "" {
			return fmt.Errorf("源文件「%s」的虚拟%s", file.RelativePath, reason)
		}
		if f.DirectoryID != "" {
			if _, ok := dirs[f.DirectoryID]; !ok {
				return fmt.Errorf("文件目录不存在")
			}
		}
		if f.GroupID != "" {
			if _, ok := groups[f.GroupID]; !ok {
				return fmt.Errorf("文件分组不存在")
			}
		}
		key := f.DirectoryID + "/" + strings.ToLower(f.Name)
		if other, exists := entries[key]; exists {
			return fmt.Errorf("「%s」与「%s」在同一目录下重名，请修改其中一个虚拟名称", other, file.RelativePath)
		}
		entries[key] = file.RelativePath
		if err := validateWorkspaceConfig(f.Config); err != nil {
			return err
		}
		if d.LayoutVersion >= 2 {
			if f.Config.VideoCollectionIDs != nil || f.Config.ImageCollectionIDs != nil {
				return fmt.Errorf("合集目标请在分组中设置")
			}
			prev := old.Files[id]
			if workspaceSuccess(file) && (prev.Excluded != f.Excluded || !reflect.DeepEqual(prev.Config, f.Config)) {
				return fmt.Errorf("已入库文件不能修改入库内容或排除资格")
			}
			if active[id] || file.Status == "processing" {
				if oldDirs == nil {
					oldDirs = make(map[string]ArchiveWorkspaceDirectory, len(old.Directories))
					for _, dir := range old.Directories {
						oldDirs[dir.ID] = dir
					}
				}
				if !reflect.DeepEqual(prev, f) || workspaceLogicalPath(oldDirs, prev) != workspaceLogicalPath(dirs, f) {
					return fmt.Errorf("处理中文件不能修改")
				}
			}
			if (lockedGroups[prev.GroupID] || lockedGroups[f.GroupID]) && prev.GroupID != f.GroupID {
				return fmt.Errorf("执行中的分组不能增删成员")
			}
		} else if workspaceSuccess(file) || active[id] || file.Status == "processing" {
			prev := old.Files[id]
			if prev.GroupID != f.GroupID || prev.Excluded != f.Excluded || !reflect.DeepEqual(prev.Config, f.Config) {
				return fmt.Errorf("旧工作区活动成员不可修改")
			}
		}
	}
	for _, g := range old.Groups {
		if lockedGroups[g.ID] && !reflect.DeepEqual(g, groups[g.ID]) {
			return fmt.Errorf("执行中的分组不能编辑或删除")
		}
	}
	if d.LayoutVersion != old.LayoutVersion || !reflect.DeepEqual(d.Template, old.Template) {
		return fmt.Errorf("工作区版本及上传模板不可修改")
	}
	if len(d.Files) != expected {
		return fmt.Errorf("工作区文件清单与源文件不一致")
	}
	return nil
}

func workspaceValidGroupName(s string) bool {
	return s != "" && s == strings.TrimSpace(s) && !strings.ContainsAny(s, "\x00\r\n") && utf8.RuneCountInString(s) <= 2000
}

func workspaceLockedGroups(d ArchiveWorkspaceDraft, active map[string]bool) map[string]bool {
	locked := make(map[string]bool)
	for id, running := range active {
		if group := d.Files[id].GroupID; running && group != "" {
			locked[group] = true
		}
	}
	return locked
}

func workspaceLogicalPath(dirs map[string]ArchiveWorkspaceDirectory, f ArchiveWorkspaceFile) string {
	parts := []string{f.Name}
	seen := map[string]bool{}
	for cur := f.DirectoryID; cur != "" && !seen[cur]; {
		seen[cur] = true
		dir := dirs[cur]
		parts = append(parts, dir.Name)
		cur = dir.ParentID
	}
	return strings.Join(parts, "/")
}
