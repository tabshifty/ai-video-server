package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

var errStashRateLimit = errors.New("站点限流")

const javStashBase = "https://javstash.org"
const javStashFields = `{id code title details release_date duration performers{performer{name}} tags{name} studio{name} images{url}}`

type javStashCrawler struct{ svc *ScraperService }

func (*javStashCrawler) Name() string { return "javstash" }
func javStashKey() string             { return strings.TrimSpace(os.Getenv("JAVSTASH_API_KEY")) }

type javStashName struct{ Name string }
type javStashScene struct {
	ID, Code, Title, Details string
	Date                     string `json:"release_date"`
	Duration                 int
	Performers               []struct{ Performer javStashName }
	Tags                     []javStashName
	Studio                   javStashName
	Images                   []struct{ URL string }
}
type javStashData struct {
	FindScenesBySceneFingerprints [][]javStashScene
	SearchScene                   []javStashScene
	FindScene                     *javStashScene
}

func (c *javStashCrawler) request(ctx context.Context, query string, variables map[string]string) (javStashData, error) {
	return c.svc.stashRequest(ctx, c.Name(), query, variables)
}

// 两个独立的 Stash-Box 仅共享协议，凭据和固定域名成对选择。
func (s *ScraperService) stashRequest(ctx context.Context, site, query string, variables map[string]string) (javStashData, error) {
	base, key := javStashBase, javStashKey()
	if site == "stashdb" {
		base, key = stashDBBase, s.avStashDBAPIKey
	}
	var out struct {
		Data   *javStashData
		Errors []struct{ Message string }
	}

	if key == "" {
		return javStashData{}, errAVLoginRequired
	}
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return javStashData{}, err
	}
	req, err := http.NewRequestWithContext(avSiteContext(ctx, site), http.MethodPost, base+"/graphql", bytes.NewReader(body))
	if err != nil {
		return javStashData{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("ApiKey", key)
	// 自定义认证头不能跟随重定向，也不能被站点覆盖地址带走。
	client := *s.avHTTPClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return javStashData{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return javStashData{}, errAVLoginRequired
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return javStashData{}, errStashRateLimit
	}
	if resp.StatusCode != 200 {
		return javStashData{}, errAVAccessRestricted
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out) != nil {
		return javStashData{}, errAVParse
	}
	for _, e := range out.Errors {
		if strings.Contains(strings.ToLower(e.Message), "not authorized") {
			return javStashData{}, errAVLoginRequired
		}
	}
	if len(out.Errors) > 0 || out.Data == nil {
		return javStashData{}, errAVParse
	}
	return *out.Data, nil
}

func javStashURL(id string) string {
	u, e := uuid.Parse(id)
	if e != nil || u.String() != id {
		return ""
	}
	return javStashBase + "/scenes/" + id
}

func (d javStashScene) stashCandidate(site, base string) (avScrapeCandidate, error) {
	return d.parseStashCandidate(site, base, false)
}

func (d javStashScene) parseStashCandidate(site, base string, allowMissingTitle bool) (avScrapeCandidate, error) {
	if javStashURL(d.ID) == "" {
		return avScrapeCandidate{}, errAVParse
	}
	detail := base + "/scenes/" + d.ID
	title := stripHTMLText(d.Title)
	if d.Code == "" || title == "" && !allowMissingTitle {
		return avScrapeCandidate{}, errAVParse
	}
	var actors, tags []string
	for _, p := range d.Performers {
		actors = appendUniqueString(actors, p.Performer.Name)
	}
	for _, t := range d.Tags {
		tags = appendUniqueString(tags, t.Name)
	}
	raw := map[string]any{"site": site, "av_code": d.Code, "detail_url": detail, "studio": d.Studio.Name, "tags": tags}
	if d.Duration > 0 {
		raw["runtime"] = strconv.Itoa((d.Duration + 30) / 60)
	}
	var poster string
	for _, img := range d.Images {
		if strings.HasPrefix(img.URL, base+"/images/") {
			poster = img.URL
			break
		}
	}
	overview := stripHTMLText(d.Details)
	if title == "" && cleanAVField("overview", overview) == "" && len(filterActorNames(actors)) == 0 && cleanAVField("poster_url", poster) == "" {
		return avScrapeCandidate{}, errAVParse
	}
	return avScrapeCandidate{Source: site, ExternalID: d.ID, DetailURL: detail, Code: d.Code, Title: title, Overview: overview, Actors: actors, PosterURL: poster, ReleaseDate: d.Date, Raw: raw}, nil
}

func (c *javStashCrawler) SearchCandidates(ctx context.Context, run *avScrapeRunContext, query string, limit int) ([]avScrapeCandidate, error) {
	if m := avFC2Number.FindStringSubmatch(query); m != nil {
		if strings.Trim(m[2], "0") == "" {
			return nil, nil
		}
		query = "FC2-PPV-" + m[2]
	} else if !avCatalogNumber.MatchString(query) {
		return nil, nil
	}
	if run != nil {
		run.addSearchURL(javStashBase + "/graphql")
	}
	data, err := c.request(ctx, `query($term:String!){searchScene(term:$term)`+javStashFields+"}", map[string]string{"term": query})
	if err != nil {
		return nil, err
	}
	var hits []avScrapeCandidate
	for _, d := range data.SearchScene {
		if avNumberMatch(d.Code, query) != avMatchExact {
			continue
		}
		hit, e := d.parseStashCandidate(c.Name(), javStashBase, run != nil && run.allowMissingTitle)
		if e != nil {
			return nil, e
		}
		hits = append(hits, hit)
		if limit > 0 && len(hits) >= limit {
			break
		}
	}
	return hits, nil
}
func (c *javStashCrawler) FetchByDetailURL(ctx context.Context, run *avScrapeRunContext, detail string) (avScrapeCandidate, error) {
	id := strings.TrimPrefix(detail, javStashBase+"/scenes/")
	if detail == "" || javStashURL(id) != detail {
		return avScrapeCandidate{}, errAVParse
	}
	if run != nil {
		run.addDetailURL(detail)
	}
	data, e := c.request(ctx, `query($id:ID!){findScene(id:$id)`+javStashFields+"}", map[string]string{"id": id})
	if e != nil {
		return avScrapeCandidate{}, e
	}
	if data.FindScene == nil || data.FindScene.ID != id {
		return avScrapeCandidate{}, errAVParse
	}
	return data.FindScene.stashCandidate(c.Name(), javStashBase)
}
