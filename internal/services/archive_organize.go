package services

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"sort"
	"strings"

	"github.com/google/uuid"
	"video-server/internal/models"
)

// ArchiveOrganizationRequest previews groups, collections or file titles against one snapshot.
type ArchiveOrganizationRequest struct {
	Version      int64          `json:"version"`
	Cursor       *ArchiveCursor `json:"cursor,omitempty"`
	Collections  bool           `json:"collections,omitempty"`
	MergeIDs     []string       `json:"merge_ids,omitempty"`
	SuggestIDs   []string       `json:"suggest_ids,omitempty"`
	TitleFileIDs []string       `json:"title_file_ids,omitempty"`
}

// ArchiveOrganization is a read-only proposal against one saved workspace.
type ArchiveOrganization struct {
	Targets    []ArchiveCollectionTarget `json:"targets,omitempty"`
	Catalog    []ArchiveCollectionOption `json:"catalog,omitempty"`
	TitleModes map[string]string         `json:"title_modes,omitempty"`
	ArchiveCursor
	Version     int64                     `json:"version"`
	Items       []ArchiveOrganizationItem `json:"items"`
	ModelStatus string                    `json:"model_status"`
}

// ArchiveOrganizationItem represents one source directory. Only merge actions are selectable.
type ArchiveOrganizationItem struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Groups  []string       `json:"groups"`
	Videos  int            `json:"videos"`
	Images  int            `json:"images"`
	Similar int            `json:"similar"`
	Action  string         `json:"action"`
	Reason  string         `json:"reason"`
	Advice  *archiveAdvice `json:"advice,omitempty"`
	labels  []string
	depth   int
}

// PreviewArchiveOrganization reads a snapshot without initializing, repairing or saving a draft.
func (s *ArchiveImportService) PreviewArchiveOrganization(ctx context.Context, id uuid.UUID, in ArchiveOrganizationRequest) (ArchiveOrganization, error) {
	var out ArchiveOrganization
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY"); err != nil {
		return out, err
	}
	d, v, err := readWorkspace(ctx, tx, id)
	if err != nil {
		return out, err
	}
	if v != in.Version || d.LayoutVersion < 2 {
		return out, ErrArchiveWorkspaceConflict
	}
	store := ArchiveImportService{db: tx}
	cursor, err := store.archiveCursor(ctx, id)
	if err != nil {
		return out, err
	}
	files, err := store.ListFiles(ctx, id)
	if err != nil {
		return out, err
	}
	active, err := workspaceActiveJobs(ctx, tx, id)
	if err != nil {
		return out, err
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}

	out.ArchiveCursor = cursor
	out.Version = v
	if in.TitleFileIDs != nil {
		if in.Cursor == nil || *in.Cursor != cursor {
			return out, ErrArchiveWorkspaceConflict
		}
		if in.Collections || len(in.MergeIDs) > 0 || len(in.SuggestIDs) > 0 {
			return out, errors.New("标题复核只能使用已保存的分组")
		}
		out.TitleModes, out.ModelStatus, err = s.organizer.reviewTitles(ctx, d, files, active, in.TitleFileIDs)
		if err != nil {
			return out, err
		}
	} else if in.Collections {
		if in.Cursor == nil || *in.Cursor != cursor {
			return out, ErrArchiveWorkspaceConflict
		}
		if len(in.MergeIDs) > 0 {
			d, err = mergeOrganizeItems(d, organizeItems(d, files, active), in.MergeIDs)
			if err != nil {
				return out, err
			}
		}
		if err = s.previewArchiveCollections(ctx, d, files, active, in.SuggestIDs, &out); err != nil {
			return out, err
		}
	} else {
		out.Items = organizeItems(d, files, active)
		out.ModelStatus = s.organizer.advise(ctx, out.Items)
	}
	if err = ctx.Err(); err != nil {
		return out, err
	}
	// 模型调用期间可能有其他窗口编辑，不能向当前窗口展示过时的方案。
	progress, err := s.ArchiveProgress(ctx, id, -1)
	if err != nil {
		return out, err
	}
	if progress.Version != v || progress.ArchiveCursor != cursor || progress.Status == "extracting" {
		return out, ErrArchiveWorkspaceConflict
	}
	return out, nil
}

func cleanOrganizeName(name string) string {
	return strings.TrimSpace(archiveFilenameAdPattern.ReplaceAllString(name, ""))
}

func mediumLabel(name string) string {
	switch strings.ToLower(cleanOrganizeName(name)) {
	case "p", "pic", "pics", "img", "image", "images", "photo", "photos", "图片", "照片", "图", "图集", "相片", "写真":
		return "图片"
	case "v", "vid", "video", "videos", "视频", "影片", "录像":
		return "视频"
	case "短", "短片", "短视频", "clips", "clip":
		return "短片"
	case "长", "长片", "长视频":
		return "长片"
	}
	return ""
}

type organizeBranch struct {
	ArchiveOrganizationItem
	dirs      map[string]string
	groups    map[string]bool
	protected bool
	themes    bool
	mismatch  bool
}

// 索引按父子关系一次展开，避免深层目录下逐文件重走整条路径。
type organizeLocation struct {
	root  string
	depth int
	label string
}

func organizeLocations(d ArchiveWorkspaceDraft) (map[string]ArchiveWorkspaceDirectory, map[string]organizeLocation) {
	dirs := make(map[string]ArchiveWorkspaceDirectory, len(d.Directories))
	children := map[string][]string{}
	rootMedia := true
	for _, dir := range d.Directories {
		dirs[dir.ID] = dir
		children[dir.ParentID] = append(children[dir.ParentID], dir.ID)
		if dir.ParentID == "" && mediumLabel(dir.Name) == "" {
			rootMedia = false
		}
	}
	loc := map[string]organizeLocation{"": {label: "直属"}}
	queue := []string{""}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		for _, id := range children[parent] {
			cur := organizeLocation{root: loc[parent].root, depth: loc[parent].depth + 1}
			if parent == "" && !rootMedia {
				cur = organizeLocation{root: id}
			}
			cur.label = "直属"
			if cur.depth > 0 {
				cur.label = mediumLabel(dirs[id].Name)
				if cur.label == "" {
					cur.label = "主题目录"
				}
			}
			loc[id] = cur
			queue = append(queue, id)
		}
	}
	return dirs, loc
}

func organizeItems(d ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem, active map[string]bool) []ArchiveOrganizationItem {
	dirs, loc := organizeLocations(d)
	type sizeKey struct {
		kind string
		size int64
	}
	sizes := map[sizeKey]int{}
	for _, f := range files {
		if workspaceMedia(f) && f.FileSize > 0 {
			sizes[sizeKey{f.MediaKind, f.FileSize}]++
		}
	}
	groupByID := workspaceGroupsByID(d)
	locked := workspaceLockedGroups(d, active)
	// 一个被其他目录借用、或含非媒体文件的组也不能随本目录删除。
	for _, node := range d.Files {
		if g, ok := groupByID[node.GroupID]; ok && g.DirectoryID != node.DirectoryID {
			locked[g.ID] = true
		}
	}
	used := map[string]bool{}
	for _, g := range d.Groups {
		used[strings.ToLower(g.Name)] = true
	}
	branches := map[string]*organizeBranch{}
	ordered := []*organizeBranch{}
	for _, f := range files {
		node, ok := d.Files[f.ID.String()]
		if !ok {
			continue
		}
		if !workspaceMedia(f) {
			if node.GroupID != "" {
				locked[node.GroupID] = true
			}
			continue
		}
		place := loc[node.DirectoryID]
		b := branches[place.root]
		if b == nil {
			b = &organizeBranch{dirs: map[string]string{}, groups: map[string]bool{}}
			b.Name = cleanOrganizeName(dirs[place.root].Name)
			if place.root == "" && d.Template.Title != nil {
				b.Name = cleanOrganizeName(*d.Template.Title)
			}
			if !workspaceValidGroupName(b.Name) {
				b.Name = "根目录"
			}
			branches[place.root] = b
			ordered = append(ordered, b)
		}
		if f.MediaKind == "video" {
			b.Videos++
			b.mismatch = b.mismatch || place.label == "图片"
		} else {
			b.Images++
			b.mismatch = b.mismatch || place.label == "视频" || place.label == "短片" || place.label == "长片"
		}
		if sizes[sizeKey{f.MediaKind, f.FileSize}] > 1 {
			b.Similar++
		}
		g, exists := groupByID[node.GroupID]
		if !exists || node.Excluded || f.Status != "pending" || f.LinkedVideoID != nil || f.LinkedImageID != nil || g.DirectoryID != node.DirectoryID {
			b.protected = true
		}
		if prev, seen := b.dirs[node.DirectoryID]; !seen {
			b.dirs[node.DirectoryID] = node.GroupID
			b.depth = max(b.depth, place.depth)
			b.themes = b.themes || place.label == "主题目录"
			b.labels = append(b.labels, place.label)
		} else if prev != node.GroupID {
			b.protected = true
		}
		if exists && !b.groups[g.ID] {
			b.groups[g.ID] = true
			b.Groups = append(b.Groups, g.ID)
			if b.ID == "" || node.DirectoryID == place.root {
				b.ID = g.ID
			}
			dir := dirs[node.DirectoryID]
			automatic := g.Name == dir.Name || g.Name == dirs[dir.ParentID].Name+" / "+dir.Name
			if node.DirectoryID == "" {
				automatic = g.Name == "根目录" || d.Template.Title != nil && g.Name == *d.Template.Title
			}
			if !automatic || !reflect.DeepEqual(g.Config, d.Template) {
				b.protected = true
			}
		}
	}
	items := make([]ArchiveOrganizationItem, 0, len(ordered))
	for _, b := range ordered {
		for id := range b.groups {
			b.protected = b.protected || locked[id]
		}
		key := strings.ToLower(b.Name)
		switch {
		case b.protected:
			b.Action, b.Reason = "review", "存在人工调整、排除项或非待入库成员，保留原分组"
		case b.depth > 1 || b.themes && len(b.dirs) > 1:
			b.Action, b.Reason = "review", "包含独立主题或多层子目录，请逐组核对"
		case b.mismatch:
			b.Action, b.Reason = "review", "子目录名称与文件类型不一致，请核对归属"
		case b.Similar > 0:
			b.Action, b.Reason = "review", "存在同类型、同大小的文件，请核对内容"
		case len(b.Groups) < 2:
			b.Action, b.Reason = "keep", "已独立成组，无需合并"
		case used[key] && !strings.EqualFold(groupByID[b.ID].Name, b.Name):
			b.Action, b.Reason = "review", "目标名称与其他分组重名，请手动调整"
		default:
			b.Action, b.Reason = "merge", "仅按媒体类型或时长拆分，分组配置一致"
			used[key] = true
		}
		items = append(items, b.ArchiveOrganizationItem)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items
}

// Rebuild the selected proposals from the locked draft. No model text is persisted.
func mergeOrganizeItems(old ArchiveWorkspaceDraft, items []ArchiveOrganizationItem, ids []string) (ArchiveWorkspaceDraft, error) {
	invalid := errors.New("所选合并建议无效或已变化，请重新分析")
	selected := map[string]bool{}
	for _, id := range ids {
		if id == "" || selected[id] {
			return old, invalid
		}
		selected[id] = true
	}
	if len(selected) == 0 {
		return old, invalid
	}
	moves, names := map[string]string{}, map[string]string{}
	for _, it := range items {
		if it.Action != "merge" || !selected[it.ID] {
			continue
		}
		names[it.ID] = it.Name
		for _, id := range it.Groups {
			moves[id] = it.ID
		}
	}
	if len(names) != len(selected) {
		return old, invalid
	}
	next := old
	next.Files = maps.Clone(old.Files)
	next.Groups = make([]ArchiveWorkspaceGroup, 0, len(old.Groups))
	for _, g := range old.Groups {
		if id, ok := moves[g.ID]; ok {
			if id != g.ID {
				continue
			}
			g.Name = names[id]
		}
		next.Groups = append(next.Groups, g)
	}
	for id, f := range next.Files {
		if target, ok := moves[f.GroupID]; ok {
			f.GroupID = target
			next.Files[id] = f
		}
	}
	return next, nil
}
