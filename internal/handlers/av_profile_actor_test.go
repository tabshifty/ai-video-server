package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/services"
)

func TestAVActorConfirmation(t *testing.T) {
	dsn := os.Getenv("CLOUD_VIDEO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("需要隔离 PostgreSQL")
	}
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	check(err)
	schema := "av_actor_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	check(err)
	defer db.Close()
	exec := func(sql string, args ...any) { t.Helper(); _, err := db.Exec(ctx, sql, args...); check(err) }
	exec("CREATE SCHEMA " + schema)
	defer exec("DROP SCHEMA " + schema + " CASCADE")
	files, err := filepath.Glob("../../migrations/*.up.sql")
	check(err)
	for _, file := range files {
		b, err := os.ReadFile(file)
		check(err)
		exec(strings.TrimPrefix(string(b), "\ufeff"))
	}
	repo := repository.NewVideoRepository(db)
	id := uuid.New()
	exec("INSERT INTO videos(id,title,type,status) VALUES($1,'示例影片','av','ready')", id)
	_, err = repo.LinkAV(ctx, id, "ABC-123", uuid.Nil, false)
	check(err)
	p, err := repo.AVProfile(ctx, id)
	check(err)
	p.Fields = map[string]string{"actors": "演员甲、演员乙"}
	check(repo.SaveAV(ctx, p))
	p, err = repo.AVProfile(ctx, id)
	check(err)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer upstream.Close()
	svc := services.NewScraperService(repo, "", "", "", "", time.Second)
	svc.ConfigureAVScraper(upstream.URL, "test", time.Second)
	api := &API{repo: repo, scrapeSvc: svc}
	post := func(args gin.H) json.RawMessage {
		t.Helper()
		args["profile"], args["revision"] = p.ID, p.Revision
		body, err := json.Marshal(args)
		check(err)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("POST", "/", bytes.NewReader(body))
		c.Params = gin.Params{{Key: "id", Value: id.String()}}
		api.AVProfile(c)
		var result struct {
			Code int
			Msg  string
			Data json.RawMessage
		}
		check(json.Unmarshal(rec.Body.Bytes(), &result))
		if result.Code != 0 {
			t.Fatal(result.Msg)
		}
		return result.Data
	}
	var preview models.AdminActor
	check(json.Unmarshal(post(gin.H{"action": "actor", "name": "演员甲"}), &preview))
	if preview.Name != "演员甲" || preview.ID != uuid.Nil {
		t.Fatal("新演员核对结果异常")
	}
	if _, err = repo.GetActorByName(ctx, "演员甲"); !repository.IsNotFound(err) {
		t.Fatal("预览不应创建演员")
	}
	var result struct {
		Actors  []models.AdminVideoActor
		Warning string `json:"avatar_warning"`
	}
	check(json.Unmarshal(post(gin.H{"action": "actor", "name": "演员甲", "confirm": true}), &result))
	if len(result.Actors) != 1 || result.Actors[0].Name != "演员甲" || result.Warning == "" {
		t.Fatalf("头像失败时仍应返回已关联演员 %+v", result)
	}
	// 基本信息没有改演员时，省略两个演员字段，保留独立提交的关系及来源。
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("PUT", "/", strings.NewReader(`{"title":"改过的标题","status":"ready"}`))
	c.Params = gin.Params{{Key: "id", Value: id.String()}}
	api.AdminUpdateVideo(c)
	var saved apiEnvelope
	check(json.Unmarshal(rec.Body.Bytes(), &saved))
	if saved.Code != 0 {
		t.Fatal(rec.Body.String())
	}
	detail, err := repo.AdminVideoDetail(ctx, id)
	check(err)
	if detail.Title != "改过的标题" || len(detail.Actors) != 1 || detail.Actors[0].ID != result.Actors[0].ID || detail.Actors[0].BindSource != "scrape_av" {
		t.Fatal("基本信息和演员关联不一致")
	}
	target, err := repo.CreateActor(ctx, models.AdminActorInput{Name: "演员乙", Active: true})
	check(err)
	check(json.Unmarshal(post(gin.H{"action": "merge", "from": result.Actors[0].ID, "target": target.ID, "confirm": true}), &result))
	if len(result.Actors) != 1 || result.Actors[0].ID != target.ID || !slices.Contains(result.Actors[0].Aliases, "演员甲") {
		t.Fatal("合并后应返回保留的演员")
	}
}
