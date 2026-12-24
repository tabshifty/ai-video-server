package services

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
)

const testStashID = "0a1cd032-1760-4131-a8f3-d9bf9f6befc3"
const testStashScene = `{"id":"` + testStashID + `","title":"Example Scene","release_date":"2025-01-02","duration":3600,"studio":{"name":"Studio"},"performers":[{"performer":{"name":"Jane Doe"}}],"tags":[{"name":"测试"}],"images":[{"url":"https://stashdb.org/images/example"}]}`

func TestWesternTerm(t *testing.T) {
	for name, want := range map[string]string{
		"/private/Studio.25.01.02.Jane.Doe.1080p.x265.mp4": "Studio 2025-01-02 Jane Doe",
		"Studio - Jane Doe - Example Scene [720p].mkv":     "Studio Jane Doe Example Scene",
		"0123456789abcdef.mp4":                             "",
		"https://dl.115cdn.net/a.mp4?token=private":        "",
	} {
		if got := westernTerm(name); got != want {
			t.Errorf("%q 得到 %q", name, got)
		}
	}
}

func TestStashDB(t *testing.T) {
	s := NewScraperService(nil, "", "", "", "", 0)
	s.ConfigureAVScraperConfig(AVScraperConfig{StashDBAPIKey: "test-only"})
	calls := 0
	s.avHTTPClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://stashdb.org/graphql" || r.Header.Get("ApiKey") != "test-only" || r.Method != "POST" {
			t.Fatal("认证边界错误")
		}
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), "OSHASH") || !strings.Contains(string(b), "9090909090948000") || strings.Contains(string(b), "private") {
			t.Fatal("指纹请求内容不正确")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":{"findScenesBySceneFingerprints":[[` + testStashScene + `]]}}`))}, nil
	})
	hits, e := s.stashScenes(context.Background(), "oshash", "9090909090948000")
	if e != nil || len(hits) != 1 || calls != 1 {
		t.Fatal(e, len(hits))
	}
	h := hits[0]
	if h.Code != "STASHDB:"+testStashID || RecognizeAVCode(h.Code) != h.Code || h.Raw["match_source"] != "oshash" || avFields(h)["runtime"] != "60" || avFields(h)["actors"] != "Jane Doe" || h.PosterURL == "" || h.ReleaseDate != "2025-01-02" {
		t.Fatal(h)
	}
}

// 只读联调仅用合成值，不读取片库或输出响应和凭据。
func TestStashDBLive(t *testing.T) {
	key := os.Getenv("STASHDB_TEST_API_KEY")
	if key == "" {
		t.Skip("未配置只读联调")
	}
	s := NewScraperService(nil, "", "", "", "", 20*time.Second)
	s.ConfigureAVScraperConfig(AVScraperConfig{StashDBAPIKey: key, Timeout: 20 * time.Second})
	for kind, v := range map[string]string{"oshash": "53291398afd13d02", "keyword:stashdb": "NoMatchQueryTest53291398afd13d02", "stashid": testStashID} {
		if _, err := s.stashScenes(context.Background(), kind, v); err != nil {
			t.Error(kind, err)
		}
	}
}

func TestCloudWesternJobs(t *testing.T) {
	ctx := context.Background()
	r := repository.NewVideoRepository(avTestDB(t))
	s := NewScraperService(r, "", "", t.TempDir(), "", time.Second)
	s.ConfigureAVScraperConfig(AVScraperConfig{StashDBAPIKey: "test-only"})
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	reads := 0
	s.avRemoteHash = func(_ context.Context, f cloud.DriveFile) (string, error) {
		reads++
		if f.ID == "21" {
			return "9090909090948000", nil
		}
		return "", errors.New("原画不可用")
	}
	requests := 0
	s.avHTTPClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests++
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "private") || strings.Contains(string(b), "1080p") || strings.Contains(string(b), ".mp4") {
			t.Fatal("向资料站传递了原始信息")
		}
		scene := strings.ReplaceAll(testStashScene, "https://stashdb.org/images/example", "")
		var data string
		switch {
		case strings.Contains(string(b), "9090909090948000"):
			data = `{"findScenesBySceneFingerprints":[[` + scene + `]]}`
		case strings.Contains(string(b), "Studio Jane Doe"):
			data = `{"searchScene":[` + scene + `]}`
		case strings.Contains(string(b), testStashID):
			data = `{"findScene":` + scene + `}`
		default:
			t.Fatal("意外检索方式")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":` + data + `}`))}, nil
	})
	add := func(file, name string) uuid.UUID {
		id, _, e := r.AddCloudVideo(ctx, nil, cloud.DriveFile{ID: file, Account: "private", Pick: "private", Size: 256 * 1024, Name: name}, repository.CloudVideoInput{Type: "av", Site: "western", AVScrape: true}, 0)
		check(e)
		_, sites, e := s.AVPlan(ctx, r, id, "missing", "")
		check(e)
		if len(sites) != 1 || sites[0] != "stashdb" {
			t.Fatal(sites)
		}
		return id
	}
	run := func() string {
		j, e := r.ClaimAV(ctx)
		check(e)
		state, msg := s.processAV(ctx, r, j)
		check(r.FinishAV(ctx, j, state, msg))
		t.Log(state, msg)
		return state
	}
	id := add("21", "0123456789abcdef.mp4")
	if reads != 0 || requests != 0 {
		t.Fatal("计划阶段不应访问云端")
	}
	run()
	p, e := r.AVProfile(ctx, id)
	check(e)
	v, e := r.GetVideoByID(ctx, id)
	check(e)
	if p.Code != "STASHDB:"+testStashID || p.Fields["title"] != "Example Scene" || v.Status != "ready" || v.OSHash != "9090909090948000" || v.OriginalPath != "" || v.TranscodedPath != "" {
		t.Fatal(p.Code, p.Fields, v.OSHash, v.Status)
	}
	check(r.EnqueueAV(ctx, id, uuid.New(), "refresh", ""))
	run()
	if reads != 1 || requests != 2 {
		t.Fatal(reads, requests)
	}
	second := add("22", "Studio.Jane.Doe.1080p.mp4")
	if run() != "待人工确认" {
		t.Fatal("仅文字匹配不应自动采用")
	}
	p, e = r.AVProfile(ctx, second)
	check(e)
	v, e = r.GetVideoByID(ctx, second)
	check(e)
	if p.ID != uuid.Nil || v.Status != "ready" || v.OSHash != "" {
		t.Fatal("待确认不应创建发行或改变播放状态")
	}
	preview, handled, e := s.PreviewCloudWestern(ctx, r, v, "", "")
	check(e)
	if !handled || len(preview.Candidates) != 1 {
		t.Fatal("文件名兜底未命中")
	}
	preview, handled, e = s.PreviewCloudWestern(ctx, r, v, stashDBBase+"/scenes/"+testStashID, "stashdb")
	check(e)
	if !handled || len(preview.Candidates) != 1 || reads != 3 {
		t.Fatal("按编号不应读取原文件")
	}
	c := preview.Candidates[0]
	_, e = s.AdoptAVSelection(ctx, r, second, p, AVSelection{Code: c["av_code"].(string), Key: c["selection_key"].(string), Separate: true})
	check(e)
	p, e = r.AVProfile(ctx, second)
	check(e)
	if p.Fields["title"] != "Example Scene" || p.Code != "STASHDB:"+testStashID {
		t.Fatal(p)
	}
}

func TestWesternEvidence(t *testing.T) {
	h := avScrapeCandidate{Source: "stashdb", ExternalID: testStashID, Code: "STASHDB:" + testStashID, Title: "Test", Raw: map[string]any{"match_source": "oshash"}}
	other := h
	other.Title = "Different"
	for _, scans := range [][]avSiteScan{
		{{hits: []avScrapeCandidate{h, other}}},
		{{hits: []avScrapeCandidate{h}}, {hits: []avScrapeCandidate{other}}},
	} {
		if code, state, msg := westernEvidence(scans, models.AVProfile{}); code != "" || state != "待人工确认" || msg == "" {
			t.Fatal("冲突未拦截")
		}
	}
}

func TestWesternBoundSceneProtection(t *testing.T) {
	h := avScrapeCandidate{Source: "stashdb", ExternalID: testStashID, Code: "STASHDB:" + testStashID, Title: "Test", Raw: map[string]any{"match_source": "oshash"}}
	bound := "STASHDB:" + uuid.NewString()
	_, state, _ := westernEvidence([]avSiteScan{{hits: []avScrapeCandidate{h}}}, models.AVProfile{Code: bound})
	if state != "待人工确认" || !westernSceneConflict(bound, h.Code) || avNumberMatch(bound, h.Code) != avMatchNone || avNumberMatch("TPDB:a-b", "TPDB:ab") != avMatchNone {
		t.Fatal("不同场景不应被当作同一发行")
	}
}

func TestWesternHashSources(t *testing.T) {
	s := NewScraperService(nil, "", "", "", "", 0)
	s.ConfigureAVScraperConfig(AVScraperConfig{StashDBAPIKey: "test-only", ThePornDBAPIToken: "other"})
	calls := 0
	s.avHTTPClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		var body string
		switch r.URL.Host {
		case "stashdb.org":
			if r.Header.Get("Authorization") != "" || r.Header.Get("ApiKey") != "test-only" {
				t.Fatal("StashDB 凭据错误")
			}
			body = `{"data":{"findScenesBySceneFingerprints":[[]]}}`
		case "api.theporndb.net":
			if r.Header.Get("ApiKey") != "" || r.Header.Get("Authorization") != "Bearer other" || r.URL.Path != "/scenes/hash/9090909090948000" {
				t.Fatal("ThePornDB 凭据或路径错误")
			}
			body = `{"data":{"slug":"example","title":"Example Scene"}}`
		default:
			t.Fatal("不应访问其他站点")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	w := westernInput{sites: []string{"stashdb", "theporndb"}, video: models.Video{OSHash: "9090909090948000"}}
	scans := s.westernSearch(context.Background(), nil, w, "")
	code, state, _ := westernEvidence(scans, models.AVProfile{})
	if code != "TPDB:example" || state != "" || calls != 2 {
		t.Fatal(code, state, calls)
	}
}

func TestStashDBRedirect(t *testing.T) {
	s := NewScraperService(nil, "", "", "", "", 0)
	s.ConfigureAVScraperConfig(AVScraperConfig{StashDBAPIKey: "test-only", SiteURLs: map[string]string{"stashdb": "https://example.org"}})
	calls := 0
	s.avHTTPClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "stashdb.org" {
			t.Fatal("凭据流向其他站点")
		}
		return &http.Response{StatusCode: 307, Header: http.Header{"Location": {"https://example.org"}}, Body: io.NopCloser(strings.NewReader("test-only"))}, nil
	})
	_, e := s.stashScenes(context.Background(), "keyword:stashdb", "example")
	if calls != 1 || e == nil || strings.Contains(e.Error(), "test-only") {
		t.Fatal("未阻止跳转或未隐藏密钥")
	}
}

func TestWesternRangeHash(t *testing.T) {
	const size = 256 * 1024
	calls := 0
	open := func(ctx context.Context, start, end int64) (io.ReadCloser, error) {
		want := int64(calls * 192 * 1024)
		calls++
		if start != want || end != want+65535 {
			t.Fatal(start, end)
		}
		return io.NopCloser(strings.NewReader(strings.Repeat("B", 65536))), nil
	}
	h, e := westernRangeHash(context.Background(), size, open)
	if e != nil || h != "9090909090948000" || calls != 2 {
		t.Fatal(h, e, calls)
	}
	h, e = westernRangeHash(context.Background(), size, func(context.Context, int64, int64) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("短响应")), nil
	})
	if h != "" || !errors.Is(e, io.ErrUnexpectedEOF) {
		t.Fatal("不完整的响应不应生成指纹")
	}
}
