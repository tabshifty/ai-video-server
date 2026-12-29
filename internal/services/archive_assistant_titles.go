package services

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ArchiveAISource maps one saved group to its title rules for this media kind.
// The ID belongs only to the administrator's preview, never to the provider request.
type ArchiveAISource struct {
	ID    string            `json:"id"`
	Rules map[string]string `json:"rules,omitempty"`
}

// ArchiveAITitleSelection contains the confirmed choices for one preview group.
// A missing file keeps its current effective title.
type ArchiveAITitleSelection struct {
	Uniform string            `json:"uniform"`
	Choices map[string]string `json:"choices"`
}

var assistantEpisode = regexp.MustCompile(`^(?:s\d+e|ep?|part|pt|vol|第)\d+(?:集|期|话|章|季|部|段|课)?$`)

type assistantTitlePolicy struct {
	base  string
	rules map[string]string
}

// 标题字段独立降级。单个错误不影响分组，也不能成为可写入的文本。
func assistantTitleRules(raw json.RawMessage) assistantTitlePolicy {
	var fields map[string]json.RawMessage
	var policy assistantTitlePolicy
	if len(raw) == 0 || json.Unmarshal(raw, &fields) != nil {
		return policy
	}
	policy.rules = make(map[string]string)
	for k, value := range fields {
		var mode string
		if json.Unmarshal(value, &mode) != nil {
			continue
		}
		switch k {
		case "base":
			if mode == "source" || mode == "topic" {
				policy.base = mode
			}
		case "number", "generic":
			if mode == "uniform" || mode == "review" || k == "number" && mode == "prefix" {
				policy.rules[k] = mode
			}
		case "episode", "text", "series":
			if mode == "prefix" || mode == "filename" || mode == "review" {
				policy.rules[k] = mode
			}
		}
	}
	return policy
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
		uniform := p.Groups[i].Kind == "video" && (d.Template.TitleMode == nil || *d.Template.TitleMode == "uniform")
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
