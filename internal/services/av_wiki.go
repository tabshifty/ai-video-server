package services

import (
	"context"
	"strings"

	"golang.org/x/net/html"
)

type avWikiCrawler struct{ svc *ScraperService }

func (*avWikiCrawler) Name() string { return "avwiki" }

func (c *avWikiCrawler) SearchCandidates(ctx context.Context, run *avScrapeRunContext, query string, limit int) ([]avScrapeCandidate, error) {
	if !avCatalogNumber.MatchString(query) {
		return nil, nil
	}
	hit, err := c.FetchByDetailURL(ctx, run, c.svc.buildAVDetailURLBySource(c.Name(), query))
	if err != nil {
		return nil, err
	}
	return []avScrapeCandidate{hit}, nil
}

func (c *avWikiCrawler) FetchByDetailURL(ctx context.Context, run *avScrapeRunContext, detail string) (avScrapeCandidate, error) {
	base := c.svc.avSiteBaseURL(c.Name(), avCheckBases[c.Name()])
	query := strings.Trim(strings.TrimPrefix(detail, base+"/"), "/")
	if !avCatalogNumber.MatchString(query) {
		return avScrapeCandidate{}, errAVParse
	}
	endpoint := base + "/" + query + "/"
	if run != nil {
		run.addDetailURL(endpoint)
	}
	root, _, err := c.svc.fetchAVHTMLDocument(ctx, endpoint, nil)
	if err != nil {
		return avScrapeCandidate{}, err
	}
	body := findFirst(root, func(n *html.Node) bool { return n.Data == "section" && hasClass(n, "article-body") })
	if body == nil {
		return avScrapeCandidate{}, errAVParse
	}
	table := findFirst(body, func(n *html.Node) bool { return n.Data == "dl" && hasClass(n, "dltable") })
	if table == nil {
		return avScrapeCandidate{}, errAVParse
	}
	fields := map[string]string{}
	var actors []string
	label := ""
	for n := table.FirstChild; n != nil; n = n.NextSibling {
		switch n.Data {
		case "dt":
			label = strings.TrimSpace(nodeText(n))
		case "dd":
			fields[label] = strings.TrimSpace(nodeText(n))
			// 只采信演员条目，不把素人名义或未确认的自由文本写入演员库。
			if label == "AV女優名" {
				actors = avLinkTexts(n)
			}
		}
	}
	code := chooseStr(fields["メーカー品番"], fields["MGS品番"])
	if avNumberMatch(code, query) != avMatchExact {
		return avScrapeCandidate{}, errAVNotFound
	}
	p := findFirst(body, func(n *html.Node) bool {
		return n.Data == "p" && strings.HasPrefix(strings.TrimSpace(nodeText(n)), "【"+code+"】")
	})
	if p == nil {
		return avScrapeCandidate{}, errAVParse
	}
	title := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(nodeText(p)), "【"+code+"】"))
	if title == "" {
		return avScrapeCandidate{}, errAVParse
	}
	return avScrapeCandidate{Source: c.Name(), ExternalID: query, Code: code, Title: title, Actors: actors, DetailURL: endpoint,
		Raw: map[string]any{"site": c.Name(), "av_code": code, "detail_url": endpoint, "studio": fields["メーカー"], "series": fields["シリーズ"], "distribution_date": normalizeSlashDate(fields["配信開始日"])}}, nil
}
