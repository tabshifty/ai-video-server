package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

// ArchiveAITarget is resolved against the local catalog, never a provider-supplied database ID.
type ArchiveAITarget struct {
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Reuse    bool   `json:"reuse"`
	existing uuid.UUID
}

// ArchiveAIGroup maps the exact files of one working group to independent media targets.
type ArchiveAIGroup struct {
	Name        string            `json:"name"`
	From        []string          `json:"from"`
	Count       int               `json:"count"`
	Videos      int               `json:"videos"`
	Images      int               `json:"images"`
	Review      bool              `json:"review"`
	Reason      string            `json:"reason,omitempty"`
	Title       string            `json:"title"`
	Sources     []ArchiveAISource `json:"sources"`
	Targets     []ArchiveAITarget `json:"targets"`
	Suggestions map[string]string `json:"suggestions"`
	separate    string
}

type assistantPartition struct {
	Name       string   `json:"name"`
	IDs        []string `json:"ids"`
	Collection string   `json:"collection"`
	Reason     string   `json:"reason"`
	Review     bool     `json:"review"`
}

func assistantLabel(s string, limit int) string {
	if strings.IndexFunc(s, unicode.IsControl) >= 0 || strings.ContainsAny(s, "<>{}/\\") || utf8.RuneCountInString(s) > limit {
		return ""
	}
	return cleanAssistantName(s)
}

func assistantMedium(name string) bool {
	return mediumLabel(name) != "" || strings.EqualFold(name, "tp") || strings.EqualFold(name, "sp")
}

// 专属合集须有同组目录或文件中的真实名称做依据，不能仅凭模型返回的任意字符串建库。
func assistantGrounded(name string, units []assistantUnit) bool {
	if name == "" {
		return false
	}
	for _, part := range strings.Split(name, "·") {
		word := collectionWords(strings.TrimSpace(part))
		if word == "" {
			return false
		}
		found := false
		for _, u := range units {
			for _, values := range [][]string{u.Dirs, u.Names} {
				if slices.ContainsFunc(values, func(v string) bool { return strings.Contains(collectionWords(v), word) }) {
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func assistantGroups(units []assistantUnit, content string) ([]ArchiveAIGroup, error) {
	var answer struct {
		Root   string               `json:"root"`
		Groups []assistantPartition `json:"groups"`
		Titles json.RawMessage      `json:"titles"`
	}
	dec := json.NewDecoder(strings.NewReader(content))
	dec.DisallowUnknownFields()
	if !json.Valid([]byte(content)) || dec.Decode(&answer) != nil || len(answer.Groups) == 0 || len(answer.Groups) > len(units) {
		return nil, errAssistantOutput
	}
	var templates map[string]json.RawMessage
	if json.Unmarshal(answer.Titles, &templates) != nil {
		templates = nil
	}
	byID := make(map[string]int, len(units))
	for i, u := range units {
		byID[u.ID] = i
	}
	rows := make([]ArchiveAIGroup, len(answer.Groups))
	root := assistantRoot(units[0].parentTitle, answer.Root)
	titles := make(map[string][]assistantTitleCandidate, len(units))
	for i, g := range answer.Groups {
		if len(g.IDs) == 0 {
			return nil, errAssistantOutput
		}
		var members []assistantUnit
		for _, id := range g.IDs {
			pos, ok := byID[id]
			if !ok {
				return nil, errAssistantOutput
			}
			delete(byID, id)
			members = append(members, units[pos])
		}
		name := assistantLabel(g.Name, 120)
		if name == "" {
			return nil, errAssistantOutput
		}
		if assistantMedium(name) {
			name = root
		}
		if name == "" {
			return nil, errAssistantOutput
		}
		row := &rows[i]
		*row = ArchiveAIGroup{Name: name, Review: g.Review, Title: assistantChildTitle(root, name), Suggestions: map[string]string{}}
		if g.Collection != "" {
			separate := assistantLabel(g.Collection, 120)
			reason := assistantLabel(g.Reason, 200)
			row.Review = true
			if reason != "" && !assistantMedium(separate) && assistantGrounded(separate, members) {
				row.separate = separate
				row.Reason = reason
				// 已判定不属于总合集时，标题也不强行拼上无关的总标题。
				row.Title = assistantChildTitle(separate, name)
			} else {
				row.Reason = "缺少独立主题依据，已回到默认合集"
			}
		}
		if !assistantGrounded(name, members) && name != root {
			row.Review = true
		}
		sources := map[string]int{}
		for _, u := range members {
			j, ok := sources[u.groupID]
			if !ok {
				j = len(row.Sources)
				sources[u.groupID] = j
				row.Sources = append(row.Sources, ArchiveAISource{ID: u.groupID})
				row.From = append(row.From, u.groupName)
			}
			row.Sources[j].Files = append(row.Sources[j].Files, u.files...)
			row.Count += len(u.files)
			if u.Kind == "video" {
				row.Videos += len(u.files)
			} else {
				row.Images += len(u.files)
			}
			var pattern string
			if json.Unmarshal(templates[u.ID], &pattern) == nil {
				titles[u.ID] = assistantCandidates(row, u, pattern)
			}
		}
	}
	if len(byID) > 0 {
		return nil, errAssistantOutput
	}
	expandAssistantTitles(units, titles)
	return rows, nil
}

func selectedAssistantCollections(d ArchiveWorkspaceDraft, catalog []ArchiveCollectionOption) (map[string][]ArchiveCollectionOption, error) {
	var defaults ArchiveWorkspaceValues
	applyWorkspaceConfig(&defaults, d.Template)
	out := map[string][]ArchiveCollectionOption{}
	for kind, ids := range map[string][]uuid.UUID{"video": defaults.VideoCollectionIDs, "image": defaults.ImageCollectionIDs} {
		for _, id := range dedupeArchiveUUIDs(ids) {
			j := slices.IndexFunc(catalog, func(o ArchiveCollectionOption) bool { return o.ID == id && o.Kind == kind })
			if j < 0 || !catalog[j].Active {
				return nil, errors.New("默认合集已停用或不存在，请先核对入库配置")
			}
			out[kind] = append(out[kind], catalog[j])
		}
	}
	return out, nil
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
	for i := range rows {
		r := &rows[i]
		r.Name = uniqueWorkspaceGroupName(r.Name, groups)
		groups = append(groups, ArchiveWorkspaceGroup{Name: r.Name})
		for _, kind := range []string{"video", "image"} {
			if kind == "video" && r.Videos == 0 || kind == "image" && r.Images == 0 {
				continue
			}
			if r.separate == "" && len(defaults[kind]) > 0 {
				for _, o := range defaults[kind] {
					r.Targets = append(r.Targets, ArchiveAITarget{Kind: kind, Name: o.Name, Reuse: true, existing: o.ID})
				}
				continue
			}
			// 未选一侧时优先找另一侧选中合集的同名目标，再考虑入库标题。
			name := r.separate
			if name == "" {
				other := "video"
				if kind == "video" {
					other = "image"
				}
				if len(defaults[other]) == 1 {
					name = defaults[other][0].Name
				}
				if name == "" && d.Template.Title != nil {
					name = *d.Template.Title
				}
				if cleanAssistantName(name) == "" {
					name = r.Name
				}
			}
			target, err := assistantTarget(kind, name, catalog)
			if err != nil {
				return err
			}
			r.Targets = append(r.Targets, target)
		}
	}
	return nil
}

func assistantTarget(kind, name string, catalog []ArchiveCollectionOption) (ArchiveAITarget, error) {
	cleaned := shortHint(cleanAssistantName(name), 120)
	for _, query := range []string{name, cleaned} {
		for _, o := range catalog {
			if o.Kind == kind && strings.EqualFold(o.Name, query) {
				if !o.Active {
					return ArchiveAITarget{}, fmt.Errorf("同名合集「%s」已停用，请先核对", o.Name)
				}
				return ArchiveAITarget{Kind: kind, Name: o.Name, Reuse: true, existing: o.ID}, nil
			}
		}
	}
	if cleaned == "" {
		return ArchiveAITarget{}, errors.New("建议的合集名称无效，请先选择合适的默认合集")
	}
	return ArchiveAITarget{Kind: kind, Name: cleaned}, nil
}

func resolveAssistantTarget(ctx context.Context, tx pgx.Tx, t ArchiveAITarget) (uuid.UUID, error) {
	pick := ArchiveCollectionPick{ID: t.existing}
	if !t.Reuse {
		pick.Name = t.Name
	}
	id, err := resolveArchivePick(ctx, tx, &pick, t.Kind == "video")
	if err != nil {
		return uuid.Nil, err
	}
	if t.Reuse {
		query := "SELECT name FROM collections WHERE id=$1"
		if t.Kind == "image" {
			query = "SELECT name FROM collections_images WHERE id=$1"
		}
		var name string
		if err = tx.QueryRow(ctx, query, id).Scan(&name); err != nil || name != t.Name {
			return uuid.Nil, ErrArchiveWorkspaceConflict
		}
	}
	return id, nil
}

func applyAssistantGroups(ctx context.Context, tx pgx.Tx, d ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem, active map[string]bool, p *ArchiveAIPreview) (ArchiveWorkspaceDraft, error) {
	units, _ := assistantUnits(d, files, active)
	if !reflect.DeepEqual(units, p.units) {
		return d, ErrArchiveWorkspaceConflict
	}
	next := d
	next.Groups = nil
	next.Files = maps.Clone(d.Files)
	members := make(map[string]string)
	for _, u := range units {
		for _, id := range u.files {
			members[id] = u.groupID
		}
	}
	replaced := map[string]bool{}
	resolved := map[string]uuid.UUID{}
	for _, r := range p.Groups {
		g := ArchiveWorkspaceGroup{ID: uuid.NewString(), Name: r.Name, Config: d.Template}
		var videos, images []uuid.UUID
		for _, t := range r.Targets {
			k := t.Kind + "/" + strings.ToLower(t.Name)
			id, ok := resolved[k]
			if !ok {
				var err error
				id, err = resolveAssistantTarget(ctx, tx, t)
				if err != nil {
					return d, err
				}
				resolved[k] = id
			}
			if t.Kind == "video" {
				videos = append(videos, id)
			} else {
				images = append(images, id)
			}
		}
		g.Config.VideoCollectionIDs = workspaceSlicePointer(videos)
		g.Config.ImageCollectionIDs = workspaceSlicePointer(images)
		next.Groups = append(next.Groups, g)
		for _, s := range r.Sources {
			for _, id := range s.Files {
				node, ok := next.Files[id]
				if !ok || s.ID == "" || members[id] != s.ID || node.GroupID != s.ID {
					return d, ErrArchiveWorkspaceConflict
				}
				node.GroupID = g.ID
				next.Files[id] = node
				delete(members, id)
			}
			replaced[s.ID] = true
		}
	}
	if len(members) != 0 {
		return d, ErrArchiveWorkspaceConflict
	}
	for _, g := range d.Groups {
		if !replaced[g.ID] {
			next.Groups = append(next.Groups, g)
		}
	}
	if err := applyAssistantTitles(&next, p); err != nil {
		return d, err
	}
	return next, nil
}
