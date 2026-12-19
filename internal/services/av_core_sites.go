package services

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

var (
	avRuntimeDigits = regexp.MustCompile(`[0-9]{1,4}`)
	javDBStars      = regexp.MustCompile(`^\s*([0-5](?:\.[0-9]+)?)\s*(?:分|/|,|，|$)`)
)

func avClass(root *html.Node, class string) *html.Node {
	return findFirst(root, func(n *html.Node) bool { return n.Type == html.ElementNode && hasClass(n, class) })
}

func avElement(root *html.Node, tag string) *html.Node {
	return findFirst(root, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == tag })
}

func avLinkTexts(root *html.Node) []string {
	var out []string
	for _, a := range findAll(root, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" }) {
		if text := normalizeWhitespace(nodeText(a)); text != "" {
			out = appendUniqueString(out, text)
		}
	}
	return out
}

// 搜索页只使用声明的番号挑选详情入口，旧布局没有独立字段时仍需由详情核实。
func (c *javDBAVCrawler) parseSearchHits(content, query string, limit int) []avSearchHit {
	root, _ := html.Parse(strings.NewReader(content))
	target := OriginalAVCode(query)
	var exact, loose, unknown []avSearchHit
	seen := map[string]bool{}
	for _, a := range findAll(root, func(n *html.Node) bool { return n.Data == "a" && strings.Contains(attrValue(n, "href"), "/v/") }) {
		u, err := url.Parse(attrValue(a, "href"))
		if err != nil || !strings.HasPrefix(u.Path, "/v/") {
			continue
		}
		id := extractJavDBVideoID(u.Path)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		code := OriginalAVCode(nodeText(avElement(avClass(a, "video-title"), "strong")))
		hit := avSearchHit{ExternalID: id, DetailURL: toAbsoluteURL(c.baseURL(), u.Path), Code: code}
		switch {
		case target == "" || code == "":
			unknown = append(unknown, hit)
		case avNumberMatch(code, target) == avMatchExact:
			exact = append(exact, hit)
		case avNumberMatch(code, target) == avMatchLoose:
			loose = append(loose, hit)
		}
	}
	if limit <= 0 {
		limit = avPreviewLimitDefault
	}
	for _, hits := range [][]avSearchHit{exact, loose, unknown} {
		if len(hits) > 0 {
			return hits[:min(len(hits), max(2, limit))]
		}
	}
	return nil
}

func javDBExtra(root *html.Node, raw map[string]any, base string) {
	for _, label := range findAll(root, func(n *html.Node) bool { return n.Data == "strong" && n.Parent != nil }) {
		key := strings.ToLower(strings.TrimRight(normalizeWhitespace(nodeText(label)), "：: "))
		var field string
		switch key {
		case "片商", "販賣者", "贩卖者", "販売者", "销售商", "銷售商", "seller", "製作商", "制作商", "maker", "studio":
			field = "studio"
		case "發行", "发行", "publisher", "label":
			field = "publisher"
		case "導演", "导演", "director":
			field = "directors"
		case "系列", "series":
			field = "series"
		case "類別", "类别", "類型", "类型", "tags", "genre", "genres":
			field = "tags"
		case "時長", "时长", "duration", "runtime":
			raw["runtime"] = avRuntimeDigits.FindString(textUntilBreak(label.NextSibling))
			continue
		default:
			continue
		}
		if names := avLinkTexts(label.Parent); len(names) > 0 {
			raw[field] = strings.Join(names, "、")
		}
	}
	if stars := avClass(root, "score-stars"); stars != nil {
		if m := javDBStars.FindStringSubmatch(textUntilBreak(stars.NextSibling)); m != nil {
			if v, _ := strconv.ParseFloat(m[1], 64); v > 0 && v <= 5 {
				raw["rating"] = m[1] + "/5"
			}
		}
	}
	var stills []string
	for _, a := range findAll(avClass(root, "preview-images"), func(n *html.Node) bool { return n.Data == "a" && hasClass(n, "tile-item") }) {
		if link := toAbsoluteURL(base, attrValue(a, "href")); link != "" {
			stills = appendUniqueString(stills, link)
		}
	}
	raw["extrafanart"] = stills
	video := findFirst(root, func(n *html.Node) bool { return n.Data == "video" && attrValue(n, "id") == "preview-video" })
	if src := attrValue(avElement(video, "source"), "src"); src != "" {
		raw["trailer_url"] = toAbsoluteURL(base, src)
	}
}

// 下拉菜单列出同一发行的不同语言，其他 /video/ 链接常指向推荐影片。
func jav321DetailLink(root *html.Node, base string) string {
	for _, menu := range findAll(root, func(n *html.Node) bool { return n.Data == "ul" && hasClass(n, "dropdown-menu") }) {
		for _, a := range findAll(menu, func(n *html.Node) bool { return n.Data == "a" }) {
			u, err := url.Parse(attrValue(a, "href"))
			if err == nil && jav321DetailPathRe.MatchString(u.Path) {
				return toAbsoluteURL(base, u.Path)
			}
		}
	}
	return ""
}

func jav321Extra(root *html.Node, c *avScrapeCandidate, base string) {
	for _, b := range findAll(root, func(n *html.Node) bool { return n.Data == "b" }) {
		label := strings.TrimRight(normalizeWhitespace(nodeText(b)), "：: ")
		field := map[string]string{"メーカー": "studio", "シリーズ": "series", "ジャンル": "tags", "監督": "directors", "レーベル": "publisher"}[label]
		if field == "" {
			continue
		}
		var items []string
		for n := b.NextSibling; n != nil && n.Data != "br" && n.Data != "b"; n = n.NextSibling {
			if n.Type == html.ElementNode {
				items = append(items, avLinkTexts(n)...)
			}
		}
		if len(items) > 0 {
			c.Raw[field] = strings.Join(items, "、")
		} else {
			c.Raw[field] = jav321LabeledText(root, label)
		}
	}
	c.ReleaseDate = normalizeAVDate(jav321LabeledText(root, "発売日"))
	c.Raw["distribution_date"] = normalizeAVDate(jav321LabeledText(root, "配信開始日"))
	c.Raw["release_date"] = c.ReleaseDate
	c.Raw["runtime"] = avRuntimeDigits.FindString(jav321LabeledText(root, "収録時間"))
	panel := avClass(root, "panel-body")
	if panel != nil {
		for _, div := range findAll(panel, func(n *html.Node) bool {
			return n.Data == "div" && hasClass(n, "col-md-12") && hasClass(n.Parent, "row")
		}) {
			var text []string
			for n := div.FirstChild; n != nil; n = n.NextSibling {
				if n.Type == html.TextNode {
					text = append(text, n.Data)
				}
			}
			if value := cleanAVField("overview", normalizeWhitespace(strings.Join(text, " "))); value != "" {
				c.Overview = value
				break
			}
		}
		if src := attrValue(avElement(panel, "img"), "src"); src != "" {
			c.PosterURL = toAbsoluteURL(base, src)
			c.ThumbURL = c.PosterURL
		}
	}
	c.Raw["overview"] = c.Overview
	var shots []string
	for _, a := range findAll(root, func(n *html.Node) bool { return n.Data == "a" && strings.HasPrefix(attrValue(n, "href"), "/snapshot/") }) {
		if src := attrValue(avElement(a, "img"), "src"); src != "" {
			shots = appendUniqueString(shots, toAbsoluteURL(base, src))
		}
	}
	if len(shots) > 0 {
		c.ThumbURL = shots[0]
		c.Raw["extrafanart"] = shots[1:]
	}
	c.Raw["thumb_url"], c.Raw["poster_url"] = c.ThumbURL, c.PosterURL
}
