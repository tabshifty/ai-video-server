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
	Shared   bool   `json:"shared"`
	Assigned bool   `json:"assigned,omitempty"`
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
	topic       string
	fillID      string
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
		topic, reason, review := assistantTopic(g, name, root, members)
		if topic == "" && assistantGeneric(name) && root != "" {
			name = root
		}
		row := &rows[i]
		*row = ArchiveAIGroup{Name: name, Review: review, Reason: reason, Title: assistantChildTitle(root, name), Suggestions: map[string]string{}, topic: topic}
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
	units, _ := assistantPlanUnits(d, files, active, p.CollectionsOnly)
	if !reflect.DeepEqual(units, p.units) {
		return d, ErrArchiveWorkspaceConflict
	}
	next := d
	if p.CollectionsOnly {
		next.Groups = slices.Clone(d.Groups)
		indices := make(map[string]int, len(d.Groups))
		for i, g := range d.Groups {
			indices[g.ID] = i
		}
		resolved := map[string]uuid.UUID{}
		for _, r := range p.Groups {
			i, ok := indices[r.fillID]
			if !ok || r.fillID == "" {
				return d, ErrArchiveWorkspaceConflict
			}
			delete(indices, r.fillID)
			if err := applyAssistantTargets(ctx, tx, &next.Groups[i], r, resolved); err != nil {
				return d, err
			}
		}
		return next, nil
	}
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
		g.Config.VideoCollectionIDs, g.Config.ImageCollectionIDs = nil, nil
		if err := applyAssistantTargets(ctx, tx, &g, r, resolved); err != nil {
			return d, err
		}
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
