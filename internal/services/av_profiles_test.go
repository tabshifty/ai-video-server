package services

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
)

func TestAVAggregateAndPending(t *testing.T) {
	now := time.Now()
	p := models.AVProfile{Code: "ABC-123", AVContent: models.AVContent{Fields: map[string]string{"overview": "手填", "studio": "已确认"}, Locks: map[string]bool{"overview": true}, Sources: map[string]string{"studio": "手动"}, Orders: map[string][]string{"title": {"jav321", "javdb"}, "actors": {"javdb", "jav321"}}}, History: []models.AVSnapshot{
		{At: now, Site: "javdb", Result: "请求超时"},
		{At: now, Site: "javdb", Result: "成功", Fields: map[string]string{"actors": "甲、乙", "title": "甲", "overview": "覆盖"}},
		{At: now.Add(-31 * 24 * time.Hour), Site: "jav321", Result: "成功", Fields: map[string]string{"actors": "乙、丙", "title": "乙", "studio": "覆盖"}},
		{At: now, Site: "fc2", Result: "成功"},
	}}
	AggregateAV(&p)
	if p.Fields["overview"] != "手填" || p.Fields["title"] != "乙" || p.Fields["actors"] != "甲、乙、丙" || p.Fields["studio"] != "已确认" {
		t.Fatal(p)
	}
	sites := []string{"javdb", "jav321", "fc2", "javbus"}
	if !slices.Equal(AVPending(p, sites, "missing", ""), []string{"javdb", "jav321", "javbus"}) || !slices.Equal(AVPending(p, sites, "retry", ""), []string{"javdb"}) || !slices.Equal(AVPending(p, sites, "refresh", "fc2"), []string{"fc2"}) {
		t.Fatal("站点范围不对")
	}
}

func avTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("CLOUD_VIDEO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("需要隔离 PostgreSQL")
	}
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	check(e)
	schema := "avtest_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, e := pgxpool.NewWithConfig(ctx, cfg)
	check(e)
	t.Cleanup(db.Close)
	exec := func(sql string) { t.Helper(); _, err := db.Exec(ctx, sql); check(err) }
	exec("CREATE SCHEMA " + schema)
	t.Cleanup(func() { exec("DROP SCHEMA " + schema + " CASCADE") })
	paths, e := filepath.Glob("../../migrations/*.up.sql")
	check(e)
	for _, file := range paths {
		b, e := os.ReadFile(file)
		check(e)
		exec(strings.TrimPrefix(string(b), "\uFEFF"))
	}
	return db
}

func TestAVCloudProfileJob(t *testing.T) {
	ctx := context.Background()
	db := avTestDB(t)
	exec := func(sql string) {
		t.Helper()
		_, err := db.Exec(ctx, sql)
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	r := repository.NewVideoRepository(db)
	check(r.UpsertAVScraperConfig(ctx, models.AVScraperSiteConfig{EnabledSites: []string{"javdb", "jav321"}}))
	svc := NewScraperService(r, "", "", t.TempDir(), "", time.Second)
	cipher, e := NewPasswordVaultCipher("test-session")
	check(e)
	svc.ConfigureAVSessionCipher(cipher)
	check(svc.SaveAVSession(ctx, "javdb", "sid=private", false))
	sealed, e := r.GetAVSession(ctx, "javdb")
	check(e)
	if sealed == "" || strings.Contains(sealed, "private") {
		t.Fatal("会话未加密")
	}
	worker := NewScraperService(r, "", "", "", "", time.Second)
	worker.ConfigureAVSessionCipher(cipher)
	loaded, e := worker.loadAVSession(ctx, "javdb")
	check(e)
	if loaded.cookie != "sid=private" {
		t.Fatal("工作进程无法读取会话")
	}
	check(svc.SaveAVSession(ctx, "javdb", "", true))
	loaded, e = worker.loadAVSession(ctx, "javdb")
	check(e)
	if loaded.cookie != "" {
		t.Fatal("会话未删除")
	}
	ok := &fakeAVCrawlerForExecution{name: "javdb", searchResult: []avScrapeCandidate{{Source: "javdb", Code: "ABC-123", Title: "站点标题", Overview: "共享简介", Actors: []string{"甲"}, Raw: map[string]any{"tags": []string{"标签"}, "extrafanart": []string{"https://images.invalid/still.jpg"}}}}}
	fail := &fakeAVCrawlerForExecution{name: "jav321", searchErr: errors.New("代理不可达")}
	svc.avProvider = &fakeAVCrawlerProviderForExecution{crawlers: []avCrawler{ok, fail}}
	f := cloud.DriveFile{ID: "1234", Name: "abc_123-C.mp4", Account: "user", Pick: "secret", Size: 1234}
	in := repository.CloudVideoInput{Type: "av", Site: "japanese", Title: "手填标题", AVScrape: true}
	id, _, e := r.AddCloudVideo(ctx, nil, f, in, 0)
	check(e)
	_, dup, e := r.AddCloudVideo(ctx, nil, f, in, 0)
	check(e)
	if !dup {
		t.Fatal("重复入库")
	}
	j, e := r.ClaimAV(ctx)
	check(e)
	state, msg := svc.processAV(ctx, r, j)
	check(r.FinishAV(ctx, j, state, msg))
	if state != "部分成功" || !strings.Contains(msg, "代理") || !strings.Contains(msg, "缺少") {
		t.Fatal(state, msg)
	}
	p, e := r.AVProfile(ctx, id)
	check(e)
	if len(p.History) != 2 || latestAV(p, true)["javdb"].Fields["extrafanart"] == "" || p.Fields["tags"] != "标签" || p.Fields["overview"] != "共享简介" {
		t.Fatalf("未保留成功来源 %+v", p)
	}
	if _, e = r.ClaimAV(ctx); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal(e)
	}
	calls := ok.searchCalls
	check(r.EnqueueAV(ctx, id, uuid.New(), "retry", ""))
	j, e = r.ClaimAV(ctx)
	check(e)
	state, msg = svc.processAV(ctx, r, j)
	check(r.FinishAV(ctx, j, state, msg))
	if ok.searchCalls != calls {
		t.Fatal("重复抓取")
	}
	detail, e := r.GetVideoDetail(ctx, id, uuid.New())
	check(e)
	if !detail.CloudOnly || detail.Title != "手填标题" || detail.Description != "共享简介" {
		t.Fatal(detail)
	}
	f.ID = "5678"
	in.AVScrape = false
	other, _, e := r.AddCloudVideo(ctx, nil, f, in, 0)
	check(e)
	_, e = r.LinkAV(ctx, other, p.Code, p.ID, false)
	check(e)
	p, e = r.AVProfile(ctx, other)
	check(e)
	if len(p.Versions) != 2 {
		t.Fatal(p.Versions)
	}
	check(r.EnqueueAV(ctx, id, uuid.New(), "refresh", ""))
	check(r.EnqueueAV(ctx, other, uuid.New(), "refresh", ""))
	j, e = r.ClaimAV(ctx)
	check(e)
	if _, e = r.ClaimAV(ctx); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("同一发行不能并发重抓", e)
	}
	check(r.FinishAV(ctx, j, "成功", ""))
	jobs, e := r.AVJobs(ctx)
	check(e)
	if len(jobs) == 0 || jobs[0].State != "跳过" {
		t.Fatal("重复任务应保留跳过原因", jobs)
	}
	art := models.AVArtwork{ID: uuid.New(), Kind: "poster"}
	clip := models.AVArtwork{ID: uuid.New(), Kind: "trailer"}
	still := models.AVArtwork{ID: uuid.New(), Kind: "still"}
	p.Artwork = []models.AVArtwork{art, clip, still}
	p.Fields["cover"] = art.ID.String()
	p.Fields["trailer"] = clip.ID.String()
	check(r.SaveAV(ctx, p))
	if !r.AVImageAllowed(ctx, other, art.ID) || r.AVImageAllowed(ctx, uuid.New(), art.ID) {
		t.Fatal("图片授权异常")
	}
	local := uuid.New()
	_, e = db.Exec(ctx, "INSERT INTO videos(id,title,type,status,transcoded_path,description,thumbnail_path,duration_seconds) VALUES($1,'本地版本','av','ready','local.mp4','','',60)", local)
	check(e)
	if r.AVMediaKind(ctx, local, clip.ID) != "" {
		t.Fatal("未关联版本不得使用预告片")
	}
	_, e = r.LinkAV(ctx, local, p.Code, p.ID, false)
	check(e)
	for _, video := range []uuid.UUID{local, id, other} {
		d, e := r.GetVideoDetail(ctx, video, uuid.New())
		check(e)
		base := "/api/v1/videos/" + video.String() + "/av-images/"
		if d.AV["trailer"] != base+clip.ID.String() || !slices.Contains(d.AVImages, base+still.ID.String()) || slices.Contains(d.AVImages, d.AV["trailer"]) || r.AVMediaKind(ctx, video, clip.ID) != "trailer" {
			t.Fatal("各版本的受保护资源链接应使用自己的视频标识，图片列表不包含视频", d.AV, d.AVImages)
		}
	}
	_, e = db.Exec(ctx, "DELETE FROM videos WHERE id=$1", local)
	check(e)
	if r.AVMediaKind(ctx, local, clip.ID) != "" || r.AVMediaKind(ctx, id, clip.ID) != "trailer" || !r.AVImageAllowed(ctx, id, art.ID) {
		t.Fatal("删除本地版本不应影响 115 关联的图片和预告片")
	}
	first, e := r.CreateActor(ctx, models.AdminActorInput{Name: "演员甲", Active: true})
	check(e)
	second, e := r.CreateActor(ctx, models.AdminActorInput{Name: "演员乙", Active: true})
	check(e)
	check(r.AddVideoActors(ctx, id, []uuid.UUID{first.ID}, "scrape_av"))
	check(r.AddVideoActors(ctx, other, []uuid.UUID{second.ID}, "scrape_av"))
	_, e = r.MergeAVActor(ctx, first.ID, second.ID, true)
	check(e)
	detail, e = r.GetVideoDetail(ctx, id, uuid.New())
	check(e)
	if len(detail.AVRelated) != 1 || detail.AVRelated[0]["id"] != other.String() {
		t.Fatal("演员关联错误", detail.AVRelated)
	}
	ok.searchResult[0].Title = "仅预览标题"
	check(r.EnqueueAV(ctx, id, uuid.New(), "preview", "javdb"))
	j, e = r.ClaimAV(ctx)
	check(e)
	state, msg = svc.processAV(ctx, r, j)
	check(r.FinishAV(ctx, j, state, msg))
	p, e = r.AVProfile(ctx, id)
	check(e)
	if p.Fields["title"] != "站点标题" || p.History[0].Fields["title"] != "仅预览标题" {
		t.Fatal("预览提前发布", p)
	}
	translator := &fakeContentTranslator{result: TranslationResult{Title: "译文"}}
	svc.textTranslator = translator
	for i := 0; i < 2; i++ {
		_, e = svc.AVTranslate(ctx, r, "title", "原文")
		check(e)
	}
	if translator.calls != 1 {
		t.Fatal("未命中译文缓存")
	}
	// 同一份简介依次遇到超时、重试失败和校验失败，任何一次失败都不能写入缓存。
	for _, tc := range []struct{ name, want string }{
		{"超时", "超时"}, {"重试时服务不可用", "HTTP 503"}, {"译文残留假名", "校验"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				calls++
				if tc.name == "超时" {
					time.Sleep(100 * time.Millisecond)
				} else if calls == 2 && tc.name == "重试时服务不可用" {
					http.Error(w, "private-content", 503)
					return
				}
				w.Write([]byte(`{"choices":[{"message":{"content":"冬の旅"}}]}`))
			}))
			defer server.Close()
			timeout := 2 * time.Second
			if tc.name == "超时" {
				timeout = 30 * time.Millisecond
			}
			svc.ConfigureContentTranslation(TranslationConfig{APIURL: server.URL, Timeout: timeout})
			_, err := svc.AVTranslate(ctx, r, "overview", "冬の旅")
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private-content") || strings.Contains(err.Error(), server.URL) {
				t.Fatalf("未正确说明翻译错误 %v", err)
			}
		})
	}
	svc.textTranslator = translator
	// 旧影片地区即便默认为日本，显式补抓也只处理明确的 FC2，不改变原分类。
	f.ID = "56789"
	f.Name = "FC2-PPV-1234567.mp4"
	fcID, _, e := r.AddCloudVideo(ctx, nil, f, in, 0)
	check(e)
	check(r.UpsertAVScraperConfig(ctx, models.AVScraperSiteConfig{EnabledSites: []string{"fc2", "fc2cmadb"}}))
	official := &fakeAVCrawlerForExecution{name: "fc2", searchResult: []avScrapeCandidate{{Source: "fc2", ExternalID: "1234567", Code: "FC2-1234567", Title: "商品原名", Overview: "真实影片介绍"}}}
	community := &fakeAVCrawlerForExecution{name: "fc2cmadb", searchResult: []avScrapeCandidate{{Source: "fc2cmadb", ExternalID: "1234567", Code: "FC2-PPV-1234567", Title: "社区资料", Actors: []string{"演员乙"}}}}
	svc.avProvider = &staticAVCrawlerProvider{crawlers: []avCrawler{community, official}}
	fill := func(video uuid.UUID) string {
		check(r.EnqueueAV(ctx, video, uuid.New(), "fc2_missing", ""))
		j, err := r.ClaimAV(ctx)
		check(err)
		state, msg := svc.processAV(ctx, r, j)
		check(r.FinishAV(ctx, j, state, msg))
		return state
	}
	if fill(id) != "跳过" || fill(fcID) != "部分成功" {
		t.Fatal("补抓范围或状态异常")
	}
	fc, e := r.AVProfile(ctx, fcID)
	check(e)
	if fc.Fields["title"] != "商品原名" || fc.Fields["actors"] != "演员乙" || len(fc.History) != 2 {
		t.Fatalf("FC2 多来源聚合失败 %+v", fc)
	}
	community.searchResult[0].Raw = map[string]any{"tags": []string{"新增标签"}}
	official.searchResult[0].Title = "后来改名"
	if fill(fcID) != "部分成功" {
		t.Fatal("缺失标签仍应支持补抓")
	}
	fc, e = r.AVProfile(ctx, fcID)
	check(e)
	if fc.Fields["title"] != "商品原名" || fc.Fields["tags"] != "新增标签" || fc.Sources["title"] != "fc2" {
		t.Fatal(fc.Fields, fc.Sources)
	}
	detail, e = r.GetVideoDetail(ctx, fcID, uuid.New())
	check(e)
	if detail.AV["tags"] != "新增标签" || detail.AV["actors"] != "演员乙" {
		t.Fatal("详情未读到补抓结果", detail.AV)
	}
	t.Run("发行日期与图片可分开选择", func(t *testing.T) {
		ctx := context.Background()
		poster := testJPEGLandscapeBytes(t)
		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.URL.Path == "/bad" {
				w.WriteHeader(502)
				return
			}
			w.Write(poster)
		}))
		defer proxy.Close()
		review := NewScraperService(r, "", "", t.TempDir(), "", time.Second)
		review.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{EnabledSites: []string{"javdb", "jav321"}, Network: models.AVNetwork{Enabled: true, Proxy: proxy.URL}}}
		const code = "ABC-875"
		a := &fakeAVCrawlerForExecution{name: "javdb", searchResult: []avScrapeCandidate{{Source: "javdb", Code: code, Title: "原片名", ReleaseDate: "2024-01-01"}}}
		b := &fakeAVCrawlerForExecution{name: "jav321", searchResult: []avScrapeCandidate{{Source: "jav321", Code: code, Title: "第二站片名", ReleaseDate: "2024-02-02", PosterURL: "http://img.invalid/cover?token=secret", Raw: map[string]any{"extrafanart": "http://img.invalid/still?token=secret", "studio": "新片商"}}}}
		review.avProvider = &staticAVCrawlerProvider{crawlers: []avCrawler{a, b}}
		video := uuid.New()
		exec("INSERT INTO videos(id,title,type,status) VALUES('" + video.String() + "','ABC-875','av','ready')")
		_, err := r.LinkAV(ctx, video, code, uuid.Nil, false)
		check(err)
		run := func(mode, site string) int64 {
			check(r.EnqueueAV(ctx, video, uuid.New(), mode, site))
			j, err := r.ClaimAV(ctx)
			check(err)
			state, msg := review.processAV(ctx, r, j)
			check(r.FinishAV(ctx, j, state, msg))
			jobs, err := r.AVJobs(ctx)
			check(err)
			if jobs[0].DateReview != "待选择" || state == "失败" {
				t.Fatal(state, msg, jobs[0])
			}
			return j.ID
		}
		job := run("refresh", "")
		p, err := r.AVProfile(ctx, video)
		check(err)
		opts := review.AVDateChoices(p, job)
		if len(opts) != 2 || p.Fields["release_date"] != "2024-01-01" || p.Fields["cover"] != "" || len(review.AVDateChoices(p, job+1)) != 0 {
			t.Fatalf("任务候选不符 %+v %+v", opts, p)
		}
		var choice AVDateChoice
		for _, o := range opts {
			if o.Site == "jav321" {
				choice = o
			}
		}
		if _, err = review.AVPreviewPoster(ctx, choice.PosterKey); err != nil {
			t.Fatal(err)
		}
		for _, bad := range []struct {
			date, site string
			index      int
		}{{"2000-01-01", "jav321", 0}, {choice.Date, "javbus", 0}, {choice.Date, "jav321", 1}} {
			if _, err = review.ConfirmAVDate(ctx, r, video, p, job, bad.date, bad.site, bad.index); err == nil {
				t.Fatal("不应接受越界候选")
			}
		}
		p, err = r.AVProfile(ctx, video)
		check(err)
		p.Locks = map[string]bool{"release_date": true}
		if _, err = review.ConfirmAVDate(ctx, r, video, p, job, choice.Date, "", 0); err == nil {
			t.Fatal("不应改写锁定日期")
		}
		p.Locks = nil
		stale := p
		warning, err := review.ConfirmAVDate(ctx, r, video, p, job, "2024-01-01", "jav321", 0)
		check(err)
		if warning != "" {
			t.Fatal(warning)
		}
		if _, err = review.ConfirmAVDate(ctx, r, video, stale, job, choice.Date, "", 0); err == nil {
			t.Fatal("旧修订不应覆盖日期")
		}
		p, err = r.AVProfile(ctx, video)
		check(err)
		jobs, err := r.AVJobs(ctx)
		check(err)
		if jobs[0].State != "部分成功" || jobs[0].DateReview != "2024-01-01" || p.Sources["release_date"] != "手动" || p.Fields["title"] != "原片名" || p.Fields["studio"] != "新片商" || len(p.Artwork) != 1 || p.Fields["cover"] != p.Artwork[0].ID.String() {
			t.Fatal(p, jobs[0])
		}
		key := avMediaKey("http://img.invalid/still?token=secret")
		if _, err = review.AVChoiceMedia(ctx, p, job+1, "jav321", 0, "extrafanart", 0, false, key); err == nil {
			t.Fatal("不应跨任务使用图片")
		}
		if _, err = review.AVChoiceMedia(ctx, p, job, "jav321", 0, "extrafanart", 0, false, key); err != nil {
			t.Fatal(err)
		}
		b.searchResult[0].PosterURL = "http://img.invalid/bad"
		next := run("preview", "jav321")
		before := p.Fields["cover"]
		p, err = r.AVProfile(ctx, video)
		check(err)
		warning, err = review.ConfirmAVDate(ctx, r, video, p, next, choice.Date, "jav321", 0)
		check(err)
		p, err = r.AVProfile(ctx, video)
		check(err)
		AggregateAV(&p)
		jobs, err = r.AVJobs(ctx)
		check(err)
		if jobs[0].State != "已确认" || jobs[0].DateReview != choice.Date {
			t.Fatal("已核对的单站任务应结束", jobs[0])
		}
		if warning == "" || p.Fields["release_date"] != choice.Date || p.Fields["cover"] != before {
			t.Fatalf("坏图不得影响日期和原主图 %+v %s", p, warning)
		}
	})
	t.Run("云端手动刮削直接保存到发行", func(t *testing.T) {
		check := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		f.ID, f.Name = "78901", "avfan09.com@SONE-573_restored_wm.mp4"
		video, _, err := r.AddCloudVideo(ctx, nil, f, in, 0)
		check(err)
		ok.searchResult = []avScrapeCandidate{{Source: "javdb", Code: "SONE-573", Title: "候选标题", Actors: []string{"甲", "乙"}, Raw: map[string]any{"studio": "片商"}}}
		svc.avProvider = &staticAVCrawlerProvider{crawlers: []avCrawler{ok}}
		result, err := svc.PreviewAVSearch(ctx, "SONE-573", AVPreviewOptions{SiteSource: "javdb", BypassCache: true, ForSelection: true})
		check(err)
		if len(result.Candidates) != 1 {
			t.Fatal("缺少候选")
		}
		key := asString(AVPreviewView(result.Candidates)[0]["selection_key"])
		if key == "" {
			t.Fatal("缺少预览标识")
		}
		selection := AVSelection{Key: key, Code: "SONE-573", Fields: map[string]string{"title": "人工修改"}}
		for _, invalid := range []AVSelection{{Code: "SONE-573", Key: "expired"}, {Code: "ABC-001", Key: key}} {
			if _, err = svc.AdoptAVSelection(ctx, r, video, models.AVProfile{}, invalid); err == nil {
				t.Fatal("不能采用过期或异号的候选")
			}
		}
		_, err = svc.AdoptAVSelection(ctx, r, video, models.AVProfile{}, selection)
		check(err)
		saved, err := r.AVProfile(ctx, video)
		check(err)
		if saved.Fields["actors"] != "甲、乙" || saved.Fields["title"] != "人工修改" || saved.Sources["title"] != "手动" || saved.Fields["studio"] != "片商" {
			t.Fatal(saved)
		}
		d, err := r.AdminVideoDetail(ctx, video)
		check(err)
		if !d.CloudOnly || d.Title != "手填标题" || d.Status != "ready" {
			t.Fatal("改变了播放或基本信息")
		}
		saved.Locks = map[string]bool{"studio": true}
		saved.Fields["studio"] = "锁定片商"
		check(r.SaveAV(ctx, saved))
		selection.Fields = map[string]string{"overview": "手填简介"}
		if _, err = svc.AdoptAVSelection(ctx, r, video, saved, selection); err == nil {
			t.Fatal("应拒绝过期修订")
		}
		saved, err = r.AVProfile(ctx, video)
		check(err)
		_, err = svc.AdoptAVSelection(ctx, r, video, saved, selection)
		check(err)
		saved, err = r.AVProfile(ctx, video)
		check(err)
		if saved.Fields["title"] != "人工修改" || saved.Fields["studio"] != "锁定片商" || saved.Fields["overview"] != "手填简介" {
			t.Fatal(saved.Fields)
		}
		f.ID = "78902"
		second, _, err := r.AddCloudVideo(ctx, nil, f, in, 0)
		check(err)
		if _, err = svc.AdoptAVSelection(ctx, r, second, models.AVProfile{}, selection); err == nil {
			t.Fatal("不能自动关联合并同号发行")
		}
		stale := saved
		stale.Revision--
		if err = r.SaveAVSelection(ctx, second, true, false, stale); err == nil {
			t.Fatal("修订过期时不能绑定")
		}
		empty, err := r.AVProfile(ctx, second)
		check(err)
		if empty.ID != uuid.Nil {
			t.Fatal("失败后不能留下关联")
		}
		selection.Target, selection.TargetRevision = saved.ID, saved.Revision
		_, err = svc.AdoptAVSelection(ctx, r, second, empty, selection)
		check(err)
		linked, err := r.AVProfile(ctx, second)
		check(err)
		if linked.ID != saved.ID {
			t.Fatal("未关联已确认的同号发行")
		}
		selection.Target, selection.Separate = uuid.Nil, true
		if _, err = svc.AdoptAVSelection(ctx, r, second, empty, selection); err == nil {
			t.Fatal("不得覆盖并发建立的关联")
		}
		f.ID = "78903"
		third, _, err := r.AddCloudVideo(ctx, nil, f, in, 0)
		check(err)
		_, err = svc.AdoptAVSelection(ctx, r, third, empty, selection)
		check(err)
		independent, err := r.AVProfile(ctx, third)
		check(err)
		if independent.ID == saved.ID || independent.ID == uuid.Nil {
			t.Fatal("未建立独立发行")
		}
	})
	// LTX 工作流依赖发行与刮削任务，回滚前先按逆序解除外键。
	for _, name := range []string{"0081_ltx_wait_minutes", "0080_ltx_workflow", "0079_ltx_catalogue", "0062_av_profiles"} {
		down, err := os.ReadFile("../../migrations/" + name + ".down.sql")
		check(err)
		exec(string(down))
	}
	if _, e = r.CloudSource(ctx, id); e != nil {
		t.Fatal("回滚后云端播放不可用", e)
	}
}
