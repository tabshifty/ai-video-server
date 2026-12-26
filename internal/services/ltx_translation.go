package services

import (
	"context"
	"log/slog"
	"strings"
	"time"
	"unicode"

	"video-server/internal/models"
	"video-server/internal/repository"
)

func ltxChinese(value string) bool {
	return !hasKana(value) && strings.ContainsFunc(value, func(c rune) bool { return unicode.Is(unicode.Han, c) })
}

// 校验正文时排除已核实的演员原名，避免姓名内的假名误伤中文或汉字掩盖未翻译的正文。
func checkedLTXTranslation(source, value string, retainedNames []string) string {
	body := value
	for _, name := range retainedNames {
		if strings.Count(source, name) != strings.Count(value, name) {
			return ""
		}
		body = strings.ReplaceAll(body, name, "")
	}
	if !ltxChinese(body) {
		return ""
	}
	return checkedTranslationCodes(source, value)
}

// RunLTXTranslations 与下载和刮削分开认领，单项失败不影响播放及后续资料。
func (s *ScraperService) RunLTXTranslations(ctx context.Context, r *repository.VideoRepository, logger *slog.Logger) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		job, cancel := context.WithTimeout(ctx, 7*time.Minute)
		err := s.translateLTX(job, r)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Warn("LTX 资料翻译暂时失败，稍后重新核对")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *ScraperService) translateLTX(ctx context.Context, r *repository.VideoRepository) error {
	j, err := r.ClaimLTXTranslation(ctx)
	if err != nil || j == nil {
		return err
	}
	p, err := r.AVProfile(ctx, j.Video)
	if err != nil {
		return err
	}
	if p.ID != j.Profile || p.Code != j.Code || p.OriginalCode != j.Original {
		return r.FinishLTXTranslation(ctx, j, p, nil, "", "")
	}
	fields := j.Fields
	if fields == nil {
		fields = make(map[string]models.LTXText)
	}
	if p.Adopted == nil {
		p.Adopted = make(map[string]models.LTXText)
	}
	for _, field := range []string{"title", "overview"} {
		if j.Field != "" && j.Field != field && !(j.Field == "title" && p.Sources[field] == avTitleFallback) {
			continue
		}
		fields[field] = s.translateLTXField(ctx, r, &p, field, fields)
	}
	state, note := "成功", ""
	failed, ok := 0, 0
	for _, f := range fields {
		switch f.State {
		case "翻译失败":
			failed++
		case "已采用", "沿用标题", "原文为中文":
			ok++
		}
	}
	if failed > 0 {
		state, note = "失败", "译文未通过校验或服务暂时不可用，可单独补译"
		if s.textTranslator == nil {
			note = "请先配置翻译服务"
		}
		if ok > 0 {
			state = "部分成功"
		}
	} else if ok == 0 {
		state = "跳过"
	}
	return r.FinishLTXTranslation(ctx, j, p, fields, state, note)
}

func (s *ScraperService) translateLTXField(ctx context.Context, r *repository.VideoRepository, p *models.AVProfile, field string, fields map[string]models.LTXText) models.LTXText {
	source := p.Sources[field]
	value := strings.TrimSpace(p.Fields[field])
	if p.Locks[field] || source == "手动" {
		return models.LTXText{State: "保留人工资料"}
	}
	if value == "" || source != "javstash" && source != avTitleFallback {
		return models.LTXText{State: "无可用原文"}
	}
	if old, ok := p.Adopted[field]; ok && old.Translated != "" && value == old.Translated {
		// 仍从原文生成缓存键。模型、端点、策略或演员变化才会再次请求服务。
		if s.textTranslator == nil {
			return old
		}
		value = old.Source
	}
	result := models.LTXText{Source: value, State: "翻译失败"}
	if source == avTitleFallback {
		title := fields["title"]
		if title.Translated != "" && p.Fields["title"] == title.Translated {
			result.Source, result.Translated, result.State = title.Source, title.Translated, "沿用标题"
		} else if ltxChinese(value) {
			result.State = "原文为中文"
		} else if title.State != "翻译失败" {
			result.State = "等待标题"
		}
	} else if ltxChinese(value) {
		result.State = "原文为中文"
	} else {
		translated, err := s.avTranslate(ctx, r, field, value, true, strings.FieldsFunc(p.Fields["actors"], func(c rune) bool { return c == '、' })...)
		if err == nil && translated != "" {
			result.Translated, result.State = translated, "已采用"
		}
	}
	if result.Translated != "" {
		p.Fields[field] = result.Translated
		p.Adopted[field] = result
	}
	return result
}
