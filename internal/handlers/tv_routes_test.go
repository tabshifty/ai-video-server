package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestTVFullRouterRequiresLogin(t *testing.T) {
	server := gin.New()
	(&API{}).Register(server)
	for _, tc := range []struct{ method, path string }{
		{"POST", "/tv/playback-heartbeat"}, {"GET", "/admin/tv/skip-guard"}, {"POST", "/admin/tv/skip-guard"}, {"POST", "/admin/tv/skip-guard/resume"},
		{"GET", "/tv/series"}, {"GET", "/tv/series/item"}, {"POST", "/tv/series/item/progress"},
		{"GET", "/admin/tv/series"}, {"GET", "/admin/tv/batches"}, {"POST", "/admin/tv/batches/batch/imports/share/receive"},
		{"POST", "/admin/tv/batches/batch/publish"}, {"GET", "/admin/tv/batches/batch/preview/item/index.m3u8"},
		{"GET", "/admin/tv/metadata"}, {"GET", "/videos/item/cloud/index.m3u8"},
	} {
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, httptest.NewRequest(tc.method, "/api/v1"+tc.path, nil))
		var got struct{ Code int }
		if e := json.Unmarshal(rec.Body.Bytes(), &got); e != nil || got.Code != 401 {
			t.Fatalf("未登录时 %s 应拒绝，实际 %s", tc.path, rec.Body.String())
		}
	}
}
