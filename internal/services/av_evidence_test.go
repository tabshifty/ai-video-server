package services

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"video-server/internal/models"
)

func TestAVEvidence(t *testing.T) {
	for _, tt := range []struct {
		name       string
		candidates []avScrapeCandidate
		result     string
	}{
		{"无证据", []avScrapeCandidate{{Title: "ABC-123 片名"}}, "没有匹配"},
		{"多个近似", []avScrapeCandidate{{Title: "甲", Code: "123ABC-123", ExternalID: "a"}, {Title: "乙", Code: "456ABC-123", ExternalID: "b"}}, "待人工确认"},
		{"唯一近似", []avScrapeCandidate{{Title: "甲", Code: "123ABC-123"}}, "成功"},
		{"精确优先", []avScrapeCandidate{{Title: "乙", Code: "123ABC-123"}, {Title: "甲", Code: "ABC-123"}}, "成功"},
		{"同号冲突", []avScrapeCandidate{{Title: "甲", Code: "ABC-123", ReleaseDate: "2024-06-01", ExternalID: "a"}, {Title: "乙", Code: "ABC-123", ReleaseDate: "2025-01-01", ExternalID: "b"}}, "发行信息冲突"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewScraperService(nil, "", "", "", "", 0)
			f := &fakeAVCrawlerForExecution{name: "javdb", searchResult: tt.candidates}
			svc.avProvider = &fakeAVCrawlerProviderForExecution{crawlers: []avCrawler{f}}
			x := svc.scanSite(context.Background(), models.AVProfile{Code: "ABC-123"}, "javdb")
			if x.Result != tt.result || (x.Result == "成功" && (x.Fields["title"] != "甲" || x.Fields["match_reason"] == "" || f.searchCalls != 1)) {
				t.Fatalf("%+v, 查询 %v", x, f.searchQueries)
			}
		})
	}
}

func TestAVCrossSourceReview(t *testing.T) {
	hits := []avScrapeCandidate{{Source: "javdb", Code: "123ABC-001", Title: "甲"}, {Source: "jav321", Code: "456ABC-001", Title: "乙"}}
	if avReviewReason(hits) == "" {
		t.Error("不同数字前缀不能跨来源合并")
	}
	p := models.AVProfile{Code: "ABC-1", AVContent: models.AVContent{OriginalCode: "ABC-001"}, History: []models.AVSnapshot{{Site: "javdb", Result: "成功", Fields: map[string]string{"code": "123ABC-001"}}}}
	svc := NewScraperService(nil, "", "", "", "", 0)
	f := &fakeAVCrawlerForExecution{name: "jav321", searchResult: hits[1:]}
	svc.avProvider = &fakeAVCrawlerProviderForExecution{crawlers: []avCrawler{f}}
	if s := svc.scanSite(context.Background(), p, "jav321"); s.Result != "发行信息冲突" {
		t.Errorf("未拦截异号 %+v", s)
	}
}
func TestAVJobOutcomes(t *testing.T) {
	complete := map[string]string{"title": "甲", "overview": "有效剧情内容", "actors": "演员", "release_date": "2024-07-01", "poster_url": "https://cdn.invalid/poster.jpg"}
	for _, tt := range []struct {
		results []string
		want    string
	}{
		{[]string{"成功"}, "成功"}, {[]string{"成功", "需要登录"}, "部分成功"}, {[]string{"访问受限", "没有匹配"}, "失败"}, {[]string{"没有匹配"}, "没有匹配"}, {[]string{"发行信息冲突"}, "待人工确认"},
	} {
		if got, _ := avJobResult(tt.results, complete); got != tt.want {
			t.Error(tt, got)
		}
	}
	if got, gaps := avJobResult([]string{"成功"}, map[string]string{"title": "甲"}); got != "部分成功" || gaps == "" {
		t.Error(got, gaps)
	}
	p := models.AVProfile{History: []models.AVSnapshot{{Site: "a", Result: "成功"}, {Site: "b", Result: "请求失败"}}}
	if sites := AVPending(p, []string{"a", "b", "c"}, "preview_retry", ""); len(sites) != 1 || sites[0] != "b" {
		t.Fatal(sites)
	}
}

func TestAVEvidenceMediaAndAttribution(t *testing.T) {
	ctx := avPosterContext(context.Background(), "jav321", map[string]any{"field_sources": map[string]any{"poster_url": "javdb", "thumb_url": "jav321"}})
	if ctx.Value(avSiteKey{}) != "javdb" || avThumbContext(ctx).Value(avSiteKey{}) != "jav321" {
		t.Fatal("图片请求未使用来源的网络策略")
	}
	c := avScrapeCandidate{Code: "ABC-123", Source: "javdb", Title: "影片甲", Raw: map[string]any{"studio": "片商甲", "rating": "4/5", "match_reason": "番号精确匹配"}}
	merged, ok := mergeAVCandidatesByField([]avScrapeCandidate{c}, "ABC-123", "ABC-123")
	if !ok || merged.Raw["studio"] != "片商甲" || merged.Raw["rating"] != "4/5" || merged.Raw["match_reason"] != "番号精确匹配" {
		t.Fatal("预览合并后丢失站点资料")
	}
}
func TestAVRejectUnverifiedActors(t *testing.T) {
	one := ActorScrapeCandidate{Name: "演员甲", AvatarURL: "https://images.invalid/one"}
	other := ActorScrapeCandidate{Name: "演员甲", AvatarURL: "https://images.invalid/two"}
	if _, ok := chooseActorAvatarCandidate("演员乙", []ActorScrapeCandidate{one}); ok {
		t.Fatal("无同名演员不应绑定首张头像")
	}
	if _, ok := chooseActorAvatarCandidate("演员甲", []ActorScrapeCandidate{one, other}); ok {
		t.Fatal("同名演员需人工确认")
	}
}
func TestAVJobSourceReasons(t *testing.T) {
	for input, want := range map[error]string{errAVNotFound: "没有匹配", errAVAccessRestricted: "访问受限", errAVLoginRequired: "需要登录", errAVParse: "页面解析失败", context.DeadlineExceeded: "请求超时"} {
		if got := avSiteFailure(input); got != want {
			t.Error(input, got, want)
		}
	}
}

func TestAVPreviewRedactsCredentials(t *testing.T) {
	raw := map[string]any{"tags": []string{"标签"}, "trailer_url": "https://cdn.invalid/v.mp4?sig=secret"}
	items := []map[string]any{{"poster_url": "https://media.invalid/a.jpg?token=secret", "poster_key": "poster", "metadata": map[string]any{"raw_candidates": []map[string]any{{"metadata": raw}}, "scrape_trace": map[string]any{"search_urls": []string{"https://user:secret@example.invalid/"}, "site_queries": map[string][]string{"javdb": {"ABC-001"}}}}}}
	got := AVPreviewView(items)
	if strings.Contains(fmt.Sprint(got), "secret") || !strings.Contains(fmt.Sprint(got), "ABC-001") || got[0]["poster_key"] != "poster" || raw["trailer_url"] == "" {
		t.Fatal("预览泄露签名或修改原始数据")
	}
}

func TestAVStudioReleaseEvidence(t *testing.T) {
	const title = "同一部影片的完整标题"
	const code = "RLMP-035"
	p := models.AVProfile{Code: "RLMP-35", AVContent: models.AVContent{OriginalCode: code, Fields: map[string]string{"title": title, "studio": "ケイ・エム・プロデュース", "release_date": "2026-12-08"}}}
	old := avScrapeCandidate{Source: "javdb", Code: code, Title: title, ReleaseDate: "2026-12-08", Raw: map[string]any{"studio": p.Fields["studio"]}}
	for _, tt := range []struct{ studio, date, name, want string }{
		{"REAL", "2026-12-08", title, ""},
		{"レアルワークス", "", title, ""},
		{"REAL", "2026-12-09", title, "发行日期"},
		{"REAL", "2026-12-08", "另一部影片", "片商"},
		{"REAL", "", "", "片商"},
	} {
		hit := avScrapeCandidate{Source: "javstash", Code: code, Title: tt.name, ReleaseDate: tt.date, Raw: map[string]any{"studio": tt.studio}}
		x := (avSiteScan{snapshot: models.AVSnapshot{Site: hit.Source, Fields: map[string]string{}}, hits: []avScrapeCandidate{hit}}).match(p, code)
		reason := avReviewReason([]avScrapeCandidate{old, hit})
		if tt.want == "" {
			if x.Result != "成功" || reason != "" || x.Fields["studio"] != tt.studio {
				t.Errorf("同号误判 %+v %s", x, reason)
			}
		} else if x.Result != "发行信息冲突" || reason != x.Result || !strings.Contains(x.Fields["conflict"], tt.want) || x.Fields["choices"] == "" {
			t.Errorf("冲突明细异常 %+v", x)
		}
	}
}

func TestAVStudioWeakEvidence(t *testing.T) {
	for _, tc := range []struct{ a, b, title string }{
		{"ABC-001", "123ABC-001", "相同标题"},
		{"ABC-001", "ABC-001", "ABC-001"},
		{"FC2-123456", "FC2-123456", "相同标题"},
	} {
		a := map[string]string{"code": tc.a, "title": tc.title, "studio": "甲"}
		b := map[string]string{"code": tc.b, "title": tc.title, "studio": "乙"}
		if detail := avReleaseDifference(a, b); !strings.Contains(detail, "甲 / 乙") {
			t.Errorf("证据不足却合并 %+v", tc)
		}
	}
}

func TestAVDateConflictKeepsPrivateMedia(t *testing.T) {
	const link = "https://img.invalid/poster.jpg?token=private"
	p := models.AVProfile{Code: "ABC-123", AVContent: models.AVContent{Fields: map[string]string{"release_date": "2025-01-01"}}}
	x := (avSiteScan{snapshot: models.AVSnapshot{Site: "javdb", Fields: map[string]string{}}, hits: []avScrapeCandidate{
		{Code: p.Code, Title: "站点标题", ReleaseDate: "2025-02-02", PosterURL: link, ThumbURL: link, Raw: map[string]any{"extrafanart": link}},
	}}).match(p, p.Code)
	if x.Result != "发行信息冲突" || x.Fields["poster_url"] != "" || !strings.Contains(x.Fields["choice_media"], "private") {
		t.Fatalf("待核对图片应留在候选中 %+v", x)
	}
	p.History = []models.AVSnapshot{x}
	if view := fmt.Sprint(AVMediaView(p)); strings.Contains(view, "private") || !strings.Contains(view, "站点标题") {
		t.Fatal("候选泄露链接或丢失文字", view)
	}
}

func TestAVDateChoicesLegacyAndMultiple(t *testing.T) {
	svc := NewScraperService(nil, "", "", t.TempDir(), "", 0)
	x := models.AVSnapshot{JobID: 9, Site: "javdb", Result: "发行信息冲突", Fields: map[string]string{
		"conflict": "发行日期不一致（2024-01-01 / 2024-02-02）",
		"choices":  `[{"title":"候选甲","release_date":"2024-01-01"},{"title":"候选乙","release_date":"2024-02-02"}]`,
	}}
	p := models.AVProfile{History: []models.AVSnapshot{x}}
	options := svc.AVDateChoices(p, 9)
	if len(options) != 2 || options[1].Date != "2024-02-02" || options[1].PosterKey != "" {
		t.Fatal("旧快照仍可选择日期", options)
	}
	x.Fields["choice_media"] = `[{},{"thumb_url":"https://img.invalid/b.jpg?token=private"}]`
	options = svc.AVDateChoices(p, 9)
	if options[0].PosterKey != "" || options[1].PosterKey == "" || options[1].Index != 1 {
		t.Fatal("候选图片错位", options)
	}
	x.Fields["conflict"] = "片商不一致（甲 / 乙）"
	if len(svc.AVDateChoices(p, 9)) != 0 {
		t.Fatal("不可用日期选择绕过其他冲突")
	}
}
