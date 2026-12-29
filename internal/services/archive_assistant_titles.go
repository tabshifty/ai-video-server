package services

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ArchiveAISource lists only the local files moved from one original group.
type ArchiveAISource struct {
	ID    string   `json:"id"`
	Files []string `json:"files"`
}

// ArchiveAITitleSelection contains the confirmed choices for one preview group.
// A missing file keeps its current effective title.
type ArchiveAITitleSelection struct {
	Uniform string            `json:"uniform"`
	Choices map[string]string `json:"choices"`
}

func assistantRoot(title, short string) string {
	short = assistantLabel(short, 60)
	if short != "" && title != "" {
		// 短称只能摘取入库标题的原有词，不能让模型改写大合集的主体。
		source := []rune(collectionWords(title))
		ok := true
		for _, r := range collectionWords(short) {
			for len(source) > 0 && source[0] != r {
				source = source[1:]
			}
			if len(source) == 0 {
				ok = false
				break
			}
			source = source[1:]
		}
		if ok && collectionWords(short) != "" {
			return short
		}
	}
	return shortHint(title, 80)
}

type assistantTitleCandidate struct {
	group                  *ArchiveAIGroup
	id, kind, base, number string
	sequence               bool
}

var assistantUnsupportedPart = regexp.MustCompile(`(?:续集|单段|第[一二三四五六七八九十]+季|长片续|短片续|续篇)`)

func assistantCandidates(row *ArchiveAIGroup, u assistantUnit, pattern string) []assistantTitleCandidate {
	if !validAssistantTitle(pattern) || strings.ContainsAny(pattern, "<>/\\") {
		return nil
	}
	// 归属、本组名、日期和序号均从本地展开，模型只建议有意义的子标题。
	p := strings.NewReplacer("{总}", "", "{主体}", "", "{日期}", u.Date, "{号}", "", "{序}", "").Replace(pattern)
	if strings.ContainsAny(p, "{}") || strings.Contains(pattern, "{日期}") && u.Date == "" {
		return nil
	}
	p = cleanAssistantName(p)
	base := row.Title
	if u.Kind == "image" {
		base = strings.Trim(strings.ReplaceAll(base, "视频", ""), " ·_-")
		p = strings.ReplaceAll(p, "视频", "图片")
	}
	if strings.HasSuffix(p, "续") || assistantUnsupportedPart.MatchString(p) {
		evidence := strings.Join(u.Dirs, " ") + " " + strings.Join(u.Names, " ")
		p = assistantUnsupportedPart.ReplaceAllStringFunc(p, func(s string) string {
			if strings.Contains(evidence, s) {
				return s
			}
			if s == "长片续" || s == "短片续" {
				return strings.TrimSuffix(s, "续")
			}
			return ""
		})
		if strings.HasSuffix(p, "续") && !strings.Contains(evidence, "续") {
			p = strings.TrimSuffix(p, "续")
		}
	}
	p = strings.Trim(strings.Join(strings.Fields(p), " "), " ·_-")
	if assistantDevice.MatchString(p) {
		p = ""
	}
	if p == "" && u.Pattern == "设备码" {
		if u.Kind == "image" {
			p = "图片"
		} else {
			p = "视频"
		}
	}
	base = assistantChildTitle(base, p)
	if !validAssistantTitle(base) {
		return nil
	}
	list := make([]assistantTitleCandidate, 0, len(u.files))
	for j, id := range u.files {
		x := assistantTitleCandidate{group: row, id: id, kind: u.Kind, base: base}
		if episode := assistantEpisode.FindStringSubmatch(u.Names[j]); episode != nil {
			x.base = assistantChildTitle(base, episode[1])
		} else if number := assistantNumber(u.Names[j]); number != "" {
			if len(number) == 1 {
				number = "0" + number
			}
			if assistantNumber(base) != number {
				x.number = number
			}
		} else {
			x.sequence = u.Pattern == "设备码" || len(u.files) > 1 || strings.Contains(pattern, "{序}") || strings.Contains(pattern, "{号}")
		}
		list = append(list, x)
	}
	return list
}

// 保持清单顺序，不依赖模型给出的 ID 排序。优先保留原号，其次处理括号编号，最后为设备码编号。
func expandAssistantTitles(units []assistantUnit, titles map[string][]assistantTitleCandidate) {
	order := slices.Clone(units)
	priority := map[string]int{"括号编号": 1, "设备码": 2}
	slices.SortStableFunc(order, func(a, b assistantUnit) int { return cmp.Compare(priority[a.Pattern], priority[b.Pattern]) })
	used := map[string]bool{}
	var list []assistantTitleCandidate
	for _, u := range order {
		series := titles[u.ID]
		// 两套编号有重叠时给后一套整体顺排，避免只改冲突项导致顺序错乱。
		overlap := slices.ContainsFunc(series, func(x assistantTitleCandidate) bool {
			return x.number != "" && used[x.kind+"/"+strings.ToLower(x.base+" "+x.number)]
		})
		for _, x := range series {
			name := strings.TrimSpace(x.base + " " + x.number)
			k := x.kind + "/" + strings.ToLower(name)
			if x.sequence || used[k] || overlap && x.number != "" {
				list = append(list, x)
				continue
			}
			if validAssistantTitle(name) {
				used[k] = true
				x.group.Suggestions[x.id] = name
			}
		}
	}
	next := map[string]int{}
	for _, x := range list {
		k := x.kind + "/" + strings.ToLower(x.base)
		for {
			next[k]++
			name := fmt.Sprintf("%s %02d", x.base, next[k])
			key := x.kind + "/" + strings.ToLower(name)
			if used[key] {
				continue
			}
			if validAssistantTitle(name) {
				used[key] = true
				x.group.Suggestions[x.id] = name
			}
			break
		}
	}
}

// 与浏览器的 subsetTitle 保持一致。子标题本身已能体现归属时保留自然表述。
func assistantChildTitle(parent, child string) string {
	parent, child = strings.TrimSpace(parent), strings.TrimSpace(child)
	parts := strings.Split(parent, " · ")
	for i, part := range parts {
		if part == "" || child == "" {
			continue
		}
		if strings.EqualFold(child, part) {
			child = ""
			break
		}
		if len(child) <= len(part) || !strings.EqualFold(child[:len(part)], part) {
			continue
		}
		tail := child[len(part):]
		if rest := strings.TrimLeft(tail, " ·_-—/／|｜:："); rest != tail {
			child = rest
		} else if i < len(parts)-1 && strings.HasPrefix(strings.ToLower(tail), strings.ToLower(parts[i+1])) {
			child = tail
		} else if i == len(parts)-1 && !strings.ContainsAny(part, "0123456789") {
			// “海边”下的“海边日落”不再叠一层“海边”。
			parts[i] = child
			child = ""
		}
	}
	if child == "" {
		return strings.Join(parts, " · ")
	}
	if parent == "" {
		return child
	}
	return parent + " · " + child
}

func validAssistantTitle(title string) bool {
	return title != "" && utf8.RuneCountInString(title) <= 200 && strings.IndexFunc(title, unicode.IsControl) < 0
}

// 只允许给本次新分组中的待处理成员设置标题。调用前已持锁复核分组及其全体成员。
func applyAssistantTitles(d *ArchiveWorkspaceDraft, p *ArchiveAIPreview) error {
	if len(p.titles) == 0 {
		return nil
	}
	if len(p.titles) != len(p.Groups) {
		return ErrArchiveWorkspaceConflict
	}
	// 保持原样或显式指定统一模式的文件可能依赖旧的组标题，此时只写入选中的文件。
	inherited := make(map[string]bool)
	indices := make(map[string]int)
	for i, pick := range p.titles {
		if pick != nil {
			indices[d.Groups[i].ID] = i
		}
	}
	for id, node := range d.Files {
		i, ok := indices[node.GroupID]
		if !ok || node.Config.Title != nil {
			continue
		}
		if _, chosen := p.titles[i].Choices[id]; chosen {
			continue
		}
		uniform := p.Groups[i].Videos > 0 && (d.Template.TitleMode == nil || *d.Template.TitleMode == "uniform")
		if node.Config.TitleMode != nil {
			uniform = *node.Config.TitleMode == "uniform"
		}
		if uniform {
			inherited[node.GroupID] = true
		}
	}
	for i, pick := range p.titles {
		if pick == nil || len(pick.Choices) == 0 {
			continue
		}
		group := &d.Groups[i]
		base := strings.TrimSpace(pick.Uniform)
		setDefault := false
		for _, choice := range pick.Choices {
			if choice == "prefix" || choice == "uniform" {
				setDefault = true
				break
			}
		}
		if setDefault {
			if !validAssistantTitle(base) {
				return errors.New("请填写 1 至 200 字的统一标题，不能包含控制字符")
			}
			if !inherited[group.ID] {
				group.Config.Title = &base
			}
		}
		for id, choice := range pick.Choices {
			node, ok := d.Files[id]
			if !ok || node.GroupID != group.ID || node.Excluded || node.Config.Title != nil || node.Config.TitleMode != nil {
				return ErrArchiveWorkspaceConflict
			}
			title, mode := base, "uniform"
			switch choice {
			case "suggested":
				title = p.Groups[i].Suggestions[id]
				if title == "" {
					return ErrArchiveWorkspaceConflict
				}
			case "filename", "prefix":
				title = deriveArchiveFilenameTitle(node.Name)
				if title == "" {
					return errors.New("文件名清理后为空，请改用统一标题")
				}
				if choice == "prefix" {
					title = assistantChildTitle(base, title)
				} else {
					mode = "filename"
				}
			case "uniform":
			default:
				return errors.New("标题处理方式无效")
			}
			if !validAssistantTitle(title) {
				return errors.New("请填写 1 至 200 字的标题，不能包含控制字符")
			}
			node.Config.TitleMode = &mode
			if mode == "uniform" && (group.Config.Title == nil || title != *group.Config.Title) {
				node.Config.Title = &title
			}
			d.Files[id] = node
		}
	}
	return nil
}
