package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
)

func TestLTXPublicationAndTranslation(t *testing.T) {
	ctx := context.Background()
	db := avTestDB(t)
	r := repository.NewVideoRepository(db)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	owner := uuid.New()
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash,role) VALUES($1,'ltx-test','ltx@test.local','unused','admin')", owner)
	check(err)
	syncLTXFixture(t, r, sampleHeader+ltxFixtureRow("ABC-001", 1, "")+ltxFixtureRow("ABC-01", 2, ""))
	target := models.CloudTarget{Account: "99", ID: "43", Path: "云盘链接/daily-ltx"}
	check(r.SaveLTXTarget(ctx, models.CloudTarget{}, target))
	check(r.CheckLTXLibrary(ctx, RecognizeAVCode))
	for _, id := range []int64{1, 1, 2} {
		check(r.LTXAction(ctx, id, owner, models.LTXAction{Action: "ingest", Revision: 1}, RecognizeAVCode))
	}
	rows, err := r.LTXWorkflows(ctx, []int64{1, 2})
	check(err)
	if rows[1].State != "queued" || rows[2].State != "review" {
		t.Fatal(rows[1], rows[2])
	}
	work, err := r.ClaimLTX(ctx, RecognizeAVCode)
	check(err)
	if work == nil || work.ID != 1 {
		t.Fatal(work)
	}
	task := work.Task
	task.Status = "completed"
	task.CloudUserID = target.Account
	task.CloudParentID = target.ID
	task.CloudFileID = "300"
	task.CloudFileCategory = 1
	f := cloud.DriveFile{ID: "300", Parent: target.ID, Account: target.Account, Pick: "secret", Name: "ABC-001.mp4", Size: 1234567890, SeenAt: time.Now()}
	file := models.LTXDriveFile{ID: uuid.New(), Path: f.Name, Size: f.Size, File: f}
	check(r.UpdateLTXTask(ctx, work.Task, &task, []models.LTXDriveFile{file}, work.Lease))
	check(r.PublishLTX(ctx, work.ID, work.Lease, uuid.Nil, models.LTXAction{CandidateID: file.ID}, f, RecognizeAVCode))
	check(r.LTXRecheck(ctx))
	check(r.CheckLTXLibrary(ctx, RecognizeAVCode))
	rows, err = r.LTXWorkflows(ctx, []int64{1, 2})
	check(err)
	if rows[1].State != "linked" || rows[2].State != "matched" || *rows[1].VideoID != *rows[2].VideoID {
		t.Fatal(rows[1], rows[2])
	}
	id := *rows[1].VideoID
	source, err := r.CloudSource(ctx, id)
	check(err)
	if source.ID != f.ID {
		t.Fatal(source)
	}
	if err := r.LTXAction(ctx, 1, owner, models.LTXAction{Action: "translate", Revision: rows[1].Revision}, RecognizeAVCode); err == nil {
		t.Fatal("尚未抓取不应允许补译")
	}
	t.Setenv("JAVSTASH_API_KEY", "test")
	check(r.UpsertAVScraperConfig(ctx, models.AVScraperSiteConfig{EnabledSites: []string{"javdb", "javstash"}}))
	svc := NewScraperService(r, "", "", t.TempDir(), "", time.Second)
	crawler := &fakeAVCrawlerForExecution{name: "javstash", searchResult: []avScrapeCandidate{{Source: "javstash", Code: "ABC-001", Title: "ABC-001 こんにちは", Overview: "おはようございます", Actors: []string{"甲乙"}, Raw: map[string]any{}}}}
	other := &fakeAVCrawlerForExecution{name: "javdb"}
	svc.avProvider = &fakeAVCrawlerProviderForExecution{crawlers: []avCrawler{crawler, other}}
	job, err := r.ClaimAV(ctx)
	check(err)
	if job.Site != "javstash" || job.Video != id {
		t.Fatal(job)
	}
	if _, sites, err := svc.AVPlan(ctx, r, id, "refresh", "javdb"); err == nil && len(sites) > 0 {
		t.Fatal("通用重试不能转交其他站点")
	}
	state, msg := svc.processAV(ctx, r, job)
	if state != "部分成功" || other.searchCalls == 0 || crawler.searchCalls == 0 || crawler.searchQueries[0] != "ABC-001" || other.searchQueries[0] != "ABC-001" {
		t.Fatal("缺海报应按原号补查已启用的 JavDB", state, msg, crawler.searchQueries, other.searchQueries)
	}
	check(r.FinishAV(ctx, job, state, msg))
	translator := &fakeContentTranslator{result: TranslationResult{Title: "ABC-001 你好"}}
	svc.textTranslator = translator
	_, err = db.Exec(ctx, "UPDATE ltx_settings SET auto_translate=false")
	check(err)
	check(svc.translateLTX(ctx, r))
	if translator.calls != 0 {
		t.Fatal("关闭自动翻译仍改写")
	}
	_, err = db.Exec(ctx, "UPDATE ltx_settings SET auto_translate=true")
	check(err)
	check(svc.translateLTX(ctx, r))
	p, err := r.AVProfile(ctx, id)
	check(err)
	if p.Fields["title"] != "ABC-001 你好" || p.Fields["overview"] != "おはようございます" {
		t.Fatal(p.Fields)
	}
	rows, err = r.LTXWorkflows(ctx, []int64{1})
	check(err)
	if rows[1].TranslationState != "部分成功" {
		t.Fatal(rows[1])
	}
	app := NewAppService(r)
	check(app.RecordHistory(ctx, owner, id, 51, false))
	_, err = app.ToggleInteraction(ctx, owner, id, "favorite")
	check(err)
	translator.result.Description = "早上好"
	check(r.LTXAction(ctx, 1, owner, models.LTXAction{Action: "translate", Revision: rows[1].Revision, Field: "overview"}, RecognizeAVCode))
	check(svc.translateLTX(ctx, r))
	p, err = r.AVProfile(ctx, id)
	check(err)
	if p.Fields["overview"] != "早上好" || translator.calls != 3 || p.OriginalCode != "ABC-001" {
		t.Fatal(p, translator.calls)
	}
	detail, err := app.VideoDetail(ctx, owner, id)
	check(err)
	if !detail.CloudOnly || detail.TranscodedPath != "" || detail.AV["code"] != "ABC-001" || detail.AV["title"] != "ABC-001 你好" || detail.Description != "早上好" || detail.UserState.WatchSeconds != 51 || !detail.UserState.IsFavorited {
		t.Fatal(detail)
	}
	AggregateAV(&p)
	if p.Fields["title"] != "ABC-001 你好" || p.Fields["overview"] != "早上好" {
		t.Fatal("重新聚合不能覆盖原文未变的有效译文", p.Fields)
	}
	rows, err = r.LTXWorkflows(ctx, []int64{1})
	check(err)
	check(r.LTXAction(ctx, 1, owner, models.LTXAction{Action: "translate", Revision: rows[1].Revision}, RecognizeAVCode))
	j, err := r.ClaimLTXTranslation(ctx)
	check(err)
	p.Fields["title"] = "人工校对"
	p.Locks = map[string]bool{"title": true}
	check(r.SaveAV(ctx, p))
	check(r.FinishLTXTranslation(ctx, j, models.AVProfile{ID: p.ID, Revision: p.Revision}, nil, "成功", ""))
	latest, err := r.AVProfile(ctx, id)
	check(err)
	if latest.Fields["title"] != "人工校对" {
		t.Fatal("迟到译文覆盖了人工校对")
	}
}

func syncLTXFixture(t *testing.T, r *repository.VideoRepository, body string) {
	t.Helper()
	ctx := context.Background()
	if _, err := r.QueueLTXSync(ctx); err != nil {
		t.Fatal(err)
	}
	run, err := r.ClaimLTXSync(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := r.LTXSyncSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if msg := syncLTXVersion(ctx, r, &run, ltxTestClient(t, body), cfg.Version); msg != "" {
		t.Fatal(msg)
	}
	if err = r.CheckLTXLibrary(ctx, RecognizeAVCode); err != nil {
		t.Fatal(err)
	}
}

func ltxFixtureRow(code string, i int, added string) string {
	return fmt.Sprintf("%s,原题,中文,甲乙,2025-01-01,片商,,,4.1,2,ed2k://|file|%s.mp4|1234567890|%032x|/,,%s,导演\n", code, code, i, added)
}

func TestLTXCatalogueNumberRecheck(t *testing.T) {
	ctx := context.Background()
	db := avTestDB(t)
	r := repository.NewVideoRepository(db)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	owner := uuid.New()
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash,role) VALUES($1,'ltx-test','ltx@test.local','unused','admin')", owner)
	check(err)
	// 同一作品的两种原号共用查重键，已有候选的记录不参加定向复查。
	_, err = db.Exec(ctx, `INSERT INTO ltx_resources(code) VALUES ('LUXU-1901'), ('259LUXU-1901'), ('GETCHU-4035780'), ('ABC-001');
 INSERT INTO ltx_entries(resource_id,effective_code,normalized,state,checked_links)
 SELECT id,code,'','unchecked',now() FROM ltx_resources WHERE id<4;
 INSERT INTO ltx_entries(resource_id,effective_code,normalized,state,checked_links,revision,matches)
 VALUES(4,'ABC-001','ABC-1','review',now(),7,'[{"reason":"仅标题或文件名匹配"}]')`)
	check(err)
	check(r.CheckLTXLibrary(ctx, RecognizeAVCode))
	o, err := r.LTXOverview(ctx)
	check(err)
	if o.Stats["available"] != 3 || o.Stats["distinct_codes"] != 3 || o.Stats["review"] != 1 || o.Stats["task_count"] != 0 {
		t.Fatal(o.Stats)
	}
	rows, err := r.LTXWorkflows(ctx, []int64{1, 2, 3, 4})
	check(err)
	if rows[1].EffectiveCode != "LUXU-1901" || rows[2].EffectiveCode != "259LUXU-1901" ||
		rows[1].Normalized != rows[2].Normalized || rows[3].Normalized != "GETCHU-4035780" ||
		rows[4].Revision != 7 || len(rows[4].Matches) != 1 || rows[4].Matches[0].Reason != "仅标题或文件名匹配" {
		t.Fatal("查重结果或保留的人工候选不符", rows)
	}
	check(r.SaveLTXTarget(ctx, models.CloudTarget{}, models.CloudTarget{Account: "99", ID: "43", Path: "云盘链接/daily-ltx"}))
	for _, id := range []int64{1, 2} {
		check(r.LTXAction(ctx, id, owner, models.LTXAction{Action: "ingest", Revision: rows[id].Revision}, RecognizeAVCode))
	}
	rows, err = r.LTXWorkflows(ctx, []int64{1, 2})
	check(err)
	if rows[1].State != "queued" || rows[2].State != "review" || rows[2].TaskID != nil {
		t.Fatal("长短号重复排队", rows)
	}
}

func TestLTXDailyWorkflow(t *testing.T) {
	db := avTestDB(t)
	r := repository.NewVideoRepository(db)
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string) { t.Helper(); _, err := db.Exec(ctx, sql); check(err) }
	owner := uuid.New()
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash,role) VALUES($1,'ltx-test','ltx@test.local','unused','admin')", owner)
	check(err)
	exec(`INSERT INTO videos(id,title,type,status,original_path,transcoded_path,thumbnail_path)
 SELECT gen_random_uuid(),'ABC-'||i,'av','ready','','','' FROM generate_series(101,103)i;
 INSERT INTO av_profiles(id,code) SELECT gen_random_uuid(),title FROM videos WHERE title<>'ABC-103';
 INSERT INTO av_bindings(video_id,profile_id) SELECT v.id,p.id FROM videos v JOIN av_profiles p ON p.code=v.title;
 INSERT INTO video_cloud_sources(video_id,account_id,file_id,pick_code,file_name,file_size,sha1,subtitle_parent)
 SELECT id,'56','100','cloud-test','ABC-101.mp4',1234567890,'','2' FROM videos WHERE title='ABC-101'`)
	var history strings.Builder
	history.WriteString(sampleHeader)
	for i := 101; i <= 135; i++ {
		history.WriteString(ltxFixtureRow(fmt.Sprintf("ABC-%d", i), i, "2026-01-01"))
	}
	syncLTXFixture(t, r, history.String())
	stats := func(want map[string]int64) {
		t.Helper()
		o, err := r.LTXOverview(ctx)
		check(err)
		for k, n := range want {
			if o.Stats[k] != n {
				t.Fatal(k, n, o.Stats)
			}
		}
	}
	stats(map[string]int64{"total": 35, "matched": 2, "review": 1, "available": 32, "task_count": 0})
	claim := func(want bool) *repository.LTXWork {
		t.Helper()
		w, err := r.ClaimLTX(ctx, RecognizeAVCode)
		check(err)
		if (w != nil) != want {
			t.Fatal("认领任务不符合预期", w)
		}
		return w
	}
	claim(false)
	d := &ltxDriveFake{entries: map[string]cloud.DriveFile{}}
	target, err := resolveLTXTarget(ctx, d, "56", true)
	check(err)
	check(r.SaveLTXTarget(ctx, models.CloudTarget{}, target))
	settings := models.LTXSettings{AutoNew: true, AutoHistory: true, AutoTranslate: true, Concurrency: 2, Interval: 30, WaitMinutes: 15,
		DailyLimit: 30, QuotaPercent: 60, ReservePercent: 30}
	check(r.SaveLTXSettings(ctx, settings, owner))
	exec(`UPDATE cloud_guard SET config=config||'{"ltx_daily":30,"ltx_concurrency":2,"allow_history":true}'`)
	exec("UPDATE ltx_sync_settings SET enabled=false")
	session := &fakeCloudSession{quota: cloud.Quota{Total: 2000, SurplusKnown: true, Surplus: 2000}, submitResult: cloud.SubmitResult{State: true}}
	svc := &CloudDownloadService{ensureSession: func(context.Context) (cloudSession, cloud.State, error) {
		return session, cloud.State{LoggedIn: true, UserID: "56"}, nil
	}}
	check(svc.refreshLTXQuota(ctx, r))
	poll := func(w *repository.LTXWork, want string) {
		t.Helper()
		res, err := svc.pollLTX(ctx, r, d, w.Task, w.Code, 0, w.Lease)
		check(err)
		if res.State != want {
			t.Fatal(res)
		}
		check(r.FinishLTX(ctx, w, res.State, res.Message))
	}
	// 只把隔离库的时间戳前移，不修改主机时间。模拟重启时重建仓储实例。
	advance := func() { exec("UPDATE ltx_settings SET next_submit=now(); UPDATE ltx_entries SET due=now()") }
	finish := func(w *repository.LTXWork, fail bool) {
		t.Helper()
		session.findTask = nil
		poll(w, "downloading")
		advance()
		original := claim(true)
		if original.Task.ID != w.Task.ID {
			t.Fatal("查询进度不应更换任务")
		}
		session.findTask = &cloud.Task{InfoHash: w.Task.InfoHash, WPPathID: target.ID, FileCategory: 1, DeleteFileID: "300", Status: "finished"}
		d.entries["300"] = cloud.DriveFile{Account: "56", ID: "300", Name: "需要人工核对.mp4", Pick: "test", Size: 1234567890, Parent: target.ID, SeenAt: time.Now()}
		if fail {
			session.findTask.Status = "failed"
			poll(original, "failed")
		} else {
			poll(original, "review")
		}
		session.findTask = nil
	}
	for i := 0; i < 30; i++ {
		if i == 12 {
			r = repository.NewVideoRepository(db)
			syncLTXFixture(t, r, history.String())
		}
		w := claim(true)
		if w.Code != fmt.Sprintf("ABC-%d", 104+i) {
			t.Fatal("历史顺序", i, w.Code)
		}
		finish(w, i == 5)
	}
	claim(false)
	stats(map[string]int64{"history_used": 30, "history_left": 0, "history_pending": 2, "failed": 1, "task_count": 30})
	exec("UPDATE ltx_entries SET charged_date=charged_date-1 WHERE charged_date IS NOT NULL; UPDATE ltx_attempts SET auto_submitted_at=auto_submitted_at-interval '1 day'")
	updated := strings.Replace(history.String(), "中文", "新标题", 1)
	for i, added := range []string{time.Now().Format(time.DateOnly), "2020-01-01", ""} {
		updated += ltxFixtureRow(fmt.Sprintf("DEF-%d", 201+i), 201+i, added)
	}
	updated += ltxFixtureRow("ABC-0101", 999, "")
	syncLTXFixture(t, r, updated)
	stats(map[string]int64{"matched": 3, "new_pending": 3, "history_used": 0, "history_pending": 2})
	session.quota.Surplus = 0
	w := claim(true)
	poll(w, "waiting")
	claim(false)
	stats(map[string]int64{"blocked": 1, "history_used": 0})
	exec("UPDATE ltx_resources SET first_seen_at=first_seen_at-interval '1 day' WHERE NOT historical; UPDATE ltx_entries SET updated_at=updated_at-interval '1 day' WHERE state='blocked'")
	session.quota.Surplus = 1900
	exec("UPDATE ltx_settings SET quota_checked_at=now()-interval '15 minutes'")
	check(svc.refreshLTXQuota(ctx, r))
	syncLTXFixture(t, r, updated)
	stats(map[string]int64{"today_new": 0, "new_pending": 3, "blocked": 1})
	advance()
	first := claim(true)
	if first.Task.ID != w.Task.ID {
		t.Fatal("配额恢复后未复用原任务")
	}
	for i := 0; i < 5; i++ {
		var item *repository.LTXWork
		if i == 0 {
			item = first
		} else {
			item = claim(true)
		}
		if strings.HasPrefix(item.Code, "DEF") != (i < 3) {
			t.Fatal("新增未优先", i, item.Code)
		}
		finish(item, false)
	}
	claim(false)
	stats(map[string]int64{"history_used": 2, "history_pending": 0, "new_pending": 0, "task_count": 35, "daily_used": 5, "daily_left": 25})
	if session.submitted != 35 || session.deleteCalls != 0 || session.triggered != 0 {
		t.Fatal(session)
	}
}

func TestLTXTranslationRules(t *testing.T) {
	ctx := context.Background()
	r := repository.NewVideoRepository(avTestDB(t))
	translator := &fakeContentTranslator{result: TranslationResult{Title: "错号 ABC-999"}}
	s := &ScraperService{textTranslator: translator}
	p := models.AVProfile{AVContent: models.AVContent{Fields: map[string]string{}, Sources: map[string]string{}, Locks: map[string]bool{}, Adopted: map[string]models.LTXText{}}}
	p.History = []models.AVSnapshot{{Site: "javstash", Result: "成功", Fields: map[string]string{"title": "こんにちは ABC-001", "actors": "甲乙"}}}
	AggregateAV(&p)
	fields := map[string]models.LTXText{}
	translate := func(field string) models.LTXText {
		v := s.translateLTXField(ctx, r, &p, field, fields)
		fields[field] = v
		return v
	}
	if v := translate("title"); v.State != "翻译失败" {
		t.Fatal(v)
	}
	translator.result.Title = "你好 ABC-001"
	if v := translate("title"); v.Translated != "你好 ABC-001" || translator.calls != 2 {
		t.Fatal("校验失败不应缓存", v)
	}
	if v := translate("overview"); v.State != "沿用标题" || v.Translated != "你好 ABC-001" || translator.calls != 2 {
		t.Fatal(v)
	}
	p.History[0].Fields["overview"] = "本当のあらすじ"
	AggregateAV(&p)
	translator.result.Description = "这里是真实简介"
	if v := translate("overview"); v.Translated != "这里是真实简介" || translator.calls != 3 || p.Sources["overview"] != "javstash" {
		t.Fatal(v)
	}
	p.Fields["actors"] = "甲乙、丙丁"
	if v := translate("title"); v.Source != "こんにちは ABC-001" || translator.calls != 4 {
		t.Fatal("演员上下文变化应复核原文", v)
	}
	if v := translate("title"); v.Translated != "你好 ABC-001" || translator.calls != 4 {
		t.Fatal("未变原文应命中缓存", v)
	}
	p.Locks["title"] = true
	p.Sources["overview"] = "手动"
	if translate("title").State != "保留人工资料" || translate("overview").State != "保留人工资料" || translator.calls != 4 {
		t.Fatal(fields)
	}
}

func TestLTXTranslationRetainedName(t *testing.T) {
	r := repository.NewVideoRepository(avTestDB(t))
	const source = "小林あきの旅 ABC-123"
	for _, tc := range []struct{ name, answer, want string }{
		{"保留演员原名", "演员甲的旅行 ABC-123", "小林あき的旅行 ABC-123"},
		{"正文仍有假名", "演员甲の旅行 ABC-123", ""},
		{"演员代称丢失", "她的旅行 ABC-123", ""},
		{"影片错号", "演员甲的旅行 ABC-456", ""},
		{"原名以外无中文", "演员甲 Trip ABC-123", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				var in openAIChatCompletionRequest
				if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
					t.Error(err)
					return
				}
				answer := tc.answer
				if strings.Contains(in.Messages[0].Content, "日本演员姓名") {
					answer = "小林あき"
				} else if strings.Contains(in.Messages[0].Content, `"title"`) {
					answer = fmt.Sprintf(`{"title":%q,"description":""}`, answer)
				}
				_ = json.NewEncoder(w).Encode(openAIChatCompletionResponse{Choices: []openAIChatCompletionChoice{{Message: openAIChatMessage{Content: answer}}}})
			}))
			defer server.Close()
			s := ScraperService{textTranslator: NewOpenAITextTranslator(TranslationConfig{APIURL: server.URL})}
			got, err := s.avTranslate(context.Background(), r, "title", source, true, "小林あき")
			if got != tc.want || (err == nil) != (tc.want != "") {
				t.Fatalf("译文 %q，错误 %v", got, err)
			}
		})
	}
}

func TestLTXFailedED2KThenMagnet(t *testing.T) {
	run := setupLTXDrive(t, "magnet", false)
	ctx, r := run.ctx, run.r
	syncLTXFixture(t, r, sampleHeader+"ABC-001,原题,中文,甲乙,2025-01-01,片商,,,4.1,2,magnet:?xt=urn:btih:"+strings.Repeat("b", 40)+" | "+testED2K+",,,导演\n")
	first := run.claim(t)
	if first.Task.Protocol != "ed2k" {
		t.Fatal("应该优先尝试单文件")
	}
	session := &fakeCloudSession{findTask: &cloud.Task{InfoHash: first.Task.InfoHash, WPPathID: "43", Status: "failed"}}
	svc := &CloudDownloadService{ensureSession: func(context.Context) (cloudSession, cloud.State, error) {
		return session, cloud.State{LoggedIn: true, UserID: "99"}, nil
	}}
	run.check(t, svc.handleLTXWork(ctx, r, run.drive, first))
	if session.deleteCalls != 0 || session.submitted != 0 || run.entry(t).State != "queued" {
		t.Fatal("已失败的任务不应删除或重交")
	}
	_, err := run.db.Exec(ctx, "UPDATE ltx_settings SET next_submit=now()")
	run.check(t, err)
	run.submit(t)
	run.check(t, run.svc.handleLTXWork(ctx, r, run.drive, run.claim(t)))
	run.checkPublication(t, "linked", "300")
	e := run.entry(t)
	if len(e.Attempts) != 2 || e.Attempts[0].State != "下载失败" || e.Attempts[1].State != "已关联" {
		t.Fatal(e.Attempts)
	}
}

func TestLTXLinkRecoveryAndConcurrency(t *testing.T) {
	run := setupLTXDrive(t, "ed2k", false)
	ctx, r := run.ctx, run.r
	check := func(err error) { t.Helper(); run.check(t, err) }
	exec := func(sql string) { t.Helper(); _, err := run.db.Exec(ctx, sql); check(err) }
	// 从有历史基线但还未发起下载的状态开始。
	exec(`UPDATE cloud_guard SET config=config||'{"allow_history":true}'`)
	exec("UPDATE ltx_entries SET state='available',origin=''; UPDATE ltx_settings SET auto_history=true,owner_id=(SELECT id FROM users LIMIT 1),monthly_total=200")
	check(run.svc.refreshLTXQuota(ctx, r))
	syncLTXFixture(t, r, sampleHeader+"ABC-001,原题,中文,甲乙,2025-01-01,片商,,,4.1,2,失效链接,,,导演\n")
	w, err := r.ClaimLTX(ctx, RecognizeAVCode)
	check(err)
	if w != nil || run.entry(t).State != "failed" {
		t.Fatal("没有可用来源不应建下载任务")
	}
	syncLTXFixture(t, r, sampleHeader+"ABC-001,原题,中文,甲乙,2025-01-01,片商,,,4.1,2,ed2k://|file|ABC-001.mp4|8589934592|"+strings.Repeat("a", 32)+"|/,,,导演\n")
	revision := run.entry(t).Revision
	start := make(chan struct{})
	results := make(chan error, 12)
	works := make(chan *repository.LTXWork, 6)
	for i := 0; i < 6; i++ {
		go func() {
			<-start
			results <- r.LTXAction(ctx, 1, run.owner, models.LTXAction{Action: "ingest", Revision: revision}, RecognizeAVCode)
		}()
		go func() { <-start; w, err := r.ClaimLTX(ctx, RecognizeAVCode); works <- w; results <- err }()
	}
	close(start)
	for i := 0; i < 12; i++ {
		check(<-results)
	}
	for i := 0; i < 6; i++ {
		if got := <-works; got != nil {
			if w != nil {
				t.Fatal("同一番号获得两个执行者")
			}
			w = got
		}
	}
	if w == nil {
		w = run.claim(t)
	}
	check(run.svc.handleLTXWork(ctx, r, run.drive, w))
	exec("UPDATE ltx_entries SET due=now()")
	check(run.svc.handleLTXWork(ctx, r, run.drive, run.claim(t)))
	run.checkPublication(t, "linked", "300")
	if len(run.entry(t).Attempts) != 1 || run.submitted.Load() != 1 {
		t.Fatal("并发重复提交")
	}
}

func TestLTXLargeIncrement(t *testing.T) {
	ctx := context.Background()
	db := avTestDB(t)
	r := repository.NewVideoRepository(db)
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	syncLTXFixture(t, r, sampleHeader+ltxFixtureRow("OLD-001", 1, ""))
	body := sampleHeader + ltxFixtureRow("OLD-001", 1, "")
	for i := 101; i <= 212; i++ {
		body += ltxFixtureRow(fmt.Sprintf("ABC-%d", i), i, "")
	}
	syncLTXFixture(t, r, body)
	exec(`UPDATE ltx_settings SET auto_new=true,owner_id=gen_random_uuid(),target='{"account":"56","id":"13","path":"云盘链接/daily-ltx"}',
 daily_limit=30,quota_total=2000,quota_remaining=2000,quota_checked_at=now()`)
	o0, err := r.LTXOverview(ctx)
	if err != nil || o0.Stats["daily_limit"] != 20 {
		t.Fatal("保护中心限制未生效", err, o0.Stats)
	}
	exec(`UPDATE cloud_guard SET config=config||'{"ltx_daily":30}'`)
	for i := 0; i < 112; i++ {
		if i > 0 && i%30 == 0 {
			w, err := r.ClaimLTX(ctx, RecognizeAVCode)
			if err != nil || w != nil {
				t.Fatal("超出当日共享名额", i, w, err)
			}
			// 挪动记账日期模拟跨日，上游清单不变也应继续消化新增。
			exec("UPDATE ltx_entries SET charged_date=charged_date-1 WHERE charged_date IS NOT NULL")
		}
		if i == 58 {
			syncLTXFixture(t, r, body)
			r = repository.NewVideoRepository(db)
		}
		w, err := r.ClaimLTX(ctx, RecognizeAVCode)
		if err != nil || w == nil || w.Code != fmt.Sprintf("ABC-%d", i+101) {
			t.Fatal(i, w, err)
		}
		task := w.Task
		task.Status = "failed"
		if err = r.UpdateLTXTask(ctx, w.Task, &task, nil, w.Lease); err != nil {
			t.Fatal(err)
		}
		if err = r.FinishLTX(ctx, w, "failed", "无可用来源"); err != nil {
			t.Fatal(err)
		}
		exec("UPDATE ltx_settings SET next_submit=now()")
	}
	o, err := r.LTXOverview(ctx)
	if err != nil || o.Stats["task_count"] != 112 || o.Stats["new_pending"] != 0 || o.Stats["history_used"] != 0 || o.Stats["history_pending"] != 1 ||
		o.Stats["daily_used"] != 22 || o.Stats["daily_left"] != 8 {
		t.Fatal(o, err)
	}
}

func TestLTXJAVStashReview(t *testing.T) {
	run := setupLTXDrive(t, "ed2k", false)
	ctx, r := run.ctx, run.r
	run.submit(t)
	run.check(t, run.svc.handleLTXWork(ctx, r, run.drive, run.claim(t)))
	t.Setenv("JAVSTASH_API_KEY", "mock")
	run.check(t, r.UpsertAVScraperConfig(ctx, models.AVScraperSiteConfig{EnabledSites: []string{"javdb", "javstash"}}))
	svc := NewScraperService(r, "", "", t.TempDir(), "", time.Second)
	crawler := &fakeAVCrawlerForExecution{name: "javstash", searchResult: []avScrapeCandidate{
		{Source: "javstash", ExternalID: "first", Code: "ABC-001", Title: "版本甲", Raw: map[string]any{}},
		{Source: "javstash", ExternalID: "second", Code: "ABC-001", Title: "版本乙", Raw: map[string]any{}}}}
	other := &fakeAVCrawlerForExecution{name: "javdb"}
	svc.avProvider = &fakeAVCrawlerProviderForExecution{crawlers: []avCrawler{crawler, other}}
	j, err := r.ClaimAV(ctx)
	run.check(t, err)
	state, msg := svc.processAV(ctx, r, j)
	if state != "待人工确认" || other.searchCalls != 0 {
		t.Fatal(state, msg)
	}
	run.check(t, r.FinishAV(ctx, j, state, msg))
	p, err := r.AVProfile(ctx, j.Video)
	run.check(t, err)
	if len(p.History) != 1 || !strings.Contains(p.History[0].Fields["choices"], "版本乙") || p.Fields["title"] != "" {
		t.Fatal(p)
	}
	e := run.entry(t)
	if err = r.LTXAction(ctx, 1, run.owner, models.LTXAction{Action: "translate", Revision: e.Revision}, RecognizeAVCode); err == nil {
		t.Fatal("待确认不应卡在补译中")
	}
	run.check(t, r.LTXAction(ctx, 1, run.owner, models.LTXAction{Action: "scrape", Revision: e.Revision}, RecognizeAVCode))
	retry, err := r.ClaimAV(ctx)
	run.check(t, err)
	if retry.Site != "javstash" || retry.Mode != "ltx" || retry.Video != j.Video || retry.ID == j.ID {
		t.Fatal(retry)
	}
	crawler.searchResult = crawler.searchResult[:1]
	state, msg = svc.processAV(ctx, r, retry)
	if !strings.Contains(state, "成功") || other.searchCalls == 0 {
		t.Fatal("解决歧义后仍缺字段，应查询候补站", state, msg)
	}
	run.check(t, r.FinishAV(ctx, retry, state, msg))
	run.check(t, svc.translateLTX(ctx, r))
	if run.submitted.Load() != 1 || len(run.entry(t).Attempts) != 1 {
		t.Fatal("补刮重复入盘")
	}
}

func TestLTXTaggedSource(t *testing.T) {
	for _, tc := range []struct {
		name, other string
		review      bool
	}{
		{"【ABC-001】【JA0.13.0-LTX/D】【6.5G】.mp4", "", false},
		{"ABC-001【JA0.13.0-LTX/D】XYZ-456.mp4", "", true},
		{"ABC-001【JA0.13.0-LTX/D】.mp4", "ABC-001【JA0.14.0-LTX/D】.mp4", true},
		{"ABC-001_LTX_60FPS.VFI_98T.mp4", "", false},
		{"ABC-001_LTX_98T.mp4", "ABC-001-LTX-98T.mp4", false},
		{"ABC-001_XYZ-456_LTX_98T.mp4", "", true},
		{"ABC-001_2_LTX_98T.mp4", "", true},
		{"ABC-001_LTX_98T", "", false},
		{"ABC-001_XYZ-456_LTX_98T", "", true},
		{"ABC-001_2_LTX_98T", "", true},
		{"ABC-001_LTX_98T.mp4", "ABC-001_LTX_60FPS.VFI_98T.mp4", true},
		{"ABC-001_LTX_98T.mp4", "ABC-001-LTX-BD-98T.mp4", true},
		{"ABC-001_LTX_98T.mp4", "ABC-001-4K_LTX_98T.mp4", true},
	} {
		t.Run(tc.name+"+"+tc.other, func(t *testing.T) {
			run := setupLTXDrive(t, "ed2k", false)
			primary := "ed2k://|file|" + tc.name + "|8589934592|" + strings.Repeat("a", 32) + "|/"
			if !strings.HasSuffix(tc.name, ".mp4") {
				primary = strings.Replace(testMagnet, "ABC-001", tc.name, 1)
			}
			links := primary
			if tc.other != "" {
				links += " | ed2k://|file|" + tc.other + "|4294967296|" + strings.Repeat("b", 32) + "|/"
			}
			syncLTXFixture(t, run.r, sampleHeader+"ABC-001,原题,中文,甲乙,2025-01-01,片商,,,4.1,2,"+links+",,,导演\n")
			w, err := run.r.ClaimLTX(run.ctx, RecognizeAVCode)
			run.check(t, err)
			if tc.review {
				if e := run.entry(t); w != nil || e.State != "review" || e.TaskID != nil || len(e.Attempts) != 0 {
					t.Fatal(e)
				}
			} else if w == nil || w.Task.DeclaredName != tc.name || w.Task.SourceURL != primary {
				t.Fatal("未按原文件名和原链接选源")
			}
		})
	}
}

func TestLTXChooseVersion(t *testing.T) {
	run := setupLTXDrive(t, "ed2k", false)
	ctx, r := run.ctx, run.r
	syncLTXFixture(t, r, sampleHeader+"ABC-001,原题,中文,甲乙,2025-01-01,片商,,,4.1,2,"+testED2K+" | ed2k://|file|ABC-001-4K.mp4|8589934592|"+strings.Repeat("c", 32)+"|/,,,导演\n")
	w, err := r.ClaimLTX(ctx, RecognizeAVCode)
	run.check(t, err)
	e := run.entry(t)
	if w != nil || e.State != "review" || e.TaskID != nil {
		t.Fatal(e)
	}
	var id int64
	run.check(t, run.db.QueryRow(ctx, "SELECT id FROM ltx_links WHERE file_name='ABC-001-4K.mp4' AND active").Scan(&id))
	run.check(t, r.LTXAction(ctx, 1, run.owner, models.LTXAction{Action: "ingest", Revision: e.Revision, LinkID: id}, RecognizeAVCode))
	if w = run.claim(t); w.Task.DeclaredName != "ABC-001-4K.mp4" {
		t.Fatal("未采用管理员选择")
	}
}

func TestLTXQuotaRefreshAndRetry(t *testing.T) {
	ctx := context.Background()
	db := avTestDB(t)
	r := repository.NewVideoRepository(db)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string) { t.Helper(); _, err := db.Exec(ctx, sql); check(err) }
	d := &ltxDriveFake{entries: map[string]cloud.DriveFile{}}
	target, err := resolveLTXTarget(ctx, d, "56", true)
	check(err)
	check(r.SaveLTXTarget(ctx, models.CloudTarget{}, target))
	session := &fakeCloudSession{quota: cloud.Quota{Total: 5000, SurplusKnown: true, Surplus: 3000}, submitResult: cloud.SubmitResult{State: true}}
	account := "56"
	calls := 0
	svc := &CloudDownloadService{ensureSession: func(context.Context) (cloudSession, cloud.State, error) {
		calls++
		return session, cloud.State{LoggedIn: true, UserID: account}, nil
	}}
	check(svc.refreshLTXQuota(ctx, r))
	if calls != 0 {
		t.Fatal("两个自动开关都关闭时不查询 115")
	}
	exec(`UPDATE ltx_settings SET auto_new=true,daily_limit=1,owner_id=gen_random_uuid();
 INSERT INTO ltx_resources(code,historical) VALUES('ABC-111',false);
 INSERT INTO ltx_links(resource_id,protocol,info_hash,raw_url,file_name)
 SELECT 1,'ed2k',md5(i::text),'ed2k://|file|ABC-111.mp4|'||(i*1000000000)||'|'||md5(i::text)||'|/','ABC-111.mp4' FROM generate_series(1,2)i`)
	check(r.CheckLTXLibrary(ctx, RecognizeAVCode))
	check(svc.refreshLTXQuota(ctx, r))
	check(svc.refreshLTXQuota(ctx, r))
	if calls != 1 {
		t.Fatal("余额未过期时不应重复查询")
	}
	exec("UPDATE ltx_settings SET quota_checked_at=now()-interval '6 minutes'")
	session.quotaErr = context.DeadlineExceeded
	if svc.refreshLTXQuota(ctx, r) == nil {
		t.Fatal("查询失败应报告错误")
	}
	claim := func(want bool) *repository.LTXWork {
		t.Helper()
		exec("UPDATE ltx_settings SET next_submit=now(); UPDATE ltx_entries SET due=now()")
		w, err := r.ClaimLTX(ctx, RecognizeAVCode)
		check(err)
		if (w != nil) != want {
			t.Fatal("认领结果不符", want, w)
		}
		return w
	}
	claim(false)
	session.quotaErr = nil
	account = "78"
	check(svc.refreshLTXQuota(ctx, r))
	claim(false)
	account = "56"
	check(svc.refreshLTXQuota(ctx, r))
	w := claim(true)
	poll := func(w *repository.LTXWork, state string) {
		t.Helper()
		res, err := svc.pollLTX(ctx, r, d, w.Task, w.Code, 0, w.Lease)
		check(err)
		if res.State != state {
			t.Fatal(state, res)
		}
		check(r.FinishLTX(ctx, w, res.State, res.Message))
	}
	session.quota.Surplus = 1500
	poll(w, "waiting")
	if session.submitted != 0 {
		t.Fatal("不能越过预留线")
	}
	claim(false)
	session.quota.Surplus = 2800
	exec("UPDATE ltx_settings SET quota_checked_at=now()-interval '6 minutes'")
	check(svc.refreshLTXQuota(ctx, r))
	poll(claim(true), "downloading")
	session.findTask = &cloud.Task{InfoHash: w.Task.InfoHash, WPPathID: target.ID, Status: "failed"}
	poll(claim(true), "failed")
	session.findTask = nil
	retry := claim(true)
	if retry.Task.ID == w.Task.ID {
		t.Fatal("应使用备用来源")
	}
	poll(retry, "downloading")
	o, err := r.LTXOverview(ctx)
	check(err)
	if session.submitted != 2 || o.Stats["daily_used"] != 1 || o.Stats["monthly_used"] != 2 || o.Stats["daily_left"] != 0 {
		t.Fatal("备用来源应消耗第二次提交，但仍共用一个番号名额", o)
	}
}
