package services

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

var genericAssistantTopic = regexp.MustCompile(`(?i)^(?:根目录|未分组|默认分组|主分组|未分类|其他|其它|未知|合集|花絮|vlog|长v|短v|散v|[0-9]{1,8}(?:[年._ -][0-9]{1,2})?(?:[月._ -][0-9]{1,2})?[日号月年]?)$`)

func assistantGeneric(name string) bool {
	return collectionWords(name) == "" || assistantMedium(name) || genericAssistantTopic.MatchString(name) || assistantDevice.MatchString(name)
}

// 模型提供主题线索，是否保留总合集及如何配对由本地统一决定。
func assistantTopic(g assistantPartition, name, root string, units []assistantUnit) (string, string, bool) {
	topic := assistantLabel(g.Collection, 120)
	reason := assistantLabel(g.Reason, 200)
	// 模型有时会把总合集回填到所有组，清单能印证的具体组名优先。
	if !assistantGeneric(name) && !strings.EqualFold(name, root) && assistantGrounded(name, units) {
		if g.Collection != "" && (topic == "" || assistantGeneric(topic) || !assistantGrounded(topic, units)) {
			return name, "按清单中的分组名匹配主题合集，请核对", true
		}
		return name, reason, g.Review
	}
	if topic != "" && assistantGrounded(topic, units) && !strings.EqualFold(topic, root) {
		if !assistantGeneric(topic) {
			return topic, reason, g.Review
		}
		// 单纯的类型、缩写和日期不建合集。独立系列需有明确的上下文说明。
		if strings.EqualFold(topic, name) && reason != "" && collectionWords(topic) != "" {
			return topic, reason, true
		}
	}
	if !strings.EqualFold(name, root) || g.Collection != "" {
		return "", "缺少明确主题，仅使用总合集", true
	}
	return "", reason, g.Review
}

// 工作台为同名目录生成“西湖 / V”“西湖 / P”等组名。只在匹配合集时略过末尾的通用标记。
func assistantSavedTopic(name string) string {
	parts := strings.Split(name, " / ")
	for len(parts) > 0 && assistantGeneric(cleanAssistantName(parts[len(parts)-1])) {
		parts = parts[:len(parts)-1]
	}
	return shortHint(cleanAssistantName(strings.Join(parts, " ")), 120)
}

// 补齐仅取已保存工作组及可编辑成员，不再按解压目录或标题重分组。
func assistantPlanUnits(d ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem, active map[string]bool, collectionsOnly bool) ([]assistantUnit, int) {
	if !collectionsOnly {
		return assistantUnits(d, files, active)
	}
	members := configurableMembers(d, files, active)
	var units []assistantUnit
	skipped := 0
	for _, f := range files {
		if workspaceMedia(f) {
			skipped++
		}
	}
	for _, g := range d.Groups {
		if assistantSavedTopic(g.Name) == "" {
			continue
		}
		for _, kind := range []string{"video", "image"} {
			u := assistantUnit{groupID: g.ID, groupName: g.Name, Kind: kind}
			for _, f := range members[g.ID] {
				if f.MediaKind == kind {
					u.files = append(u.files, f.ID.String())
				}
			}
			if len(u.files) > 0 {
				units = append(units, u)
				skipped -= len(u.files)
			}
		}
	}
	return units, skipped
}

func assistantSavedGroups(units []assistantUnit) []ArchiveAIGroup {
	var rows []ArchiveAIGroup
	for _, u := range units {
		if len(rows) == 0 || rows[len(rows)-1].fillID != u.groupID {
			rows = append(rows, ArchiveAIGroup{Name: u.groupName, topic: assistantSavedTopic(u.groupName), fillID: u.groupID})
		}
		row := &rows[len(rows)-1]
		row.Count += len(u.files)
		if u.Kind == "video" {
			row.Videos += len(u.files)
		} else {
			row.Images += len(u.files)
		}
	}
	return rows
}

func assistantTotalName(d ArchiveWorkspaceDraft, defaults map[string][]ArchiveCollectionOption, kind string) string {
	if len(defaults[kind]) == 1 {
		return defaults[kind][0].Name
	}
	other := "video"
	if kind == "video" {
		other = "image"
	}
	if len(defaults[kind]) == 0 && len(defaults[other]) == 1 {
		return defaults[other][0].Name
	}
	if d.Template.Title != nil {
		return *d.Template.Title
	}
	return ""
}

// 同一主题优先复用带总集名的精确匹配，再查主题原名。仅查本批相关名称。
func (a *ArchiveAssistant) targetCatalog(ctx context.Context, d ArchiveWorkspaceDraft, rows []ArchiveAIGroup) ([]ArchiveCollectionOption, error) {
	catalog, err := a.svc.workspaceCatalog(ctx, d, nil)
	if err != nil {
		return nil, err
	}
	defaults, err := selectedAssistantCollections(d, catalog)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, kind := range []string{"video", "image"} {
		total := assistantTotalName(d, defaults, kind)
		base := shortHint(cleanAssistantName(total), 120)
		names = append(names, strings.ToLower(total), strings.ToLower(base))
		for _, r := range rows {
			names = append(names, strings.ToLower(r.Name))
			if r.topic != "" {
				names = append(names, strings.ToLower(r.topic), strings.ToLower(assistantChildTitle(base, r.topic)))
			}
		}
	}
	slices.Sort(names)
	return a.svc.workspaceCatalog(ctx, d, slices.Compact(names))
}

func bindAssistantTargets(rows []ArchiveAIGroup, d ArchiveWorkspaceDraft, catalog []ArchiveCollectionOption) error {
	defaults, err := selectedAssistantCollections(d, catalog)
	if err != nil {
		return err
	}
	removed := map[string]bool{}
	for _, r := range rows {
		for _, s := range r.Sources {
			removed[s.ID] = true
		}
	}
	var groups []ArchiveWorkspaceGroup
	for _, g := range d.Groups {
		if !removed[g.ID] {
			groups = append(groups, g)
		}
	}
	original := workspaceGroupsByID(d)
	for i := range rows {
		r := &rows[i]
		var config ArchiveWorkspaceValues
		if r.fillID == "" {
			r.Name = uniqueWorkspaceGroupName(r.Name, groups)
			groups = append(groups, ArchiveWorkspaceGroup{Name: r.Name})
		} else {
			applyWorkspaceConfig(&config, original[r.fillID].Config)
		}
		for _, kind := range []string{"video", "image"} {
			if kind == "video" && r.Videos == 0 || kind == "image" && r.Images == 0 {
				continue
			}
			assigned := config.VideoCollectionIDs
			if kind == "image" {
				assigned = config.ImageCollectionIDs
			}
			total := assistantTotalName(d, defaults, kind)
			var shared []ArchiveAITarget
			for _, o := range defaults[kind] {
				shared = append(shared, ArchiveAITarget{Kind: kind, Name: o.Name, Reuse: true, existing: o.ID})
			}
			if len(shared) == 0 && cleanAssistantName(total) != "" {
				t, err := assistantTarget(kind, total, catalog)
				if err != nil {
					return err
				}
				shared = append(shared, t)
			}
			for _, t := range shared {
				t.Shared = true
				t.Assigned = t.Reuse && slices.Contains(assigned, t.existing)
				r.Targets = append(r.Targets, t)
			}
			// 保留已经选中的其他合集。已分开配对的旧组可以有管理员自定的主题名称。
			group := original[r.fillID]
			knownShared := group.SharedVideos
			if kind == "image" {
				knownShared = group.SharedImages
			}
			hasTopic := false
			for _, id := range assigned {
				if slices.ContainsFunc(shared, func(t ArchiveAITarget) bool { return t.existing == id }) {
					continue
				}
				at := slices.IndexFunc(catalog, func(o ArchiveCollectionOption) bool { return o.Kind == kind && o.ID == id && o.Active })
				if at < 0 {
					return errors.New("分组所选合集已停用或不存在，请先核对入库配置")
				}
				o := catalog[at]
				isShared := slices.Contains(knownShared, id)
				r.Targets = append(r.Targets, ArchiveAITarget{Kind: kind, Name: o.Name, Reuse: true, Shared: isShared, Assigned: true, existing: id})
				if !isShared && (group.SeparateCollections || strings.EqualFold(o.Name, r.topic)) {
					hasTopic = true
				}
			}
			if hasTopic {
				continue
			}
			topic := r.topic
			if topic == "" && len(shared) == 0 {
				topic = r.Name
			}
			if topic == "" || slices.ContainsFunc(shared, func(t ArchiveAITarget) bool { return strings.EqualFold(cleanAssistantName(t.Name), topic) }) {
				continue
			}
			scoped := assistantChildTitle(shortHint(cleanAssistantName(total), 120), topic)
			if slices.ContainsFunc(catalog, func(o ArchiveCollectionOption) bool {
				return o.Kind == kind && o.Active && strings.EqualFold(o.Name, scoped)
			}) {
				topic = scoped
			}
			t, err := assistantTarget(kind, topic, catalog)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(r.Targets, func(s ArchiveAITarget) bool { return s.Kind == kind && strings.EqualFold(s.Name, t.Name) }) {
				continue
			}
			r.Targets = append(r.Targets, t)
		}
	}
	return nil
}

// 新整理和旧草稿补齐共用目标解析，后者从原有配置追加，不改变组和文件的其它字段。
func applyAssistantTargets(ctx context.Context, tx pgx.Tx, g *ArchiveWorkspaceGroup, row ArchiveAIGroup, resolved map[string]uuid.UUID) error {
	var values ArchiveWorkspaceValues
	applyWorkspaceConfig(&values, g.Config)
	sharedV, sharedI := slices.Clone(g.SharedVideos), slices.Clone(g.SharedImages)
	for _, t := range row.Targets {
		k := t.Kind + "/" + strings.ToLower(t.Name)
		id, ok := resolved[k]
		if !ok {
			var err error
			id, err = resolveAssistantTarget(ctx, tx, t)
			if err != nil {
				return err
			}
			resolved[k] = id
		}
		if t.Kind == "video" {
			values.VideoCollectionIDs = append(values.VideoCollectionIDs, id)
			if t.Shared {
				sharedV = append(sharedV, id)
			}
		} else {
			values.ImageCollectionIDs = append(values.ImageCollectionIDs, id)
			if t.Shared {
				sharedI = append(sharedI, id)
			}
		}
	}
	if row.Videos > 0 {
		g.Config.VideoCollectionIDs = workspaceSlicePointer(dedupeArchiveUUIDs(values.VideoCollectionIDs))
	}
	if row.Images > 0 {
		g.Config.ImageCollectionIDs = workspaceSlicePointer(dedupeArchiveUUIDs(values.ImageCollectionIDs))
	}
	g.SharedVideos, g.SharedImages = dedupeArchiveUUIDs(sharedV), dedupeArchiveUUIDs(sharedI)
	g.SeparateCollections = true
	return nil
}

// PreviewCollections prepares a local, collection-only plan, even if the model is disabled.
func (a *ArchiveAssistant) PreviewCollections(ctx context.Context, id uuid.UUID, in ArchiveAIRequest) (*ArchiveAIPreview, error) {
	d, units, skipped, err := a.snapshot(ctx, id, in, true)
	if err != nil {
		return nil, err
	}
	rows := assistantSavedGroups(units)
	catalog, err := a.targetCatalog(ctx, d, rows)
	if err != nil {
		return nil, err
	}
	if err = bindAssistantTargets(rows, d, catalog); err != nil {
		return nil, err
	}
	out := &ArchiveAIPreview{ArchiveAIRequest: in, ID: uuid.New(), CollectionsOnly: true, Original: len(d.Groups), units: units, Skipped: skipped}
	for _, row := range rows {
		if slices.ContainsFunc(row.Targets, func(t ArchiveAITarget) bool { return !t.Assigned }) {
			out.Groups = append(out.Groups, row)
		} else {
			out.Skipped += row.Count
		}
	}
	if len(out.Groups) == 0 {
		return nil, errors.New("现有分组已配齐合集，或没有可补齐的明确主题")
	}
	return a.remember(ctx, id, out)
}
