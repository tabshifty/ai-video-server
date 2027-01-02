package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"video-server/internal/services"
)

type workspaceHandlerStub struct {
	archiveImportService
	err       error
	version   int64
	guardErr  error
	guardKind string
	released  bool
}

func TestArchiveAssistantTitleRequestLimits(t *testing.T) {
	router := gin.New()
	(&API{archiveAssistant: services.NewArchiveAssistant(nil, nil)}).registerArchiveAssistant(router.Group("/admin"))
	path := "/admin/archive-import/batches/" + uuid.NewString() + "/workspace/assistant/"
	oldPage := httptest.NewRecorder()
	router.ServeHTTP(oldPage, httptest.NewRequest("POST", path+"preview", strings.NewReader(`{"version":1}`)))
	if !strings.Contains(oldPage.Body.String(), "请刷新页面") {
		t.Fatal("旧版匿名页面不能发送真实名称", oldPage.Body.String())
	}
	choices := map[string]string{}
	for i := 0; i < 500; i++ {
		choices[uuid.NewString()] = "prefix"
	}
	body, err := json.Marshal(map[string]any{"id": uuid.NewString(), "titles": []services.ArchiveAITitleSelection{{Uniform: "旅行合集", Choices: choices}}})
	if err != nil || len(body) <= 16<<10 {
		t.Fatal("测试清单过短", err)
	}
	for endpoint, want := range map[string]string{"apply": "建议已过期", "preview": "批次或草稿版本无效"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("POST", path+endpoint, strings.NewReader(string(body))))
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("%s: %s", endpoint, rec.Body.String())
		}
	}
}

func (s *workspaceHandlerStub) GetArchiveWorkspace(context.Context, uuid.UUID) (services.ArchiveWorkspaceResponse, error) {
	return services.ArchiveWorkspaceResponse{Version: 7}, s.err
}
func (s *workspaceHandlerStub) SaveArchiveWorkspace(_ context.Context, _ uuid.UUID, in services.ArchiveWorkspaceSave) (services.ArchiveWorkspaceResponse, error) {
	s.version = in.Version
	return services.ArchiveWorkspaceResponse{Version: in.Version + 1}, s.err
}
func (s *workspaceHandlerStub) PreviewArchiveFolders(_ context.Context, _ uuid.UUID, in services.ArchiveWorkspaceSubmit) (services.ArchiveFolderPreview, error) {
	s.version = in.Version
	return services.ArchiveFolderPreview{}, s.err
}
func (s *workspaceHandlerStub) SubmitArchiveWorkspace(_ context.Context, _ uuid.UUID, in services.ArchiveWorkspaceSubmit) (services.ArchiveWorkspaceResponse, error) {
	s.version = in.Version
	if in.SubmissionID != nil {
		return services.ArchiveWorkspaceResponse{Receipt: &services.ArchiveSubmissionReceipt{SubmissionID: *in.SubmissionID, Accepted: 2}}, s.err
	}
	return services.ArchiveWorkspaceResponse{}, s.err
}
func (s *workspaceHandlerStub) GenerateArchiveWorkspaceGroups(_ context.Context, _ uuid.UUID, v int64) (services.ArchiveWorkspaceResponse, error) {
	s.version = v
	return services.ArchiveWorkspaceResponse{Version: v + 1}, s.err
}
func (s *workspaceHandlerStub) AcquireLegacyWorkspaceGuard(_ context.Context, kind string, _ uuid.UUID) (func(), error) {
	s.guardKind = kind
	return func() { s.released = true }, s.guardErr
}

func TestArchiveWorkspaceRoutesWithoutLegacyOrganization(t *testing.T) {
	router := gin.New()
	(&API{}).Register(router)
	const workspace = "/api/v1/admin/archive-import/batches/:id/workspace"
	routes := make(map[string]bool)
	for _, route := range router.Routes() {
		routes[route.Method+" "+route.Path] = true
	}
	if routes["POST "+workspace+"/organize"] {
		t.Fatal("智能整理和千问复核已暂停，不应注册预览接口")
	}
	for _, key := range []string{
		"GET " + workspace,
		"PUT " + workspace,
		"POST " + workspace + "/submit",
		"POST " + workspace + "/batch-preview",
		"POST " + workspace + "/generate-groups",
		"GET /api/v1/admin/archive-import/assistant",
		"PUT /api/v1/admin/archive-import/assistant",
		"POST /api/v1/admin/archive-import/assistant/models",
		"POST " + workspace + "/assistant/preview",
		"POST " + workspace + "/assistant/apply",
		"POST " + workspace + "/assistant/collections",
		"POST /api/v1/admin/archive-import/upload",
	} {
		if !routes[key] {
			t.Errorf("缺少压缩包接口 %s", key)
		}
	}
}

func TestArchiveWorkspaceRejectsOrganizationChanges(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"合并分组", `{"version":7,"cursor":{},"merge_ids":["g"]}`},
		{"追加配置", `{"version":7,"cursor":{},"group_additions":[{"group_id":"g","tags":["示例"]}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &workspaceHandlerStub{}
			r := gin.New()
			r.PUT("/:id/workspace", (&API{archiveImportSvc: stub}).AdminSaveArchiveWorkspace)
			req := httptest.NewRequest("PUT", "/"+uuid.NewString()+"/workspace", strings.NewReader(tc.body))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			got := decodeAdminArchiveImportResponse(t, w)
			if got.Code != 1071 || !strings.Contains(got.Msg, "智能整理已暂停") || stub.version != 0 {
				t.Fatalf("应在保存前拦截旧页面整理请求，服务收到版本 %d，响应 %s", stub.version, w.Body.String())
			}
		})
	}
}

func TestArchiveWorkspaceSubmissionReceipt(t *testing.T) {
	r := gin.New()
	r.POST("/:id/submit", (&API{archiveImportSvc: &workspaceHandlerStub{}}).AdminSubmitArchiveWorkspace)
	token := uuid.NewString()
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("POST", "/"+uuid.NewString()+"/submit",
		strings.NewReader(`{"version":7,"submission_id":"`+token+`"}`)))
	got := decodeAdminArchiveImportResponse(t, rec)
	if got.Code != 0 || len(got.Data) != 2 || got.Data["submission_id"] != token || got.Data["accepted"] != float64(2) {
		t.Fatalf("带编号的提交应只返回回执，实际响应 %s", rec.Body.String())
	}
}

func TestArchiveWorkspaceHandlerConflictAndVersion(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body string
		err                      error
		want                     int
	}{
		{name: "加载工作区", method: "GET", path: "/workspace", want: 0},
		{name: "保留标题草稿保存和撤销", method: "PUT", path: "/workspace", body: `{"version":7,"cursor":{},"draft":{"directories":[],"groups":[],"files":{}}}`, want: 0},
		{name: "保存版本", method: "PUT", path: "/workspace", body: `{"version":7,"draft":{"directories":[],"groups":[],"files":{}}}`, want: 0},
		{name: "冲突保留版本", method: "PUT", path: "/workspace", body: `{"version":6}`, err: services.ErrArchiveWorkspaceConflict, want: 409},
		{name: "目录预览", method: "POST", path: "/batch-preview", body: `{"version":7,"batch_import":{"folders":[{"directory_id":"d"}]}}`, want: 0},
		{name: "过期目录预览", method: "POST", path: "/batch-preview", body: `{"version":6,"batch_import":{"folders":[]}}`, err: services.ErrArchiveWorkspaceConflict, want: 409},
		{name: "后台提交失败", method: "POST", path: "/submit", body: `{"version":7,"file_ids":[]}`, err: errors.New("入库队列不可用"), want: 1071},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &workspaceHandlerStub{err: tc.err}
			a := &API{archiveImportSvc: stub}
			r := gin.New()
			r.GET("/:id/workspace", a.AdminArchiveWorkspace)
			r.PUT("/:id/workspace", a.AdminSaveArchiveWorkspace)
			r.POST("/:id/submit", a.AdminSubmitArchiveWorkspace)
			r.POST("/:id/batch-preview", a.AdminPreviewArchiveFolders)
			req := httptest.NewRequest(tc.method, "/"+uuid.NewString()+tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			var got struct {
				Code int `json:"code"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Code != tc.want {
				t.Fatalf("响应 %s", w.Body.String())
			}
			if tc.method == "PUT" && tc.want == 0 && stub.version != 7 {
				t.Fatal("未传递版本")
			}
		})
	}
}

func TestArchiveWorkspaceLegacyGuard(t *testing.T) {
	t.Run("初始化后旧接口拒绝", func(t *testing.T) {
		stub := &workspaceHandlerStub{guardErr: errors.New("请在工作台内编辑")}
		a := &API{archiveImportSvc: stub}
		r := gin.New()
		called := false
		r.PUT("/:id", a.legacyArchiveWorkspaceGuard("file"), func(c *gin.Context) { called = true })
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("PUT", "/"+uuid.NewString(), nil))
		if called || !strings.Contains(w.Body.String(), `"code":409`) {
			t.Fatalf("旧接口绕过保护: %s", w.Body.String())
		}
	})
	t.Run("批量请求体可复读并释放锁", func(t *testing.T) {
		stub := &workspaceHandlerStub{}
		a := &API{archiveImportSvc: stub}
		r := gin.New()
		seen := false
		r.PUT("/batch", a.legacyArchiveWorkspaceGuard("targets"), func(c *gin.Context) {
			var req adminArchiveImportBatchUpdateRequest
			if err := c.ShouldBindBodyWithJSON(&req); err != nil {
				t.Fatal(err)
			}
			seen = len(req.Targets) == 1
		})
		req := httptest.NewRequest("PUT", "/batch", strings.NewReader(`{"targets":[{"id":"`+uuid.NewString()+`"}]}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(httptest.NewRecorder(), req)
		if !seen || stub.guardKind != "file" || !stub.released {
			t.Fatalf("批量保护未正确处理: %+v", stub)
		}
	})
}

func (s *workspaceHandlerStub) ArchiveProgress(_ context.Context, _ uuid.UUID, since int64) (services.ArchiveProgress, error) {
	s.version = since
	return services.ArchiveProgress{Status: "extracting"}, nil
}
func (s *workspaceHandlerStub) CancelArchiveExtract(_ context.Context, _ uuid.UUID, attempt uuid.UUID) error {
	if attempt == uuid.Nil {
		return errors.New("尝试已过期")
	}
	return nil
}
func TestAdminArchiveProgressAndCancel(t *testing.T) {
	stub := &workspaceHandlerStub{}
	api := &API{archiveImportSvc: stub}
	r := gin.New()
	r.GET("/:id/progress", api.AdminArchiveProgress)
	r.POST("/:id/cancel-extract", api.AdminCancelArchiveExtract)
	for _, tc := range []struct {
		method, path, body string
		ok                 bool
	}{
		{"GET", "progress?since=-1", "", false},
		{"GET", "progress?since=7", "", true},
		{"POST", "cancel-extract", "{}", false},
		{"POST", "cancel-extract", `{"attempt":"` + uuid.NewString() + `"}`, true},
	} {
		req := httptest.NewRequest(tc.method, "/"+uuid.NewString()+"/"+tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var result struct {
			Code int `json:"code"`
		}
		if e := json.Unmarshal(w.Body.Bytes(), &result); e != nil || (result.Code == 0) != tc.ok {
			t.Fatal(tc.path, w.Body.String(), e)
		}
	}
	if stub.version != 7 {
		t.Fatal("游标没有传递")
	}
}

func TestArchiveAssistantSettingsHTTP(t *testing.T) {
	db := adminMediaTestDB(t)
	cipher, err := services.NewPasswordVaultCipher("test-secret")
	if err != nil {
		t.Fatal(err)
	}
	svc := services.NewArchiveImportService(db, nil, nil, nil, nil, "", "", nil)
	api := &API{archiveAssistant: services.NewArchiveAssistant(svc, cipher)}
	r := gin.New()
	api.registerArchiveAssistant(r.Group("/admin"))
	request := func(method, path, body string, ok bool) string {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/admin/archive-import/"+path, strings.NewReader(body)))
		envelope := decodeAdminArchiveImportResponse(t, w)
		s := w.Body.String()
		if w.Header().Get("Cache-Control") != "no-store" || strings.Contains(s, "test-credential") || strings.Contains(s, "sealed") || strings.Contains(s, "api_key") || (envelope.Code == 0) != ok {
			t.Fatalf("%s %s 的响应不符合约定", method, path)
		}
		return s
	}
	first := request("GET", "assistant", "", true)
	if !strings.Contains(first, `"enabled":false`) {
		t.Fatal("must be off by default")
	}
	// 关闭状态仅写入本地。无须联系渠道，密钥不能回显。
	request("PUT", "assistant", `{"revision":0,"base_url":"https://example.org","protocol":"responses","api_key":"test-credential","enabled":false}`, true)
	saved := request("GET", "assistant", "", true)
	if !strings.Contains(saved, `"has_key":true`) || !strings.Contains(saved, `"protocol":"responses"`) {
		t.Fatal("saved settings missing")
	}
	request("POST", "assistant/models", `{"revision":1,"base_url":"https://changed.example.org","protocol":"chat"}`, false)
	request("PUT", "assistant", `{"revision":1,"base_url":"https://example.org","protocol":"unsupported"}`, false)
	path := "batches/" + uuid.NewString() + "/workspace/assistant/"
	request("POST", path+"preview", `{"version":1,"settings_revision":1}`, false)
	request("POST", path+"apply", `{"id":"`+uuid.NewString()+`"}`, false)
	request("PUT", "assistant", `{"revision":1,"clear_key":true}`, true)
	if cleared := request("GET", "assistant", "", true); !strings.Contains(cleared, `"has_key":false`) {
		t.Fatal("key retained")
	}
}
