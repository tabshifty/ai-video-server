package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"

	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"video-server/internal/cloud"
	"video-server/internal/middleware"
	"video-server/internal/repository"
)

func tvHTTPTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("CLOUD_VIDEO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("需要隔离 PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	check(err)
	schema := "tvshows_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	check(err)
	t.Cleanup(db.Close)
	exec := func(sql string, args ...any) { t.Helper(); _, e := db.Exec(ctx, sql, args...); check(e) }
	exec("CREATE SCHEMA " + schema)
	t.Cleanup(func() { exec("DROP SCHEMA " + schema + " CASCADE") })
	files, err := filepath.Glob("../../migrations/*.up.sql")
	check(err)
	for _, file := range files {
		b, e := os.ReadFile(file)
		check(e)
		exec(strings.TrimPrefix(string(b), "\ufeff"))
	}
	return db
}

func TestSeriesHTTP(t *testing.T) {
	db := tvHTTPTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	owner, id := uuid.New(), uuid.New()
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'test','test@test','test')", owner)
	check(err)
	api := &API{repo: repository.NewVideoRepository(db)}
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("auth_user_id", owner); c.Set("auth_role", c.GetHeader("Role")) })
	group := r.Group("/admin/tv/series", middleware.AdminRequired())
	r.POST("/tv/playback-heartbeat", api.tvPlaybackHeartbeat)
	guard := r.Group("/admin/tv/skip-guard", middleware.AdminRequired())
	guard.GET("", api.adminTVSkipGuard)
	guard.POST("", api.saveTVSkipGuard)
	guard.POST("/resume", api.resumeTVSkip)
	group.POST("", api.adminCreateSeries)
	group.GET("/:id", api.adminSeriesDetail)
	group.GET("/:id/skip", api.adminTVSkip)
	group.POST("/:id/skip", api.adminChangeTVSkip)
	group.POST("/:id/episodes", api.adminSaveEpisode)
	r.GET("/videos/:id/cloud/:part", api.cloudVideoPart)
	call := func(method, path, role string, body any, want int) json.RawMessage {
		t.Helper()
		b, e := json.Marshal(body)
		check(e)
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		req.Header.Set("Role", role)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var result struct {
			Code int
			Data json.RawMessage
		}
		check(json.Unmarshal(rec.Body.Bytes(), &result))
		if result.Code != want {
			t.Fatalf("响应码 %d，期望 %d", result.Code, want)
		}
		return result.Data
	}
	const config = "/admin/tv/skip-guard"
	call("GET", config, "user", nil, 403)
	call("POST", config, "user", nil, 403)
	call("POST", config+"/resume", "user", nil, 403)
	call("POST", config, "admin", gin.H{}, 1)
	call("POST", config+"/resume", "admin", gin.H{"risk_id": uuid.New()}, 409)
	var current repository.TVSkipGuard
	check(json.Unmarshal(call("GET", config, "admin", nil, 0), &current))
	cfg := current.Config
	cfg.Mbps = 0
	call("POST", config, "admin", cfg, 1)
	cfg.Mbps = 4
	cfg.PreferLocal = false
	check(json.Unmarshal(call("POST", config, "admin", cfg, 0), &current))
	if current.Config != cfg {
		t.Fatal(current)
	}
	call("POST", "/tv/playback-heartbeat", "user", nil, 0)
	check(json.Unmarshal(call("GET", config, "admin", nil, 0), &current))
	if !current.Playing {
		t.Fatal("电视播放未生效")
	}
	info := repository.SeriesInfo{ID: id, Title: "预览测试"}
	root := "/admin/tv/series"
	call("POST", root, "user", info, 403)
	call("POST", root, "admin", info, 0)
	path := root + "/" + id.String()
	call("POST", path+"/episodes", "admin", gin.H{"season": 1, "number": 1, "file_id": "123"}, 1)
	call("POST", path+"/episodes", "admin", gin.H{"season": 1, "number": 1, "empty": true}, 0)
	var detail repository.SeriesDetail
	check(json.Unmarshal(call("GET", path, "admin", nil, 0), &detail))
	if len(detail.Episodes) != 1 || detail.Episodes[0].Playable {
		t.Fatal("未保留空位")
	}
	skip := path + "/skip"
	enable := gin.H{"action": "enable", "season": 1}
	call("GET", skip+"?season=1", "user", nil, 403)
	call("POST", skip, "user", enable, 403)
	call("GET", skip+"?season=abc", "admin", nil, 1)
	call("POST", skip, "admin", enable, 503)
	api.SetDrive(cloud.NewDrive(nil), repository.NewCloudDownloadRepository(db))
	call("POST", skip, "admin", enable, 0)
	call("POST", skip, "admin", gin.H{"season": 1, "action": "set", "episode_id": detail.Episodes[0].ID, "skip_segments": []any{}}, 409)
	var status repository.TVSkipSeason
	check(json.Unmarshal(call("GET", skip+"?season=1", "admin", nil, 0), &status))
	if !status.Enabled || len(status.Items) != 0 {
		t.Fatal("空位不应加入分析")
	}
	call("POST", skip, "admin", gin.H{"action": "pause", "season": 1}, 0)
	call("POST", skip, "admin", gin.H{"action": "retry", "season": 1}, 409)
	// 可选的真实样本只读取测试目录中的一个文件，仅写入上面创建的隔离库。
	base := os.Getenv("DRIVE_TEST_CDP")
	if base == "" || os.Getenv("TV_SERIES_READ_SAMPLE") != "1" {
		return
	}
	drive := cloud.NewDrive(cloud.NewClient(base, ""))
	api.SetDrive(drive, repository.NewCloudDownloadRepository(db))
	dir, account := "0", ""
	for _, name := range []string{"电视剧关联测试", "单文件"} {
		p, e := drive.Folders(ctx, dir, account, 1)
		check(e)
		dir, account = "", p.Account
		for _, f := range p.Items {
			if f.Name == name {
				dir = f.ID
				break
			}
		}
		if dir == "" {
			t.Fatal("未找到授权的样本目录")
		}
	}
	page, e := drive.BrowseAccount(ctx, owner, dir, "", 1, account, false)
	check(e)
	if len(page.Items) != 1 || !page.Items[0].Valid() {
		t.Fatal("测试样本不唯一")
	}
	selection := gin.H{"season": 1, "number": 1, "token": page.Items[0].Token}
	call("POST", path+"/episodes", "admin", selection, 0)
	call("POST", path+"/episodes", "admin", selection, 0)
	check(json.Unmarshal(call("GET", path, "admin", nil, 0), &detail))
	if len(detail.Episodes) != 1 || !detail.Episodes[0].Playable || detail.Episodes[0].VideoID == nil {
		t.Fatal("关联失败")
	}
	for _, part := range []string{"index.m3u8", "0.ts"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", "/videos/"+detail.Episodes[0].VideoID.String()+"/cloud/"+part, nil))
		if rec.Code != 200 || rec.Body.Len() == 0 {
			t.Fatalf("取源失败 %s %d", part, rec.Code)
		}
		t.Log("已验证", part, rec.Body.Len(), "字节")
	}
}
