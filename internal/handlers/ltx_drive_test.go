package handlers

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"video-server/internal/middleware"
	"video-server/internal/models"
	"video-server/internal/repository"
)

func TestLTXDriveAuthorization(t *testing.T) {
	ctx := context.Background()
	db := tvHTTPTestPool(t)
	api := &API{repo: repository.NewVideoRepository(db)}
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("auth_role", c.GetHeader("Role")) })
	api.registerLTXDrive(router.Group("/admin/ltx", middleware.AdminRequired()))
	call := func(role, method, path string, want int) models.CloudTarget {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader("{}"))
		req.Header.Set("Role", role)
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		var res struct {
			Code int
			Data models.CloudTarget
		}
		if err := json.Unmarshal(out.Body.Bytes(), &res); err != nil || res.Code != want {
			t.Fatalf("%s %s 返回 %d，期望 %d，%v", method, path, res.Code, want, err)
		}
		if role == "admin" && out.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("目录信息允许缓存")
		}
		return res.Data
	}
	for _, route := range router.Routes() {
		call("user", route.Method, strings.ReplaceAll(route.Path, ":id", "1"), 403)
	}
	const path = "/admin/ltx/target"
	empty := call("admin", "GET", path, 0)
	if empty != (models.CloudTarget{}) {
		t.Fatal("空库不应回退到默认目录")
	}
	call("admin", "POST", path+"/check", 503)
	call("admin", "POST", path+"/save", 503)
	target := models.CloudTarget{Account: "504", ID: "99991234876543210123", Path: "云盘链接/daily-ltx"}
	if err := api.repo.SaveLTXTarget(ctx, empty, target); err != nil {
		t.Fatal(err)
	}
	if saved := call("admin", "GET", path, 0); saved != target {
		t.Fatal("目录编号或路径丢失")
	}
	if err := api.repo.SaveLTXTarget(ctx, empty, empty); err == nil {
		t.Fatal("旧请求覆盖了设置")
	}
	var count int
	if err := db.QueryRow(ctx, "SELECT (SELECT count(*) FROM videos)+(SELECT count(*) FROM cloud_download_tasks)").Scan(&count); err != nil || count != 0 {
		t.Fatal("目录检查不应产生影片或下载", err, count)
	}
}
