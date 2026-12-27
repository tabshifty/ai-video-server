package services

import (
	"context"
	"image"
	"maps"
	"os"
	"slices"
	"strings"

	"video-server/internal/models"
	"video-server/internal/repository"
)

var ltxAVSites = []string{"javstash", "javdb", "jav321"}

func ltxTranslationSource(site string) bool {
	return site == avTitleFallback || slices.Contains(ltxAVSites, site)
}

// 同一 LTX 任务按原号逐站核实，上一站的资料和图片处理完才决定是否请求下一站。
func (s *ScraperService) processLTXAV(ctx context.Context, r *repository.VideoRepository, j models.AVJob) (string, string) {
	p, err := r.AVProfile(ctx, j.Video)
	if err != nil || j.Profile == nil || p.ID != *j.Profile || westernSceneCode.MatchString(p.Code) {
		return "失败", "请核对 LTX 发行绑定及站点配置"
	}
	if p.Fields == nil {
		p.Fields = map[string]string{}
	}
	if p.Sources == nil {
		p.Sources = map[string]string{}
	}
	// 简短的中文译文可能被站点简介清洗规则过滤。用原文判缺，保存前再复用有效译文。
	for key, value := range p.Adopted {
		if !p.Locks[key] && ltxTranslationSource(p.Sources[key]) && value.Translated != "" && p.Fields[key] == value.Translated {
			p.Fields[key] = value.Source
		}
	}
	before := len(p.Artwork)
	saved := false
	defer func() {
		if !saved {
			for _, art := range p.Artwork[before:] {
				os.Remove(s.AVImagePath(art.ID))
			}
		}
	}()

	query := AVLookupCode(p, "")
	enabled := s.loadAVScraperSiteConfig(ctx).EnabledSites
	// 候补站的日期、片商只用于核对下一站的发行，不能跟着四个缺项写入资料。
	evidence := p
	evidence.Fields = maps.Clone(p.Fields)
	var outcomes, results []string
	for _, site := range ltxAVSites {
		if !slices.Contains(enabled, site) {
			continue
		}
		if site != "javstash" && !ltxNeedsSite(p, site) {
			continue
		}
		if !r.LTXAVCurrent(ctx, j, p) {
			return "失败", "LTX 发行绑定或任务已变化"
		}
		x := s.readLTXSite(ctx, evidence, query, site)
		if ctx.Err() != nil {
			return "失败", "任务超时，请补刮发行资料"
		}
		if err = r.RecordAV(ctx, j, p.ID, x); err != nil {
			return "失败", "写入来源失败"
		}
		results = append(results, avSiteSummary(x))
		outcomes = append(outcomes, x.Result)
		if x.Result == "待人工确认" || x.Result == "发行信息冲突" {
			break
		}
		if x.Result != "成功" {
			continue
		}
		for _, field := range []string{"title", "release_date", "studio"} {
			if evidence.Fields[field] == "" {
				evidence.Fields[field] = x.Fields[field]
			}
		}
		ltxApplyFields(&p, x)
		if ltxCanFill(p, site, "poster_url") && s.cacheLTXPoster(ctx, &p, x) != nil {
			results = append(results, site+" 海报下载失败")
		}
	}
	state, gaps := ltxScrapeResult(p, enabled, outcomes)
	if gaps != "" {
		results = append(results, gaps)
	}
	if state == "待人工确认" {
		return state, strings.Join(results, " · ")
	}
	matched := slices.Contains(outcomes, "成功")
	if matched {
		finalizeAVFields(&p)
	}
	retainAVTranslations(&p)
	if err = s.completeLTXCover(&p); err != nil {
		if matched {
			state = "部分成功"
		}
		results = append(results, "生成竖版海报失败，请检查本地横图")
	} else if !matched && len(p.Artwork) > before {
		state = "部分成功"
		results = append(results, "已从本地横图补齐竖版海报")
	}
	if !matched && len(p.Artwork) == before {
		return state, strings.Join(results, " · ")
	}
	if err = r.SaveLTXAV(ctx, j, p); err != nil {
		return "失败", "保存失败，请核对发行资料后补刮"
	}
	saved = true
	return state, strings.Join(results, " · ")
}

func ltxScrapeResult(p models.AVProfile, enabled, outcomes []string) (string, string) {
	if len(outcomes) == 0 {
		if slices.Contains(enabled, "javdb") || slices.Contains(enabled, "jav321") {
			return "跳过", "没有可补刮的字段"
		}
		return "失败", "请启用 JAVStash、JavDB 或 Jav321"
	}
	report := maps.Clone(p.Fields)
	if p.Sources["overview"] == avTitleFallback {
		delete(report, "overview")
	}
	if p.Fields["cover"] == "" {
		delete(report, "poster_url")
	}
	return avJobResult(outcomes, report)
}

func (s *ScraperService) readLTXSite(ctx context.Context, p models.AVProfile, query, site string) models.AVSnapshot {
	if site == "javstash" && javStashKey() == "" {
		return models.AVSnapshot{Site: site, Result: "缺少 JAVStash 密钥", Fields: map[string]string{}}
	}
	scan := s.readAVProfileSite(ctx, query, site, site == "javstash")
	if len(scan.hits) != 1 || avNumberMatch(scan.hits[0].Code, query) != avMatchExact {
		for i := range scan.hits {
			scan.hits[i].Raw["match_reason"] = "待人工确认"
		}
	}
	return scan.match(p, query)
}

func ltxCanFill(p models.AVProfile, site, field string) bool {
	if p.Locks[field] || p.Sources[field] == "手动" {
		return false
	}
	if order, custom := p.Orders[field]; custom && !slices.Contains(order, site) {
		return false
	}
	if field == "poster_url" {
		return p.Fields["cover"] == "" && !p.Locks["cover"] && p.Sources["cover"] != "手动"
	}
	if site == "javstash" {
		return true
	}
	switch field {
	case "title":
		return strings.TrimSpace(p.Fields[field]) == "" || avNumberMatch(p.Fields[field], p.OriginalCode) == avMatchExact
	case "overview":
		return p.Sources[field] == avTitleFallback || cleanAVField(field, p.Fields[field]) == ""
	case "actors":
		return cleanAVField(field, p.Fields[field]) == ""
	default:
		return false
	}
}

func ltxNeedsSite(p models.AVProfile, site string) bool {
	for _, key := range []string{"title", "overview", "actors", "poster_url"} {
		if ltxCanFill(p, site, key) {
			return true
		}
	}
	return false
}

// 只让首选站刷新发行资料，候补站按缺项填入，避免通用评分或合并演员改写高优先级结果。
func ltxApplyFields(p *models.AVProfile, x models.AVSnapshot) {
	for _, key := range AVFields {
		if key == "poster_url" || !ltxCanFill(*p, x.Site, key) {
			continue
		}
		value := cleanAVField(key, x.Fields[key])
		if value == "" || key == "title" && avNumberMatch(value, x.Fields["code"]) == avMatchExact ||
			key == "overview" && value == x.Fields["title"] {
			continue
		}
		p.Fields[key], p.Sources[key] = value, x.Site
	}
}

// 只有实际下载、解码并保存后才采用图片来源。坏图仍留在原始站点快照中，供人工重试。
func (s *ScraperService) cacheLTXPoster(ctx context.Context, p *models.AVProfile, x models.AVSnapshot) error {
	// Jav321 可能把横向封套放在 thumb_url。仅有竖图时保留原比例。
	var src image.Image
	var link string
	var last error
	for _, key := range []string{"poster_url", "thumb_url"} {
		url := x.Fields[key]
		if url == "" || key == "thumb_url" && url == x.Fields["poster_url"] {
			continue
		}
		img, err := s.fetchAVImage(ctx, x.Site, url)
		if err != nil {
			last = err
			continue
		}
		if img.Bounds().Dx() > img.Bounds().Dy() {
			src, link = img, url
			break
		}
		if src == nil {
			src, link = img, url
		}
	}
	if src == nil {
		return last
	}

	var poster models.AVArtwork
	var err error
	if src.Bounds().Dx() > src.Bounds().Dy() {
		var cover models.AVArtwork
		cover, poster, err = s.storeAVCoverPair(*p, x.Site, src)
		if err == nil && !slices.Contains(p.Artwork, cover) {
			p.Artwork = append(p.Artwork, cover)
		}
	} else {
		poster, err = s.storeAVImage(*p, x.Site, "poster", "", src)
	}
	if err != nil {
		return err
	}
	if !slices.Contains(p.Artwork, poster) {
		p.Artwork = append(p.Artwork, poster)
	}
	p.Fields["cover"] = poster.ID.String()
	p.Fields["poster_url"], p.Sources["poster_url"] = link, x.Site
	return nil
}

// 旧资料可能已选中本地横图。只补缺少的正面，不更换主图，也不再次请求图片站点。
func (s *ScraperService) completeLTXCover(p *models.AVProfile) error {
	id := p.Fields["cover"]
	for _, art := range p.Artwork {
		if art.Kind == "poster" && art.OriginalID == id {
			return nil
		}
	}
	for _, cover := range p.Artwork {
		if cover.Kind != "cover" || cover.ID.String() != id {
			continue
		}
		f, err := os.Open(s.AVImagePath(cover.ID))
		if err != nil {
			return err
		}
		defer f.Close()
		src, _, err := readAVImage(f)
		if err != nil {
			return err
		}
		poster, err := s.storeAVFront(*p, cover, src)
		if err != nil {
			return err
		}
		p.Artwork = append(p.Artwork, poster)
		break
	}
	return nil
}
