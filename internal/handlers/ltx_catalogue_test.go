package handlers

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/middleware"
	"video-server/internal/repository"
	"video-server/internal/services"
)

func TestLTXCatalogueHTTP(t *testing.T) {
	db := tvHTTPTestPool(t)
	ctx := context.Background()
	cipher, err := services.NewPasswordVaultCipher("test")
	if err != nil {
		t.Fatal(err)
	}
	api := &API{repo: repository.NewVideoRepository(db), passwordVaultCipher: cipher}
	r := gin.New()
	owner := uuid.New()
	r.Use(func(c *gin.Context) { c.Set("auth_user_id", owner); c.Set("auth_role", c.GetHeader("Role")) })
	api.registerLTX(r.Group("", middleware.AdminRequired()))
	call := func(role, method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/ltx/"+path, strings.NewReader(body))
		req.Header.Set("Role", role)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var result struct {
			Code int
			Data json.RawMessage
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Code != want {
			t.Fatalf("%s %s 预期 %d，取得 %d，%v", method, path, want, result.Code, err)
		}
		for _, forbid := range []string{"private-username", "private-password", "secret-raw-link", "secret-hash"} {
			if strings.Contains(rec.Body.String(), forbid) {
				t.Fatal("返回了敏感字段")
			}
		}
		return string(result.Data)
	}
	for _, route := range r.Routes() {
		call("user", route.Method, strings.TrimPrefix(strings.ReplaceAll(route.Path, ":id", "1"), "/ltx/"), "", 403)
	}
	root := gin.New()
	api.Register(root)
	for _, route := range r.Routes() {
		rec := httptest.NewRecorder()
		root.ServeHTTP(rec, httptest.NewRequest(route.Method, "/api/v1/admin"+strings.ReplaceAll(route.Path, ":id", "1"), nil))
		var got struct{ Code int }
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Code != 401 {
			t.Fatalf("未登录可访问 %s", route.Path)
		}
	}
	body := `{"enabled":true,"time":"10:05","proxy_enabled":true,"proxy_url":"http://localhost:8031","proxy_user":"private-username","proxy_password":"private-password"}`
	call("admin", "PUT", "sync-settings", body, 0)
	if !strings.Contains(call("admin", "GET", "sync-settings", "", 0), `"has_proxy_auth":true`) {
		t.Fatal("凭据已保存标志丢失")
	}
	call("admin", "PUT", "sync-settings", strings.ReplaceAll(body, "10:05", "31:53"), 1)
	call("admin", "POST", "sync", "", 0)
	call("admin", "POST", "sync", "", 0)
	if !strings.Contains(call("admin", "GET", "sync-runs", "", 0), `"total_count":1`) {
		t.Fatal("重复任务")
	}
	_, err = db.Exec(ctx, `INSERT INTO ltx_resources(code)VALUES ('TEST-0001');
 INSERT INTO ltx_links(resource_id,protocol,raw_url,info_hash) VALUES(1,'ed2k','secret-raw-link','secret-hash');
 INSERT INTO ltx_entries(resource_id,state,effective_code,normalized,checked_links,fields,matches)
 VALUES(1,'review','TEST-001','TEST-1',now(),'{"title":{"source":"原文","translated":"译文"}}','[{"reason":"候选依据"}]')`)
	if err != nil {
		t.Fatal(err)
	}
	list := call("admin", "GET", "resources?state=review&q=TEST-001", "", 0)
	if !strings.Contains(list, `"total_count":1`) || !strings.Contains(list, `"state":"review"`) || strings.Contains(list, `"fields"`) || strings.Contains(list, `"matches"`) {
		t.Fatal("列表筛选失败或携带了大段详情")
	}
	detail := call("admin", "GET", "resources/1", "", 0)
	if !strings.Contains(detail, `"state":"review"`) || !strings.Contains(detail, "译文") || !strings.Contains(detail, "候选依据") {
		t.Fatal("资源状态或详情缺失")
	}
	call("admin", "GET", "resources/2", "", 404)
	if _, err = db.Exec(ctx, `INSERT INTO ltx_resources(code,row_hash) VALUES ('TEST-0002','snapshot')`); err != nil {
		t.Fatal(err)
	}
	if err = api.repo.CheckLTXLibrary(ctx, services.RecognizeAVCode); err != nil {
		t.Fatal(err)
	}
	waiting := call("admin", "GET", "resources?state=waiting_links", "", 0)
	if !strings.Contains(waiting, `"total_count":1`) || !strings.Contains(waiting, `"state":"waiting_links"`) ||
		!strings.Contains(waiting, `"links":[]`) || !strings.Contains(call("admin", "GET", "overview", "", 0), `"waiting_links":1`) {
		t.Fatal("等待补链的统计、筛选或来源不符", waiting)
	}
	call("admin", "GET", "resources?sort=code+desc", "", 1)
	call("admin", "POST", "resources/1/action", `{"action":"ignore","revision":1}`, 0)
	call("admin", "POST", "resources/1/action", `{"action":"correct","code":"DEF-003","revision":1}`, 409)
	call("admin", "POST", "recheck", "", 0)
	if err = api.repo.CheckLTXLibrary(ctx, services.RecognizeAVCode); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(call("admin", "GET", "resources/1", "", 0), `"state":"ignored"`) {
		t.Fatal("重新核对不应覆盖人工忽略")
	}
	call("admin", "POST", "resources/1/action", `{"action":"restore","revision":2}`, 0)
	call("admin", "POST", "resources/1/action", `{"action":"correct","code":"DEF-003","revision":3}`, 0)
	if out := call("admin", "GET", "resources/1", "", 0); !strings.Contains(out, `"effective_code":"DEF-003"`) || !strings.Contains(out, `"code":"TEST-0001"`) {
		t.Fatal(out)
	}
	if !strings.Contains(call("admin", "GET", "overview", "", 0), `"wait_minutes":15`) {
		t.Fatal("入盘等待上限默认应为 15 分钟")
	}
	overview := call("admin", "GET", "overview", "", 0)
	for _, field := range []string{`"quota_percent":60`, `"reserve_percent":30`, `"daily_limit":0`, `"monthly_total":0`} {
		if !strings.Contains(overview, field) {
			t.Fatal("默认配额有误", overview)
		}
	}
	for _, extra := range []string{`"quota_percent":71`, `"quota_percent":0`, `"reserve_percent":-1`, `"monthly_total":1000001`, `"daily_limit":-1`, `"daily_limit":1.2`} {
		call("admin", "POST", "settings", `{"concurrency":2,"interval_seconds":30,`+extra+`}`, 1)
	}
	call("admin", "POST", "settings", `{"concurrency":2,"interval_seconds":30,"daily_limit":12,"monthly_total":800,"quota_percent":50,"reserve_percent":40}`, 0)
	for _, minutes := range []string{"1", "1440", "4"} {
		call("admin", "POST", "settings", `{"concurrency":2,"interval_seconds":30,"wait_minutes":`+minutes+`}`, 0)
	}
	for _, minutes := range []string{"0", "-1", "1.5", "1441"} {
		call("admin", "POST", "settings", `{"concurrency":2,"interval_seconds":30,"wait_minutes":`+minutes+`}`, 1)
	}
	call("admin", "POST", "settings", `{"auto_new":true,"concurrency":2,"interval_seconds":30}`, 503)
	_, err = db.Exec(ctx, `UPDATE ltx_settings SET target='{"id":"13","account":"9","path":"云盘链接/daily-ltx"}',auto_new=true,auto_history=true`)
	if err != nil {
		t.Fatal(err)
	}
	call("admin", "POST", "settings", `{"auto_new":true,"auto_history":false,"auto_translate":false,"concurrency":2,"interval_seconds":30}`, 0)
	overview = call("admin", "GET", "overview", "", 0)
	for _, field := range []string{`"wait_minutes":4`, `"daily_limit":12`, `"monthly_total":800`, `"quota_percent":50`, `"reserve_percent":40`} {
		if !strings.Contains(overview, field) {
			t.Fatal("旧版保存丢失等待上限或配额设置", overview)
		}
	}
}
