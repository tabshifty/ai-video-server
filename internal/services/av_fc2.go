package services

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

type fc2CMADBCrawler struct{ svc *ScraperService }

func (*fc2CMADBCrawler) Name() string { return "fc2cmadb" }

func (c *fc2CMADBCrawler) SearchCandidates(ctx context.Context, run *avScrapeRunContext, query string, _ int) ([]avScrapeCandidate, error) {
	detailURL := c.svc.buildAVDetailURLBySource(c.Name(), query)
	if detailURL == "" {
		return nil, nil
	}
	run.addSearchURL(detailURL)
	hit, err := c.FetchByDetailURL(ctx, run, detailURL)
	if err != nil {
		return nil, err
	}
	return []avScrapeCandidate{hit}, nil
}

type fc2Name struct{ Name string }

func fc2Names(rows []fc2Name) []string {
	var names []string
	for _, row := range rows {
		if name := normalizeWhitespace(row.Name); name != "" {
			names = appendUniqueString(names, name)
		}
	}
	return names
}

// 站点把影片放在 Inertia 首屏数据中，演员可能作为独立的延迟字段返回。
type fc2Page struct {
	Component, Version, URL string
	DeferredProps           map[string][]string
	Props                   struct {
		Actresses []fc2Name
		Article   struct {
			ID              json.Number `json:"video_id"`
			Title, Duration string
			Release         string `json:"release_date"`
			Image           string `json:"image_url"`
			Writer          fc2Name
			Tags            []fc2Name
		}
	}
}

func fc2Minutes(raw string) string {
	t, err := time.Parse("15:04:05", strings.TrimSpace(raw))
	if err != nil || t.Hour()+t.Minute()+t.Second() == 0 {
		return ""
	}
	return strconv.Itoa(max(1, t.Hour()*60+t.Minute()))
}

func (c *fc2CMADBCrawler) FetchByDetailURL(ctx context.Context, run *avScrapeRunContext, detailURL string) (avScrapeCandidate, error) {
	var hit avScrapeCandidate
	id := normalizeFC2NumericIDFromDetailPath(detailURL)
	if id == "" {
		return hit, errAVParse
	}
	run.addDetailURL(detailURL)
	body, err := c.svc.fetchAVHTML(ctx, detailURL)
	if err != nil {
		return hit, err
	}
	root, _ := html.Parse(strings.NewReader(body))
	n := findFirst(root, func(n *html.Node) bool { return n.Type == html.ElementNode && attrValue(n, "data-page") != "" })
	if n == nil {
		return hit, errAVParse
	}
	raw := attrValue(n, "data-page")
	if n.Data == "script" && n.FirstChild != nil {
		raw = n.FirstChild.Data
	}
	var page fc2Page
	if json.Unmarshal([]byte(raw), &page) != nil || page.Component != "Articles/Show" {
		return hit, errAVParse
	}
	a := page.Props.Article
	if a.ID.String() != id {
		return hit, errAVNotFound
	}
	if strings.TrimSpace(a.Title) == "" {
		return hit, errAVParse
	}
	actors := fc2Names(page.Props.Actresses)
	if page.Props.Actresses == nil && page.Version != "" {
		for _, keys := range page.DeferredProps {
			if slices.Contains(keys, "actresses") {
				actors = c.deferredActors(ctx, detailURL, id, page)
				break
			}
		}
	}
	hit = avScrapeCandidate{
		Source: c.Name(), ExternalID: id, DetailURL: detailURL, Code: "FC2-PPV-" + id,
		Title: normalizeWhitespace(a.Title), ReleaseDate: normalizeAVDate(a.Release),
		PosterURL: toAbsoluteURL(detailURL, a.Image), Actors: actors,
	}
	hit.Raw = map[string]any{
		"source": hit.Source, "external_id": id, "detail_url": detailURL, "code": hit.Code,
		"title": hit.Title, "release_date": hit.ReleaseDate, "studio": normalizeWhitespace(a.Writer.Name),
		"actors": actors, "tags": fc2Names(a.Tags), "runtime": fc2Minutes(a.Duration), "poster_source": "cover_img",
	}
	enrichAVCandidatePoster(&hit)
	return hit, nil
}

func (c *fc2CMADBCrawler) deferredActors(ctx context.Context, detailURL, id string, page fc2Page) []string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, detailURL, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", c.svc.avUserAgent)
	req.Header.Set("X-Inertia", "true")
	req.Header.Set("X-Inertia-Version", page.Version)
	req.Header.Set("X-Inertia-Partial-Component", page.Component)
	req.Header.Set("X-Inertia-Partial-Data", "actresses")
	body, err := c.svc.readAVPage(req, false)
	var extra fc2Page
	if err != nil || json.Unmarshal([]byte(body), &extra) != nil || normalizeFC2NumericIDFromDetailPath(extra.URL) != id {
		return nil
	}
	return fc2Names(extra.Props.Actresses)
}

var fc2SaleDate = regexp.MustCompile(`販売日\s*[:：]\s*(\d{4}/\d{2}/\d{2})`)

// 官方页面下架后也可能返回 200。以商品对象或正文中的商品 ID 核实当前发行。
func fc2OfficialDetails(content, detailURL string, hit *avScrapeCandidate) error {
	root, _ := html.Parse(strings.NewReader(content))
	if strings.Contains(extractMinimalHTMLTitle(root), "お探しの商品が見つかりません") {
		return errAVNotFound
	}
	id := extractFC2VideoID(detailURL)
	if id == "" {
		return errAVParse
	}
	verified := false
	for _, script := range findAll(root, func(n *html.Node) bool {
		return n.Data == "script" && n.FirstChild != nil && attrValue(n, "type") == "application/ld+json"
	}) {
		var product struct {
			Type              string `json:"@type"`
			ProductID         json.Number
			Name, Description string
			Image             struct{ URL string }
			Brand             fc2Name
		}
		if json.Unmarshal([]byte(script.FirstChild.Data), &product) != nil || product.Type != "Product" || product.ProductID == "" {
			continue
		}
		if product.ProductID.String() != id {
			return errAVNotFound
		}
		verified = true
		hit.Title = chooseStr(normalizeWhitespace(product.Name), hit.Title)
		if image := cleanAVField("poster_url", toAbsoluteURL(detailURL, product.Image.URL)); image != "" {
			hit.PosterURL = image
			hit.Raw["poster_source"] = "big_image"
		}
		if desc := cleanAVField("overview", stripHTMLText(product.Description)); desc != "" {
			hit.Overview = desc
			hit.Raw["overview_source"] = "product"
		}
		hit.Raw["studio"] = normalizeWhitespace(product.Brand.Name)
		break
	}
	for _, n := range findAll(root, func(n *html.Node) bool {
		return hasClass(n, "items_article_softDevice") || hasClass(n, "items_article_Releasedate")
	}) {
		text := nodeText(n)
		if m := fc2SaleDate.FindStringSubmatch(text); m != nil {
			hit.ReleaseDate = normalizeAVDate(m[1])
		}
		if strings.Contains(text, "商品ID") {
			if normalizeFC2NumericID(text) != id {
				return errAVNotFound
			}
			verified = true
		}
	}
	if !verified || hit.Title == "" {
		return errAVParse
	}
	if asString(hit.Raw["studio"]) == "" {
		hit.Raw["studio"] = nodeText(avElement(avClass(root, "items_article_writer"), "a"))
	}
	hit.Raw["runtime"] = fc2Minutes(nodeText(avClass(root, "items_article_info")))
	hit.Raw["tags"] = avLinkTexts(avClass(root, "items_article_TagArea"))
	var stills []string
	for _, link := range findAll(avClass(root, "items_article_SampleImagesArea"), func(n *html.Node) bool { return n.Data == "a" }) {
		if src := cleanAVField("poster_url", toAbsoluteURL(detailURL, attrValue(link, "href"))); src != "" {
			stills = appendUniqueString(stills, src)
		}
	}
	if len(stills) > 0 {
		hit.Raw["sample_images"] = stills
	}
	hit.Raw["title"], hit.Raw["poster_url"], hit.Raw["overview"], hit.Raw["release_date"] = hit.Title, hit.PosterURL, hit.Overview, hit.ReleaseDate
	return nil
}

// 第三方详情的请求路径不能独自证明发行。只核对主标题、商品资料行及明确的商品编号。
var fc2DetailID = regexp.MustCompile(`(?i)^(?:(?:商品ID|ID|番号|番號|品番)\s*[:：]?\s*(?:FC2[-_ ]?(?:PPV[-_ ]?)?)?|FC2[-_ ]?(?:PPV[-_ ]?)?)([0-9]{5,9})(?:\b|$)`)

func fc2ThirdPartyDetails(root *html.Node, hit *avScrapeCandidate) error {
	expected := normalizeFC2NumericIDFromDetailPath(hit.DetailURL)
	if expected == "" {
		return errAVParse
	}
	verified := false
	for _, n := range findAll(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode {
			return false
		}
		for parent := n.Parent; parent != nil; parent = parent.Parent {
			if parent.Data == "aside" || parent.Data == "nav" || parent.Data == "footer" || hasClass(parent, "related") || hasClass(parent, "recommendations") {
				return false
			}
		}
		switch n.Data {
		case "h1", "h2", "h3", "p":
			return true
		case "div":
			return n.FirstChild != nil && n.FirstChild.Type == html.TextNode && strings.TrimSpace(n.FirstChild.Data) != ""
		}
		return false
	}) {
		text := nodeText(n)
		if m := fc2DetailID.FindStringSubmatch(text); m != nil {
			if normalizeFC2NumericID(m[1]) != expected {
				return errAVNotFound
			}
			verified = true
			continue
		}
		k, value, ok := strings.Cut(strings.Replace(text, "：", ":", 1), ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(k) {
		case "販売日":
			hit.ReleaseDate = normalizeAVDate(value)
		case "販売者":
			hit.Raw["studio"] = value
		case "収録時間":
			hit.Raw["runtime"] = fc2Minutes(value)
		case "女優":
			hit.Actors = avLinkTexts(n)
		case "タグ":
			hit.Raw["tags"] = avLinkTexts(n)
		}
	}
	if !verified {
		return errAVParse
	}
	hit.Raw["actors"] = hit.Actors
	hit.Raw["release_date"] = hit.ReleaseDate
	return nil
}
