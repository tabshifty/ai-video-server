package services

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDMMNumberForms(t *testing.T) {
	for input, expected := range map[string]string{
		"ABC-001":     "abc00001 abc001",
		"abc00001":    "abc00001 abc001",
		"13DSVR-1968": "13dsvr01968 13dsvr1968",
		"ABC-12345":   "abc12345",
		"ABC-12 / 34": "",
	} {
		got := []string{}
		for _, address := range dmmSearchURLs("https://example.invalid", input) {
			got = append(got, strings.TrimSuffix(strings.TrimPrefix(address, "https://example.invalid/search/=/searchstr="), "/sort=ranking/"))
		}
		if strings.Join(got, " ") != expected {
			t.Errorf("%s: %v want %s", input, got, expected)
		}
	}
}

func TestDMMSearchEvidenceAndOrder(t *testing.T) {
	page := `<a href="/mono/dvd/=/cid=abc001/">文案</a>
<a href="/rental/=/cid=abc0011/">ABC-001</a>
<a href="/digital/=/cid=abc00001a/">条目</a>
<a href="https://evil.invalid/digital/=/cid=abc001/">ABC-001</a>
<a href="https://tv.dmm.co.jp/detail/?content=abc00001">条目</a>
<a href="/mono/dvd/=/cid=abc001/?tracking=1">重复</a>
<a href="/mono/dvd/=/cid=zabc001/">ABC-001</a>
<a href="/mono/dvd/=/cid=abc0010/">ABC-001</a>
<a href="/mono/dvd/=/cid=abc001/?other=2">重复</a>
<script>{"detailUrl":"https://video.dmm.co.jp/av/content/?id=abc00001\u0026ref=2"}</script>
<script>{\"detailUrl\":\"/rental/=/cid=118abc001/\"}</script>`
	h := dmmParseSearchCandidates(page, "ABC-001", "https://www.dmm.co.jp")
	var got []string
	for _, v := range h {
		got = append(got, v.Category+":"+extractDMMContentID(v.URL))
	}
	if strings.Join(got, " ") != "digital:abc00001 digital:abc00001a fanza_tv:abc00001 mono:abc001 rental:118abc001" {
		t.Fatalf("候选选择或去重错误 %v", got)
	}
}

func TestDMMDetailEvidence(t *testing.T) {
	for _, tc := range []struct{ url, body, title, code, studio, release, runtime, rating, plot string }{
		{"https://www.dmm.co.jp/mono/dvd/=/cid=118abc001/", `<h1>实体版</h1><dl><dt>メーカー：</dt><dd><a>片商</a></dd><dt>発売日</dt><dd>2025/04/12</dd><dt>収録時間</dt><dd>121分</dd></dl><p class="mg-b20">实体版的介绍。</p>`, "实体版", "ABC-001", "片商", "2025-04-12", "121", "", "实体版的介绍。"},
		{"https://www.dmm.co.jp/rental/=/cid=abc001/", `<h1>租赁版</h1><table><tr><td>メーカー</td><td>厂商</td></tr><tr><td>貸出開始日</td><td>2024/02/29</td></tr><tr><td>収録時間</td><td>89分</td></tr></table><div class="clear"><p>这是剧情介绍。</p></div>`, "租赁版", "ABC-001", "厂商", "2024-02-29", "89", "", "这是剧情介绍。"},
		{"https://video.dmm.co.jp/content/?id=abc00001", `{"data":{"ppvContent":{"id":"abc00001","title":"数字版","maker":{"name":"数字片商"},"deliveryStartDate":"2025-04-15T15:00:00Z","duration":3660,"description":"内容简介。","packageImage":{"mediumUrl":"https://img.invalid/poster.jpg"},"sampleImages":[{"imageUrl":"https://img.invalid/abc00001-1.jpg"}]},"reviewSummary":{"average":4.5}}}`, "数字版", "ABC-001", "数字片商", "2025-04-16", "61", "4.5/5", "内容简介。"},
		{"https://tv.dmm.co.jp/detail/?content=abc00001", `{"data":{"fanzaTvPlus":{"content":{"id":"abc00001","title":"FANZA","maker":{"name":"TV"},"description":"<p>影片简介。</p>","playInfo":{"duration":1800},"reviewSummary":{"averagePoint":4}}}}}`, "FANZA", "ABC-001", "TV", "", "30", "4/5", "影片简介。"},
		{"https://tv.dmm.com/vod/?seasonId=123", `{"data":{"video":{"id":"123","titleName":"电视","staffs":[{"staffName":"制片","roleName":"制作"}],"description":"电视剧情。"}}}`, "电视", "", "制片", "", "", "", "电视剧情。"},
		{"https://www.dmm.co.jp/mono/=/cid=abc001/", `<h1>错误影片</h1><table><tr><td>品番</td><td>ABC-002</td></tr></table>`, "", "", "", "", "", "", ""},
		{"https://www.dmm.co.jp/other/=/cid=abc001/", `<h1>未知分类</h1>`, "", "", "", "", "", "", ""},
		{"https://video.dmm.co.jp/content/?id=abc00001", `{"data":{"ppvContent":{"id":"abc00002","title":"错号"}}}`, "", "", "", "", "", "", ""},
		{"https://tv.dmm.co.jp/detail/?content=abc00001", `{"data":{"fanzaTvPlus":{"content":{"id":"abc00002","title":"错号"}}}}`, "", "", "", "", "", "", ""},
	} {
		t.Run(tc.url, func(t *testing.T) {
			svc := NewScraperService(nil, "", "", "", "", time.Second)
			svc.avHTTPClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.Context().Value(avSiteKey{}) != "dmm" {
					t.Error("请求未使用 DMM 专用策略")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.body)), Header: http.Header{}}, nil
			})
			c, err := newDMMAVCrawler(svc).FetchByDetailURL(context.Background(), nil, tc.url)
			if tc.title == "" {
				if !errors.Is(err, errAVParse) {
					t.Errorf("返回错误资料 %+v %v", c, err)
				}
				return
			}
			date := c.ReleaseDate
			if tc.title == "数字版" || tc.title == "租赁版" {
				date = avValues(c.Raw["distribution_date"])
				if c.ReleaseDate != "" {
					t.Error("非发行日错误参与冲突判定")
				}
			}
			if err != nil || c.Title != tc.title || c.Code != tc.code || date != tc.release || c.Overview != tc.plot || avValues(c.Raw["studio"]) != tc.studio || avValues(c.Raw["runtime"]) != tc.runtime || avValues(c.Raw["rating"]) != tc.rating {
				t.Errorf("解析错误 %+v %v", c, err)
			}
			if tc.title == "数字版" && (c.ThumbURL != c.PosterURL || avValues(c.Raw["extrafanart"]) != "https://img.invalid/abc00001jp-1.jpg") {
				t.Errorf("数字版图片错误 %+v", c)
			}
		})
	}
}

func TestDMMRejectsRedirectToUnrelatedTitle(t *testing.T) {
	svc := NewScraperService(nil, "", "", "", "", time.Second)
	svc.avHTTPClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "abc001") {
			return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{"/mono/=/cid=xyz002/"}}, Body: http.NoBody}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`<h1>其他发行</h1><dl><dt>メーカー：</dt><dd>片商</dd></dl>`)), Header: http.Header{}, Request: r}, nil
	})
	_, err := newDMMAVCrawler(svc).FetchByDetailURL(context.Background(), nil, "https://www.dmm.co.jp/mono/=/cid=abc001/")
	if !errors.Is(err, errAVParse) {
		t.Fatalf("重定向后跨发行，未能拒绝 %v", err)
	}
}
func TestDMMVerifyCIDAndSuffix(t *testing.T) {
	for _, tc := range []struct{ id, category, want string }{
		{"1sods098", dmmCategoryMono, "SODS-098"},
		{"118abf007r", dmmCategoryRental, "ABF-007"},
		{"1fns264tk1", dmmCategoryMono, "FNS-264"},
		{"13dsvr01968", dmmCategoryDigital, "13DSVR-1968"},
		{"sora00652a", dmmCategoryDigital, "SORA-652"},
		{"abc00001xyz", dmmCategoryDigital, ""},
	} {
		if got := dmmDetailCode(tc.id, tc.category, ""); got != tc.want {
			t.Errorf("%s=%q want %q", tc.id, got, tc.want)
		}
	}
}
