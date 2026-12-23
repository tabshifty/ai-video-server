package services

import (
	"context"
	"errors"
	"slices"
	"time"

	"video-server/internal/models"
)

type AVSampleResult struct {
	Code     string `json:"code"`
	Status   string `json:"status"`
	Millis   int64  `json:"millis"`
	Overview bool   `json:"overview"`
	Actors   bool   `json:"actors"`
}

// 固定公开样本，仅统计站点原始字段，不使用聚合结果或标题兜底。
func (s *ScraperService) CheckAVSamples(ctx context.Context, site string) ([]AVSampleResult, error) {
	if !slices.Contains(s.loadAVScraperSiteConfig(ctx).EnabledSites, site) {
		return nil, errors.New("请先启用该站点并保存配置")
	}
	switch site {
	case "javstash", "avwiki", "r18dev", "javdb", "jav321", "javbus", "javlibrary", "mgstage", "airav_cc", "avsex", "getchu", "xcity", "theporndb":
	default:
		return nil, errors.New("该站点不支持日系样本检测")
	}
	ctx, cancel := context.WithTimeout(ctx, 100*time.Second)
	defer cancel()
	var results []AVSampleResult
	codes := []string{"ABP-001", "SSIS-001", "300MIUM-001", "IPX-535", "MIDE-001"}
	if site == "xcity" {
		codes = []string{"ADZ-335", "ABP-001", "SSIS-001", "IPX-535", "MIDE-001"}
	}
	if site == "avwiki" || site == "mgstage" {
		codes = []string{"300MIUM-382", "300MIUM-1000", "259LUXU-593", "300MIUM-001", "261ARA-001"}
	}
	for _, code := range codes {
		if ctx.Err() != nil {
			break
		}
		start := time.Now()
		probe, stop := context.WithTimeout(ctx, 18*time.Second)
		x := s.readAVSite(probe, code, site).match(models.AVProfile{}, code)
		stop()
		ok := x.Result == "成功"
		results = append(results, AVSampleResult{Code: code, Status: x.Result, Millis: time.Since(start).Milliseconds(), Overview: ok && x.Fields["overview"] != "", Actors: ok && x.Fields["actors"] != ""})
		if avBlockedResult(x.Result) || x.Result == "会话不可用" {
			break
		}
	}
	return results, nil
}
