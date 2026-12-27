package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/middleware"
	"video-server/internal/repository"
	"video-server/internal/services"
)

func TestTVViewerHTTP(t *testing.T) {
	db := tvHTTPTestPool(t)
	ctx := context.Background()
	api := &API{repo: repository.NewVideoRepository(db)}
	api.appSvc = services.NewAppService(api.repo)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id, owner, other := uuid.New(), uuid.New(), uuid.New()
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'a','a@example.org','x'),($2,'b','b@example.org','x')", owner, other)
	must(err)
	must(api.repo.CreateSeries(ctx, repository.SeriesInfo{Title: "观众测试", ID: id}))

	r := gin.New()
	r.Use(func(c *gin.Context) {
		if u, e := uuid.Parse(c.GetHeader("Test-User")); e == nil {
			c.Set("auth_user_id", u)
			if u == owner {
				c.Set("auth_role", "admin")
			}
		}
	})
	r.GET("/videos/:id", api.VideoDetail)
	r.GET("/shows", api.viewerCatalog)
	r.GET("/shows/:id", api.viewerDetail)
	r.POST("/shows/:id/favorite", api.viewerFavorite)
	r.POST("/shows/:id/start", api.viewerStart)
	r.POST("/shows/:id/progress", api.viewerProgress)
	r.POST("/admin/shows/:id/skip", middleware.AdminRequired(), api.adminChangeTVSkip)
	call := func(user uuid.UUID, method, path string, body any, want int, data any) {
		t.Helper()
		b, e := json.Marshal(body)
		must(e)
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if user != uuid.Nil {
			req.Header.Set("Test-User", user.String())
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var res struct {
			Code int
			Data json.RawMessage
		}
		must(json.Unmarshal(w.Body.Bytes(), &res))
		if res.Code != want {
			t.Fatalf("%s %s 期望 %d，实际 %s", method, path, want, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "private") || strings.Contains(w.Body.String(), "file_id") {
			t.Fatal("观众接口泄露网盘身份")
		}
		if data != nil {
			must(json.Unmarshal(res.Data, data))
		}
	}
	path := "/shows/" + id.String()
	call(uuid.Nil, "GET", "/shows", nil, 401, nil)
	call(uuid.Nil, "POST", path+"/start", nil, 401, nil)
	call(owner, "GET", path, nil, 404, nil)
	source := cloud.DriveFile{Account: "115", ID: "99", Pick: "private", Name: "private.mkv", SeenAt: time.Now(), Duration: 2000, Parent: "20"}
	must(api.repo.SaveEpisode(ctx, owner, id, repository.EpisodeInput{Season: 2, Number: 9}, &source))
	var show repository.ViewerSeries
	call(owner, "GET", path, nil, 0, &show)
	ep := show.Episodes[0]
	var playback struct {
		PlayURL string `json:"play_url"`
	}
	call(owner, "GET", "/videos/"+ep.VideoID.String(), nil, 0, &playback)
	if playback.PlayURL != "/api/v1/videos/"+ep.VideoID.String()+"/cloud/index.m3u8" {
		t.Fatal("电视剧未复用鉴权云播放路径")
	}
	call(owner, "POST", path+"/start", gin.H{"episode_id": ep.ID, "video_id": uuid.New()}, 404, nil)
	var started struct{ Session uuid.UUID }
	call(owner, "POST", path+"/start", gin.H{"episode_id": ep.ID, "video_id": ep.VideoID}, 0, &started)
	call(owner, "POST", path+"/favorite", gin.H{"enabled": true}, 0, nil)
	report := gin.H{"session": started.Session, "sequence": 1, "seconds": 754, "duration": 2000, "completed": false}
	call(owner, "POST", path+"/progress", report, 0, nil)
	report["sequence"] = 2
	report["seconds"] = 1200
	call(other, "POST", path+"/progress", report, 0, nil)
	var catalog struct{ Items []repository.ViewerSeries }
	call(owner, "GET", "/shows", nil, 0, &catalog)
	if len(catalog.Items) != 1 || catalog.Items[0].ResumeSeconds != 754 || !catalog.Items[0].Favorite {
		t.Fatalf("用户历史错误 %+v", catalog)
	}
	call(other, "GET", path, nil, 0, &show)
	if show.Favorite || show.Episodes[0].Seconds != 0 {
		t.Fatal("不同用户共享了进度")
	}
	call(owner, "POST", path+"/favorite", gin.H{"enabled": false}, 0, nil)

	marker := gin.H{"season": 2, "episode_id": ep.ID, "revision": ep.Revision, "action": "set",
		"skip_segments": []gin.H{{"kind": "intro", "start_ms": 0, "end_ms": 106600, "automatic": true}}}
	call(other, "POST", "/admin"+path+"/skip", marker, 403, nil)
	call(owner, "POST", "/admin"+path+"/skip", marker, 0, nil)
	call(owner, "POST", "/admin"+path+"/skip", marker, 409, nil)
	call(other, "GET", path, nil, 0, &show)
	current := show.Episodes[0]
	if current.Revision <= ep.Revision || len(current.SkipSegments) != 1 || current.SkipSegments[0].EndMS != 106600 || !current.SkipSegments[0].Automatic {
		t.Fatal("观众端没有收到有效的人工标记")
	}
	call(other, "POST", path+"/start", gin.H{"episode_id": ep.ID, "video_id": ep.VideoID, "revision": current.Revision}, 0, nil)
	detail, err := api.repo.SeriesDetail(ctx, id)
	must(err)
	source.ID = "100"
	source.Duration = 700
	must(api.repo.RepairEpisode(ctx, id, ep.ID, repository.EpisodeRepair{Action: "replace", Revision: detail.Episodes[0].Revision}, &source))
	call(other, "POST", path+"/start", gin.H{"episode_id": ep.ID, "video_id": ep.VideoID, "revision": current.Revision}, 404, nil)
	show = repository.ViewerSeries{}
	call(owner, "GET", path, nil, 0, &show)
	if len(show.Episodes[0].SkipSegments) != 0 {
		t.Fatal("换绑后返回了旧播放标记")
	}
	if show.Favorite || show.ResumeSeconds != 0 || show.Episodes[0].Seconds != 754 || show.Episodes[0].ID != ep.ID {
		t.Fatalf("换绑短片后应保留进度并允许从头播放 %+v", show)
	}
}
