package services

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// 直达页和卡片都可能指向相近番号，最终命中必须有详情页识别码。
func (c *javBusAVCrawler) SearchCandidates(ctx context.Context, run *avScrapeRunContext, query string, limit int) ([]avScrapeCandidate, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = avPreviewLimitDefault
	}
	target := chooseStr(run.trace.TargetCode, OriginalAVCode(query))
	if target != "" && !strings.ContainsAny(query, " /\\") {
		direct := strings.TrimRight(c.baseURL(), "/") + "/" + url.PathEscape(query)
		detail, err := c.FetchByDetailURL(ctx, run, direct)
		switch {
		case err == nil && avNumberMatch(detail.Code, target) != avMatchNone && avNumberMatch(detail.Code, query) == avMatchExact:
			return []avScrapeCandidate{detail}, nil
		case err != nil && !errors.Is(err, errAVNotFound) && !errors.Is(err, errAVParse):
			return nil, err
		}
	}
	searchURL := c.buildSearchURL(query)
	run.addSearchURL(searchURL)
	run.addStep("search %s", searchURL)
	content, err := c.svc.fetchAVHTML(ctx, searchURL)
	if errors.Is(err, errAVNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	hits := c.parseSearchHits(content, target, limit)
	var out []avScrapeCandidate
	for _, hit := range hits {
		candidate, err := c.FetchByDetailURL(ctx, run, hit.DetailURL)
		if errors.Is(err, errAVNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if hit.Code != "" && avNumberMatch(candidate.Code, hit.Code) != avMatchExact {
			continue
		}
		if target != "" && avNumberMatch(candidate.Code, target) == avMatchNone {
			continue
		}
		if len(hits) > 1 && avNumberMatch(hit.Code, target) == avMatchLoose {
			candidate.Raw["match_reason"] = "待人工确认"
		}
		out = append(out, candidate)
	}
	return out, nil
}

func (c *javBusAVCrawler) parseSearchHits(content, target string, limit int) []avSearchHit {
	doc, _ := html.Parse(strings.NewReader(content))
	var exact, loose, unknown []avSearchHit
	seen := map[string]bool{}
	for _, box := range findAll(doc, func(n *html.Node) bool { return n.Data == "a" && hasClass(n, "movie-box") }) {
		u, err := url.Parse(attrValue(box, "href"))
		if err != nil || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
			continue
		}
		id := extractJavBusVideoID(u.Path)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		number := normalizeWhitespace(nodeText(avElement(avClass(box, "photo-info"), "date")))
		hit := avSearchHit{ExternalID: id, DetailURL: toAbsoluteURL(c.baseURL(), u.Path), Code: number}
		switch {
		case target == "":
			unknown = append(unknown, hit)
		case number == "":
			// 旧版列表没有显式号码，链接只用于定位候选，仍需核对详情。
			if avNumberMatch(id, target) != avMatchNone {
				unknown = append(unknown, hit)
			}
		case avNumberMatch(number, target) == avMatchExact:
			exact = append(exact, hit)
		case avNumberMatch(number, target) == avMatchLoose:
			loose = append(loose, hit)
		}
	}
	for _, hits := range [][]avSearchHit{exact, loose, unknown} {
		if len(hits) > 0 {
			// 保留至少两条，避免列表截断使有歧义的宽松结果被当作唯一。
			return hits[:min(len(hits), max(2, limit))]
		}
	}
	return nil
}

var javBusCoverPath = regexp.MustCompile(`^/(pics|imgs)/cover/([^/]+)\.jpg$`)

// 两个目录的短编号可能对应不同发行，不能跨目录猜测竖图。
func javBusPoster(base, cover string) string {
	u, err := url.Parse(cover)
	if err != nil {
		return ""
	}
	m := javBusCoverPath.FindStringSubmatch(u.Path)
	if m == nil {
		return cover
	}
	dir := "/pics/thumb/"
	if m[1] == "imgs" {
		dir = "/imgs/thumbs/"
	}
	return toAbsoluteURL(base, dir+strings.TrimSuffix(m[2], "_b")+".jpg")
}

func javBusLabel(root *html.Node, labels ...string) string {
	for _, n := range findAll(root, func(n *html.Node) bool { return n.Data == "span" && hasClass(n, "header") }) {
		key := strings.TrimRight(normalizeWhitespace(nodeText(n)), ":： ")
		for _, label := range labels {
			if !strings.EqualFold(key, label) {
				continue
			}
			for next := n.NextSibling; next != nil; next = next.NextSibling {
				if next.Type == html.ElementNode && (next.Data != "span" || hasClass(next, "header")) {
					break
				}
				if value := normalizeWhitespace(nodeText(next)); value != "" {
					return value
				}
			}
		}
	}
	return ""
}

func (p *javBusDetailParser) Parse(content, detailURL, baseURL string) (avScrapeCandidate, map[string]string) {
	root, _ := html.Parse(strings.NewReader(content))
	info := avClass(root, "info")
	if info == nil {
		info = root
	}
	code := strings.ToUpper(javBusLabel(info, "識別碼", "识别码", "識別码", "番号", "ID"))
	title := normalizeWhitespace(nodeText(avElement(root, "h3")))
	date := normalizeAVDate(javBusLabel(info, "發行日期", "发行日期", "発売日", "Release Date"))
	runtime := avRuntimeDigits.FindString(javBusLabel(info, "長度", "长度", "収録時間", "Length", "Runtime"))
	cover := cleanAVField("thumb_url", toAbsoluteURL(baseURL, attrValue(avClass(root, "bigImage"), "href")))
	overview := cleanAVField("overview", attrValue(findFirst(root, func(n *html.Node) bool {
		return n.Data == "meta" && attrValue(n, "name") == "description"
	}), "content"))
	externalID := extractJavBusVideoID(detailURL)
	candidate := avScrapeCandidate{Source: "javbus", ExternalID: externalID, Code: code, Title: title, ReleaseDate: date,
		Overview: overview, PosterURL: javBusPoster(baseURL, cover), ThumbURL: cover, DetailURL: detailURL}
	for _, star := range findAll(root, func(n *html.Node) bool { return hasClass(n, "star-name") }) {
		for _, actor := range avLinkTexts(star) {
			candidate.Actors = appendUniqueString(candidate.Actors, actor)
		}
	}
	raw := map[string]any{
		"source": "javbus", "external_id": externalID, "detail_url": detailURL, "code": code, "title": title,
		"poster_url": candidate.PosterURL, "thumb_url": cover, "poster_source": "big_image", "actors": candidate.Actors,
		"release_date": date, "runtime": runtime, "overview": overview,
	}
	if overview != "" {
		raw["overview_source"] = "meta_description"
	}
	for path, key := range map[string]string{"/studio/": "studio", "/label/": "publisher", "/director/": "directors", "/series/": "series", "/genre/": "tags"} {
		var names []string
		for _, a := range findAll(info, func(n *html.Node) bool { return n.Data == "a" && strings.Contains(attrValue(n, "href"), path) }) {
			if name := normalizeWhitespace(nodeText(a)); name != "" {
				names = appendUniqueString(names, name)
			}
		}
		if len(names) > 0 {
			raw[key] = strings.Join(names, "、")
		}
	}
	var stills []string
	samples := findFirst(root, func(n *html.Node) bool { return attrValue(n, "id") == "sample-waterfall" })
	for _, a := range findAll(samples, func(n *html.Node) bool { return n.Data == "a" }) {
		if link := cleanAVField("extrafanart", toAbsoluteURL(baseURL, attrValue(a, "href"))); link != "" {
			stills = appendUniqueString(stills, link)
		}
	}
	raw["extrafanart"] = stills
	candidate.Raw = raw
	state := defaultAVFieldState()
	for k := range state {
		if avValues(raw[k]) != "" {
			state[k] = "filled"
		}
	}
	return candidate, state
}
