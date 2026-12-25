package services

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
	"video-server/internal/repository"
)

// ArchiveCollectionPick refers to an existing collection or an explicitly confirmed new name.
type ArchiveCollectionPick struct {
	ID   uuid.UUID `json:"id,omitempty"`
	Name string    `json:"name,omitempty"`
}

type ArchiveGroupAddition struct {
	GroupID string                 `json:"group_id"`
	Video   *ArchiveCollectionPick `json:"video,omitempty"`
	Image   *ArchiveCollectionPick `json:"image,omitempty"`
	Tags    []string               `json:"tags,omitempty"`
}

type ArchiveCollectionOption struct {
	Kind   string    `json:"kind"`
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Active bool      `json:"active"`
}

type ArchiveCollectionTarget struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Owner         string   `json:"owner"`
	RuleName      string   `json:"rule_name"`
	SuggestedName string   `json:"suggested_name"`
	Videos        int      `json:"videos"`
	Images        int      `json:"images"`
	Folders       []string `json:"folders"`
	VideoExamples []string `json:"video_examples,omitempty"`
	ImageExamples []string `json:"image_examples,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	Modeled       bool     `json:"modeled,omitempty"`
	owners        []string
}

// 预览、应用共用同一份准入规则。只为整组待入库的媒体追加配置。
func configurableMembers(d ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem, active map[string]bool) map[string][]*models.ArchiveImportFileListItem {
	members := map[string][]*models.ArchiveImportFileListItem{}
	locked := workspaceLockedGroups(d, active)
	for i := range files {
		f := &files[i]
		node := d.Files[f.ID.String()]
		if node.GroupID == "" || !workspaceMedia(*f) {
			continue
		}
		if node.Excluded || f.Status != "pending" || f.LinkedVideoID != nil || f.LinkedImageID != nil {
			locked[node.GroupID] = true
			continue
		}
		members[node.GroupID] = append(members[node.GroupID], f)
	}
	for id := range locked {
		delete(members, id)
	}
	return members
}

func shortHint(s string, limit int) string {
	s = strings.Join(strings.Fields(cleanOrganizeName(s)), " ")
	if utf8.RuneCountInString(s) > limit {
		return string([]rune(s)[:limit])
	}
	return s
}

// 按去掉末尾流水号的名称归并，优先展示出现次数多的不同词干。
// 目录中只有编号时仍留一个样本，让审核者看见命名依据的局限。
type archiveNameSamples struct {
	first []string
	count map[string]int
}

func (s *archiveNameSamples) add(filename string) {
	name := shortHint(deriveArchiveFilenameTitle(filename), 42)
	if name == "" {
		return
	}
	stem := strings.TrimRightFunc(collectionWords(name), unicode.IsNumber)
	if s.count == nil {
		s.count = map[string]int{}
	}
	if s.count[stem] == 0 {
		s.first = append(s.first, name)
	}
	s.count[stem]++
}

func (s archiveNameSamples) examples() []string {
	var top []string
	best := [2]int{-1, -1}
	for _, name := range s.first {
		stem := strings.TrimRightFunc(collectionWords(name), unicode.IsNumber)
		score := s.count[stem]
		if stem == "" {
			score = 0
		}
		if score > best[0] {
			best[0], best[1] = score, best[0]
			top = append([]string{name}, top[:min(1, len(top))]...)
		} else if score > best[1] {
			best[1] = score
			top = append(top[:1], name)
		}
	}
	return top
}

func targetEvidence(d ArchiveWorkspaceDraft, dirs map[string]ArchiveWorkspaceDirectory, loc map[string]organizeLocation, g ArchiveWorkspaceGroup, members []*models.ArchiveImportFileListItem) ArchiveCollectionTarget {
	t := ArchiveCollectionTarget{ID: g.ID, Name: g.Name}
	seen := map[string]bool{}
	var common []string
	var videoNames, imageNames archiveNameSamples
	for _, f := range members {
		node := d.Files[f.ID.String()]
		if f.MediaKind == "video" {
			t.Videos++
			videoNames.add(node.Name)
		} else {
			t.Images++
			imageNames.add(node.Name)
		}
		if seen[node.DirectoryID] {
			continue
		}
		var trail []string
		// 极深目录仅保留来源和最近几层，避免为每个文件夹重走整棵目录树。
		for id := node.DirectoryID; id != "" && len(trail) < len(dirs); id = dirs[id].ParentID {
			if len(trail) == 5 {
				if root := loc[id].root; root != "" {
					trail = append(trail, root)
				}
				break
			}
			trail = append(trail, id)
		}
		slices.Reverse(trail)
		if len(seen) == 0 {
			common = trail
		} else {
			n := 0
			for n < len(trail) && n < len(common) && trail[n] == common[n] {
				n++
			}
			common = common[:n]
		}
		seen[node.DirectoryID] = true
		if len(t.Folders) < 3 {
			names := []string{}
			for _, id := range trail {
				names = append(names, shortHint(dirs[id].Name, 48))
			}
			if len(names) == 0 {
				names = append(names, "根目录")
			}
			t.Folders = append(t.Folders, strings.Join(names, " / "))
		}
	}
	t.VideoExamples, t.ImageExamples = videoNames.examples(), imageNames.examples()
	for _, id := range common {
		name := shortHint(dirs[id].Name, 80)
		if name != "" && mediumLabel(name) == "" {
			t.owners = append(t.owners, name)
		}
	}
	if len(t.owners) == 0 {
		root := "根目录"
		if d.Template.Title != nil && strings.TrimSpace(*d.Template.Title) != "" {
			root = shortHint(*d.Template.Title, 80)
		}
		t.owners = []string{root}
	}
	t.Owner = t.owners[0]
	leaf := t.owners[len(t.owners)-1]
	// 介质目录只表示存放方式。多层主题保留上级，避免不同来源的“第一期”重名。
	t.SuggestedName = shortHint(strings.ReplaceAll(g.Name, " / ", " · "), 120)
	if t.SuggestedName == "" || mediumLabel(dirs[g.DirectoryID].Name) != "" || (len(common) > 0 && mediumLabel(dirs[common[len(common)-1]].Name) != "") {
		t.SuggestedName = leaf
	}
	if len(t.owners) > 1 && t.SuggestedName == leaf {
		// 中间目录也能区分同一大文件夹下的两套“第一期”。
		parts := slices.Clone(t.owners)
		if utf8.RuneCountInString(strings.Join(parts, " · ")) > 120 {
			for i, part := range parts {
				parts[i] = shortHint(part, 120/len(parts)-3)
			}
		}
		t.SuggestedName = strings.Join(parts, " · ")
	}
	t.RuleName = t.SuggestedName
	return t
}

// 先按整批计算规则建议，按需只把本页的文字证据交给本机模型。
func (s *ArchiveImportService) previewArchiveCollections(ctx context.Context, d ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem, active map[string]bool, ids []string, out *ArchiveOrganization) error {
	if len(ids) > 6 {
		return fmt.Errorf("每次最多优化六组")
	}
	chosen := map[string]bool{}
	for _, id := range ids {
		chosen[id] = true
	}
	members := configurableMembers(d, files, active)
	dirs, loc := organizeLocations(d)
	var tags []models.VideoTagStat
	if s.repo != nil {
		var err error
		tags, err = s.repo.ListPopularVideoTags(ctx, 200)
		if err != nil {
			return err
		}
	}
	for _, g := range d.Groups {
		if len(members[g.ID]) == 0 || len(ids) > 0 && !chosen[g.ID] {
			continue
		}
		t := targetEvidence(d, dirs, loc, g, members[g.ID])
		if t.Videos > 0 {
			text := strings.ToLower(t.SuggestedName + " " + strings.Join(t.VideoExamples, " "))
			for _, tag := range tags {
				if strings.Contains(text, strings.ToLower(tag.Tag)) {
					t.Tags = append(t.Tags, tag.Tag)
				}
				if len(t.Tags) >= 3 {
					break
				}
			}
		}
		out.Targets = append(out.Targets, t)
	}
	out.ModelStatus = "rules"
	if len(ids) > 0 {
		if len(out.Targets) != len(ids) {
			return ErrArchiveWorkspaceConflict
		}
		out.ModelStatus = s.organizer.suggestCollections(ctx, out.Targets, tags)
	}
	// 一次按规范名与现有编号查询，避免逐组分页搜索导致漏掉同名合集。
	names := make([]string, 0, len(out.Targets)*3)
	for _, t := range out.Targets {
		names = append(names, strings.ToLower(t.RuleName), strings.ToLower(t.SuggestedName), strings.ToLower(t.Owner))
	}
	var err error
	out.Catalog, err = s.workspaceCatalog(ctx, d, names)
	return err
}

func (s *ArchiveImportService) workspaceCatalog(ctx context.Context, d ArchiveWorkspaceDraft, names []string) ([]ArchiveCollectionOption, error) {
	var videoIDs, imageIDs []uuid.UUID
	addIDs := func(c ArchiveWorkspaceConfig) {
		if c.VideoCollectionIDs != nil {
			videoIDs = append(videoIDs, *c.VideoCollectionIDs...)
		}
		if c.ImageCollectionIDs != nil {
			imageIDs = append(imageIDs, *c.ImageCollectionIDs...)
		}
	}
	addIDs(d.Template)
	for _, g := range d.Groups {
		addIDs(g.Config)
	}
	if len(names)+len(videoIDs)+len(imageIDs) == 0 {
		return nil, nil
	}
	videoIDs = dedupeArchiveUUIDs(videoIDs)
	imageIDs = dedupeArchiveUUIDs(imageIDs)
	var result []ArchiveCollectionOption
	rows, err := s.db.Query(ctx, `SELECT 'video',id,name,active FROM collections WHERE normalized_name=ANY($1) OR id=ANY($2)
 UNION ALL SELECT 'image',id,name,active FROM collections_images WHERE normalized_name=ANY($1) OR id=ANY($3)`, names, videoIDs, imageIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item ArchiveCollectionOption
		if err = rows.Scan(&item.Kind, &item.ID, &item.Name, &item.Active); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func resolveArchivePick(ctx context.Context, tx pgx.Tx, p *ArchiveCollectionPick, video bool) (uuid.UUID, error) {
	if p.ID != uuid.Nil {
		if p.Name != "" {
			return uuid.Nil, fmt.Errorf("不能同时选择已有合集和创建合集")
		}
		query := "SELECT active FROM collections WHERE id=$1 FOR SHARE"
		if !video {
			query = "SELECT active FROM collections_images WHERE id=$1 FOR SHARE"
		}
		var active bool
		if err := tx.QueryRow(ctx, query, p.ID).Scan(&active); err != nil || !active {
			return uuid.Nil, fmt.Errorf("所选合集不存在或已停用，请重新选择")
		}
		return p.ID, nil
	}
	name := strings.Join(strings.Fields(p.Name), " ")
	if name == "" || utf8.RuneCountInString(name) > 120 || strings.ContainsRune(name, 0) {
		return uuid.Nil, fmt.Errorf("合集名称须为 1 至 120 字")
	}
	var id uuid.UUID
	var err error
	if video {
		var v models.AdminCollection
		v, err = repository.CreateCollectionWith(ctx, tx, models.AdminCollectionInput{Name: name, Active: true})
		id = v.ID
	} else {
		var i models.AdminImageCollection
		i, err = repository.CreateImageCollectionWith(ctx, tx, models.AdminImageCollectionInput{Name: name, Active: true})
		id = i.ID
	}
	if repository.IsUniqueViolation(err) {
		return uuid.Nil, fmt.Errorf("「%s」已存在，请搜索并复用或修改名称", name)
	}
	return id, err
}

func applyArchiveCollections(ctx context.Context, tx pgx.Tx, d *ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem, active map[string]bool, additions []ArchiveGroupAddition) error {
	members := configurableMembers(*d, files, active)
	byID := map[string]*ArchiveWorkspaceGroup{}
	for i := range d.Groups {
		g := &d.Groups[i]
		byID[g.ID] = g
	}
	var defaults ArchiveWorkspaceValues
	applyWorkspaceConfig(&defaults, d.Template)
	var requested []string
	for _, a := range additions {
		requested = append(requested, a.Tags...)
	}
	if tags := normalizeArchiveTags(requested); len(tags) > 0 {
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(DISTINCT lower(trim(tag))) FROM video_tags WHERE lower(trim(tag))=ANY($1)", tags).Scan(&count); err != nil {
			return err
		}
		if count != len(tags) {
			return fmt.Errorf("只能复用已有的视频标签，请刷新后再试")
		}
	}
	// 跨次整理也不能把已分配的专属合集再挂给另一个组。
	chosen := map[uuid.UUID]bool{}
	for _, group := range d.Groups {
		var current ArchiveWorkspaceValues
		applyWorkspaceConfig(&current, group.Config)
		for _, id := range current.VideoCollectionIDs {
			chosen[id] = true
		}
		for _, id := range current.ImageCollectionIDs {
			chosen[id] = true
		}
	}
	for _, a := range additions {
		g := byID[a.GroupID]
		if g == nil || len(members[a.GroupID]) == 0 {
			return fmt.Errorf("分组重复、已变化或包含不可编辑的成员")
		}
		delete(byID, a.GroupID)
		hasVideo, hasImage := false, false
		for _, f := range members[a.GroupID] {
			hasVideo = hasVideo || f.MediaKind == "video"
			hasImage = hasImage || f.MediaKind == "image"
		}
		tags := normalizeArchiveTags(a.Tags)
		if a.Video == nil && a.Image == nil && len(tags) == 0 {
			return fmt.Errorf("未选择新增的合集或标签")
		}
		if !hasVideo && (a.Video != nil || len(tags) > 0) || !hasImage && a.Image != nil {
			return fmt.Errorf("所选配置与组内媒体类型不符")
		}
		var v ArchiveWorkspaceValues
		applyWorkspaceConfig(&v, g.Config)
		add := func(p *ArchiveCollectionPick, video bool, shared, current []uuid.UUID) (*[]uuid.UUID, error) {
			values := append(slices.Clone(shared), current...)
			if p != nil {
				id, err := resolveArchivePick(ctx, tx, p, video)
				if err != nil {
					return nil, err
				}
				if slices.Contains(shared, id) {
					return nil, fmt.Errorf("共用合集不能同时作为专属合集")
				}
				if chosen[id] {
					return nil, fmt.Errorf("该合集已配置到分组，请选择其他专属合集")
				}
				chosen[id] = true
				values = append(values, id)
			}
			return workspaceSlicePointer(dedupeArchiveUUIDs(values)), nil
		}
		var err error
		g.Config.VideoCollectionIDs, err = add(a.Video, true, defaults.VideoCollectionIDs, v.VideoCollectionIDs)
		if err != nil {
			return err
		}
		g.Config.ImageCollectionIDs, err = add(a.Image, false, defaults.ImageCollectionIDs, v.ImageCollectionIDs)
		if err != nil {
			return err
		}
		if len(tags) > 0 {
			g.Config.Tags = workspaceSlicePointer(normalizeArchiveTags(append(v.Tags, tags...)))
		}
		g.SeparateCollections = true
	}
	return nil
}
