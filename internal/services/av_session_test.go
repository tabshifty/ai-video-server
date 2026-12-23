package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"video-server/internal/models"
)

func TestAVRetiredSource(t *testing.T) {
	s := NewScraperService(nil, "", "", "", "", time.Second)
	ctx := context.Background()
	s.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{EnabledSites: []string{"DMM", "javdb"}}}
	cfg := s.loadAVScraperSiteConfig(ctx)
	if strings.Join(cfg.EnabledSites, ",") != "javdb" {
		t.Error("旧配置仍启用已移除站点")
	}
	if _, err := s.resolveAVSearchPlan(ctx, "ABC-123", AVPreviewOptions{SiteSource: "dmm"}); err == nil {
		t.Error("仍可指定旧站点")
	}
	if s.buildAVDetailURLBySource("dmm", "abc123") != "" {
		t.Error("仍生成旧站点地址")
	}
	if _, _, err := s.fetchAVCandidateBySourceAndDetailURLWithTrace(ctx, "", "https://www.dmm.co.jp/detail/1"); err == nil {
		t.Fatal("仍能使用旧详情链接")
	}
	legacy := AVScraperSiteConfig{EnabledSites: []string{"dmm", "javbus"}, CategorySiteOrder: map[string][]string{"japanese": {"dmm", "javbus"}}, Network: models.AVNetwork{Sites: map[string]models.AVSitePolicy{"dmm": {}, "javbus": {Rate: 0.5}}}}
	FilterAVSites(&legacy)
	if len(legacy.EnabledSites) != 1 || len(legacy.Network.Sites) != 1 || len(legacy.CategorySiteOrder["japanese"]) != 1 || ValidateAVNetwork(legacy.Network) != nil || legacy.Network.Sites["javbus"].Rate != 0.5 {
		t.Fatal("旧配置清理或小数限速异常")
	}
}

func TestAVSessionPageTypes(t *testing.T) {
	for _, tc := range []struct{ page, want string }{
		{"<title>Age Verification JavBus</title>", "需要年龄验证"},
		{"<title>Just a moment...</title><script src='/cdn-cgi/challenge-platform/x'></script>", "需要人机验证"},
		{"<title>このページはお住まいの地域からご利用になれません</title>", "地区限制"},
	} {
		if got := avSiteFailure(validateAVPage(tc.page)); got != tc.want {
			t.Errorf("得到 %s，期望 %s", got, tc.want)
		}
	}
}

type avSessionTestStore struct {
	fakeAVConfigStore
	values map[string]string
}

func (st *avSessionTestStore) GetAVSession(_ context.Context, site string) (string, error) {
	return st.values[site], nil
}

func (st *avSessionTestStore) SetAVSession(_ context.Context, site, value string) error {
	st.values[site] = value
	return nil
}

type avSessionTransport func(*http.Request) (*http.Response, error)

func (f avSessionTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func sessionTestService(t *testing.T, store *avSessionTestStore) *ScraperService {
	t.Helper()
	s := NewScraperService(nil, "", "", "", "", time.Second)
	s.avConfigStore = store
	cipher, err := NewPasswordVaultCipher("test-session")
	if err != nil {
		t.Fatal(err)
	}
	s.ConfigureAVSessionCipher(cipher)
	return s
}

func TestAVSessionIsolation(t *testing.T) {
	st := &avSessionTestStore{values: map[string]string{}}
	s := sessionTestService(t, st)
	ctx := avSiteContext(context.Background(), "javdb")
	s.avJavDBCookie = "sid=env"
	for _, raw := range []string{"", "secret", "sid=ok\r\nHeader: secret", "sid=ok; Path=/", "Cookie: sid=ok", strings.Repeat("a", 16385) + "=1"} {
		if s.SaveAVSession(ctx, "javdb", raw, false) == nil {
			t.Error("错误接受无效会话")
		}
	}
	if s.SaveAVSession(ctx, "jav321", "sid=test", false) == nil {
		t.Fatal("不应支持其他站点")
	}
	const cookie = "sid=private==; locale=zh"
	if err := s.SaveAVSession(ctx, "javdb", cookie, false); err != nil {
		t.Fatal(err)
	}
	status, err := s.AVSessionStatus(ctx, "javdb")
	data, _ := json.Marshal(status)
	if err != nil || status.Source != "saved" || !status.HasEnv || strings.Contains(string(data), "private") || strings.Contains(st.values["javdb"], "private") {
		t.Fatal("会话保存或脱敏错误")
	}
	st.values["javbus"] = st.values["javdb"]
	if _, err := s.loadAVSession(ctx, "javbus"); !errors.Is(err, errAVSession) {
		t.Fatal("跨站密文复用")
	}
	var hits int
	s.avHTTPClient.Transport = avSessionTransport(func(r *http.Request) (*http.Response, error) {
		hits++
		resp := &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("<main>站点</main>"))}
		if r.URL.Path == "/search" {
			if r.Header.Get("Cookie") != cookie {
				t.Error("会话缺失")
			}
			resp.StatusCode = 302
			resp.Header.Set("Location", "https://other.javdb.com/private")
		} else if r.Header.Get("Cookie") != "" {
			t.Error("不应转发会话")
		}
		return resp, nil
	})
	for _, link := range []string{"https://javdb.com/search", "http://javdb.com/private", "https://javdb.com:8080/private", "https://www.javbus.com/private", "https://javdb.com.invalid/private"} {
		if _, err := s.fetchAVHTML(ctx, link); err != nil {
			t.Fatal(err)
		}
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://javdb.com/poster.jpg", nil)
	resp, err := s.avHTTPClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if hits != 7 {
		t.Fatal("未覆盖重定向")
	}
	if err := s.SaveAVSession(ctx, "javdb", "", true); err != nil {
		t.Fatal(err)
	}
	v, err := s.loadAVSession(ctx, "javdb")
	if err != nil || v.cookie != "sid=env" || v.status.Source != "env" {
		t.Error("应恢复环境配置")
	}
}

func TestAVSessionChecksAndRefresh(t *testing.T) {
	st := &avSessionTestStore{values: map[string]string{}}
	s := sessionTestService(t, st)
	other := sessionTestService(t, st)
	ctx := avSiteContext(context.Background(), "javdb")
	requests := 0
	s.avHTTPClient.Transport = avSessionTransport(func(r *http.Request) (*http.Response, error) {
		requests++
		body := `<nav class="auth-page"><form class="auth-view"><input type="password"></form></nav>`
		switch r.URL.Host {
		case "javdb.com":
			if r.Header.Get("Cookie") == "sid=updated" {
				body = `<a class="box" href="/v/right"><div class="video-title"><strong>ABC-001</strong></div></a>`
				if r.URL.Path == "/v/right" {
					body = `<a href="/logout">退出</a><a class="copy-to-clipboard" data-clipboard-text="ABC-001"></a><h2 class="title is-4"><strong class="current-title">影片甲</strong></h2>`
				}
			}
		case "www.javbus.com":
			body = "<title>Age Verification JavBus</title>"
			if r.Header.Get("Cookie") == "sid=verified" {
				body = testBusDetail("ABC-001")
			}
		default:
			t.Fatal("意外站点")
		}
		return &http.Response{Request: r, StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	check := func(site, want string) {
		t.Helper()
		result, err := s.VerifyAVSession(ctx, site, "ABC-001")
		if site == "javbus" && want == "详情可读取" && result.Session != "已携带 JavBus 会话读取详情" {
			t.Fatal("未显示会话检测结果")
		}
		if site == "javdb" && want == "详情可读取" && result.Session != "检测到已登录" {
			t.Fatal("未识别官方退出操作")
		}
		if err != nil || result.Message != want {
			t.Fatalf("%s 检测结果 %s，期望 %s，错误 %v", site, result.Message, want, err)
		}
	}
	check("javdb", "需要登录")
	if _, err := s.fetchAVHTML(ctx, "https://javdb.com/search"); !errors.Is(err, errAVLoginRequired) || requests != 1 {
		t.Fatal("未暂停重复请求")
	}
	check("javbus", "需要年龄验证")
	if err := other.SaveAVSession(ctx, "javdb", "sid=updated", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.fetchAVHTML(ctx, "https://javdb.com/search"); err != nil {
		t.Fatal("未及时恢复", err)
	}
	if err := s.SaveAVSession(ctx, "javbus", "sid=verified", false); err != nil {
		t.Fatal(err)
	}
	check("javdb", "详情可读取")
	check("javbus", "详情可读取")
	check("javdb", "详情可读取")
	if requests != 8 {
		t.Fatalf("检测未走真实详情流程，请求数 %d", requests)
	}
}

func TestAVSessionPublicAndExpired(t *testing.T) {
	probe := &avSessionProbe{}
	if inspectAVPage(`<main>公共资料</main><script>var path='/logout'</script><a href="/login">登录</a>`, probe) != nil || probe.loggedIn {
		t.Fatal("公开详情误报已登录")
	}
	st := &avSessionTestStore{values: map[string]string{}}
	s := sessionTestService(t, st)
	ctx := context.Background()
	if err := s.SaveAVSession(ctx, "javdb", "sid=expired", false); err != nil {
		t.Fatal(err)
	}
	s.avHTTPClient.Transport = avSessionTransport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{Request: req, StatusCode: 401, Body: http.NoBody}, nil
	})
	out, err := s.VerifyAVSession(ctx, "javdb", "ABC-001")
	if err != nil || out.Message != "需要登录" || !strings.Contains(out.Session, "失效") {
		t.Fatal(out, err)
	}
	if _, err := s.VerifyAVSession(ctx, "javdb", "ABC-001 XYZ-002"); err == nil {
		t.Fatal("检测应拒绝多番号")
	}
}
