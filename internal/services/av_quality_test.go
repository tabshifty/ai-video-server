package services

import (
	"context"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"video-server/internal/models"
)

const testAVPromotion = "🔥 官方App: app.javdb000.invalid / app.javdb001.invalid"

func TestAVQualityOverview(t *testing.T) {
	for _, ad := range []string{testAVPromotion, "官方 APP：app.example.invalid", "JavDB 是一个影片资料库，免费在线观看", "请登录后查看", "暫無簡介"} {
		if got, _ := extractJavDBOverview(`<meta name="description" content="` + ad + `">`); got != "" {
			t.Errorf("错误采用网页说明 %q", got)
		}
	}
	if isLikelyGenericOverview("她在 JavDB 看见了久别的同学，决定动身去见她。") {
		t.Error("正常剧情被误拦")
	}
}

func TestAVQualityReaggregate(t *testing.T) {
	const still = "https://img.invalid/1.jpg"
	c := avScrapeCandidate{Overview: testAVPromotion, PosterURL: "https://img.invalid/now_printing.jpg", Raw: map[string]any{"extrafanart": []string{still, "https://img.invalid/no-image.png"}}}
	if f := avFields(c); f["overview"] != "" || f["poster_url"] != "" || f["extrafanart"] != still {
		t.Errorf("无效资料进入快照 %v", f)
	}
	for _, code := range []string{"ABC-123", "DEF-234", "XYZ-345"} {
		p := models.AVProfile{Code: code, AVContent: models.AVContent{
			Fields:  map[string]string{"overview": testAVPromotion},
			Orders:  map[string][]string{"overview": {"javdb", "jav321"}, "poster_url": {"javdb", "jav321"}},
			Sources: map[string]string{"overview": "javdb"},
		}, History: []models.AVSnapshot{
			{Site: "javdb", Result: "成功", Fields: map[string]string{"overview": testAVPromotion, "poster_url": c.PosterURL}},
			{Site: "jav321", Result: "成功", Fields: map[string]string{"overview": "实际剧情简介", "poster_url": still}},
		}}
		AggregateAV(&p)
		if p.Fields["overview"] != "实际剧情简介" || p.Sources["overview"] != "jav321" || p.Fields["poster_url"] != still || p.History[0].Fields["overview"] != testAVPromotion {
			t.Errorf("来源回退失败或改变原始快照 %v", p)
		}
		p.History = p.History[:1]
		AggregateAV(&p)
		if p.Fields["overview"] != "实际剧情简介" {
			t.Error("无来源时已有值丢失")
		}
		p.Fields["overview"] = testAVPromotion
		p.Locks = map[string]bool{"overview": true}
		AggregateAV(&p)
		if p.Fields["overview"] != testAVPromotion {
			t.Error("改动了锁定字段")
		}
		p.Locks = nil
		AggregateAV(&p)
		if p.Fields["overview"] != "" || p.Sources["overview"] != "" {
			t.Error("无来源仍保留无效站点值")
		}
	}
}

func TestAVQualityPages(t *testing.T) {
	const login = `<form class="auth-view form"><input type="password"></form>`
	for _, tc := range []struct{ page, want string }{
		{login, "需要登录"},
		{`<nav class="panel form-panel auth-page"><div class="auth-panel is-page"><form class="auth-view" action="/auth/signin"><input type="password"></form></div></nav>`, "需要登录"},
		{`window.openAuthModal ? window.openAuthModal('signin') : window.location.href="/login";`, "需要登录"},
		{`<title>Age Verification JavBus - JavBus</title>`, "需要年龄验证"},
		{`<title>このページはお住まいの地域からご利用になれません。 - FANZA</title>`, "地区限制"},
		{`<script>window.openAuthModal ? window.openAuthModal('signin') : window.location.href="/login";</script>`, "需要登录"},
		{`<nav><a onclick="window.openAuthModal ? window.openAuthModal('signin') : window.location.href='/login';">登录</a></nav><div>正常详情</div>`, ""},
		{`<div class="modal">` + login + `</div><div>正常详情</div>`, ""},
		{`<nav><a href="/login">登入</a></nav><a href="/v/abc">ABC-123</a>`, ""},
		{`<html><body><div id="app"></div><script src="/main.js"></script></body></html>`, "页面为空"},
		{"", "页面为空"},
		{`<title>Just a moment...</title><script src="/cdn-cgi/challenge-platform/x"></script>`, "需要人机验证"},
		{`<body><h1>无符合条件的结果</h1></body>`, ""},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(tc.page)) }))
		s := NewScraperService(nil, "", "", "", "", time.Second)
		_, err := s.fetchAVHTML(context.Background(), server.URL)
		server.Close()
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: %v，期望 %s", tc.page, err, tc.want)
		}
	}
}

func TestAVQualityImage(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, "http://cdn.invalid/now_printing.jpg", 302)
		case "/html":
			w.Write([]byte("<html>login</html>"))
		case "/broken":
			w.Write([]byte{0xff, 0xd8, 0xff})
		default:
			jpeg.Encode(w, image.NewRGBA(image.Rect(0, 0, 24, 18)), nil)
		}
	}))
	defer proxy.Close()
	s := NewScraperService(nil, "", "", "", "", time.Second)
	s.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{Network: models.AVNetwork{Enabled: true, Proxy: proxy.URL}}}
	ctx := avSiteContext(context.Background(), "jav321")
	output := filepath.Join(t.TempDir(), "existing.jpg")
	if err := os.WriteFile(output, []byte("原海报"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/html", "/broken", "/start", "/no_image.jpg"} {
		link := "http://img.invalid" + path
		if _, err := s.fetchAVImage(ctx, "jav321", link); err == nil {
			t.Errorf("共享图片误收 %s", link)
		}
		if err := s.downloadPosterToPath(ctx, link, output); err == nil {
			t.Errorf("上传海报误收 %s", link)
		}
	}
	if got, err := os.ReadFile(output); err != nil || string(got) != "原海报" {
		t.Error("原海报意外改写")
	}
}

func TestAVQualityTitleFallbackAndActorLabels(t *testing.T) {
	for _, overview := range []string{"", "JavDB 成人影片資料庫", "JavBus - AV磁力連結分享站", "The best JAV database", "立即注册，免费观看高清视频", "No description available"} {
		c := avScrapeCandidate{Title: "原始片名", Overview: overview, Actors: []string{"有碼", "演员甲", "无码", "【無修正】", "Uncensored", "有碼影片", "有码", "無碼", "中文字幕"}}
		f := avFields(c)
		if f["actors"] != "演员甲" || f["overview"] != "" {
			t.Errorf("站点字段清洗失败 %v", f)
		}
		p := models.AVProfile{History: []models.AVSnapshot{{Site: "javdb", Result: "成功", Fields: map[string]string{"title": c.Title, "overview": overview, "actors": avValues(c.Actors), "tags": "无码"}}}}
		AggregateAV(&p)
		if p.Fields["overview"] != c.Title || p.Fields["actors"] != "演员甲" || p.Fields["tags"] != "无码" {
			t.Errorf("聚合失败 %v", p.Fields)
		}
		p.Fields["title"], p.Sources["title"] = "修订片名", "手动"
		AggregateAV(&p)
		if p.Fields["overview"] != "修订片名" {
			t.Error("简介未跟随标题")
		}
		p.History = append(p.History, models.AVSnapshot{Site: "jav321", Result: "成功", Fields: map[string]string{"overview": "后来补抓到的真实剧情"}})
		AggregateAV(&p)
		if p.Fields["overview"] != "后来补抓到的真实剧情" {
			t.Error("真实简介未覆盖标题")
		}
	}
}

func TestAVQualityFallbackTranslationAndRecovery(t *testing.T) {
	s := ScraperService{textTranslator: &fakeContentTranslator{result: TranslationResult{Title: "翻译片名"}}}
	got := s.localizeAVFields(context.Background(), "Original title", "")
	if got.descriptionZH != "翻译片名" || got.descriptionOriginal != "Original title" {
		t.Fatalf("未复用片名译文 %+v", got)
	}
	p := models.AVProfile{Code: "FC2-PPV-1234567", AVContent: models.AVContent{
		Fields:  map[string]string{"title": "原始片名", "cover": "封面", "release_date": "2026-01-01", "studio": "制作方", "runtime": "60", "tags": "标签", "actors": "有码、无码"},
		Sources: map[string]string{},
	}}
	finalizeAVFields(&p)
	if !fc2NeedsSite(p, "fc2") || p.Fields["actors"] != "" {
		t.Fatalf("兜底后仍应可补抓 %+v", p)
	}
	p.Fields["overview"], p.Sources["overview"] = "手填", "手动"
	p.Fields["actors"], p.Locks = "有碼", map[string]bool{"actors": true}
	AggregateAV(&p)
	if fc2NeedsSite(p, "fc2") || p.Fields["overview"] != "手填" || p.Fields["actors"] != "有碼" {
		t.Fatal("手填或锁定内容未受保护")
	}
}
