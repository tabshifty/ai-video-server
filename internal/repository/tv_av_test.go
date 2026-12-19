package repository

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"video-server/internal/models"
)

func TestTVAVCardsPostgres(t *testing.T) {
	dsn := os.Getenv("TV_AV_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("设置 TV_AV_TEST_DATABASE_URL 后验证 TV 片库临时表")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TEMP TABLE videos(id uuid, type text, status text,title text,description text,thumbnail_path text, duration_seconds int,height int,created_at timestamptz,metadata jsonb);
 CREATE TEMP TABLE av_bindings(video_id uuid,profile_id uuid);
 CREATE TEMP TABLE av_profiles(id uuid,code text,content jsonb);
 CREATE TEMP TABLE user_video_actions(user_id uuid,video_id uuid,action_type text,watch_seconds int,updated_at timestamptz);
 CREATE TEMP TABLE actors(id uuid,name text,active bool);
 CREATE TEMP TABLE video_actors(video_id uuid,actor_id uuid);`)
	id, other, user, art := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO videos VALUES ($1,'av','ready','原片',null,'',100,2160,now(),null),
 ($2,'av','ready','ABC-100','  ',null,null,null,now()-interval '1 day','{"release_date":"未知"}'),
 (gen_random_uuid(),'av','failed','坏片',null,null,0,0,now(),null),(gen_random_uuid(),'movie','ready','电影',null,null,0,0,now(),null)`, id, other)
	exec("INSERT INTO av_bindings VALUES($1,$1)", id)
	exec(`INSERT INTO av_profiles VALUES($1,'ABC101',jsonb_build_object('original_code','ABC-101','fields',jsonb_build_object('actors','甲、乙','overview','剧情','release_date','2026-01-02','cover',$2::text)))`, id, art.String())
	exec(`INSERT INTO user_video_actions VALUES ($1,$2,'view',30,now()),($1,$2,'favorite',0,now())`, user, id)
	repo := NewVideoRepository(db)
	fetch := func(u uuid.UUID, f models.TVAVFilter, offset int) []models.TvCatalogWallItemDto {
		t.Helper()
		items, total, err := repo.TVAVCards(ctx, u, f, 1, offset)
		if err != nil {
			t.Fatal(err)
		}
		if f.Tab == "" && f.Query == "" && f.Filter == "" && total != 2 {
			t.Fatalf("总数 %d", total)
		}
		return items
	}
	first := fetch(user, models.TVAVFilter{SortBy: "release"}, 0)[0]
	if first.Title != "ABC-101" || first.VideoID != id.String() || first.Overview != "剧情" || first.Actors != "甲、乙" || first.PosterURL != "/api/v1/videos/"+id.String()+"/av-images/"+art.String() || first.ProgressPercent != 30 || !first.Favorited {
		t.Fatalf("共享资料 %+v", first)
	}
	blank := fetch(user, models.TVAVFilter{}, 1)[0]
	if blank.Title != "ABC-100" || blank.Overview != "" || blank.PosterURL != "" || blank.VideoID != other.String() {
		t.Fatalf("无资料 %+v", blank)
	}
	if len(fetch(user, models.TVAVFilter{Query: "甲", Filter: "4K", Tab: "favorites"}, 0)) != 1 || len(fetch(user, models.TVAVFilter{Filter: "no_poster"}, 0)) != 1 {
		t.Fatal("组合筛选异常")
	}
	for _, tab := range []string{"favorites", "continue"} {
		if len(fetch(uuid.New(), models.TVAVFilter{Tab: tab}, 0)) != 0 {
			t.Fatal("跨用户返回记录")
		}
	}
	exec("INSERT INTO user_video_actions VALUES ($1,$2,'completed',100,now())", user, id)
	if len(fetch(user, models.TVAVFilter{Tab: "continue"}, 0)) != 0 {
		t.Fatal("已播完仍显示续播")
	}
}
