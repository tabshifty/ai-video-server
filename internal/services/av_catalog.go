package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// 只请求本站构造的目录地址，确认时也不直接使用客户端传入的 URL。
func (s *ScraperService) catalogJSON(ctx context.Context, endpoint string, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	agent := s.avUserAgent
	// 目录接口只使用真实的产品标识，保留管理员自定义的请求头。
	if agent == "Mozilla/5.0 (compatible; VideoServerBot/1.0; +https://example.invalid/bot)" {
		agent = "VideoServerBot/1.0"
	}
	req.Header.Set("User-Agent", agent)
	body, err := s.readAVPage(req, false)
	if err != nil {
		return err
	}
	if json.Unmarshal([]byte(body), dest) != nil {
		return errAVParse
	}
	return nil
}

type r18Crawler struct{ svc *ScraperService }

func (*r18Crawler) Name() string { return "r18dev" }

const r18Path = "/videos/vod/movies/detail/-/"

var r18ID = regexp.MustCompile(`^[a-zA-Z0-9_+-]{1,80}$`)

func (c *r18Crawler) SearchCandidates(ctx context.Context, run *avScrapeRunContext, query string, limit int) ([]avScrapeCandidate, error) {
	if !avCatalogNumber.MatchString(query) {
		return nil, nil
	}
	base := c.svc.avSiteBaseURL(c.Name(), avCheckBases[c.Name()]) + r18Path
	endpoint := base + "dvd_id=" + url.PathEscape(query) + "/json"
	if run != nil {
		run.addSearchURL(endpoint)
	}
	var lookup struct {
		ID   string `json:"content_id"`
		Code string `json:"dvd_id"`
	}
	if err := c.svc.catalogJSON(ctx, endpoint, &lookup); err != nil {
		return nil, err
	}
	if !r18ID.MatchString(lookup.ID) {
		return nil, errAVParse
	}
	if lookup.Code != "" && avNumberMatch(lookup.Code, query) != avMatchExact {
		return nil, nil
	}
	hit, err := c.FetchByDetailURL(ctx, run, base+"combined="+lookup.ID+"/json")
	if err != nil {
		return nil, err
	}
	if avNumberMatch(hit.Code, query) != avMatchExact {
		return nil, nil
	}
	return []avScrapeCandidate{hit}, nil
}

type r18Person struct {
	Kanji string `json:"name_kanji"`
	Kana  string `json:"name_kana"`
	Roman string `json:"name_romaji"`
}

func r18Names(people []r18Person) []string {
	var names []string
	for _, p := range people {
		if v := chooseStr(p.Kanji, chooseStr(p.Kana, p.Roman)); v != "" {
			names = appendUniqueString(names, v)
		}
	}
	return names
}

func (c *r18Crawler) FetchByDetailURL(ctx context.Context, run *avScrapeRunContext, detail string) (avScrapeCandidate, error) {
	prefix := c.svc.avSiteBaseURL(c.Name(), avCheckBases[c.Name()]) + r18Path + "combined="
	id := strings.TrimSuffix(strings.TrimPrefix(detail, prefix), "/json")
	if !r18ID.MatchString(id) || detail != prefix+id+"/json" {
		return avScrapeCandidate{}, errAVParse
	}
	if run != nil {
		run.addDetailURL(detail)
	}
	var d struct {
		ID                   string `json:"content_id"`
		Code                 string `json:"dvd_id"`
		Title                string `json:"title_ja"`
		English              string `json:"title_en"`
		Description          string
		DescriptionEN        string `json:"description_en"`
		Date                 string `json:"release_date"`
		Cover                string `json:"jacket_full_url"`
		Thumb                string `json:"jacket_thumb_url"`
		Maker                string `json:"maker_name_ja"`
		MakerEN              string `json:"maker_name_en"`
		Series               string `json:"series_name_ja"`
		SeriesEN             string `json:"series_name_en"`
		Runtime              int    `json:"runtime_mins"`
		Actresses, Directors []r18Person
		Categories           []struct {
			JA string `json:"name_ja"`
			EN string `json:"name_en"`
		}
	}
	if err := c.svc.catalogJSON(ctx, detail, &d); err != nil {
		return avScrapeCandidate{}, err
	}
	title := chooseStr(d.Title, d.English)
	if d.ID != id || d.Code == "" || title == "" {
		return avScrapeCandidate{}, errAVParse
	}
	var tags []string
	for _, tag := range d.Categories {
		if name := chooseStr(tag.JA, tag.EN); name != "" {
			tags = appendUniqueString(tags, name)
		}
	}
	raw := map[string]any{"site": c.Name(), "content_id": id, "av_code": d.Code, "detail_url": detail, "tags": tags, "directors": r18Names(d.Directors), "studio": chooseStr(d.Maker, d.MakerEN), "series": chooseStr(d.Series, d.SeriesEN)}
	if d.Runtime > 0 {
		raw["runtime"] = strconv.Itoa(d.Runtime)
	}
	return avScrapeCandidate{Source: c.Name(), Code: d.Code, ExternalID: id, Title: stripHTMLText(title), Overview: stripHTMLText(chooseStr(d.Description, d.DescriptionEN)), PosterURL: d.Cover, ThumbURL: d.Thumb, Actors: r18Names(d.Actresses), ReleaseDate: d.Date, DetailURL: detail, Raw: raw}, nil
}

const airPath = "/api/video/barcode/"

func (c *aggregateSupplementAVCrawler) airDetail(ctx context.Context, run *avScrapeRunContext, code string) (avScrapeCandidate, error) {
	if !avCatalogNumber.MatchString(code) {
		return avScrapeCandidate{}, errAVParse
	}
	endpoint := c.svc.avSiteBaseURL(c.site, avCheckBases[c.site]) + airPath + code + "?lng=zh-TW"
	if run != nil {
		run.addDetailURL(endpoint)
	}
	type named struct{ Name string }
	var response struct {
		Count  *int
		Result json.RawMessage
	}
	if err := c.svc.catalogJSON(ctx, endpoint, &response); err != nil {
		return avScrapeCandidate{}, err
	}
	if response.Count != nil && *response.Count == 0 {
		return avScrapeCandidate{}, errAVNotFound
	}
	var d struct {
		Barcode, Name, Description string
		Cover                      string `json:"img_url"`
		Date                       string `json:"publish_date"`
		Actors, Tags, Factories    []named
	}
	if json.Unmarshal(response.Result, &d) != nil || d.Barcode == "" || d.Name == "" {
		return avScrapeCandidate{}, errAVParse
	}
	if avNumberMatch(d.Barcode, code) != avMatchExact {
		return avScrapeCandidate{}, errAVNotFound
	}
	names := func(items []named) []string {
		var out []string
		for _, item := range items {
			out = appendUniqueString(out, item.Name)
		}
		return out
	}
	return avScrapeCandidate{Source: c.site, Code: d.Barcode, ExternalID: "barcode:" + code, Title: stripHTMLText(d.Name), Overview: stripHTMLText(d.Description), Actors: names(d.Actors), PosterURL: d.Cover, ReleaseDate: normalizeSlashDate(d.Date), DetailURL: endpoint, Raw: map[string]any{"site": c.site, "tags": names(d.Tags), "studio": names(d.Factories), "detail_url": endpoint, "av_code": d.Barcode}}, nil
}
