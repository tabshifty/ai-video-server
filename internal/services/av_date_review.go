package services

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/google/uuid"

	"video-server/internal/models"
	"video-server/internal/repository"
)

// AVDateChoice 只向管理端提供辨认发行所需的文字和短期图片凭据。
type AVDateChoice struct {
	Site      string `json:"site"`
	Index     int    `json:"index"`
	Code      string `json:"code"`
	Title     string `json:"title"`
	Studio    string `json:"studio"`
	Date      string `json:"release_date"`
	PosterKey string `json:"poster_key,omitempty"`
	fields    map[string]string
}

func avSnapshotChoices(x models.AVSnapshot) []map[string]string {
	if x.Result == "成功" {
		return []map[string]string{x.Fields}
	}
	var choices, media []map[string]string
	if json.Unmarshal([]byte(x.Fields["choices"]), &choices) != nil {
		return nil
	}
	if json.Unmarshal([]byte(x.Fields["choice_media"]), &media) == nil && len(media) == len(choices) {
		for i, m := range media {
			if choices[i] != nil {
				maps.Copy(choices[i], m)
			}
		}
	}
	return choices
}

func avDateChoices(p models.AVProfile, job int64) []AVDateChoice {
	var out []AVDateChoice
	conflict := false
	for _, x := range p.History {
		if job <= 0 || x.JobID != job {
			continue
		}
		if strings.HasPrefix(x.Fields["conflict"], "发行日期不一致") {
			conflict = true
		} else if x.Result != "成功" {
			continue
		}
		for index, f := range avSnapshotChoices(x) {
			if f == nil {
				continue
			}
			out = append(out, AVDateChoice{
				Site: x.Site, Index: index, Code: f["code"], Title: f["title"],
				Studio: f["studio"], Date: f["release_date"], fields: f,
			})
		}
	}
	if !conflict {
		return nil
	}
	return out
}

// AVDateChoices 按任务还原当时的来源。旧快照没有图片时仍可选择日期。
func (s *ScraperService) AVDateChoices(p models.AVProfile, job int64) []AVDateChoice {
	options := avDateChoices(p, job)
	for i, c := range options {
		if link := chooseStr(c.fields["poster_url"], c.fields["thumb_url"]); link != "" {
			key := uuid.NewString()
			s.setPreviewCache("av-poster:"+key, []map[string]any{{"site": c.Site, "url": link}})
			options[i].PosterKey = key
		}
	}
	return options
}

// ConfirmAVDate 独立选择日期和补充来源，不能借确认操作覆盖其他已填字段或替换主图。
func (s *ScraperService) ConfirmAVDate(ctx context.Context, r *repository.VideoRepository, video uuid.UUID, p models.AVProfile, job int64, date, site string, index int) (string, error) {
	options := avDateChoices(p, job)
	knownDate := date == p.Fields["release_date"] || slices.ContainsFunc(options, func(c AVDateChoice) bool { return c.Date == date })
	if len(options) == 0 || date == "" || !knownDate {
		return "", errors.New("请从本次任务或已保存资料中选择发行日期")
	}
	if p.Locks["release_date"] && date != p.Fields["release_date"] {
		return "", errors.New("发行日期已锁定，请先解锁")
	}
	var choice *AVDateChoice
	if site != "" {
		pos := slices.IndexFunc(options, func(c AVDateChoice) bool { return c.Site == site && c.Index == index })
		if pos < 0 {
			return "", errors.New("请选择本次任务中的来源")
		}
		choice = &options[pos]
	}
	p.Fields = maps.Clone(p.Fields)
	p.Sources = maps.Clone(p.Sources)
	if p.Fields == nil {
		p.Fields = map[string]string{}
	}
	if p.Sources == nil {
		p.Sources = map[string]string{}
	}
	p.Fields["release_date"], p.Sources["release_date"] = date, "手动"
	var created, warning string
	if choice != nil {
		for _, key := range AVFields {
			if key == "poster_url" || p.Locks[key] || p.Sources[key] == "手动" || p.Fields[key] != "" && p.Sources[key] != avTitleFallback {
				continue
			}
			if value := cleanAVField(key, choice.fields[key]); value != "" {
				p.Fields[key], p.Sources[key] = value, site
			}
		}
		var err error
		created, err = s.cacheChoicePoster(ctx, &p, *choice)
		if err != nil {
			warning = "图片未能下载，可在「封面与剧照」中重试"
		}
	}
	if err := r.ConfirmAVDate(ctx, video, p, job); err != nil {
		if created != "" {
			os.Remove(created)
		}
		return "", err
	}
	return warning, nil
}

// 海报不可用时尝试同一候选的封面。只返回本次新增文件，供修订冲突时清理。
func (s *ScraperService) cacheChoicePoster(ctx context.Context, p *models.AVProfile, c AVDateChoice) (string, error) {
	source := *p
	source.History = []models.AVSnapshot{{Site: c.Site, Result: "成功", Fields: c.fields}}
	var last error
	for _, key := range []string{"poster_url", "thumb_url"} {
		link := c.fields[key]
		if link == "" || key == "thumb_url" && link == c.fields["poster_url"] {
			continue
		}
		art, err := s.AVImage(ctx, source, c.Site, key, 0, false)
		if err != nil {
			last = err
			continue
		}
		if p.Fields["cover"] == "" && !p.Locks["cover"] && !p.Locks["poster_url"] && p.Sources["poster_url"] != "手动" {
			p.Fields["cover"] = art.ID.String()
			p.Fields["poster_url"], p.Sources["poster_url"] = link, c.Site
		}
		if slices.Contains(p.Artwork, art) {
			return "", nil
		}
		p.Artwork = append(p.Artwork, art)
		return s.AVImagePath(art.ID), nil
	}
	return "", last
}
