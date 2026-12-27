package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"video-server/internal/models"
	"video-server/internal/repository"
)

func TestAdminVideoAVCollections(t *testing.T) {
	db := tvHTTPTestPool(t)
	ctx := context.Background()
	api := &API{repo: repository.NewVideoRepository(db)}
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
	video, movie, a, b, c := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec("INSERT INTO videos(id,title,type,status) VALUES($1,'原片','av','ready'),($2,'电影','movie','ready')", video, movie)
	exec("INSERT INTO av_collections(id,title,active,sort_order) VALUES($1,'甲',false,3),($2,'乙',true,2),($3,'丙',true,1)", a, b, c)
	exec("INSERT INTO av_collection_videos VALUES($1,$2)", a, video)
	exec("UPDATE av_collections SET cover_video_id=$1 WHERE id=$2", video, a)
	router := gin.New()
	router.GET("/videos/:id", api.AdminVideoDetail)
	router.PUT("/videos/:id", api.AdminUpdateVideo)
	type detail struct {
		Title   string
		Options []struct {
			ID             uuid.UUID
			Title          string
			Active, Joined bool
		} `json:"av_collection_options"`
	}
	call := func(id uuid.UUID, payload gin.H, success bool) detail {
		t.Helper()
		method := "PUT"
		if payload == nil {
			method = "GET"
		}
		raw, err := json.Marshal(payload)
		check(err)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/videos/"+id.String(), bytes.NewReader(raw)))
		var result struct {
			Code int
			Data detail
		}
		check(json.Unmarshal(rec.Body.Bytes(), &result))
		if (result.Code == 0) != success {
			t.Fatalf("单片编辑结果异常 %s", rec.Body.String())
		}
		return result.Data
	}
	d := call(video, nil, true)
	if len(d.Options) != 3 || d.Options[0].ID != a || d.Options[0].Title != "甲" || d.Options[0].Active || !d.Options[0].Joined || d.Options[1].Joined {
		t.Fatalf("应回显停用合集和空合集 %+v", d)
	}
	// 打开编辑后，另一位管理员加入丙。本次只从甲移到乙。
	check(api.repo.AVCollections().ChangeMembers(ctx, c, []uuid.UUID{video}, true))
	call(video, gin.H{"title": "改名", "av_collection_changes": gin.H{"add": []uuid.UUID{b, b}, "remove": []uuid.UUID{a}}}, true)
	call(video, gin.H{"title": "只改标题"}, true)
	call(video, gin.H{"title": "不能生效", "av_collection_changes": gin.H{"add": []uuid.UUID{uuid.New()}, "remove": []uuid.UUID{b}}}, false)
	call(video, gin.H{"title": "冲突", "av_collection_changes": gin.H{"add": []uuid.UUID{b}, "remove": []uuid.UUID{b}}}, false)
	call(video, gin.H{"title": "混用", "collection_ids": []uuid.UUID{a}, "av_collection_changes": gin.H{"remove": []uuid.UUID{b}}}, false)
	d = call(video, nil, true)
	if d.Title != "只改标题" || d.Options[0].Joined || !d.Options[1].Joined || !d.Options[2].Joined {
		t.Fatalf("增删、保留或回滚异常 %+v", d)
	}
	var auto bool
	check(db.QueryRow(ctx, "SELECT cover_video_id IS NULL FROM av_collections WHERE id=$1", a).Scan(&auto))
	if !auto {
		t.Fatal("移出封面影片后应恢复自动封面")
	}
	call(video, gin.H{"title": "清空", "av_collection_changes": gin.H{"remove": []uuid.UUID{b, c}}}, true)
	for _, option := range call(video, nil, true).Options {
		if option.Joined {
			t.Fatal("清空后仍有关联")
		}
	}
	call(movie, gin.H{"title": "误改", "av_collection_changes": gin.H{"add": []uuid.UUID{a}}}, false)
	if d := call(movie, nil, true); d.Title != "电影" || len(d.Options) != 0 {
		t.Fatal("电影不应支持 AV 合集")
	}
}

func TestAVCollectionCoverValidation(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	for _, tc := range []struct {
		name           string
		in             models.FilmCollectionInput
		creating, want bool
	}{
		{"保留", models.FilmCollectionInput{}, false, true},
		{"上传", models.FilmCollectionInput{CoverAction: "upload", CoverData: buf.Bytes()}, true, true},
		{"截断", models.FilmCollectionInput{CoverAction: "upload", CoverData: buf.Bytes()[:40]}, true, false},
		{"超限", models.FilmCollectionInput{CoverAction: "upload", CoverData: make([]byte, 2<<20+1)}, false, false},
		{"新建没有成员", models.FilmCollectionInput{CoverAction: "video", CoverVideoID: &id}, true, false},
		{"成员", models.FilmCollectionInput{CoverAction: "video", CoverVideoID: &id}, false, true},
		{"冲突", models.FilmCollectionInput{CoverAction: "video", CoverVideoID: &id, CoverData: buf.Bytes()}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if validFilmCover(tc.in, tc.creating) != tc.want {
				t.Fatal("封面校验不符合预期")
			}
		})
	}
}
