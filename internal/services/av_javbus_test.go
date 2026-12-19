package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func testBusDetail(number string) string {
	return `<h3>作品标题</h3>
	<p><span class="header">識別碼:</span> <span>` + number + `</span></p>
	<p><span class="header">發行日期：</span> 2024-04-09</p>
	<p><span class="header">長度:</span> 125分鐘</p>
	<a class="bigImage" href="/imgs/cover/xy_b.jpg?size=1"></a>
	<a href="/studio/1">片商甲</a><a href="/label/2">发行乙</a>
	<a href="/director/3">导演丙</a><a href="/series/4">系列丁</a>
	<span class="genre"><label><a href="/genre/5">剧情</a></label></span>
	<div class="star-name"><a href="/star/6">演员戊</a></div>
	<div id="sample-waterfall"><a href="/still.jpg"></a><a href="/now_printing.jpg"></a></div>`
}

func TestJavBusVerifiedDirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ABC-001" {
			t.Errorf("意外请求 %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, testBusDetail("ABC-001"))
	}))
	defer server.Close()
	svc := NewScraperService(nil, "", "", "", "", time.Second)
	svc.ConfigureAVScraper(server.URL, "javbus-test", time.Second)
	run := newAVScrapeRunContext("ABC-001", "ABC-001")
	hits, err := newJavBusAVCrawler(svc).SearchCandidates(context.Background(), run, "ABC-001", 1)
	if err != nil || len(hits) != 1 {
		t.Fatalf("%v: %+v", err, hits)
	}
	got := hits[0]
	if got.Code != "ABC-001" || got.Title != "作品标题" || got.ReleaseDate != "2024-04-09" || !slices.Equal(got.Actors, []string{"演员戊"}) || got.PosterURL != server.URL+"/imgs/thumbs/xy.jpg" || got.ThumbURL != server.URL+"/imgs/cover/xy_b.jpg?size=1" {
		t.Errorf("详情未保真 %+v", got)
	}
	fields := avFields(got)
	for k, v := range map[string]string{"studio": "片商甲", "publisher": "发行乙", "directors": "导演丙", "series": "系列丁", "tags": "剧情", "runtime": "125", "extrafanart": server.URL + "/still.jpg"} {
		if avValues(got.Raw[k]) != v || fields[k] != v {
			t.Errorf("%s 解析值 %v，保存值 %v", k, got.Raw[k], fields[k])
		}
	}
	variant, err := newJavBusAVCrawler(svc).SearchCandidates(context.Background(), newAVScrapeRunContext("123ABC-001", "123ABC-001"), "ABC-001", 1)
	if err != nil || len(variant) != 1 || variant[0].Code != "ABC-001" {
		t.Errorf("前缀变体的有效直达未命中 %v %+v", err, variant)
	}
	parsed, _ := (&javBusDetailParser{}).Parse(strings.ReplaceAll(testBusDetail("ABC-001"), "/imgs/", "/pics/"), server.URL+"/ABC-001", server.URL)
	if parsed.PosterURL != server.URL+"/pics/thumb/xy.jpg" {
		t.Errorf("不应跨图片目录 %s", parsed.PosterURL)
	}
}

func TestJavBusFallback(t *testing.T) {
	card := func(link, num string) string {
		return `<a href="/` + link + `" class="movie-box"><div class="photo-info"><date>` + num + `</date><date>2024-01-01</date></div></a>`
	}
	for _, tc := range []struct {
		name, direct, search, number string
		want                         int
		wantErr                      error
	}{
		{"相近号在前", "", card("other", "ABC-0010") + card("right", "ABC-001"), "ABC-001", 1, nil},
		{"直达错号", testBusDetail("ABC-002"), card("right", "ABC-001"), "ABC-001", 1, nil},
		{"详情与卡片不符", "", card("right", "ABC-001"), "ABC-010", 0, nil},
		{"仅标题含番号", `<h3>ABC-001</h3>`, "", "", 0, nil},
		{"无匹配", "", "", "", 0, nil},
		{"年龄限制", "<title>Age Verification JavBus - JavBus</title>", "", "", 0, errAVAccessRestricted},
		{"登录表单", "", `<form class="auth-view"><input type="password"></form>`, "", 0, errAVLoginRequired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var data string
				switch r.URL.Path {
				case "/ABC-001":
					data = tc.direct
				case "/search/ABC-001":
					if tc.wantErr == errAVAccessRestricted {
						t.Error("访问受限仍然发起搜索")
					}
					data = tc.search
				case "/right":
					data = testBusDetail(tc.number)
				default:
					t.Errorf("不应请求 %s", r.URL.Path)
				}
				if data == "" {
					http.NotFound(w, r)
					return
				}
				fmt.Fprint(w, data)
			}))
			defer srv.Close()
			svc := NewScraperService(nil, "", "", "", "", time.Second)
			svc.ConfigureAVScraper(srv.URL, "javbus-test", time.Second)
			hits, err := newJavBusAVCrawler(svc).SearchCandidates(context.Background(), newAVScrapeRunContext("ABC-001", "ABC-001"), "ABC-001", 1)
			if len(hits) != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("意外结果 %v %+v", err, hits)
			}
		})
	}
}

func TestJavBusAmbiguousVariants(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ABC-001":
			http.NotFound(w, r)
		case "/search/ABC-001":
			fmt.Fprint(w, `<a href="/a" class="movie-box"><div class="photo-info"><date>123ABC-001</date></div></a><a href="/b" class="movie-box"><div class="photo-info"><date>456ABC-001</date></div></a>`)
		case "/a":
			fmt.Fprint(w, testBusDetail("123ABC-001"))
		case "/b":
			fmt.Fprint(w, testBusDetail("456ABC-001"))
		default:
			t.Errorf("意外请求 %s", r.URL.Path)
		}
	}))
	defer server.Close()
	svc := NewScraperService(nil, "", "", "", "", time.Second)
	svc.ConfigureAVScraper(server.URL, "javbus-test", time.Second)
	run := newAVScrapeRunContext("ABC-001", "ABC-001")
	hits, err := newJavBusAVCrawler(svc).SearchCandidates(context.Background(), run, "ABC-001", 1)
	if err != nil || avReviewReason(avEvidence(hits, "ABC-001")) != "待人工确认" {
		t.Fatalf("宽松匹配不能因列表截断被自动选中 %v %+v", err, hits)
	}
}
