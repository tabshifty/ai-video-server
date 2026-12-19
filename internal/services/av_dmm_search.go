package services

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/net/html"
)

var (
	dmmNumber   = regexp.MustCompile(`^([0-9]*[a-z]+)-?([0-9]+)$`)
	dmmID       = regexp.MustCompile(`(?i)(?:^|[/?&])(?:cid|content|id|seasonId)=([a-z0-9_]+)(?:[/&#?]|$)`)
	dmmItem     = regexp.MustCompile(`^([0-9]*[a-z]+)([0-9]+)([a-z]+[0-9]*|)$`)
	dmmStore    = regexp.MustCompile(`^(?:[a-z]_[0-9]+|d[0-9]+|[0-9]+)([a-z])`)
	dmmLinks    = regexp.MustCompile(`(?i)(?:<a\b[^>]*?\bhref\s*=\s*["']|\bdetailUrl"\s*:\s*")([^"']+)`)
	dmmPriority = map[string]int{dmmCategoryDigital: 5, dmmCategoryFanzaTV: 4, dmmCategoryDMMTV: 3, dmmCategoryMono: 2, dmmCategoryRental: 1}
)

type dmmSearchHit struct {
	URL, Category, ID string
	Exact             bool
}

// 仅反解五位 CID 的站点填充，原有三位编号的前导零是番号的一部分。
func dmmSerial(digits string) string {
	if len(digits) == 5 {
		if strings.HasPrefix(digits, "00") {
			return digits[2:]
		}
		return strings.TrimPrefix(digits, "0")
	}
	return digits
}

func dmmSearchIDs(input string) []string {
	m := dmmNumber.FindStringSubmatch(strings.ToLower(strings.TrimSpace(input)))
	if m == nil {
		return nil
	}
	digits := dmmSerial(m[2])
	return appendUniqueString([]string{m[1] + leftPad(digits, 5)}, m[1]+digits)
}

func dmmSearchURLs(baseURL, input string) []string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "https://www.dmm.co.jp"
	}
	var out []string
	for _, id := range dmmSearchIDs(input) {
		out = append(out, baseURL+"/search/=/searchstr="+id+"/sort=ranking/")
	}
	return out
}

func extractDMMContentID(raw string) string {
	if m := dmmID.FindStringSubmatch(raw); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

func dmmParseCategory(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return dmmCategoryOther
	}
	switch strings.ToLower(u.Hostname()) {
	case "tv.dmm.co.jp":
		return dmmCategoryFanzaTV
	case "tv.dmm.com":
		return dmmCategoryDMMTV
	case "video.dmm.co.jp":
		return dmmCategoryDigital
	}
	switch {
	case strings.Contains(u.Path, "/digital/"):
		return dmmCategoryDigital
	case strings.Contains(u.Path, "/mono/"), strings.Contains(u.Path, "/monthly/"), strings.Contains(u.Path, "/prime/"):
		return dmmCategoryMono
	case strings.Contains(u.Path, "/rental/"):
		return dmmCategoryRental
	}
	return dmmCategoryOther
}

func dmmAllowedURL(u, base *url.URL) bool {
	if u == nil || u.User != nil {
		return false
	}
	if base != nil && strings.EqualFold(u.Host, base.Host) && u.Scheme == base.Scheme {
		return true
	}
	if u.Scheme != "https" || u.Port() != "" {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "www.dmm.co.jp", "www.dmm.com", "video.dmm.co.jp", "tv.dmm.com", "tv.dmm.co.jp":
		return true
	}
	return false
}

func dmmItemParts(id, category string) []string {
	if category == dmmCategoryMono || category == dmmCategoryRental || strings.Contains(id, "_") {
		id = dmmStore.ReplaceAllString(id, "$1")
	}
	return dmmItem.FindStringSubmatch(id)
}

func dmmParseSearchCandidates(content, input, baseURL string) []dmmSearchHit {
	ids := dmmSearchIDs(input)
	if len(ids) == 0 {
		return nil
	}
	base, _ := url.Parse(baseURL)
	unescaped := strings.NewReplacer(`\u0026`, "&", `\"`, `"`, `\/`, "/").Replace(content)
	var hits []dmmSearchHit
	for _, m := range dmmLinks.FindAllStringSubmatch(unescaped, -1) {
		address := toAbsoluteURL(baseURL+"/", html.UnescapeString(m[1]))
		u, err := url.Parse(address)
		if err != nil || !dmmAllowedURL(u, base) {
			continue
		}
		category, id := dmmParseCategory(address), extractDMMContentID(address)
		if category == dmmCategoryOther || id == "" {
			continue
		}
		parts := dmmItemParts(id, category)
		if parts == nil {
			continue
		}
		for _, target := range ids {
			if parts[1]+parts[2] == target {
				hits = append(hits, dmmSearchHit{URL: address, Category: category, ID: id, Exact: id == target})
				break
			}
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.Category != b.Category {
			return dmmPriority[a.Category] > dmmPriority[b.Category]
		}
		if a.Exact != b.Exact {
			return a.Exact
		}
		return a.URL < b.URL
	})
	seen := map[string]bool{}
	out := hits[:0]
	for _, hit := range hits {
		key := hit.Category + ":" + hit.ID
		if !seen[key] {
			seen[key] = true
			out = append(out, hit)
		}
	}
	return out
}

func (c *dmmAVCrawler) SearchCandidates(ctx context.Context, run *avScrapeRunContext, query string, limit int) ([]avScrapeCandidate, error) {
	base := strings.TrimRight(c.svc.avSiteBaseURL("dmm", "https://www.dmm.co.jp"), "/")
	if limit <= 0 {
		limit = avPreviewLimitDefault
	}
	var matches []avScrapeCandidate
	var firstErr error
	seen := map[string]bool{}
	for _, address := range dmmSearchURLs(base, query) {
		if run != nil {
			run.addSearchURL(address)
		}
		page, err := c.fetchDMMHTMLDocumentText(ctx, address, map[string]string{"Cookie": "age_check_done=1"})
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if dmmIsRegionBlocked(page) {
			return nil, fmt.Errorf("dmm: content is not available in this region")
		}
		for _, hit := range dmmParseSearchCandidates(page, query, base) {
			if seen[hit.URL] {
				continue
			}
			seen[hit.URL] = true
			candidate, err := c.FetchByDetailURL(ctx, run, hit.URL)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			if avNumberMatch(candidate.Code, query) == avMatchNone && !strings.EqualFold(strings.TrimSpace(query), hit.ID) {
				continue
			}
			reason := "内容标识精确匹配"
			if !hit.Exact {
				reason = "内容标识变体，已核对详情番号"
			}
			candidate.Raw["selection_reason"] = reason
			matches = append(matches, candidate)
			if len(matches) >= limit {
				break
			}
		}
		if len(matches) > 0 {
			return matches, nil
		}
	}
	return nil, firstErr
}
