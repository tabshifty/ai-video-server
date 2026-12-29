package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

// 只允许发送计数、局部编号和固定枚举。小写字段只在本地映射真实工作台。
type assistantUnit struct {
	ID       string `json:"id"`
	Root     string `json:"root"`
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	Depth    int    `json:"depth"`
	Topic    string `json:"topic,omitempty"`
	Count    int    `json:"count"`
	Numbered int    `json:"numbered,omitempty"`
	Episodes int    `json:"episodes,omitempty"`
	Serial   int    `json:"serial,omitempty"`
	Matches  int    `json:"matches,omitempty"`
	Dated    int    `json:"dated,omitempty"`
	Stems    int    `json:"stems,omitempty"`
	Known    bool   `json:"known,omitempty"`

	groupID, groupName, owner, topicName, parentTitle string
}

var assistantDate = regexp.MustCompile(`(?:19|20)\d{2}[-._年 ]?\d{1,2}[-._月 ]?\d{1,2}`)

func assistantUnits(d ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem, active map[string]bool) ([]assistantUnit, int) {
	members := configurableMembers(d, files, active)
	dirs, loc := organizeLocations(d)
	byID := workspaceGroupsByID(d)
	total := 0
	for _, f := range files {
		n := d.Files[f.ID.String()]
		if workspaceMedia(f) {
			total++
		}
		if g, ok := byID[n.GroupID]; ok && (!workspaceMedia(f) || g.DirectoryID != n.DirectoryID) {
			delete(members, n.GroupID)
		}
	}
	var units []assistantUnit
	roots, topics := map[string]string{}, map[string]string{}
	for _, g := range d.Groups {
		items := members[g.ID]
		if len(items) == 0 || g.SeparateCollections || !reflect.DeepEqual(g.Config, d.Template) {
			continue
		}
		dir := dirs[g.DirectoryID]
		name := dir.Name
		if g.DirectoryID == "" {
			name = "根目录"
			if d.Template.Title != nil && *d.Template.Title != "" {
				name = *d.Template.Title
			}
		}
		if g.Name != name && g.Name != dirs[dir.ParentID].Name+" / "+name {
			continue
		}
		place := loc[g.DirectoryID]
		if roots[place.root] == "" {
			roots[place.root] = "R" + strconv.Itoa(len(roots)+1)
		}
		base := dirs[place.root].Name
		if place.root == "" && d.Template.Title != nil {
			base = *d.Template.Title
		}
		owner := shortHint(base, 100)
		if owner == "" {
			owner = "根目录"
		}
		label := place.label
		clean := cleanOrganizeName(dir.Name)
		if strings.EqualFold(clean, "vlog") {
			label = "Vlog"
		}
		if label == "主题目录" && assistantDate.MatchString(clean) {
			label = "日期目录"
		}
		unit := assistantUnit{Root: roots[place.root], Depth: place.depth, Label: label, groupID: g.ID, groupName: g.Name, owner: owner}
		if d.Template.Title != nil {
			unit.parentTitle = *d.Template.Title
		}
		if label == "主题目录" || label == "日期目录" {
			// 子主题只用等值代号传递。去除日期和来源后为空的目录不另建主题合集。
			stem := strings.TrimRightFunc(collectionWords(assistantDate.ReplaceAllString(clean, "")), unicode.IsNumber)
			stem = strings.ReplaceAll(stem, collectionWords(owner), "")
			if stem != "" {
				key := unit.Root + "/" + stem
				if topics[key] == "" {
					topics[key] = "T" + strconv.Itoa(len(topics)+1)
				}
				unit.Topic = topics[key]
				unit.topicName = shortHint(owner+" · "+clean, 120)
			}
		}
		for _, kind := range []string{"video", "image"} {
			x := unit
			x.Kind = kind
			stems := map[string]bool{}
			for _, f := range items {
				if f.MediaKind != kind {
					continue
				}
				x.Count++
				value := deriveArchiveFilenameTitle(d.Files[f.ID.String()].Name)
				if assistantDate.MatchString(value) {
					x.Dated++
				}
				if strings.Contains(strings.ToLower(value), strings.ToLower(owner)) {
					x.Matches++
				}
				words := collectionWords(value)
				stem := strings.TrimRightFunc(words, unicode.IsNumber)
				if stem == "" {
					x.Numbered++
				} else {
					stems[stem] = true
					if assistantEpisode.MatchString(words) {
						x.Episodes++
					} else if stem != words {
						x.Serial++
					}
				}
			}
			if x.Count == 0 {
				continue
			}
			x.Stems = len(stems)
			x.ID = "G" + strconv.Itoa(len(units)+1)
			units = append(units, x)
			total -= x.Count
		}
	}
	return units, total
}

// ArchiveAIGroup represents a local collection target. Model output never supplies names or database IDs.
type ArchiveAIGroup struct {
	Name       string            `json:"name"`
	Kind       string            `json:"kind"`
	From       []string          `json:"from"`
	Count      int               `json:"count"`
	Collection string            `json:"collection"`
	Reuse      bool              `json:"reuse"`
	Review     bool              `json:"review"`
	Title      string            `json:"title"`
	Sources    []ArchiveAISource `json:"sources"`
	existing   uuid.UUID
}

func assistantGroups(units []assistantUnit, content string) ([]ArchiveAIGroup, error) {
	var answer struct {
		Groups []struct {
			IDs    []string        `json:"ids"`
			Scope  string          `json:"scope"`
			Review bool            `json:"review"`
			Title  json.RawMessage `json:"title"`
		} `json:"groups"`
	}
	dec := json.NewDecoder(strings.NewReader(content))
	dec.DisallowUnknownFields()
	if !json.Valid([]byte(content)) || dec.Decode(&answer) != nil || len(answer.Groups) == 0 {
		return nil, errAssistantOutput
	}
	byID := map[string]assistantUnit{}
	for _, u := range units {
		byID[u.ID] = u
	}
	type target struct{ root, kind, topic string }
	choices := map[string]target{}
	titles := map[string]assistantTitlePolicy{}
	review := map[target]bool{}
	for _, g := range answer.Groups {
		if len(g.IDs) == 0 || g.Scope != "topic" && g.Scope != "source" {
			return nil, errAssistantOutput
		}
		policy := assistantTitleRules(g.Title)
		var dest target
		for i, id := range g.IDs {
			u, ok := byID[id]
			if !ok {
				return nil, errAssistantOutput
			}
			delete(byID, id)
			t := target{root: u.Root, kind: u.Kind}
			if g.Scope == "topic" {
				if u.Topic == "" {
					return nil, errAssistantOutput
				}
				t.topic = u.Topic
			}
			if i > 0 && dest != t {
				return nil, errAssistantOutput
			}
			dest = t
			choices[id] = t
			titles[id] = policy
			review[t] = review[t] || g.Review
		}
	}
	if len(byID) > 0 {
		return nil, errAssistantOutput
	}
	// 模型可以保留细粒度分区。本地按相同来源、类型和目标折叠，稳定使用草稿顺序。
	var rows []ArchiveAIGroup
	indexes := map[target]int{}
	for _, u := range units {
		t := choices[u.ID]
		idx, ok := indexes[t]
		if !ok {
			idx = len(rows)
			indexes[t] = idx
			collection := u.owner
			if t.topic != "" {
				collection = u.topicName
			}
			kind := "视频"
			if t.kind == "image" {
				kind = "图片"
			}
			rows = append(rows, ArchiveAIGroup{Kind: t.kind, Name: collection + " · " + kind, Collection: collection, Review: review[t]})
		}
		row := &rows[idx]
		row.From = append(row.From, u.groupName)
		policy := titles[u.ID]
		base := row.Collection
		if policy.base == "source" {
			base = u.owner
		} else if policy.base == "topic" && u.topicName != "" {
			base = u.topicName
		}
		// 归并多个目录时，冲突的统一标题回落到共同合集名，文件策略仍按来源隔离。
		base = assistantChildTitle(u.parentTitle, base)
		if len(row.Sources) == 0 {
			row.Title = base
		} else if row.Title != base {
			row.Title = assistantChildTitle(u.parentTitle, row.Collection)
		}
		row.Sources = append(row.Sources, ArchiveAISource{ID: u.groupID, Rules: policy.rules})
		row.Count += u.Count
	}
	return rows, nil
}

func bindAssistantTargets(rows []ArchiveAIGroup, d ArchiveWorkspaceDraft, catalog []ArchiveCollectionOption) error {
	used := map[string]bool{}
	removed := map[string]bool{}
	for _, r := range rows {
		for _, source := range r.Sources {
			removed[source.ID] = true
		}
	}
	var groups []ArchiveWorkspaceGroup
	for _, g := range d.Groups {
		if !removed[g.ID] {
			groups = append(groups, g)
		}
	}
	for i := range rows {
		r := &rows[i]
		r.Name = uniqueWorkspaceGroupName(r.Name, groups)
		groups = append(groups, ArchiveWorkspaceGroup{Name: r.Name})
		key := r.Kind + "/" + strings.ToLower(r.Collection)
		if used[key] {
			return errors.New("不同来源的合集建议重名，请先调整目录名称")
		}
		used[key] = true
		for _, option := range catalog {
			if option.Kind == r.Kind && strings.EqualFold(option.Name, r.Collection) {
				if !option.Active {
					return fmt.Errorf("同名合集「%s」已停用，请先核对", option.Name)
				}
				r.Reuse = true
				r.existing = option.ID
				r.Collection = option.Name
			}
		}
	}
	return nil
}

// 根据服务端预览重建草稿，同一事务创建合集。文件名、目录和人工标题保持原值。
func applyAssistantGroups(ctx context.Context, tx pgx.Tx, d ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem, active map[string]bool, p *ArchiveAIPreview) (ArchiveWorkspaceDraft, error) {
	units, _ := assistantUnits(d, files, active)
	if !reflect.DeepEqual(units, p.units) {
		return d, ErrArchiveWorkspaceConflict
	}
	next := d
	next.Groups = nil
	next.Files = maps.Clone(d.Files)
	type key struct{ group, kind string }
	moved := map[key]string{}
	replaced := map[string]bool{}
	var defaults ArchiveWorkspaceValues
	applyWorkspaceConfig(&defaults, d.Template)
	for _, r := range p.Groups {
		pick := ArchiveCollectionPick{ID: r.existing}
		if !r.Reuse {
			pick.Name = r.Collection
		}
		video := r.Kind == "video"
		collection, err := resolveArchivePick(ctx, tx, &pick, video)
		if err != nil {
			return d, err
		}
		if r.Reuse {
			query := "SELECT name FROM collections WHERE id=$1"
			if !video {
				query = "SELECT name FROM collections_images WHERE id=$1"
			}
			var name string
			if err = tx.QueryRow(ctx, query, collection).Scan(&name); err != nil || name != r.Collection {
				return d, ErrArchiveWorkspaceConflict
			}
		}
		g := ArchiveWorkspaceGroup{ID: uuid.NewString(), Name: r.Name, Config: d.Template}
		// 仅保留当前媒体类型的模板目标，不为纯图片组挂总视频合集或反向配对。
		var videos, images []uuid.UUID
		if video {
			videos = dedupeArchiveUUIDs(append(slices.Clone(defaults.VideoCollectionIDs), collection))
		} else {
			images = dedupeArchiveUUIDs(append(slices.Clone(defaults.ImageCollectionIDs), collection))
		}
		g.Config.VideoCollectionIDs = workspaceSlicePointer(videos)
		g.Config.ImageCollectionIDs = workspaceSlicePointer(images)
		next.Groups = append(next.Groups, g)
		for _, source := range r.Sources {
			moved[key{source.ID, r.Kind}] = g.ID
			replaced[source.ID] = true
		}
	}
	for _, g := range d.Groups {
		if !replaced[g.ID] {
			next.Groups = append(next.Groups, g)
		}
	}
	for _, f := range files {
		id := f.ID.String()
		node := next.Files[id]
		if !replaced[node.GroupID] {
			continue
		}
		group := moved[key{node.GroupID, f.MediaKind}]
		if group == "" {
			return d, ErrArchiveWorkspaceConflict
		}
		node.GroupID = group
		next.Files[id] = node
	}
	if err := applyAssistantTitles(&next, p); err != nil {
		return d, err
	}
	return next, nil
}
