package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/middleware"
	"video-server/internal/repository"
	"video-server/internal/services"
)

func TestTVMetadataAdminHTTP(t *testing.T) {
	db := tvHTTPTestPool(t)
	ctx := context.Background()
	repo := repository.NewVideoRepository(db)
	id := uuid.New()
	if err := repo.CreateSeries(ctx, repository.SeriesInfo{ID: id, Title: "测试"}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tv/10":
			fmt.Fprint(w, `{"id":10,"name":"剧名","first_air_date":"2019-01-01","genres":[{"name":"悬疑"}],"overview":"简介","credits":{"cast":[{"id":77,"name":"示例演员"}]},"seasons":[{"season_number":1,"episode_count":1}],"status":"Ended"}`)
		case "/tv/10/season/1":
			fmt.Fprint(w, `{"season_number":1,"episodes":[{"episode_number":1,"name":"第一集","air_date":"2019-01-01","overview":"首集简介"}]}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	api := &API{repo: repo, scrapeSvc: services.NewScraperService(repo, "test", server.URL, t.TempDir(), "", time.Second)}
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("auth_role", c.GetHeader("Role")) })
	api.registerTVMetadata(r.Group(""), r.Group("/admin", middleware.AdminRequired()))
	call := func(method, path, role string, body any, want int) json.RawMessage {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		req.Header.Set("Role", role)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var result struct {
			Code int
			Msg  string
			Data json.RawMessage
		}
		if err = json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Code != want {
			t.Fatalf("响应有误 %d %s %v", result.Code, result.Msg, err)
		}
		return result.Data
	}
	url := "/admin/tv/series/" + id.String()
	call("POST", url+"/scrape", "user", gin.H{"revision": 1, "tmdb_id": 10}, 403)
	call("POST", url+"/scrape", "admin", gin.H{"revision": 1, "tmdb_id": 99}, 1)
	call("POST", url+"/scrape", "admin", gin.H{"revision": 1, "tmdb_id": 10}, 0)
	call("POST", url+"/scrape", "admin", gin.H{"revision": 1, "tmdb_id": 10}, 409)
	call("POST", url+"/scrape", "admin", gin.H{"revision": 2, "tmdb_id": 10}, 0)
	var count int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM actors WHERE source='scrape_tmdb' AND external_id='77'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("重复刮削时演员数量 %d %v", count, err)
	}
	match := call("GET", "/admin/tv/metadata?tmdb_id=10", "admin", nil, 0)
	if !bytes.Contains(match, []byte(id.String())) {
		t.Fatal("未提示已匹配剧")
	}
	d, err := repo.SeriesDetail(ctx, id)
	if err != nil || len(d.Episodes) != 1 {
		t.Fatalf("剧集详情 %+v %v", d, err)
	}
	call("PUT", url+"/seasons", "admin", gin.H{"revision": 3, "season": 1, "completed": false}, 0)
	ep := d.Episodes[0]
	call("PUT", url+"/episodes/"+ep.ID.String(), "admin", gin.H{"revision": ep.Revision, "action": "edit", "season": 1, "number": 2, "title": "改号"}, 0)
	call("PUT", url, "admin", gin.H{"revision": 5, "title": "我的剧集", "poster": "https://example.org/tv.jpg"}, 0)
	intervalURL := url + "/watch-interval"
	update := gin.H{"revision": 6, "watch_interval_minutes": 10080}
	call("PUT", intervalURL, "user", update, 403)
	for _, minutes := range []any{0, 29, 10081, 30.5, nil} {
		call("PUT", intervalURL, "admin", gin.H{"revision": 6, "watch_interval_minutes": minutes}, 1)
	}
	call("PUT", intervalURL, "admin", update, 0)
	call("PUT", intervalURL, "admin", update, 409)
	call("PUT", url, "admin", gin.H{"revision": 7, "title": "旧版页面改名"}, 0)
	list, err := repo.SeriesList(ctx, true)
	if err != nil || len(list) != 1 || list[0].WatchIntervalMinutes != 10080 || list[0].Title != "旧版页面改名" {
		t.Fatal("旧版页面不应重置追更间隔", list, err)
	}
	call("DELETE", url, "admin", gin.H{"revision": 5}, 409)
	call("DELETE", url, "user", gin.H{"revision": 8}, 403)
	call("DELETE", url, "admin", gin.H{"revision": 8}, 0)
}
