package services

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"

	"github.com/google/uuid"

	"video-server/internal/models"
	"video-server/internal/repository"
)

type AVSelection struct {
	Key, Code      string
	Fields         map[string]string
	Target         uuid.UUID
	TargetRevision int64
	Separate       bool
}

// 手动预览可能合并多个站点，不将其当作一次单站抓取，也不改变后台任务的补抓时间。
func (s *ScraperService) AdoptAVSelection(ctx context.Context, r *repository.VideoRepository, video uuid.UUID, p models.AVProfile, in AVSelection) (string, error) {
	code, original := RecognizeAVCode(in.Code), OriginalAVCode(in.Code)
	if code == "" {
		return "", errors.New("请填写唯一有效的发行番号")
	}
	var candidate avScrapeCandidate
	if in.Key != "" {
		items, ok := s.getPreviewCache("av-selection:" + in.Key)
		if !ok || len(items) != 1 {
			return "", errors.New("候选已过期，请重新查询预览")
		}
		candidate, ok = items[0]["candidate"].(avScrapeCandidate)
		if found := OriginalAVCode(candidate.Code); !ok || (found != "" && avNumberMatch(found, original) != avMatchExact) {
			return "", errors.New("所选候选与发行番号不同，请重新核对")
		}
	}
	unbound := p.ID == uuid.Nil
	if unbound && in.Target != uuid.Nil {
		matches, err := r.AVMatches(ctx, code)
		if err != nil {
			return "", errors.New("无法读取同号发行")
		}
		for _, match := range matches {
			if match.ID == in.Target && match.Revision == in.TargetRevision {
				p = match
				break
			}
		}
		if p.ID == uuid.Nil {
			return "", errors.New("同号发行已变化，请重新核对")
		}
	}
	if p.ID == uuid.Nil {
		p.Code, p.OriginalCode = code, original
	} else if p.Code != code || (p.OriginalCode != "" && avNumberMatch(p.OriginalCode, original) != avMatchExact) {
		return "", errors.New("已关联的发行番号不同，请先在 AV 资料中核对关联")
	}
	fields := avFields(candidate)
	if p.Fields == nil {
		p.Fields = map[string]string{}
	}
	if p.Sources == nil {
		p.Sources = map[string]string{}
	}
	var created, warning string
	changed := false
	for _, key := range AVFields {
		if p.Locks[key] || p.Sources[key] == "手动" {
			continue
		}
		value := fields[key]
		site := avFieldSite(candidate.Source, candidate.Raw, key)
		if key == "title" || key == "overview" || key == "release_date" {
			if text, ok := in.Fields[key]; ok && strings.TrimSpace(text) != value {
				value, site = strings.TrimSpace(text), "手动"
			}
		}
		if value == "" || (value == p.Fields[key] && (key != "poster_url" || p.Fields["cover"] != "")) {
			continue
		}
		if key == "poster_url" {
			// 仅从选中的站点缓存封面，已有封面和用户选择保持不变。
			if p.Fields["cover"] != "" || p.Locks["cover"] {
				continue
			}
			source := p
			source.History = []models.AVSnapshot{{Site: site, Result: "成功", Fields: fields}}
			art, err := s.AVImage(ctx, source, site, key, 0, false)
			if err != nil {
				warning = "封面下载失败"
				continue
			}
			if !slices.Contains(p.Artwork, art) {
				created = s.AVImagePath(art.ID)
				p.Artwork = append(p.Artwork, art)
			}
			p.Fields["cover"] = art.ID.String()
		}
		p.Fields[key], p.Sources[key] = value, site
		changed = true
	}
	if in.Key != "" && finalizeAVFields(&p) {
		changed = true
	}
	if !changed && (!unbound || p.ID == uuid.Nil) {
		if warning != "" {
			return "", errors.New(warning + "，没有其他可更新的资料")
		}
		return "", errors.New("没有可更新的资料，请核对内容、手填值和锁定字段")
	}
	if err := r.SaveAVSelection(ctx, video, unbound, in.Separate, p); err != nil {
		if created != "" {
			os.Remove(created)
		}
		return "", err
	}
	return warning, nil
}
