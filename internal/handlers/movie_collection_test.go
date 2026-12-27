package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/repository"
	"video-server/internal/services"
)

func TestMovieCollectionRoutesRequireLogin(t *testing.T) {
	router := gin.New()
	(&API{}).Register(router)
	for _, path := range []string{"/admin/movie-collections", "/tv/movie-collections", "/tv/movie-collections/item/videos", "/movie-collections/item/cover"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1"+path, nil))
			var got struct{ Code int }
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Code != 401 {
				t.Fatalf("未登录应拒绝 %s", rec.Body.String())
			}
		})
	}
}

func TestMovieCollectionHTTP(t *testing.T) {
	db := tvHTTPTestPool(t)
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := db.Exec(ctx, sql, args...)
		check(err)
	}
	first, second, failed, av, outside := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO videos(id,title,type,status,thumbnail_path,metadata,created_at) VALUES
    ($1,'星海','movie','ready','a.jpg','{"release_date":"2025-01-01"}',now()),
    ($2,'月光','movie','ready','b.jpg','{"release_date":"2026-02-01"}',now()-interval '1 day'),
    ($3,'失效','movie','failed','','{}',now()),
    ($4,'其他','av','ready','','{}',now()),
    ($5,'未加入','movie','ready','','{}',now())`, first, second, failed, av, outside)
	repo := repository.NewVideoRepository(db)
	api := &API{repo: repo, appSvc: services.NewAppService(repo), jwtSecret: "movie-collection-test"}
	router := gin.New()
	api.Register(router)
	admin := signAdminTelegramTestToken(t, api.jwtSecret, uuid.New(), "admin")
	user := signAdminTelegramTestToken(t, api.jwtSecret, uuid.New(), "user")
	request := func(token, method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		check(err)
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	type result struct {
		ID    string
		Total int `json:"total_count"`
		Items []struct {
			ID, Type, Title string
			Joined          bool
			Count           int    `json:"video_count"`
			Members         int    `json:"member_count"`
			Poster          string `json:"poster_url"`
		}
	}
	call := func(token, method, path string, body any, want int) result {
		t.Helper()
		rec := request(token, method, path, body)
		var got struct {
			Code int
			Data result
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Code != want {
			t.Fatalf("%s %s 期望 %d，返回 %s", method, path, want, rec.Body.String())
		}
		return got.Data
	}
	const base = "/admin/movie-collections"
	const tv = "/tv/movie-collections"
	call(user, "POST", base, gin.H{}, 403)
	call(admin, "POST", base, gin.H{"title": "  "}, 400)
	call(user, "GET", tv+"/invalid/videos", nil, 400)
	form := gin.H{"title": " 星光精选 ", "active": true, "sort_order": 8}
	id := call(admin, "POST", base, form, 0).ID
	other := call(admin, "POST", base, gin.H{"title": "另一组", "active": true}, 0).ID
	edit, videos, wall := base+"/"+id, base+"/"+id+"/videos", tv+"/"+id+"/videos"
	add := func(path string, want int, ids ...uuid.UUID) {
		t.Helper()
		call(admin, "POST", path, gin.H{"action": "add", "video_ids": ids}, want)
	}
	add(videos, 400, first, av)
	add(videos, 0, failed)
	if got := call(user, "GET", tv, nil, 0); got.Total != 0 {
		t.Fatalf("混入其他类型应整批回滚，空或全失效合集应隐藏 %+v", got)
	}
	if got := call(admin, "GET", videos, nil, 0); got.Total != 4 {
		t.Fatalf("选片应仅有电影 %+v", got)
	}
	add(videos, 0, first, first, second)
	add(base+"/"+other+"/videos", 0, second)
	if got := call(admin, "GET", videos+"?members=1&q=星", nil, 0); got.Total != 1 || !got.Items[0].Joined || got.Items[0].ID != first.String() {
		t.Fatalf("成员检索异常 %+v", got)
	}
	if got := call(admin, "GET", base+"?active=1&q=精选", nil, 0); got.Total != 1 || got.Items[0].Members != 3 || got.Items[0].Count != 2 {
		t.Fatalf("管理统计异常 %+v", got)
	}
	if got := call(user, "GET", tv+"?page_size=1", nil, 0); got.Total != 2 || len(got.Items) != 1 || got.Items[0].ID != id || got.Items[0].Type != "movie_collection" || got.Items[0].Count != 2 || got.Items[0].Title != "星光精选" || got.Items[0].Poster != "/api/v1/videos/"+first.String()+"/thumbnail" {
		t.Fatalf("目录或自动封面异常 %+v", got)
	}
	for _, tc := range []struct {
		query string
		want  uuid.UUID
	}{
		{"", first}, {"&page=2", second}, {"&sort_by=release", second}, {"&sort_by=release&sort_order=asc", first},
	} {
		got := call(user, "GET", wall+"?page_size=1"+tc.query, nil, 0)
		if got.Total != 2 || len(got.Items) != 1 || got.Items[0].Type != "movie" || got.Items[0].ID != tc.want.String() {
			t.Fatalf("成员分页或排序异常 %s %+v", tc.query, got)
		}
	}
	form["cover_action"], form["cover_video_id"] = "video", second
	call(admin, "PUT", edit, form, 0)
	if got := call(user, "GET", tv, nil, 0); got.Items[0].Poster != "/api/v1/videos/"+second.String()+"/thumbnail" {
		t.Fatal("指定封面未生效")
	}
	call(admin, "POST", videos, gin.H{"action": "remove", "video_ids": []uuid.UUID{second}}, 0)
	if got := call(user, "GET", tv, nil, 0); got.Items[0].Count != 1 || got.Items[0].Poster != "/api/v1/videos/"+first.String()+"/thumbnail" {
		t.Fatal("移出后应恢复自动封面")
	}
	var buf bytes.Buffer
	check(png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	delete(form, "cover_video_id")
	form["cover_action"], form["cover_data"] = "upload", buf.Bytes()
	call(admin, "PUT", edit, form, 0)
	cover := "/movie-collections/" + id + "/cover"
	if rec := request(user, "GET", cover, nil); !bytes.Equal(rec.Body.Bytes(), buf.Bytes()) {
		t.Fatal("上传封面无法读取")
	}
	call(admin, "PUT", edit, gin.H{"title": "已停用", "active": false}, 0)
	if got := call(user, "GET", wall, nil, 0); got.Total != 0 || len(got.Items) != 0 {
		t.Fatal("停用后不应返回成员")
	}
	if request(user, "GET", cover, nil).Code != 404 || request(admin, "GET", cover, nil).Code != 200 {
		t.Fatal("停用合集封面仅管理员可见")
	}
	call(admin, "DELETE", edit, nil, 0)
	if got := call(user, "GET", tv+"/"+other+"/videos", nil, 0); got.Total != 1 || got.Items[0].ID != second.String() {
		t.Fatal("不应影响其他合集")
	}
	// 视频管理允许转换类型。旧关联应能清理，不能展示转换后的其他片库内容。
	exec("UPDATE videos SET type='av',title='其他片库片名' WHERE id=$1", second)
	if got := call(user, "GET", tv, nil, 0); got.Total != 0 {
		t.Fatal("改为其他类型的电影不应在电视合集展示")
	}
	if got := call(admin, "GET", base+"/"+other+"/videos?members=1", nil, 0); got.Total != 1 ||
		got.Items[0].Title != "已改为其他类型" || got.Items[0].Poster != "" {
		t.Fatalf("应保留可移出的占位项，隐藏其他片库内容 %+v", got)
	}
	call(admin, "POST", base+"/"+other+"/videos", gin.H{"action": "remove", "video_ids": []uuid.UUID{second}}, 0)
	if got := call(admin, "GET", base+"/"+other+"/videos?members=1", nil, 0); got.Total != 0 {
		t.Fatal("应允许移出已改类型的电影")
	}
	if got := call(user, "GET", wall, nil, 0); got.Total != 0 {
		t.Fatal("删除后不能返回全库")
	}
	down, err := os.ReadFile("../../migrations/0084_movie_collections.down.sql")
	check(err)
	exec(string(down))
	var count int
	check(db.QueryRow(ctx, "SELECT count(*) FROM videos").Scan(&count))
	if count != 5 {
		t.Fatal("移出、删除与回滚均应保留所有原片")
	}
}
