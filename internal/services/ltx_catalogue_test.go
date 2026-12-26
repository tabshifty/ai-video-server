package services

import (
	"context"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"video-server/internal/models"
	"video-server/internal/repository"
)

const sampleHeader = "code,title,title_zh,actors,date,maker,cover,url,score,votes,links,shot,added_at,director\r\n"
const testED2K = "ed2k://|file|ABC-001.mp4|2000000000|aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa|/"
const testMagnet = "magnet:?xt=urn:btih:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&dn=ABC-001"
const sampleLTX = "ABC-001,\"hello,\nworld\",示例,甲 | 乙,2024-02-01,发行商,,,4.12,2," + testED2K + " | bad | " + testMagnet + " | " + testED2K + ",,,导演\n"

func TestLTXCSV(t *testing.T) {
	items, err := parseLTXCSV([]byte("\ufeff" + sampleHeader + sampleLTX))
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	r := items[0]
	if r.Title != "hello,\nworld" || r.AddedAt != "" || len(r.Links) != 3 || r.Links[0].RawURL != testED2K || r.Links[1].Error == "" || r.Links[2].Protocol != "magnet" || r.Links[2].SizeBytes != nil {
		t.Fatal(r)
	}
	body, err := json.Marshal(r)
	if err != nil || strings.Contains(string(body), "aaaaaaa") || strings.Contains(string(body), "magnet:") {
		t.Fatal("链接泄露或序列化错误", err)
	}
	for label, in := range map[string]string{"空表": sampleHeader, "坏编码": sampleHeader + sampleLTX + "\xff", "截断": sampleHeader + "A,B,C", "坏日期": sampleHeader + strings.Replace(sampleLTX, "2024-02-01", "2024-02-31", 1), "坏列": strings.Replace(sampleHeader, "title", "title_zh", 1) + sampleLTX, "重复": sampleHeader + sampleLTX + sampleLTX} {
		t.Run(label, func(t *testing.T) {
			if _, err := parseLTXCSV([]byte(in)); err == nil {
				t.Fatal("异常快照被接受")
			}
		})
	}
}

func TestLTXProxySettings(t *testing.T) {
	cipher, err := NewPasswordVaultCipher("ltx-tests")
	if err != nil {
		t.Fatal(err)
	}
	cfg := models.LTXSyncSettings{Time: "09:00", ProxyEnabled: true, ProxyURL: "http://localhost:8123"}
	draft, err := BuildLTXSettings(models.LTXSyncSettings{}, LTXSettingsInput{LTXSyncSettings: cfg, ProxyUser: "alice", ProxyPassword: "secret"}, cipher)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(draft)
	if err != nil || !draft.HasProxyAuth || strings.Contains(string(b), "alice") || strings.Contains(string(b), "secret") || strings.Contains(draft.ProxyAuth, "secret") {
		t.Fatal("代理凭据回显", err)
	}
	cfg.ProxyURL = "http://localhost:8124"
	if _, err := BuildLTXSettings(draft, LTXSettingsInput{LTXSyncSettings: cfg}, cipher); err == nil {
		t.Fatal("代理变更不得复用其他代理的凭据")
	}
	cfg.ProxyURL = "https://user:pass@localhost"
	if _, err := BuildLTXSettings(models.LTXSyncSettings{}, LTXSettingsInput{LTXSyncSettings: cfg}, cipher); err == nil {
		t.Fatal("不接受带凭据的地址")
	}
}

type ltxRoute func(req *http.Request) (*http.Response, error)

func (f ltxRoute) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func ltxTestClient(t *testing.T, body string) *http.Client {
	t.Helper()
	digest := sha1.Sum([]byte(fmt.Sprintf("blob %d\x00%s", len(body), body)))
	sha := fmt.Sprintf("%x", digest)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/liqman/ltx-catalogue/contents/data/ltx_catalogue.csv":
			fmt.Fprintf(w, `{"path":"data/ltx_catalogue.csv","type":"file","size":%d,"sha":%q}`, len(body), sha)
		case "/repos/liqman/ltx-catalogue/git/blobs/" + sha:
			if r.Header.Get("Accept") != "application/vnd.github.raw+json" {
				t.Error("没有按对象读取原文")
			}
			io.WriteString(w, body)
		default:
			t.Errorf("意外的地址 %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(server.Close)
	return &http.Client{Transport: ltxRoute(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "api.github.com" || req.URL.Scheme != "https" || req.Header.Get("Authorization") != "" || req.Header.Get("Proxy-Authorization") != "" {
			t.Fatal("来源或请求凭据越界")
		}
		r := req.Clone(req.Context())
		r.URL.Scheme = "http"
		r.URL.Host = server.Listener.Addr().String()
		return server.Client().Transport.RoundTrip(r)
	})}
}

func TestLTXCatalogueSync(t *testing.T) {
	db := avTestDB(t)
	repo := repository.NewVideoRepository(db)
	ctx := context.Background()
	run := func(body string) models.LTXSyncRun {
		t.Helper()
		queued, err := repo.QueueLTXSync(ctx)
		if err != nil {
			t.Fatal(err)
		}
		current, err := repo.ClaimLTXSync(ctx, time.Now())
		if err != nil || queued.ID != current.ID {
			t.Fatal(err, queued, current)
		}
		cfg, err := repo.LTXSyncSettings(ctx)
		if err != nil {
			t.Fatal(err)
		}
		reason := syncLTXVersion(ctx, repo, &current, ltxTestClient(t, body), cfg.Version)
		if reason != "" {
			if err := repo.FailLTXSync(ctx, current, reason); err != nil {
				t.Fatal(err)
			}
		}
		all, n, err := repo.LTXSyncRuns(ctx, 1, 10)
		if err != nil || n == 0 || all[0].ID != current.ID || all[0].FinishedAt == nil {
			t.Fatal(err, n, all)
		}
		return all[0]
	}
	baseline := sampleHeader + sampleLTX + strings.Replace(sampleLTX, "ABC-001", "DEF-002", 1)
	initial := run(baseline)
	if initial.Status != "success" || initial.Total != 2 || !initial.Baseline || initial.Added != 0 {
		t.Fatal(initial)
	}
	f := models.LTXCatalogueFilter{Page: 1, PageSize: 10, Query: "abc-001", Scope: "history", Protocol: "ed2k", State: "unchecked", Sort: "score"}
	rows, n, stats, err := repo.LTXCatalogue(ctx, f)
	if err != nil || n != 1 || len(rows) != 1 || len(rows[0].Links) != 3 || stats.Today != 0 || stats.Total != 2 || stats.KnownBytes != 4_000_000_000 {
		t.Fatal(err, n, stats, rows)
	}
	original := rows[0]
	if again := run(baseline); again.Status != "unchanged" || again.Total != 2 || again.Added != 0 {
		t.Fatal(again)
	}
	for _, input := range []string{sampleHeader + sampleLTX + sampleLTX, sampleHeader, sampleHeader + "something"} {
		if failed := run(input); failed.Status != "failed" || failed.Error == "" {
			t.Fatal(failed)
		}
		cfg, err := repo.LTXSyncSettings(ctx)
		if err != nil || cfg.Version != initial.Version {
			t.Fatal(err, cfg)
		}
	}
	changed := sampleHeader + strings.Replace(sampleLTX, "示例", "更新", 1) + strings.Replace(sampleLTX, "ABC-001", "XYZ-003", 1)
	if next := run(changed); next.Added != 1 || next.Removed != 1 || next.Updated != 1 || next.Total != 2 {
		t.Fatal(next)
	}
	f = models.LTXCatalogueFilter{Page: 1, PageSize: 10, Scope: "today"}
	newRows, n, stats, err := repo.LTXCatalogue(ctx, f)
	if err != nil || n != 1 || newRows[0].Code != "XYZ-003" || stats.Today != 1 || newRows[0].Historical {
		t.Fatal(err, n, stats, newRows)
	}
	if restored := run(baseline); restored.Restored != 1 || restored.Removed != 1 || restored.Added != 0 {
		t.Fatal(restored)
	}
	f = models.LTXCatalogueFilter{ID: original.ID, Page: 1, PageSize: 1}
	after, _, _, err := repo.LTXCatalogue(ctx, f)
	if err != nil || len(after) != 1 || !after[0].FirstSeenAt.Equal(original.FirstSeenAt) || after[0].Links[0].ID != original.Links[0].ID {
		t.Fatal(err, after)
	}
	_, err = db.Exec(ctx, `INSERT INTO ltx_entries(resource_id,state,effective_code,normalized,checked_links)
 SELECT id, CASE WHEN code='ABC-001' THEN 'ignored' ELSE 'failed' END,code||'X',code,links_updated_at
 FROM ltx_resources WHERE active`)
	if err != nil {
		t.Fatal(err)
	}
	// 收录日期分别为今天、过去和缺失，均按原号首次出现计入新增。
	changed = sampleHeader + strings.Replace(sampleLTX, "示例", "更新", 1) +
		strings.Replace(strings.Replace(sampleLTX, "ABC-001", "DEF-002", 1), "bad", strings.ReplaceAll(testMagnet, "aaaa", "bbbb"), 1)
	today := time.Now().In(time.FixedZone("北京时间", 8*3600)).Format(time.DateOnly)
	for i, date := range []string{today, "2000-01-01", ""} {
		line := strings.Replace(sampleLTX, "ABC-001", fmt.Sprintf("NEW-00%d", i+1), 1)
		changed += strings.Replace(line, ",,,导演", ",,"+date+",导演", 1)
	}
	if delta := run(changed); delta.Status != "success" || delta.Added != 3 || delta.Updated != 2 || delta.Total != 5 {
		t.Fatal(delta)
	}
	if replay := run(changed); replay.Status != "unchanged" || replay.Added != 0 || replay.Updated != 0 {
		t.Fatal(replay)
	}
	var preserved bool
	err = db.QueryRow(ctx, `SELECT count(*)=2 AND bool_and(e.effective_code=r.code||'X' AND
 ((r.code='ABC-001' AND e.state='ignored' AND r.links_updated_at=e.checked_links) OR
 (r.code='DEF-002' AND e.state='failed' AND r.links_updated_at>e.checked_links)))
 FROM ltx_entries e JOIN ltx_resources r ON r.id=e.resource_id`).Scan(&preserved)
	if err != nil || !preserved {
		t.Fatal("更新标题不应触发换源，补充链接应保留原任务和管理员的决定", err)
	}
	var count int
	if err := db.QueryRow(ctx, "SELECT (SELECT count(*) FROM videos)+(SELECT count(*) FROM cloud_download_tasks)+(SELECT count(*) FROM av_jobs)").Scan(&count); err != nil || count != 0 {
		t.Fatal(err, count)
	}
}

// 仅显式提供测试代理且使用隔离库时，核对实时上游格式、清单完整性和批量导入。
func TestLTXCatalogueLive(t *testing.T) {
	proxy := os.Getenv("LTX_CATALOGUE_TEST_PROXY")
	if proxy == "" {
		t.Skip("未指定实时 LTX 清单测试代理")
	}
	db := avTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	r := repository.NewVideoRepository(db)
	cfg := models.LTXSyncSettings{Time: "09:00", ProxyEnabled: true, ProxyURL: proxy}
	c, err := ltxClient(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseIdleConnections()
	if _, err = r.QueueLTXSync(ctx); err != nil {
		t.Fatal(err)
	}
	run, err := r.ClaimLTXSync(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if reason := syncLTXVersion(ctx, r, &run, c, ""); reason != "" {
		t.Fatal(reason)
	}
	rows, n, stats, err := r.LTXCatalogue(ctx, models.LTXCatalogueFilter{Page: 1, PageSize: 1})
	if err != nil || n == 0 || n != stats.Total || len(rows) != 1 || stats.Today != 0 {
		t.Fatal(err, n, stats)
	}
	if err := r.CheckLTXLibrary(ctx, RecognizeAVCode); err != nil {
		t.Fatal(err)
	}
	o, err := r.LTXOverview(ctx)
	if err != nil || o.Checking || o.Stats["task_count"] != 0 || o.Stats["total"] != int64(n) {
		t.Fatal(err, o)
	}
	t.Logf("清单 %s，历史 %d 条，大小未知 %d 条，独立编号 %d，待确认 %d", stats.Version, n, stats.UnknownCount, o.Stats["distinct_codes"], o.Stats["review"])
}

func TestLTXSourceIsolation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"登录页面", 200, "<html>private</html>"},
		{"重定向", 302, "private"},
		{"无效版本", 200, `{"sha":"private","type":"file","size":100,"path":"data/ltx_catalogue.csv"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &http.Client{Transport: ltxRoute(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			if _, err := ltxVersion(context.Background(), c); err == nil || strings.Contains(err.Error(), "private") {
				t.Fatal(err)
			}
		})
	}
	delayed := &http.Client{Transport: ltxRoute(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})}
	slow, stop := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer stop()
	if _, err := ltxVersion(slow, delayed); err == nil || !strings.Contains(err.Error(), "超时") {
		t.Fatal("等待代理超时应停止", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := CheckLTXConnection(ctx, models.LTXSyncSettings{}, nil); err == nil {
		t.Fatal("取消请求未生效")
	}
	obj := ltxObject{Size: 20, SHA: strings.Repeat("a", 40)}
	short := &http.Client{Transport: ltxRoute(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("abc"))}, nil
	})}
	if _, err := ltxSnapshot(context.Background(), short, obj); err == nil {
		t.Fatal("截断未拦截")
	}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != "api.github.com:443" || r.Header.Get("Proxy-Authorization") == "" {
			t.Error("代理握手缺失或目标错误")
		}
		w.WriteHeader(http.StatusProxyAuthRequired)
	}))
	defer proxy.Close()
	cipher, err := NewPasswordVaultCipher("tests")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := BuildLTXSettings(models.LTXSyncSettings{}, LTXSettingsInput{LTXSyncSettings: models.LTXSyncSettings{Time: "09:00", ProxyEnabled: true, ProxyURL: proxy.URL}, ProxyUser: "user", ProxyPassword: "private"}, cipher)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = CheckLTXConnection(context.Background(), cfg, cipher); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("代理拒绝后应脱敏并停止", err)
	}
	direct, err := ltxClient(models.LTXSyncSettings{}, nil)
	if err != nil || direct.Transport.(*http.Transport).Proxy != nil {
		t.Fatal("直连不能继承系统代理", err)
	}
}
