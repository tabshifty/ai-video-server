package services

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func catalogTestService(t *testing.T, handler http.HandlerFunc) *ScraperService {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	s := NewScraperService(nil, "", "", "", "", time.Second)
	s.avBaseURL = server.URL
	return s
}

func TestAVCatalogR18(t *testing.T) {
	svc := catalogTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case r18Path + "dvd_id=ABP-001/json":
			fmt.Fprint(w, `{"content_id":"118abp00001"}`)
		case r18Path + "combined=118abp00001/json":
			fmt.Fprint(w, `{"content_id":"118abp00001","dvd_id":"ABP-001","title_ja":"日文片名","title_en":"英文片名","actresses":[{"name_kanji":"演员甲"},{"name_romaji":"无码"}],"runtime_mins":102,"release_date":"2013-06-01","maker_name_ja":"片商","categories":[{"name_ja":"标签"}],"jacket_full_url":"https://example.org/cover.jpg"}`)
		case r18Path + "dvd_id=SSIS-001/json":
			fmt.Fprint(w, `{"content_id":"118abp00001"}`)
		case r18Path + "combined=bad/json":
			fmt.Fprint(w, `{"content_id":"other","dvd_id":"ABP-001","title_ja":"错误内容"}`)
		default:
			http.NotFound(w, r)
		}
	})
	ctx := context.Background()
	rows, err := svc.CheckAVSamples(ctx, "r18dev")
	if err != nil || len(rows) != 5 || rows[0].Status != "成功" || !rows[0].Actors || rows[0].Overview || rows[1].Status != "没有匹配" {
		t.Fatalf("编号或字段统计异常 %+v %v", rows, err)
	}
	detail := svc.buildAVDetailURLBySource("r18dev", "118abp00001")
	hit, _, err := svc.fetchAVCandidateBySourceAndDetailURLWithTrace(ctx, "r18dev", detail)
	f := avFields(hit)
	if err != nil || f["actors"] != "演员甲" || f["title"] != "日文片名" || f["runtime"] != "102" || f["tags"] != "标签" || f["poster_url"] == "" {
		t.Fatalf("确认未保留详情 %v %v", f, err)
	}
	for _, u := range []string{svc.buildAVDetailURLBySource("r18dev", "bad"), "https://other.invalid" + r18Path + "combined=bad/json"} {
		if _, _, err := svc.fetchAVCandidateBySourceAndDetailURLWithTrace(ctx, "r18dev", u); err == nil {
			t.Error("误采错误内容或外部地址")
		}
	}
}

func TestAVCatalogSearchAndConfirm(t *testing.T) {
	svc := catalogTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case airPath + "ABC-123":
			fmt.Fprint(w, `{"count":1,"result":{"barcode":"ABC-123","name":"片名","description":"独立中文简介","actors":[{"name":"演员甲"}],"tags":[{"name":"标签"}]}}`)
		case airPath + "ABC-124":
			fmt.Fprint(w, `{"count":1,"result":{"barcode":"ABC-123","name":"近似结果"}}`)
		case "/product/product_detail/ABC-123/":
			http.NotFound(w, r)
		case "/search/cSearch.php":
			fmt.Fprint(w, `<a href="/product/product_detail/ABC-124/">相近</a><a href="/product/product_detail/300ABC-123/">匹配</a>`)
		case "/product/product_detail/300ABC-123/":
			fmt.Fprint(w, `<h1>片名</h1><table><tr><th>品番</th><td>300ABC-123</td></tr></table>`)
		case "/result_published/":
			fmt.Fprint(w, `<div id="searchResult"><a href="/avod/detail/?id=123">结果</a></div>`)
		case "/avod/detail/":
			fmt.Fprint(w, `<h1 id="program_detail_title">片名</h1><span id="hinban">ABC-123</span>`)
		default:
			t.Errorf("不应请求 %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	for _, site := range []string{"airav_cc", "mgstage", "xcity"} {
		ctx := context.Background()
		hits := svc.readAVSite(ctx, "ABC-123", site).hits
		if len(hits) != 1 || hits[0].Title != "片名" {
			t.Errorf("%s 搜索失败 %+v", site, hits)
			continue
		}
		if site == "airav_cc" {
			detail := svc.buildAVDetailURLBySource(site, hits[0].ExternalID)
			hit, _, e := svc.fetchAVCandidateBySourceAndDetailURLWithTrace(ctx, site, detail)
			if e != nil || hit.Overview != "独立中文简介" || avFields(hit)["actors"] != "演员甲" {
				t.Errorf("详情回读失败 %+v %v", hit, e)
			}
			if len(svc.readAVSite(ctx, "ABC-124", site).hits) != 0 {
				t.Error("相邻番号不应命中")
			}
		}
	}
	if got := AVSearchQueriesForSite("mgstage", "MIUM-001", ""); strings.Join(got, ",") != "300MIUM-001,MIUM-001" {
		t.Error(got)
	}
}

func TestAVCatalogRestrictionStopsSamples(t *testing.T) {
	s := catalogTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		fmt.Fprint(w, "<title>Just a moment</title>cf-chl-")
	})
	ctx := context.Background()
	rows, err := s.CheckAVSamples(ctx, "r18dev")
	if err != nil || len(rows) != 1 || rows[0].Status != "需要人机验证" {
		t.Fatalf("%+v %v", rows, err)
	}
	rows, err = s.CheckAVSamples(ctx, "mgstage")
	if err != nil || len(rows) != 1 || rows[0].Status != "访问受限" {
		t.Fatalf("%+v %v", rows, err)
	}
	s.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{EnabledSites: []string{"javdb"}}}
	if _, e := s.CheckAVSamples(ctx, "r18dev"); e == nil {
		t.Error("不应检测未启用站点")
	}
}

func TestAVStudioTranslationConflict(t *testing.T) {
	for ja, en := range map[string]string{"エスワン ナンバーワンスタイル": "S1 NO.1 STYLE", "ムーディーズ": "MOODYZ", "アイデアポケット": "IDEA POCKET"} {
		a, b := map[string]string{"studio": ja, "release_date": "2021-01-01"}, map[string]string{"studio": en, "release_date": "2021-01-01"}
		if avReleaseDifference(a, b) != "" {
			t.Error("片商别名误判冲突", ja)
		}
		b["release_date"] = "2022-01-01"
		if avReleaseDifference(a, b) == "" {
			t.Error("不应忽略发行日差异")
		}
	}
}

func TestAVWikiActorSource(t *testing.T) {
	s := catalogTestService(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<section class="article-body"><div><p>【300MIUM-382】示例标题</p></div><dl class="dltable"><dt>素人名義</dt><dd><a>其他名字</a></dd><dt>AV女優名</dt><dd><a>演员甲</a><a>無碼</a></dd><dt>メーカー品番</dt><dd>300MIUM-382</dd><dt>配信開始日</dt><dd>2020/03/04</dd></dl></section>`)
	})
	hits := s.readAVSite(context.Background(), "MIUM-382", "avwiki").hits
	if len(hits) != 1 {
		t.Fatalf("演员补充来源未命中 %+v", hits)
	}
	f := avFields(hits[0])
	if f["title"] != "示例标题" || f["actors"] != "演员甲" || f["distribution_date"] != "2020-03-04" || f["release_date"] != "" {
		t.Fatal(f)
	}
	if len(s.readAVSite(context.Background(), "300MIUM-383", "avwiki").hits) > 0 {
		t.Fatal("不能采信相近番号")
	}
}

func TestAVSiteDefaultsKeepCustomOrder(t *testing.T) {
	cfg := AVScraperSiteConfig{}
	ApplyAVSiteDefaults(&cfg)
	if strings.Join(cfg.CategorySiteOrder["japanese"][:3], ",") != "javdb,jav321,r18dev" {
		t.Fatal(cfg)
	}
	cfg.EnabledSites = []string{"jav321", "javdb"}
	cfg.CategorySiteOrder["japanese"] = []string{"jav321"}
	ApplyAVSiteDefaults(&cfg)
	if len(cfg.EnabledSites) != 2 || len(cfg.CategorySiteOrder["japanese"]) != 1 {
		t.Error("自定义配置被覆盖")
	}
}
