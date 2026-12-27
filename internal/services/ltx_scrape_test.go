package services

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"video-server/internal/models"
)

func ltxScrapeFixture(t *testing.T, sites ...string) (*ltxDriveRun, *ScraperService, models.AVJob) {
	t.Helper()
	run := setupLTXDrive(t, "ed2k", false)
	run.submit(t)
	run.check(t, run.svc.handleLTXWork(run.ctx, run.r, run.drive, run.claim(t)))
	t.Setenv("JAVSTASH_API_KEY", "mock")
	run.check(t, run.r.UpsertAVScraperConfig(run.ctx, models.AVScraperSiteConfig{EnabledSites: sites}))
	s := NewScraperService(run.r, "", "", t.TempDir(), "", time.Second)
	job, err := run.r.ClaimAV(run.ctx)
	run.check(t, err)
	return run, s, job
}

func TestLTXScrapeFillMissingFields(t *testing.T) {
	run, s, j := ltxScrapeFixture(t, "jav321", "javdb", "javstash")
	ctx, r := run.ctx, run.r
	stash := &fakeAVCrawlerForExecution{name: "javstash", searchResult: []avScrapeCandidate{{
		Code: "ABC-001", Title: "春の旅", Overview: "暂无简介", Actors: []string{"未知"}, ReleaseDate: "2025-01-01",
		PosterURL: "https://img.invalid/broken.jpg",
	}}}
	db := &fakeAVCrawlerForExecution{name: "javdb", searchResult: []avScrapeCandidate{{
		Code: "ABC-001", Title: "不应覆盖更短的原始片名", Actors: []string{"演员甲"},
		PosterURL: "https://img.invalid/jacket.jpg",
	}}}
	last := &fakeAVCrawlerForExecution{name: "jav321", searchResult: []avScrapeCandidate{{
		Code: "ABC-001", Title: "另一标题", Actors: []string{"演员乙"}, Overview: "二人の旅です",
		PosterURL: "https://img.invalid/unused.jpg",
	}}}
	s.avProvider = &fakeAVCrawlerProviderForExecution{crawlers: []avCrawler{last, db, stash}}
	var images []string
	wide := testJPEGLandscapeBytes(t)
	s.avHTTPClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		site := req.Context().Value(avSiteKey{}).(string)
		images = append(images, site+req.URL.Path)
		body := wide
		if req.URL.Path == "/broken.jpg" {
			body = []byte("<html></html>")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
	state, note := s.processAV(ctx, r, j)
	run.check(t, r.FinishAV(ctx, j, state, note))
	p, err := r.AVProfile(ctx, j.Video)
	run.check(t, err)
	if !strings.Contains(state, "成功") || len(p.History) != 3 || !slices.Equal(images, []string{"javstash/broken.jpg", "javdb/jacket.jpg"}) {
		t.Fatal(state, note, images)
	}
	if !(strings.Index(note, "javstash") < strings.Index(note, "javdb") && strings.Index(note, "javdb") < strings.Index(note, "jav321")) {
		t.Fatal("未按优先级补刮", note)
	}
	if p.Fields["title"] != "春の旅" || p.Sources["title"] != "javstash" || p.Fields["actors"] != "演员甲" || p.Sources["actors"] != "javdb" ||
		p.Fields["overview"] != "二人の旅です" || p.Sources["overview"] != "jav321" || p.Sources["poster_url"] != "javdb" || p.Fields["poster_url"] != db.searchResult[0].PosterURL {
		t.Fatal(p.Fields, p.Sources)
	}
	if len(p.Artwork) != 2 || p.Artwork[0].Kind != "cover" || p.Artwork[1].Kind != "poster" || p.Artwork[1].OriginalID != p.Artwork[0].ID.String() {
		t.Fatal("缺少配套横竖图", p.Artwork)
	}
	for i, art := range p.Artwork {
		size := decodeJPEGFile(t, s.AVImagePath(art.ID)).Bounds().Size()
		if size.X != []int{360, 171}[i] || size.Y != 240 || art.Site != "javdb" || !r.AVImageAllowed(ctx, j.Video, art.ID) {
			t.Fatal(art, size)
		}
	}
	s.textTranslator = &fakeContentTranslator{result: TranslationResult{Title: "春天的旅行", Description: "双人游"}}
	run.check(t, s.translateLTX(ctx, r))
	translated, err := r.AVProfile(ctx, j.Video)
	run.check(t, err)
	if translated.Fields["overview"] != "双人游" || translated.Adopted["overview"].Source != "二人の旅です" || translated.Sources["overview"] != "jav321" {
		t.Fatal(translated.Fields, translated.Adopted)
	}
	// 旧任务只缓存了横图。补刮保留主图，直接从本地横图补齐正面，再次执行不重复落盘。
	translated.Artwork = translated.Artwork[:1]
	translated.Fields["cover"] = translated.Artwork[0].ID.String()
	run.check(t, r.SaveAV(ctx, translated))
	run.check(t, os.Remove(s.AVImagePath(p.Artwork[1].ID)))
	for i := 0; i < 2; i++ {
		// 首次补刮主站离线，已落盘的横图仍能独立生成正面。
		stash.searchErr = nil
		if i == 0 {
			stash.searchErr = errStashRateLimit
		}
		run.check(t, r.LTXAction(ctx, 1, run.owner, models.LTXAction{Action: "scrape", Revision: run.entry(t).Revision}, RecognizeAVCode))
		retry, err := r.ClaimAV(ctx)
		run.check(t, err)
		state, note = s.processAV(ctx, r, retry)
		run.check(t, r.FinishAV(ctx, retry, state, note))
		again, err := r.AVProfile(ctx, j.Video)
		run.check(t, err)
		if !strings.Contains(state, "成功") || db.searchCalls != 1 || last.searchCalls != 1 || len(images) != 2 || len(again.Artwork) != 2 || again.Fields["cover"] != translated.Fields["cover"] || again.Artwork[1].OriginalID != again.Fields["cover"] ||
			again.Fields["overview"] != "双人游" || again.Fields["title"] != "春天的旅行" {
			t.Fatal(state, note, images, again.AVContent)
		}
	}
}

func TestLTXScrapeFallback(t *testing.T) {
	for _, tc := range []struct {
		name, key string
		enabled   []string
		stashErr  error
	}{
		{"主站无匹配", "mock", []string{"javstash", "javdb", "jav321"}, nil},
		{"主站限流", "mock", []string{"javstash", "javdb", "jav321"}, errStashRateLimit},
		{"缺少密钥", "", []string{"javstash", "javdb", "jav321"}, nil},
		{"跳过停用站点", "mock", []string{"javdb", "jav321"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run, s, j := ltxScrapeFixture(t, tc.enabled...)
			ctx, r := run.ctx, run.r
			t.Setenv("JAVSTASH_API_KEY", tc.key)
			stash := &fakeAVCrawlerForExecution{name: "javstash", searchErr: tc.stashErr}
			db := &fakeAVCrawlerForExecution{name: "javdb", searchResult: []avScrapeCandidate{{
				Code: "ABC-001", Title: "春の旅", Actors: []string{"演员甲"}, Overview: "一段旅程的故事", PosterURL: "https://img.invalid/p.jpg",
			}}}
			last := &fakeAVCrawlerForExecution{name: "jav321"}
			s.avProvider = &fakeAVCrawlerProviderForExecution{crawlers: []avCrawler{stash, db, last}}
			img := testJPEGPortraitBytes(t)
			s.avHTTPClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(img))}, nil
			})
			state, note := s.processAV(ctx, r, j)
			if !strings.Contains(state, "成功") || last.searchCalls != 0 || !slices.Equal(db.searchQueries, []string{"ABC-001"}) || (stash.searchCalls > 0) != (tc.key != "" && slices.Contains(tc.enabled, "javstash")) {
				t.Fatal(state, note, stash.searchCalls, db.searchQueries, last.searchCalls)
			}
			run.check(t, r.FinishAV(ctx, j, state, note))
			s.textTranslator = &fakeContentTranslator{result: TranslationResult{Title: "春天的旅行"}}
			run.check(t, s.translateLTX(ctx, r))
			p, err := r.AVProfile(ctx, j.Video)
			run.check(t, err)
			AggregateAV(&p)
			if p.Fields["title"] != "春天的旅行" || p.Sources["title"] != "javdb" || len(p.Artwork) != 1 || p.Artwork[0].Kind != "poster" || p.Fields["cover"] != p.Artwork[0].ID.String() {
				t.Fatal(p.AVContent)
			}
		})
	}
}

func TestLTXScrapeConcurrentEdit(t *testing.T) {
	run, s, j := ltxScrapeFixture(t, "javstash")
	ctx, r := run.ctx, run.r
	stash := &fakeAVCrawlerForExecution{name: "javstash", searchResult: []avScrapeCandidate{{
		Code: "ABC-001", Title: "站点标题", PosterURL: "https://img.invalid/jacket.jpg",
	}}}
	s.avProvider = &fakeAVCrawlerProviderForExecution{crawlers: []avCrawler{stash}}
	img := testJPEGLandscapeBytes(t)
	s.avHTTPClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		p, err := r.AVProfile(ctx, j.Video)
		run.check(t, err)
		p.Fields = map[string]string{"title": "人工编辑"}
		run.check(t, r.SaveAV(ctx, p))
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(img))}, nil
	})
	state, note := s.processAV(ctx, r, j)
	p, err := r.AVProfile(ctx, j.Video)
	run.check(t, err)
	files, err := os.ReadDir(filepath.Join(s.storageRoot, "av-artwork"))
	run.check(t, err)
	if state != "失败" || p.Fields["title"] != "人工编辑" || len(files) != 0 {
		t.Fatal(state, note, p.Fields, files)
	}
}

func TestLTXScrapeMissingTitle(t *testing.T) {
	run, s, job := ltxScrapeFixture(t, "javstash", "javdb", "jav321")
	ctx, r := run.ctx, run.r
	const raw = `{"data":{"searchScene":[{"id":"0a1cd032-1760-4131-a8f3-d9bf9f6befc3","code":"ABC-001","title":"","details":"主站的独立简介","performers":[{"performer":{"name":"原演员"}}],"images":[{"url":"https://javstash.org/images/jacket.jpg"}]}]}}`
	img := testJPEGLandscapeBytes(t)
	s.avHTTPClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/graphql" && req.Header.Get("ApiKey") != "" {
			t.Error("站点密钥只能用于 JAVStash 查询")
		}
		var body string
		switch req.URL.Host + req.URL.Path {
		case "javstash.org/graphql":
			body = raw
		case "javstash.org/images/jacket.jpg":
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(img))}, nil
		case "javdb.com/search":
			if req.URL.Query().Get("q") != "ABC-001" {
				t.Error("候补站未使用核实的原号")
			}
			body = `<a class="box" href="/v/right"><div class="video-title"><strong>ABC-001</strong></div></a>`
		case "javdb.com/v/right":
			body = `<a class="copy-to-clipboard" data-clipboard-text="ABC-001"></a><h2 class="title is-4"><strong class="current-title">候补片名</strong></h2>`
		default:
			t.Errorf("不应请求其他来源 %s", req.URL.Host)
			return nil, errAVNotFound
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	if x := s.readAVSite(ctx, "ABC-001", "javstash"); len(x.hits) != 0 {
		t.Fatal("普通单站查询仍应要求片名")
	}
	state, note := s.processAV(ctx, r, job)
	p, err := r.AVProfile(ctx, job.Video)
	run.check(t, err)
	if p.Fields["title"] != "候补片名" || p.Sources["title"] != "javdb" || p.Fields["overview"] != "主站的独立简介" ||
		p.Fields["actors"] != "原演员" || p.Sources["poster_url"] != "javstash" || len(p.Artwork) != 2 || len(p.History) != 2 {
		t.Fatal(state, note, p.AVContent)
	}
}

func TestLTXScrapeProtectFields(t *testing.T) {
	run, s, j := ltxScrapeFixture(t, "javstash", "javdb", "jav321")
	ctx, r := run.ctx, run.r
	p, err := r.AVProfile(ctx, j.Video)
	run.check(t, err)
	p.Fields = map[string]string{"title": "手填标题", "actors": "锁定演员", "overview": "手填标题"}
	p.Sources = map[string]string{"title": "手动", "overview": avTitleFallback}
	p.Locks = map[string]bool{"actors": true, "poster_url": true}
	p.Orders = map[string][]string{"overview": {"jav321"}}
	run.check(t, r.SaveAV(ctx, p))
	hit := avScrapeCandidate{Code: "ABC-001", Title: "站点标题", Actors: []string{"其他演员"}, Overview: "独立剧情简介", PosterURL: "https://img.invalid/poster.jpg"}
	stash := &fakeAVCrawlerForExecution{name: "javstash", searchResult: []avScrapeCandidate{hit}}
	db := &fakeAVCrawlerForExecution{name: "javdb", searchResult: []avScrapeCandidate{hit}}
	last := &fakeAVCrawlerForExecution{name: "jav321", searchResult: []avScrapeCandidate{hit}}
	s.avProvider = &fakeAVCrawlerProviderForExecution{crawlers: []avCrawler{stash, db, last}}
	s.avHTTPClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		t.Fatal("海报锁定后不能发起下载")
		return nil, errAVNotFound
	})
	state, note := s.processAV(ctx, r, j)
	p, err = r.AVProfile(ctx, j.Video)
	run.check(t, err)
	if db.searchCalls != 0 || last.searchCalls == 0 || p.Fields["title"] != "手填标题" || p.Fields["actors"] != "锁定演员" ||
		p.Fields["overview"] != hit.Overview || p.Sources["overview"] != "jav321" || p.Fields["poster_url"] != "" {
		t.Fatal(state, note, p.AVContent)
	}
}

func TestLTXScrapeFallbackConflict(t *testing.T) {
	run, s, j := ltxScrapeFixture(t, "javstash", "javdb", "jav321")
	ctx, r := run.ctx, run.r
	stash := &fakeAVCrawlerForExecution{name: "javstash"}
	db := &fakeAVCrawlerForExecution{name: "javdb", searchResult: []avScrapeCandidate{{Code: "ABC-001", Title: "作品标题", ReleaseDate: "2025-01-01"}}}
	last := &fakeAVCrawlerForExecution{name: "jav321", searchResult: []avScrapeCandidate{{Code: "ABC-001", Title: "另一发行", ReleaseDate: "2025-02-01", Actors: []string{"其他演员"}}}}
	s.avProvider = &fakeAVCrawlerProviderForExecution{crawlers: []avCrawler{stash, db, last}}
	state, note := s.processAV(ctx, r, j)
	p, err := r.AVProfile(ctx, j.Video)
	run.check(t, err)
	if state != "部分成功" || !strings.Contains(note, "发行日期不一致") || p.Fields["title"] != "作品标题" || p.Fields["actors"] != "" ||
		latestAV(p, false)["jav321"].Result != "发行信息冲突" {
		t.Fatal(state, note, p.AVContent)
	}
}

func TestLTXScrapeJav321Jacket(t *testing.T) {
	run, s, job := ltxScrapeFixture(t, "jav321")
	wide, portrait := testJPEGLandscapeBytes(t), testJPEGPortraitBytes(t)
	s.avHTTPClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		var body []byte
		switch req.URL.Path {
		case "/search":
			query, err := io.ReadAll(req.Body)
			run.check(t, err)
			if string(query) != "sn=ABC-001" {
				t.Error("Jav321 应仅检索原始番号")
			}
			body = []byte(`<ul class="dropdown-menu"><li><a href="/video/h_123right">详情</a></li></ul><b>品番</b>: ABC-001<br>`)
		case "/video/h_123right":
			body = []byte(`<h3>候补站片名</h3><div class="panel-body"><img src="/portrait.jpg"><b>品番</b>: ABC-001<br></div><a href="/snapshot/1"><img src="/wide.jpg"></a>`)
		case "/portrait.jpg":
			body = portrait
		case "/wide.jpg":
			body = wide
		default:
			t.Errorf("不应请求其他资源 %s", req.URL.Path)
			return nil, errAVNotFound
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
	state, note := s.processAV(run.ctx, run.r, job)
	p, err := run.r.AVProfile(run.ctx, job.Video)
	run.check(t, err)
	if p.Sources["title"] != "jav321" || len(p.Artwork) != 2 || p.Artwork[1].OriginalID != p.Artwork[0].ID.String() || !strings.HasSuffix(p.Fields["poster_url"], "/wide.jpg") {
		t.Fatal(state, note, p.AVContent)
	}
}
