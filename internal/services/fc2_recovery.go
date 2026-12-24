package services

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"video-server/internal/models"
)

// 两个前缀表示同一商品，但不能忽略商品 ID 的位数。
func fc2GroupKey(code string) string {
	if m := avFC2Number.FindStringSubmatch(strings.ToUpper(code)); m != nil {
		return "fc2:" + m[2]
	}
	return ""
}

// 主来源可能没有演员、销售商等字段，合并时保留逐字段依据。
func mergeFC2Extras(dst map[string]any, sources map[string]string, entries []avScrapeCandidate) {
	for _, c := range entries {
		if c.Source == "fc2" && c.Title != "" {
			dst["original_title"] = c.Title
			sources["original_title"] = c.Source
			break
		}
		if v := avValues(c.Raw["original_title"]); v != "" {
			dst["original_title"] = v
			sources["original_title"] = c.Source
		}
	}
	for _, key := range []string{"studio", "publisher", "series", "directors", "runtime", "rating", "distribution_date", "tags"} {
		var vals, sites []string
		for _, c := range entries {
			v := avValues(c.Raw[key])
			if key == "tags" && v == "" {
				v = avValues(c.Raw["genres"])
			}
			if v == "" {
				continue
			}
			if key != "tags" {
				if len(vals) == 0 || c.Source == "fc2" {
					vals = []string{v}
					sites = []string{c.Source}
				}
				continue
			}
			for _, tag := range strings.Split(v, "、") {
				if tag = strings.TrimSpace(tag); tag != "" && !slices.Contains(vals, tag) {
					vals = append(vals, tag)
					sites = appendUniqueString(sites, c.Source)
				}
			}
		}
		if len(vals) == 0 {
			continue
		}
		if key == "tags" {
			dst[key] = vals
		} else {
			dst[key] = vals[0]
		}
		sources[key] = strings.Join(sites, "、")
	}
}

// 只使用本次服务端抓取且通过同号核对的图片，不能把客户端传来的候选当成下载地址。
func (s *ScraperService) fc2UploadPoster(ctx context.Context, id uuid.UUID, old string, c *avScrapeCandidate, cfg AVScraperSiteConfig) (avPosterAssets, string, error) {
	photoCtx, cancel := fc2PhotoContext(ctx)
	defer cancel()
	thumb := candidateThumbURL(*c)
	first := avFieldSite(c.Source, c.Raw, "poster_url")
	assets, decision, err := s.resolveAVPosterAssets(avPosterContext(photoCtx, c.Source, c.Raw), id, old, c.PosterURL, thumb, avPosterSourceFromCandidate(*c), candidatePosterQuality(*c), cfg)
	if err == nil {
		return assets, decision, nil
	}
	seen := map[string]bool{c.PosterURL: true}
	rows, _ := c.Raw["raw_candidates"].([]map[string]any)
	// 最后才尝试小图，仍然保留图片的实际来源。
	rows = append(slices.Clone(rows), map[string]any{"source": avFieldSite(first, c.Raw, "thumb_url"), "poster_url": thumb, "code": c.Code})
	for _, r := range rows {
		if avNumberMatch(asString(r["code"]), c.Code) != avMatchExact {
			continue
		}
		link, site := asString(r["poster_url"]), asString(r["source"])
		if link == "" || seen[link] || photoCtx.Err() != nil {
			continue
		}
		seen[link] = true
		quality := classifyAVPosterURL(link, "")
		assets, _, err = s.resolveAVPosterAssets(avSiteContext(photoCtx, site), id, old, link, "", "", quality, cfg)
		if err != nil || assets.OriginalPath == "" {
			continue
		}
		c.PosterURL = link
		if c.Raw == nil {
			c.Raw = map[string]any{}
		}
		c.Raw["poster_url"] = link
		fields, ok := c.Raw["field_sources"].(map[string]string)
		if !ok {
			fields = map[string]string{}
			c.Raw["field_sources"] = fields
		}
		fields["poster_url"] = site
		c.Raw["poster_source"] = "alternate"
		c.Raw["poster_quality"] = quality
		return assets, "alternate_selected", nil
	}
	if ctx.Err() != nil {
		return avPosterAssets{}, "", ctx.Err()
	}
	return avPosterAssets{SelectedPath: old}, "download_failed_keep_existing", nil
}

// 只向能提供缺失字段的站点补查。新站点仍可提供核心标题和封面。
func fc2NeedsSite(p models.AVProfile, site string) bool {
	if fc2GroupKey(AVLookupCode(p, "")) == "" {
		return false
	}
	fields := []string{"title", "poster_url"}
	switch site {
	case "fc2":
		fields = append(fields, "overview", "release_date", "studio", "runtime", "tags")
	case "fc2cmadb", "fc2ppvdb", "fc2hub", "fc2club":
		fields = append(fields, "actors", "release_date", "studio", "runtime", "tags")
	case "javdb", "javstash":
		fields = append(fields, "actors", "overview", "release_date", "studio", "runtime", "tags")
	}
	for _, k := range fields {
		if p.Locks[k] || p.Sources[k] == "手动" {
			continue
		}
		if order, custom := p.Orders[k]; custom && !slices.Contains(order, site) {
			continue
		}
		if k == "poster_url" && p.Fields["cover"] != "" {
			continue
		}
		if p.Sources[k] == avTitleFallback || cleanAVField(k, p.Fields[k]) == "" || k == "poster_url" && p.Sources[k] == site {
			return true
		}
	}
	return false
}

// 图片请求为文字入库留出余量，不延长任务自身期限。
func fc2PhotoContext(ctx context.Context) (context.Context, context.CancelFunc) {
	budget := 30 * time.Second
	if end, ok := ctx.Deadline(); ok {
		if left := time.Until(end) - 2*time.Second; left < budget {
			budget = left
		}
	}
	return context.WithTimeout(ctx, budget)
}

// 只从已核验的同一发行来源中重试封面，遵守管理员指定的来源范围。
func (s *ScraperService) profileCover(ctx context.Context, p models.AVProfile, first string) (models.AVArtwork, error) {
	if fc2GroupKey(p.Code) == "" {
		return s.AVImage(ctx, p, first, "poster_url", 0, false)
	}
	ctx, cancel := fc2PhotoContext(ctx)
	defer cancel()
	latest := latestAV(p, true)
	order, custom := p.Orders["poster_url"]
	if !custom {
		for site := range latest {
			order = append(order, site)
		}
		slices.Sort(order)
		order = append([]string{first}, order...)
	}
	seen := map[string]bool{}
	var last error
	for _, site := range order {
		fields := latest[site].Fields
		link := cleanAVField("poster_url", fields["poster_url"])
		if link == "" || seen[link] || avNumberMatch(fields["code"], AVLookupCode(p, "")) != avMatchExact {
			continue
		}
		seen[link] = true
		art, err := s.AVImage(ctx, p, site, "poster_url", 0, false)
		if err == nil {
			return art, nil
		}
		last = err
		if ctx.Err() != nil {
			break
		}
	}
	if last == nil {
		last = errAVNotFound
	}
	return models.AVArtwork{}, last
}
