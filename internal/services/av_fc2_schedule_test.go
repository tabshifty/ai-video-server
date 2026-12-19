package services

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"video-server/internal/models"
)

type fc2ScheduleCrawler struct {
	fakeAVCrawlerForExecution
	search func(context.Context, *avScrapeRunContext) error
}

func (c *fc2ScheduleCrawler) SearchCandidates(ctx context.Context, run *avScrapeRunContext, _ string, _ int) ([]avScrapeCandidate, error) {
	if err := c.search(ctx, run); err != nil {
		return nil, err
	}
	return []avScrapeCandidate{{Source: c.name, ExternalID: "123456", Code: "FC2-123456", Title: "测试影片", Raw: map[string]any{}}}, nil
}

func TestFC2ConcurrentSearch(t *testing.T) {
	svc := NewScraperService(nil, "", "", "", "", time.Second)
	names := []string{"fc2", "fc2club", "fc2hub"}
	var active, peak atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	var crawlers []avCrawler
	for _, name := range names {
		c := &fc2ScheduleCrawler{fakeAVCrawlerForExecution: fakeAVCrawlerForExecution{name: name}}
		c.search = func(ctx context.Context, run *avScrapeRunContext) error {
			n := active.Add(1)
			defer active.Add(-1)
			for k := peak.Load(); n > k && !peak.CompareAndSwap(k, n); k = peak.Load() {
			}
			if site := ctx.Value(avSiteKey{}); site != name {
				t.Errorf("站点上下文串用 %v，期望 %s", site, name)
			}
			run.addStep("%s", name)
			switch name {
			case "fc2":
				close(started)
				select {
				case <-release:
				case <-ctx.Done():
					return ctx.Err()
				}
			case "fc2club":
				select {
				case <-started:
					return errAVLoginRequired
				case <-ctx.Done():
					return ctx.Err()
				}
			case "fc2hub":
				close(release)
			}
			return nil
		}
		crawlers = append(crawlers, c)
	}
	svc.avProvider = &fakeAVCrawlerProviderForExecution{crawlers: crawlers}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	plan := avSearchPlan{SiteCategory: "fc2", Sources: names, RawOnly: true}
	hits, trace, err := svc.searchAVCandidatesWithTrace(ctx, "FC2-PPV-123456", 5, plan)
	if err != nil || peak.Load() != 2 || len(hits) != 2 || !slices.Equal(trace["steps"].([]string), names) || !slices.Equal(trace["errors"].([]string), []string{"需要登录"}) {
		t.Fatalf("并发、隔离或顺序错误 %v %v %v %v", peak.Load(), len(hits), trace, err)
	}
}

func TestFC2SiteTimeoutAndCancel(t *testing.T) {
	svc := NewScraperService(nil, "", "", "", "", 20*time.Millisecond)
	blocked := &fc2ScheduleCrawler{fakeAVCrawlerForExecution: fakeAVCrawlerForExecution{name: "fc2"}}
	blocked.search = func(ctx context.Context, _ *avScrapeRunContext) error { <-ctx.Done(); return ctx.Err() }
	ok := &fakeAVCrawlerForExecution{name: "fc2hub", searchResult: []avScrapeCandidate{{Code: "FC2-123456", Title: "测试影片", ExternalID: "123456"}}}
	svc.avProvider = &fakeAVCrawlerProviderForExecution{crawlers: []avCrawler{blocked, ok}}
	plan := avSearchPlan{SiteCategory: "fc2", Sources: []string{"fc2", "fc2hub"}, RawOnly: true}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	hits, trace, err := svc.searchAVCandidatesWithTrace(ctx, "FC2-PPV-123456", 5, plan)
	if err != nil || ctx.Err() != nil || len(hits) != 1 || !slices.Contains(trace["errors"].([]string), "请求超时") {
		t.Fatalf("单站超时拖累其他站点 %v %v", err, trace)
	}
	cancel()
	if _, _, err := svc.searchAVCandidatesWithTrace(ctx, "FC2-PPV-123456", 5, plan); !errors.Is(err, context.Canceled) || ok.searchCalls != 1 {
		t.Fatalf("任务取消后仍发起请求 %d %v", ok.searchCalls, err)
	}
}

func TestFC2SitePause(t *testing.T) {
	svc := NewScraperService(nil, "", "", "", "", time.Second)
	n := 0
	svc.avHTTPClient.Transport = avSessionTransport(func(r *http.Request) (*http.Response, error) {
		n++
		if r.Header.Get("Cookie") != "" {
			t.Fatal("不应发送其他站点会话")
		}
		return &http.Response{Request: r, StatusCode: 401, Body: io.NopCloser(strings.NewReader("login"))}, nil
	})
	for range 2 {
		if _, err := svc.fetchAVHTML(avSiteContext(context.Background(), "fc2"), avCheckBases["fc2"]+"/article/123456/"); !errors.Is(err, errAVLoginRequired) {
			t.Fatal(err)
		}
	}
	if n != 1 {
		t.Fatal("未暂停受限站点", n)
	}
}

func TestFC2NumericRequestsUseOneVariant(t *testing.T) {
	svc := NewScraperService(nil, "", "", "", "", time.Second)
	fc2 := &fakeAVCrawlerForExecution{name: "fc2", searchErr: errAVNotFound}
	javdb := &fakeAVCrawlerForExecution{name: "javdb", searchErr: errAVNotFound}
	svc.avProvider = &fakeAVCrawlerProviderForExecution{crawlers: []avCrawler{fc2, javdb}}
	plan := avSearchPlan{SiteCategory: "fc2", Sources: []string{"fc2", "javdb"}, RawOnly: true}
	if _, _, err := svc.searchAVCandidatesWithTrace(context.Background(), "FC2-PPV-123456", 5, plan); err != nil {
		t.Fatal(err)
	}
	if fc2.searchCalls != 1 || javdb.searchCalls != 2 {
		t.Fatalf("商品 ID 只应请求一次，文字搜索保留变体 %v %v", fc2.searchQueries, javdb.searchQueries)
	}
}

func TestFC2SiteRateLimitStopsRetries(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	svc := NewScraperService(nil, "", "", "", "", time.Second)
	svc.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{Network: models.AVNetwork{
		Sites: map[string]models.AVSitePolicy{"fc2": {Retries: 2}},
	}}}
	if _, err := svc.fetchAVHTML(avSiteContext(context.Background(), "fc2"), srv.URL); !errors.Is(err, errAVAccessRestricted) || calls.Load() != 1 {
		t.Fatal("限流响应不能触发重复请求", calls.Load(), err)
	}
}
