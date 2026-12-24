package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestShortFeedAuthAndLimits(t *testing.T) {
	api := &API{}
	router := gin.New()
	api.Register(router)
	assertCode := func(rec *httptest.ResponseRecorder, expected int) {
		t.Helper()
		var result struct{ Code int }
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Code != expected {
			t.Fatalf("期望 %d, 得到 %s", expected, rec.Body.String())
		}
	}
	for _, mode := range []string{"smart", "random"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/short/random?mode="+mode, nil))
		assertCode(rec, 401)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/short/random?exclude_ids=bad", nil))
	assertCode(rec, 1) // 旧请求仍可匿名进入参数校验
	ids := make([]string, 61)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	for _, q := range []string{"mode=bad", "mode=smart&exclude_ids=" + strings.Join(ids, ",")} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("GET", "/?"+q, nil)
		c.Set("auth_user_id", uuid.New())
		api.RandomShort(c)
		assertCode(rec, 1)
	}
}

func TestParseUUIDCSV(t *testing.T) {
	id1 := uuid.New()
	id2 := uuid.New()

	got, err := parseUUIDCSV(id1.String() + "," + id2.String() + "," + id1.String())
	if err != nil {
		t.Fatalf("parseUUIDCSV returned error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 unique ids, got %d", len(got))
	}
	if got[0] != id1 || got[1] != id2 {
		t.Fatalf("unexpected parse result: %#v", got)
	}
}

func TestParseUUIDCSVRejectsInvalidID(t *testing.T) {
	if _, err := parseUUIDCSV("not-a-uuid"); err == nil {
		t.Fatal("expected invalid uuid error")
	}
}

func TestRegisterIncludesImageCollectionRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()

	api := &API{}
	api.Register(router)

	routes := map[string]struct{}{}
	for _, route := range router.Routes() {
		routes[route.Method+" "+route.Path] = struct{}{}
	}

	for _, want := range []string{
		"GET /api/v1/image-collections",
		"GET /api/v1/image-collections/:id",
		"GET /api/v1/images/:id/view",
		"GET /api/v1/actors/:id",
		"GET /api/v1/actors/:id/avatar",
		"GET /api/v1/tv-devices",
		"GET /api/v1/tv/home",
		"POST /api/v1/tv-remote/sessions",
		"GET /api/v1/tv-remote/sessions/:session_id",
		"POST /api/v1/tv-remote/sessions/:session_id/previous",
		"POST /api/v1/tv-remote/sessions/:session_id/next",
		"POST /api/v1/tv-remote/sessions/:session_id/auto-next",
		"POST /api/v1/tv-remote/sessions/:session_id/autoplay-next",
		"GET /api/v1/tv-remote/devices/current/session",
		"POST /api/v1/tv-remote/sessions/:session_id/current-index",
		"POST /api/v1/tv-remote/sessions/:session_id/end",
		"GET /api/v1/admin/video-tags",
	} {
		if _, ok := routes[want]; !ok {
			t.Fatalf("expected route %s to be registered", want)
		}
	}
}
