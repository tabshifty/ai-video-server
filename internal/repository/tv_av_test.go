package repository

import (
	"context"
	"os"
	"strings"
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
	exec(`CREATE TEMP TABLE videos(id uuid primary key, type text, status text,title text,description text,thumbnail_path text, duration_seconds int,height int,created_at timestamptz,metadata jsonb);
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

	migration, err := os.ReadFile("../../migrations/0065_av_collections.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(strings.ReplaceAll(string(migration), "CREATE TABLE ", "CREATE TEMP TABLE "))
	exec("CREATE TEMP TABLE video_tags(video_id uuid,tag text)")
	a, err := repo.SaveAVCollection(ctx, uuid.Nil, models.AVCollectionInput{Title: "一", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	b, err := repo.SaveAVCollection(ctx, uuid.Nil, models.AVCollectionInput{Title: "二", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	list, err := repo.AVCollections(ctx, true, "", "", 1, 20)
	if err != nil || list.TotalCount != 0 {
		t.Fatal("空合集不应展示", err)
	}
	for _, cid := range []uuid.UUID{a, b} {
		if err := repo.ChangeAVMembers(ctx, cid, []uuid.UUID{id, id}, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.ChangeAVMembers(ctx, a, []uuid.UUID{other, uuid.New()}, true); err == nil {
		t.Fatal("无效成员应整批拒绝")
	}
	list, err = repo.AVCollections(ctx, true, "", "", 1, 20)
	if err != nil || list.TotalCount != 2 || list.Items[0].VideoCount != 1 || list.Items[0].PosterURL != first.PosterURL {
		t.Fatalf("目录 %+v %v", list, err)
	}
	pick, err := repo.AVCandidates(ctx, a, false, "甲", "", "", 1, 20)
	if err != nil || pick.TotalCount != 1 || !pick.Items[0].Joined {
		t.Fatalf("选片 %+v %v", pick, err)
	}
	exec("UPDATE videos SET metadata=jsonb_build_object('site_category','japanese') WHERE id=$1", id)
	exec("INSERT INTO video_tags VALUES($1,'专题')", id)
	pick, err = repo.AVCandidates(ctx, a, true, "ABC", "japanese", "专题", 1, 20)
	if err != nil || pick.TotalCount != 1 {
		t.Fatalf("组合筛选 %+v %v", pick, err)
	}
	input := models.AVCollectionInput{Title: "一", Active: true, CoverAction: "upload", CoverData: []byte("图片")}
	if _, err = repo.SaveAVCollection(ctx, a, input); err != nil {
		t.Fatal(err)
	}
	data, err := repo.AVCollectionCover(ctx, a, false)
	if err != nil || string(data) != "图片" {
		t.Fatal("读取封面", err)
	}
	input.CoverVideoID = &other
	input.CoverAction = "video"
	input.CoverData = nil
	if _, err = repo.SaveAVCollection(ctx, a, input); err == nil {
		t.Fatal("不能指定合集外的影片")
	}
	input.CoverVideoID = &id
	if _, err = repo.SaveAVCollection(ctx, a, input); err != nil {
		t.Fatal(err)
	}
	list, err = repo.AVCollections(ctx, false, "一", "1", 1, 20)
	if err != nil || list.TotalCount != 1 || list.Items[0].PosterURL != first.PosterURL {
		t.Fatal("指定海报", err)
	}
	if err := repo.ChangeAVMembers(ctx, a, []uuid.UUID{id}, false); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteAVCollection(ctx, a); err != nil {
		t.Fatal(err)
	}
	cards, n, err := repo.TVAVCards(ctx, user, models.TVAVFilter{CollectionID: &b}, 20, 0)
	if err != nil || n != 1 || cards[0].ID != id.String() {
		t.Fatalf("关联隔离 %+v %v", cards, err)
	}
	exec("UPDATE av_collections SET active=false")
	_, n, err = repo.TVAVCards(ctx, user, models.TVAVFilter{CollectionID: &b}, 20, 0)
	if err != nil || n != 0 {
		t.Fatalf("停用未隐藏 %d %v", n, err)
	}
	exec("DELETE FROM videos WHERE id=$1", id)
	list, err = repo.AVCollections(ctx, false, "", "", 1, 20)
	if err != nil || list.TotalCount != 1 || list.Items[0].MemberCount != 0 {
		t.Fatalf("删除级联 %+v %v", list, err)
	}
}
