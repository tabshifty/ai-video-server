package services

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestJavStash(t *testing.T) {
	t.Setenv("JAVSTASH_API_KEY", "test-only")
	s := NewScraperService(nil, "", "", "", "", 0)
	const id = "0a1cd032-1760-4131-a8f3-d9bf9f6befc3"
	const scene = `{"id":"` + id + `","code":"ABP-001","title":"测试片名","details":"真实的剧情简介","duration":7200,"performers":[{"performer":{"name":"演员甲"}},{"performer":{"name":"无码"}}],"tags":[{"name":"测试"}]}`
	s.avHTTPClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://javstash.org/graphql" || r.Header.Get("ApiKey") != "test-only" || r.Method != "POST" {
			t.Fatal("请求不符合约定")
		}
		b, _ := io.ReadAll(r.Body)
		body := `{"data":{"searchScene":[{"code":"ABP-002"},` + scene + `]}}`
		if strings.Contains(string(b), "findScene") {
			body = `{"data":{"findScene":` + scene + `}}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	rows, e := s.CheckAVSamples(context.Background(), "javstash")
	if e != nil || len(rows) != 5 || !rows[0].Overview || !rows[0].Actors || rows[1].Status != "没有匹配" {
		t.Fatalf("%+v %v", rows, e)
	}
	u := s.buildAVDetailURLBySource("javstash", id)
	x, _, err := s.fetchAVCandidateBySourceAndDetailURLWithTrace(context.Background(), "javstash", u)
	if err != nil || avFields(x)["actors"] != "演员甲" || avFields(x)["runtime"] != "120" {
		t.Fatal(err, avFields(x))
	}
	other := avScrapeCandidate{Source: "javdb", Actors: []string{"演员乙", "演员丙"}, Overview: strings.Repeat("更长简介", 60)}
	if _, src := selectBestOverview([]avScrapeCandidate{other, x}); src != "javstash" {
		t.Fatal(src)
	}
	if a, src := mergeBestActors([]avScrapeCandidate{other, x}); src != "javstash" || a[0] != "演员甲" {
		t.Fatal(a, src)
	}
	t.Setenv("JAVSTASH_API_KEY", "")
	if _, _, err = s.fetchAVCandidateBySourceAndDetailURLWithTrace(context.Background(), "javstash", u); !errors.Is(err, errAVLoginRequired) {
		t.Fatal(err)
	}
}

func TestJavStashFailure(t *testing.T) {
	t.Setenv("JAVSTASH_API_KEY", "test-only")
	s := NewScraperService(nil, "", "", "", "", 0)
	c := &javStashCrawler{s}
	ctx := context.Background()
	for _, status := range []int{200, 307} {
		calls := 0
		s.avHTTPClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://example.org"}}, Body: io.NopCloser(strings.NewReader(`{"errors":[{"message":"not authorized test-only"}]}`))}, nil
		})
		_, e := c.FetchByDetailURL(ctx, nil, "https://example.org/scenes/0a1cd032-1760-4131-a8f3-d9bf9f6befc3")
		if e == nil || calls != 0 {
			t.Fatal("外部地址未拦截")
		}
		_, e = c.SearchCandidates(ctx, nil, "ABP-001", 1)
		if e == nil || calls != 1 || strings.Contains(e.Error(), "test-only") || status == 200 && !errors.Is(e, errAVLoginRequired) {
			t.Fatal("认证失败或跳转处理异常")
		}
	}
}

func TestJavStashFC2(t *testing.T) {
	t.Setenv("JAVSTASH_API_KEY", "test-only")
	s := NewScraperService(nil, "", "", "", "", 0)
	ctx := context.Background()
	plan, err := s.resolveAVSearchPlan(ctx, "FC2-402422", AVPreviewOptions{})
	if err != nil || len(plan.Sources) == 0 || plan.Sources[len(plan.Sources)-1] != "javstash" {
		t.Errorf("默认顺序 %v %v", plan.Sources, err)
	}
	calls := 0
	s.avHTTPClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), `"term":"FC2-PPV-402422"`) {
			t.Fatal("请求未使用完整商品号")
		}
		body := `{"data":{"searchScene":[{"code":"FC2-PPV-0402422"},{"code":"FC2-PPV-402423"},{"id":"0a1cd032-1760-4131-a8f3-d9bf9f6befc3","code":"FC2-PPV-402422","title":"测试片名"}]}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	for _, code := range []string{"FC2-402422", "FC2-PPV-402422"} {
		scan := s.readAVSite(ctx, code, "javstash")
		if len(scan.hits) != 1 || scan.hits[0].Code != "FC2-PPV-402422" {
			t.Errorf("未精确匹配 %s %v", code, scan.snapshot.Result)
		}
	}
	if calls != 2 {
		t.Errorf("请求数 %d", calls)
	}
}
