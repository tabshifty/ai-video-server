package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"video-server/internal/models"
)

func TestFC2CMADB(t *testing.T) {
	for _, tc := range []struct{ name, id, partial, actors string }{
		{"完整", "123456789", `{"url":"/articles/123456789","props":{"actresses":[{"name":"甲"},{"name":"甲"}]}}`, "甲"},
		{"演员不可用", "123456789", "", ""},
		{"演员来自其他影片", "123456789", `{"url":"/articles/123456788","props":{"actresses":[{"name":"乙"}]}}`, ""},
		{"错误商品", "123456788", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/articles/123456789" {
					t.Errorf("商品查询路径不符 %s", r.URL.Path)
					http.NotFound(w, r)
					return
				}
				if r.Header.Get("X-Inertia-Partial-Data") == "actresses" {
					if tc.partial == "" {
						http.Error(w, "暂不可用", 503)
						return
					}
					fmt.Fprint(w, tc.partial)
					return
				}
				fmt.Fprintf(w, `<script data-page="app" type="application/json">{"component":"Articles/Show","version":"v1","deferredProps":{"default":["actresses"]},"props":{"article":{"video_id":%s,"title":"真实片名","release_date":"2024-01-02","image_url":"/image.jpg","duration":"01:02:00","writer":{"name":"发行商"},"tags":[{"name":"标签"}]}}}</script>`, tc.id)
			}))
			defer srv.Close()
			svc := NewScraperService(nil, "", "", "", "", time.Second)
			svc.ConfigureAVScraperConfig(AVScraperConfig{SiteURLs: map[string]string{"fc2cmadb": srv.URL}})
			x := svc.scanSite(context.Background(), models.AVProfile{Code: "FC2-123456789"}, "fc2cmadb")
			if tc.id != "123456789" {
				if x.Result == "成功" {
					t.Fatal(x)
				}
				return
			}
			for k, v := range map[string]string{"title": "真实片名", "actors": tc.actors, "studio": "发行商", "runtime": "62", "tags": "标签", "poster_url": srv.URL + "/image.jpg", "release_date": "2024-01-02", "external_id": tc.id} {
				if x.Fields[k] != v {
					t.Fatalf("字段 %s 异常 %+v", k, x)
				}
			}
		})
	}
}

func TestFC2OfficialDetails(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		err        error
	}{
		{"商品不存在", `<title>お探しの商品が見つかりませんでした | FC2</title><h1>找不到影片</h1>`, errAVNotFound},
		{"空模板", `<title>FC2</title><p>请稍等</p>`, errAVParse},
		{"错误商品", `<script type="application/ld+json">{"@type":"Product","productID":"1234568","name":"同厂牌"}</script>`, errAVNotFound},
		{"官方商品", `<title>网页名</title><script type="application/ld+json">{"@type":"Product","productID":"1234567","name":"正确片名","image":{"url":"/hd.jpg"},"description":"有效影片简介","brand":{"name":"甲公司"}}</script>
 <p class="items_article_info">02:05:03</p><div class="items_article_softDevice"><p>販売日 : 2024/03/05</p></div><div class="items_article_TagArea"><a>影片标签</a></div>`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, tc.body) }))
			defer srv.Close()
			svc := NewScraperService(nil, "", "", "", "", time.Second)
			x, _, err := svc.fetchAVCandidateBySourceAndDetailURLWithTrace(context.Background(), "fc2", srv.URL+"/article/1234567/")
			if !errors.Is(err, tc.err) {
				t.Fatalf("实际 %v，预期 %v", err, tc.err)
			}
			if err != nil {
				return
			}
			fields := avFields(x)
			for k, v := range map[string]string{"title": "正确片名", "studio": "甲公司", "release_date": "2024-03-05", "runtime": "125", "tags": "影片标签", "overview": "有效影片简介", "poster_url": srv.URL + "/hd.jpg"} {
				if fields[k] != v {
					t.Fatalf("字段 %s 异常 %+v", k, fields)
				}
			}
		})
	}
}

func TestFC2JavDB(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			if r.URL.Query().Get("q") == "FC2-PPV-1234567" {
				fmt.Fprint(w, `<p>没有相符项目</p>`)
				return
			}
			fmt.Fprint(w, `<a href="/v/bad"><div class="video-title"><strong>FC2-12345678</strong></div></a><a href="/v/right"><div class="video-title"><strong>FC2-1234567</strong></div></a>`)
		case "/v/right":
			fmt.Fprint(w, `<a class="copy-to-clipboard" data-clipboard-text="FC2-PPV-1234567"></a><strong class="current-title">中文标题</strong><div><strong>販賣者:</strong><span><a>发行商</a></span></div><div><strong>演員:</strong><span><a href="/actors/a">演员甲</a></span></div>`)
		default:
			t.Errorf("请求了无关详情 %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	svc := NewScraperService(nil, "", "", "", "", time.Second)
	svc.ConfigureAVScraper(srv.URL, "test", time.Second)
	x := svc.scanSite(context.Background(), models.AVProfile{Code: "FC2-1234567", AVContent: models.AVContent{OriginalCode: "FC2-PPV-1234567"}}, "javdb")
	if x.Fields["title"] != "中文标题" || x.Fields["actors"] != "演员甲" || x.Fields["studio"] != "发行商" {
		t.Fatal(x)
	}
}

func TestFC2ThirdPartyEvidence(t *testing.T) {
	got := parseFC2HubDetailURL(`<a href="/detail/12345678">相近</a><a href="https://other.invalid/detail/1234567">外站</a><a href="/detail/1234567">正确</a>`, "1234567", "https://javten.com")
	if got != "https://javten.com/detail/1234567" {
		t.Fatal(got)
	}
}

func TestFC2ThirdPartyRequiresDetailEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, html string
		ok         bool
	}{
		{"仅请求地址有番号", `<h1>载入中</h1><img src="/banner.png">`, false},
		{"正文是相邻影片", `<h1>FC2-PPV-12345678 相似影片</h1><img src="/1234567.jpg">`, false},
		{"推荐影片不能替代主影片", `<h1>未找到</h1><aside><p><a href="/detail/1234567">FC2-1234567</a></p></aside>`, false},
		{"发行资料", `<h1>真实片名</h1><div>ID：<span>1234567</span></div><div>販売日：2024-01-02</div><div>販売者：甲</div><div>女優：<a>演员甲</a> <a>演员乙</a></div><div>収録時間：01:30:01</div>`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, tc.html) }))
			defer srv.Close()
			svc := NewScraperService(nil, "", "", "", "", time.Second)
			x, _, err := svc.fetchAVCandidateBySourceAndDetailURLWithTrace(context.Background(), "fc2ppvdb", srv.URL+"/articles/1234567")
			if tc.ok != (err == nil) {
				t.Fatalf("详情核对异常 %v", err)
			}
			if tc.ok {
				f := avFields(x)
				if f["studio"] != "甲" || f["release_date"] != "2024-01-02" || f["actors"] != "演员甲、演员乙" || f["runtime"] != "90" {
					t.Fatalf("详情不完整 %v", f)
				}
			}
		})
	}
}

func TestFC2JavDBNeedsExactDeclaredCode(t *testing.T) {
	for _, tc := range []struct {
		html string
		want bool
	}{
		{`<h2 class="title is-4"><strong class="current-title">中文片名</strong><span class="origin-title">原标题</span></h2><div><strong>商品ID:</strong><span>FC2 PPV 1234567</span></div>`, true},
		{`<h2 class="title is-4"><strong class="current-title">FC2-1234567</strong></h2><div><strong>商品ID:</strong><span>1234567</span></div>`, false},
		{`<h2 class="title is-4"><strong class="current-title">FC2-1234567</strong></h2><div><strong>商品ID:</strong><span>FC2 PPV 12345678</span></div>`, false},
	} {
		c, _ := (&javDBDetailParser{}).Parse(tc.html, "/v/test", "")
		if (avNumberMatch(c.Code, "FC2-PPV-1234567") == avMatchExact) != tc.want {
			t.Fatal(c)
		}
		if tc.want && (c.Title != "中文片名" || c.Raw["original_title"] != "原标题") {
			t.Fatal(c)
		}
	}
}
