package services

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"video-server/internal/models"
)

type adviceTransport func(*http.Request) (*http.Response, error)

func (fn adviceTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }
func adviceReply(contentType, body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestArchiveAssistantEndpoint(t *testing.T) {
	for input, want := range map[string]string{
		"https://gateway.example.com/":                    "https://gateway.example.com/v1",
		"https://gateway.example.com/team/v1/":            "https://gateway.example.com/team/v1",
		"https://gateway.example.com/v1/chat/completions": "https://gateway.example.com/v1",
		"https://gateway.example.com/v1/responses":        "https://gateway.example.com/v1",
		"https://user:pw@host.com":                        "", "http://invalid.com": "", "https://127.0.0.1:443/v1": "", "https://[::1]": "", "https://10.0.0.5": "", "https://169.254.169.254": "", "https://gateway.example.com?key=abc": "", "https://gateway.example.com/a/../b": "", "https://localhost/": ""} {
		got, err := assistantBase(input)
		if got != want || (err == nil) != (want != "") {
			t.Fatalf("%s: got %s, %v", input, got, err)
		}
	}
}
func TestArchiveAssistantProtocols(t *testing.T) {
	for _, protocol := range []string{"chat", "responses"} {
		t.Run(protocol, func(t *testing.T) {
			a := &ArchiveAssistant{client: &http.Client{Transport: adviceTransport(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Authorization") != "Bearer test-only" {
					t.Fatal("authorization")
				}
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatal(err)
				}
				var body map[string]any
				if err = json.Unmarshal(raw, &body); err != nil {
					t.Fatal(err)
				}
				if body["stream"] != true || body["model"] != "chosen" {
					t.Fatalf("model selection: %v", body)
				}
				if !strings.Contains(string(raw), "episode") || !strings.Contains(string(raw), "prefix") {
					t.Fatal("同一次生成请求必须包含分组和标题策略")
				}
				if protocol == "chat" {
					if r.URL.Path != "/v1/chat/completions" || body["messages"] == nil || body["input"] != nil {
						t.Fatal("chat request")
					}
					return adviceReply("text/event-stream", "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"ignore\",\"content\":\"{}\"},\"finish_reason\":\"stop\"}]}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":100,\"completion_tokens\":50,\"prompt_tokens_details\":{\"cached_tokens\":20},\"completion_tokens_details\":{\"reasoning_tokens\":30}}}\n\ndata: [DONE]\n\n"), nil
				}
				if r.URL.Path != "/v1/responses" || body["input"] == nil || body["messages"] != nil || body["store"] != false {
					t.Fatal("responses request")
				}
				return adviceReply("text/event-stream", "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"{}\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"usage\":{\"input_tokens\":100,\"output_tokens\":50,\"input_tokens_details\":{\"cached_tokens\":20},\"output_tokens_details\":{\"reasoning_tokens\":30}}}}\n\n"), nil
			})}}
			cfg := ArchiveAISettings{BaseURL: "https://example.com/v1", Protocol: protocol, Model: "chosen", Prices: &ArchiveAIPrices{Input: 1, Output: 2, CacheRead: 0.5}}
			content, usage, err := a.complete(context.Background(), cfg, "test-only", []byte("[]"))
			if err != nil || content != "{}" || usage == nil || usage.Input != 100 || usage.Output != 50 || usage.Reasoning != 30 || usage.Cost == nil || *usage.Cost != 0.00019 {
				t.Fatalf("%q, %+v, %v", content, usage, err)
			}
		})
	}
}

func assistantFixture() (ArchiveWorkspaceDraft, []models.ArchiveImportFileListItem) {
	var fs []models.ArchiveImportFileListItem
	for i, p := range []string{"秘密甲/图片/01.jpg", "秘密甲/短/隐私001.mp4", "秘密甲/长/隐私002.mp4", "秘密乙/20260809/秘密乙001.mp4"} {
		kind := "video"
		if i == 0 {
			kind = "image"
		}
		fs = append(fs, models.ArchiveImportFileListItem{ID: uuid.New(), EntryType: "file", RelativePath: p, MediaKind: kind, Status: "pending"})
	}
	d := newArchiveWorkspace(models.ArchiveImportBatch{Title: "内部标题"}, fs, nil, true)
	return d, fs
}

func TestArchiveAssistantAnonymousPlan(t *testing.T) {
	d, files := assistantFixture()
	units, skipped := assistantUnits(d, files, nil)
	raw, err := json.Marshal(units)
	if err != nil || len(units) != 4 || skipped != 0 {
		t.Fatalf("%s %v", raw, err)
	}
	for _, secret := range []string{"秘密", "隐私", "内部标题", "20260809", "mp4", "jpg", files[0].ID.String(), d.Groups[0].ID} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("raw name leaked: %s", raw)
		}
	}
	good := "{\"groups\":[{\"ids\":[\"G1\"],\"scope\":\"source\"},{\"ids\":[\"G2\"],\"scope\":\"source\"},{\"ids\":[\"G3\"],\"scope\":\"source\"},{\"ids\":[\"G4\"],\"scope\":\"source\"}]}"
	rows, err := assistantGroups(units, good)
	if err != nil || len(rows) != 3 || rows[1].Count != 2 {
		t.Fatalf("%+v %v", rows, err)
	}
	for _, wrong := range []string{"{}", strings.Replace(good, "G2", "G1", 1), strings.Replace(good, "G1", "G9", 1), strings.Replace(good, "source", "custom", 1),
		"{\"groups\":[{\"ids\":[\"G1\",\"G2\",\"G3\",\"G4\"],\"scope\":\"source\"}]}",
		"{\"groups\":[{\"ids\":[\"G1\"],\"scope\":\"source\"},{\"ids\":[\"G2\",\"G3\",\"G4\"],\"scope\":\"source\"}]}"} {
		if _, err := assistantGroups(units, wrong); err == nil {
			t.Fatal("accepted invalid grouping", wrong)
		}
	}
	d.Groups[0].Name = "人工"
	item := d.Files[files[1].ID.String()]
	item.Excluded = true
	d.Files[files[1].ID.String()] = item
	files[2].LinkedVideoID = &files[2].ID
	units, skipped = assistantUnits(d, files, map[string]bool{files[3].ID.String(): true})
	if len(units) != 0 || skipped != 4 {
		t.Fatal("protected groups")
	}
}

func TestArchiveAssistantTitleRules(t *testing.T) {
	d, files := assistantFixture()
	node := d.Files[files[1].ID.String()]
	node.Name = "EP0098.mp4"
	d.Files[files[1].ID.String()] = node
	units, _ := assistantUnits(d, files, nil)
	raw, err := json.Marshal(units)
	if err != nil || !strings.Contains(string(raw), `"episodes":1`) || strings.Contains(string(raw), "0098") {
		t.Fatalf("只发送计数: %s %v", raw, err)
	}
	for _, tc := range []struct{ name, title, mode string }{
		{"完整", `{"base":"source","episode":"prefix","number":"uniform"}`, "prefix"},
		{"部分非法", `{"base":"随意编造","episode":"filename","text":"随意编造","bad":33}`, "filename"},
		{"遗漏", `null`, ""},
		{"格式不符", `"随意编造"`, ""},
		{"禁止抹掉分集", `{"episode":"uniform","text":"uniform"}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			content := `{"groups":[{"ids":["G1"],"scope":"source"},{"ids":["G2"],"scope":"source","title":` + tc.title + `},{"ids":["G3"],"scope":"source"},{"ids":["G4"],"scope":"source"}]}`
			rows, err := assistantGroups(units, content)
			if err != nil || len(rows) != 3 || rows[1].Title != "内部标题 · 秘密甲" || len(rows[1].Sources) != 2 {
				t.Fatalf("标题无效时仍保留合法分组: %+v %v", rows, err)
			}
			s := rows[1].Sources
			if s[0].ID != units[1].groupID || s[0].Rules["episode"] != tc.mode || len(s[1].Rules) != 0 || s[0].Rules["text"] != "" {
				t.Fatalf("不得将错误建议或相邻目录的规则带入: %+v", s)
			}
			got, err := json.Marshal(rows)
			if err != nil || strings.Contains(string(got), "随意编造") {
				t.Fatal("模型自由文本进入了预览")
			}
		})
	}
}

func TestArchiveAssistantSubsetTitle(t *testing.T) {
	for _, tc := range []struct{ parent, child, want string }{
		{"旅行合集", "海边", "旅行合集 · 海边"},
		{"旅行合集 · 海边", "海边 · EP01", "旅行合集 · 海边 · EP01"},
		{"旅行合集 · 海边", "旅行合集-海边-日落", "旅行合集 · 海边 · 日落"},
		{"旅行合集 · 海边", "海边日落", "旅行合集 · 海边日落"},
		{"旅行合集 · 海边", "旅行合集海边日落", "旅行合集 · 海边日落"},
		{"旅行合集 · 海边", "旅行合集", "旅行合集 · 海边"},
		{"海边", "海边", "海边"},
		{"", "湖畔", "湖畔"},
	} {
		if got := assistantChildTitle(tc.parent, tc.child); got != tc.want {
			t.Errorf("%q + %q: %q", tc.parent, tc.child, got)
		}
	}
}

func TestArchiveAssistantProtectedTitles(t *testing.T) {
	parent, mode, custom := "旅行合集", "uniform", "手工标题"
	for _, tc := range []struct {
		name, id, choice, base string
		valid                  bool
	}{
		{"保护已有标题", "custom", "prefix", "海边", false},
		{"保护显式继承模式", "manual", "uniform", "海边", false},
		{"拒绝未知文件", "missing", "filename", "海边", false},
		{"拒绝未知模式", "target", "任意标题", "海边", false},
		{"拒绝控制符", "target", "uniform", "海\n边", false},
		{"拒绝拼接后超长", "target", "prefix", strings.Repeat("长", 198), false},
		{"保留继承的手工模式", "target", "uniform", "旅行合集 · 海边", true},
		{"组合后的标题", "target", "prefix", "旅行合集 · 海边", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := ArchiveWorkspaceDraft{
				Groups: []ArchiveWorkspaceGroup{{ID: "new", Config: ArchiveWorkspaceConfig{Title: &parent}}},
				Files: map[string]ArchiveWorkspaceFile{
					"custom": {GroupID: "new", Config: ArchiveWorkspaceConfig{Title: &custom}},
					"manual": {GroupID: "new", Config: ArchiveWorkspaceConfig{TitleMode: &mode}},
					"target": {GroupID: "new", Name: "海边日落.mp4"},
				},
			}
			p := &ArchiveAIPreview{Groups: []ArchiveAIGroup{{Kind: "video"}}, titles: []*ArchiveAITitleSelection{{
				Uniform: tc.base, Choices: map[string]string{tc.id: tc.choice},
			}}}
			err := applyAssistantTitles(&d, p)
			if (err == nil) != tc.valid {
				t.Fatalf("校验结果不符: %v", err)
			}
			if tc.valid {
				want := tc.base
				if tc.choice == "prefix" {
					want = "旅行合集 · 海边日落"
				}
				got := d.Files["target"].Config.Title
				if got == nil || *got != want || *d.Groups[0].Config.Title != parent || d.Files["manual"].Config.Title != nil || *d.Files["custom"].Config.Title != custom {
					t.Fatalf("单文件建议不应影响手工标题或原先继承的标题: %+v", d)
				}
			}
		})
	}
}

func TestArchiveAssistantIncompleteAndNormalReplies(t *testing.T) {
	for _, tc := range []struct {
		name, protocol, contentType, body string
		valid                             bool
	}{
		{"普通Chat", "chat", "application/json", `{"choices":[{"message":{"content":"{}"},"finish_reason":"stop"}]}`, true},
		{"截断Chat", "chat", "text/event-stream", `data: {"choices":[{"delta":{"content":"{}"},"finish_reason":"length"}]}`, false},
		{"没有完成事件", "responses", "text/event-stream", `data: {"type":"response.output_text.delta","delta":"{}"}`, false},
		{"未正常结束", "responses", "text/event-stream", `data: {"type":"response.incomplete"}`, false},
		{"渠道错误", "responses", "application/json", `{"error":{"message":"private-key"}}`, false},
		{"不重复拼接最终内容", "responses", "text/event-stream", `data: {"type":"response.output_text.delta","delta":"{}"}

data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{}"}]}]}}
`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := adviceReply(tc.contentType, tc.body)
			defer resp.Body.Close()
			got, usage, err := readAssistantReply(resp, ArchiveAISettings{Protocol: tc.protocol})
			if (err == nil) != tc.valid || (tc.valid && got != "{}") || usage != nil || err != nil && strings.Contains(err.Error(), "private-key") {
				t.Fatalf("got %q, %+v, %v", got, usage, err)
			}
		})
	}
}

func TestArchiveAssistantDoesNotRetryOrExposeProviderErrors(t *testing.T) {
	for _, status := range []int{302, 401, 429, 500} {
		calls := 0
		a := NewArchiveAssistant(nil, nil)
		a.client.Transport = adviceTransport(func(req *http.Request) (*http.Response, error) {
			calls++
			resp := adviceReply("application/json", req.Header.Get("Authorization"))
			resp.StatusCode = status
			resp.Header.Set("Location", "https://other.example/v1/models")
			return resp, nil
		})
		_, err := a.models(context.Background(), "https://channel.example/v1", "private-key")
		if err == nil || strings.Contains(err.Error(), "private-key") || calls != 1 {
			t.Fatal(status, err, calls)
		}
	}
}

func TestArchiveAssistantBatchSummary(t *testing.T) {
	var files []models.ArchiveImportFileListItem
	for _, group := range []struct {
		folder string
		n      int
	}{
		{"甲/图片", 19}, {"甲/Vlog", 8}, {"甲/短", 12}, {"甲/长", 11}, {"乙", 11}, {"乙/乙20261001", 2}, {"乙/乙20261002", 2}, {"乙/乙20261003", 2}, {"丙/短", 53}, {"丙/长", 8},
	} {
		kind, ext := "video", ".mp4"
		if group.folder == "甲/图片" {
			kind, ext = "image", ".jpg"
		}
		for i := 1; i <= group.n; i++ {
			files = append(files, models.ArchiveImportFileListItem{ID: uuid.New(), EntryType: "file", MediaKind: kind, Status: "pending", RelativePath: group.folder + "/" + strconv.Itoa(i) + ext})
		}
	}
	d := newArchiveWorkspace(models.ArchiveImportBatch{Title: "素材"}, files, nil, true)
	units, skipped := assistantUnits(d, files, nil)
	if len(units) != 10 || skipped != 0 {
		t.Fatalf("unexpected units: %+v / %d", units, skipped)
	}
	groups, err := assistantGroups(units, `{"groups":[{"ids":["G9","G10"],"scope":"source"},{"ids":["G4","G3","G2"],"scope":"source"},{"ids":["G5","G6","G7","G8"],"scope":"source"},{"ids":["G1"],"scope":"source","review":true}]}`)
	if err != nil || len(groups) != 4 {
		t.Fatal(err, groups)
	}
	for i, n := range []int{19, 31, 17, 61} {
		if groups[i].Count != n {
			t.Fatal(groups)
		}
	}
	if !groups[0].Review || groups[0].Kind != "image" || groups[2].Collection != "乙" {
		t.Fatal(groups)
	}
}

func TestArchiveAssistantPriceDetails(t *testing.T) {
	p := &ArchiveAIPrices{Input: 1, Output: 2, CacheRead: 0.5, CacheWrite: 0.25}
	u := assistantCounters{Prompt: 100, Completion: 50, PromptDetails: assistantDetails{Cached: 20, Written: 20}}
	got := u.usage(p)
	if got.Cost == nil || *got.Cost != 0.000175 || u.usage(nil).Cost != nil {
		t.Fatal(got)
	}
	u.PromptDetails.Written = 90
	if u.usage(p).Cost != nil {
		t.Fatal("缓存量超出输入时不能显示费用")
	}
}
