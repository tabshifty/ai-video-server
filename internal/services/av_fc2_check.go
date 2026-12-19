package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"video-server/internal/models"
)

type FC2SourceCheck struct {
	Site      string   `json:"site"`
	Status    string   `json:"status"`
	ElapsedMS int64    `json:"elapsed_ms"`
	Fields    []string `json:"fields"`
}

// CheckFC2Sources 走真实的站点检索与详情核对，不写预览缓存、来源快照和正式资料。
// 只返回字段名称，不把原文、图片链接、站点错误正文或会话带回管理端。
func (s *ScraperService) CheckFC2Sources(ctx context.Context, code string) ([]FC2SourceCheck, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if strings.Trim(code, "0123456789") == "" {
		code = "FC2-PPV-" + code
	}
	match := avFC2Number.FindStringSubmatch(code)
	if match == nil || strings.Trim(match[2], "0") == "" {
		return nil, errors.New("请填写一个明确的 FC2 番号或商品 ID")
	}
	query := "FC2-PPV-" + match[2]

	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	plan, err := s.resolveAVSearchPlan(ctx, query, AVPreviewOptions{SiteCategory: avSiteCategoryFC2})
	if err != nil {
		return nil, err
	}
	sites := plan.Sources
	read := orderedAVReads(ctx, len(sites), true, func(i int) FC2SourceCheck {
		start := time.Now()
		site := sites[i]
		probeCtx := context.WithValue(ctx, avSessionProbeKey{}, &avSessionProbe{})
		x := s.readAVSite(probeCtx, query, site).match(models.AVProfile{}, query)
		fields := []string{}
		if x.Result == "成功" {
			s.avBlocks.Delete(site)
			for _, field := range [][2]string{
				{"title", "标题"}, {"overview", "简介"}, {"poster_url", "封面"}, {"actors", "演员"}, {"release_date", "发行日期"},
				{"distribution_date", "上架日期"}, {"studio", "片商"}, {"publisher", "发行商"}, {"series", "系列"}, {"tags", "标签"},
				{"runtime", "时长"}, {"directors", "导演"}, {"rating", "评分"}, {"sample_images", "剧照"},
			} {
				if x.Fields[field[0]] != "" {
					fields = append(fields, field[1])
				}
			}
			if len(fields) == 0 {
				x.Result = "页面解析失败"
			}
		}
		return FC2SourceCheck{Site: site, Status: x.Result, ElapsedMS: time.Since(start).Milliseconds(), Fields: fields}
	})
	out := make([]FC2SourceCheck, len(sites))
	for i, site := range sites {
		out[i] = read(i)
		if out[i].Site == "" {
			out[i] = FC2SourceCheck{Site: site, Status: "检测超时，未执行", Fields: []string{}}
		}
	}
	return out, nil
}
