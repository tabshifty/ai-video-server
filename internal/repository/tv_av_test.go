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
	collections := repo.AVCollections()
	a, err := collections.Save(ctx, uuid.Nil, models.FilmCollectionInput{Title: "一", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	b, err := collections.Save(ctx, uuid.Nil, models.FilmCollectionInput{Title: "二", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	list, err := collections.List(ctx, true, "", "", 1, 20)
	if err != nil || list.TotalCount != 0 {
		t.Fatal("空合集不应展示", err)
	}
	for _, cid := range []uuid.UUID{a, b} {
		if err := collections.ChangeMembers(ctx, cid, []uuid.UUID{id, id}, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := collections.ChangeMembers(ctx, a, []uuid.UUID{other, uuid.New()}, true); err == nil {
		t.Fatal("无效成员应整批拒绝")
	}
	list, err = collections.List(ctx, true, "", "", 1, 20)
	if err != nil || list.TotalCount != 2 || list.Items[0].VideoCount != 1 || list.Items[0].PosterURL != first.PosterURL {
		t.Fatalf("目录 %+v %v", list, err)
	}
	pick, err := collections.Candidates(ctx, a, false, "甲", "", "", 1, 20)
	if err != nil || pick.TotalCount != 1 || !pick.Items[0].Joined {
		t.Fatalf("选片 %+v %v", pick, err)
	}
	exec("UPDATE videos SET metadata=jsonb_build_object('site_category','japanese') WHERE id=$1", id)
	exec("INSERT INTO video_tags VALUES($1,'专题')", id)
	pick, err = collections.Candidates(ctx, a, true, "ABC", "japanese", "专题", 1, 20)
	if err != nil || pick.TotalCount != 1 {
		t.Fatalf("组合筛选 %+v %v", pick, err)
	}
	input := models.FilmCollectionInput{Title: "一", Active: true, CoverAction: "upload", CoverData: []byte("图片")}
	if _, err = collections.Save(ctx, a, input); err != nil {
		t.Fatal(err)
	}
	data, err := collections.Cover(ctx, a, false)
	if err != nil || string(data) != "图片" {
		t.Fatal("读取封面", err)
	}
	input.CoverVideoID = &other
	input.CoverAction = "video"
	input.CoverData = nil
	if _, err = collections.Save(ctx, a, input); err == nil {
		t.Fatal("不能指定合集外的影片")
	}
	input.CoverVideoID = &id
	if _, err = collections.Save(ctx, a, input); err != nil {
		t.Fatal(err)
	}
	list, err = collections.List(ctx, false, "一", "1", 1, 20)
	if err != nil || list.TotalCount != 1 || list.Items[0].PosterURL != first.PosterURL {
		t.Fatal("指定海报", err)
	}
	if err := collections.ChangeMembers(ctx, a, []uuid.UUID{id}, false); err != nil {
		t.Fatal(err)
	}
	if err := collections.Delete(ctx, a); err != nil {
		t.Fatal(err)
	}
	cards, n, err := repo.TVAVCards(ctx, user, models.TVAVFilter{CollectionID: &b}, 20, 0)
	if err != nil || n != 1 || cards[0].ID != id.String() {
		t.Fatalf("关联隔离 %+v %v", cards, err)
	}
	wide := uuid.New()
	exec(`UPDATE av_profiles SET content = content || jsonb_build_object('artwork',jsonb_build_array(
		jsonb_build_object('id',$1::text,'kind','cover','width',800,'height',538),
		jsonb_build_object('id',$2::text,'kind','poster','width',379,'height',538,'original_id',$1::text)))`, wide.String(), art.String())
	wantWide := "/api/v1/videos/" + id.String() + "/av-images/" + wide.String()
	paired := fetch(user, models.TVAVFilter{}, 0)[0]
	if paired.PosterURL != first.PosterURL || paired.BackdropURL != wantWide {
		t.Fatalf("竖版主图应带上同源横版 %+v", paired)
	}
	list, err = collections.List(ctx, true, "", "", 1, 20)
	if err != nil || len(list.Items) != 1 || list.Items[0].PosterURL != wantWide {
		t.Fatalf("合集横版 %+v %v", list, err)
	}
	exec(`UPDATE av_profiles SET content=jsonb_set(content,'{fields,cover}',to_jsonb($1::text))`, wide.String())
	if card := fetch(user, models.TVAVFilter{}, 0)[0]; card.PosterURL != first.PosterURL || card.BackdropURL != wantWide {
		t.Fatalf("横版主图应使用配套竖版 %+v", card)
	}
	exec(`UPDATE av_profiles SET content=content #- '{artwork,1}'`)
	if card := fetch(user, models.TVAVFilter{}, 0)[0]; card.PosterURL != wantWide+"?variant=portrait-v2" || card.BackdropURL != wantWide {
		t.Fatalf("已有横图按需生成竖版 %+v", card)
	}
	exec(`UPDATE videos SET metadata='{"site_category":"western"}' WHERE id=$1`, id)
	if card := fetch(user, models.TVAVFilter{}, 0)[0]; card.PosterURL != wantWide || card.BackdropURL != wantWide {
		t.Fatalf("欧美单张横图应完整显示 %+v", card)
	}
	exec(`UPDATE videos SET metadata=NULL WHERE id=$1`, id)
	exec(`UPDATE av_profiles SET code='TPDB:example'`)
	cards, n, err = repo.TVAVCards(ctx, user, models.TVAVFilter{CollectionID: &b}, 20, 0)
	if err != nil || n != 1 || cards[0].PosterURL != wantWide || cards[0].BackdropURL != wantWide {
		t.Fatalf("合集成员应按绑定的欧美资料保留横图 %+v %v", cards, err)
	}
	exec(`UPDATE videos SET thumbnail_path='local.jpg',metadata='{"poster_original_file_path":"original.jpg","poster_variant":"cropped"}' WHERE id=$1`, id)
	wantLocal := "/api/v1/videos/" + id.String() + "/thumbnail?variant=original"
	if card := fetch(user, models.TVAVFilter{}, 0)[0]; card.PosterURL != wantLocal || card.BackdropURL != wantLocal {
		t.Fatalf("欧美旧自动裁图应改用完整原图 %+v", card)
	}
	// 欧美发行的编号仅用于关联与检索。列表和合集均显示片名。
	for _, tc := range []struct {
		category, code, originalCode, title, want string
	}{
		{"", "STASHDB:12345678-1234-1234-1234-123456789abc", "", "  共享片名  ", "共享片名"},
		{"", "TPDB:example", "OLD-001", "共享片名", "共享片名"},
		{"", "OLD001", "TPDB:legacy", "TPDB:legacy", "原片"},
		{"western", "OLD001", "OLD-001", "  ", "原片"},
		{"japanese", "ABC101", "ABC-101", "共享片名", "ABC-101"},
		{"fc2", "FC2123", "FC2-123", "共享片名", "FC2-123"},
	} {
		exec(`UPDATE videos SET metadata=jsonb_build_object('site_category',$2::text) WHERE id=$1`, id, tc.category)
		exec(`UPDATE av_profiles SET code=$1, content=jsonb_build_object('original_code',$2::text,
			'fields',jsonb_build_object('title',$3::text)) WHERE id=$4`, tc.code, tc.originalCode, tc.title, id)
		if card := fetch(user, models.TVAVFilter{}, 0)[0]; card.Title != tc.want {
			t.Errorf("%s 列表标题 %q，期望 %q", tc.code, card.Title, tc.want)
		}
		queries := []string{tc.want, tc.code}
		if tc.originalCode != "" {
			queries = append(queries, tc.originalCode)
		}
		for _, query := range queries {
			got := fetch(user, models.TVAVFilter{CollectionID: &b, Query: query}, 0)
			if len(got) != 1 || got[0].Title != tc.want {
				t.Errorf("%s 合集搜索 %q 应返回片名 %q，实际 %+v", tc.code, query, tc.want, got)
			}
		}
	}
	exec("DELETE FROM av_bindings WHERE video_id=$1", id)
	exec(`UPDATE videos SET metadata='{"code":"TPDB:legacy"}' WHERE id=$1`, id)
	if card := fetch(user, models.TVAVFilter{}, 0)[0]; card.Title != "原片" {
		t.Errorf("未绑定的旧记录应显示原片名，实际 %q", card.Title)
	}
	exec("UPDATE videos SET title='TPDB:legacy' WHERE id=$1", id)
	if card := fetch(user, models.TVAVFilter{}, 0)[0]; card.Title != "未知片名" {
		t.Errorf("原片名也是平台编号时不应展示编号，实际 %q", card.Title)
	}
	exec("UPDATE av_collections SET active=false")
	_, n, err = repo.TVAVCards(ctx, user, models.TVAVFilter{CollectionID: &b}, 20, 0)
	if err != nil || n != 0 {
		t.Fatalf("停用未隐藏 %d %v", n, err)
	}
	exec("DELETE FROM videos WHERE id=$1", id)
	list, err = collections.List(ctx, false, "", "", 1, 20)
	if err != nil || list.TotalCount != 1 || list.Items[0].MemberCount != 0 {
		t.Fatalf("删除级联 %+v %v", list, err)
	}
}

func TestTVAVLegacyCovers(t *testing.T) {
	id := uuid.New()
	main := models.AVArtwork{ID: uuid.New(), Site: "javdb", Kind: "poster", Width: 358, Height: 538}
	wide := models.AVArtwork{ID: uuid.New(), Site: "javdb", Kind: "cover", Width: 800, Height: 538}
	other := wide
	other.ID = uuid.New()
	cover := main.ID.String()
	original := avPosterURL(id, "", cover)
	url := avPosterURL(id, "", wide.ID.String())
	for _, tc := range []struct {
		name                string
		arts                []models.AVArtwork
		portrait, landscape string
	}{
		{"旧右裁", []models.AVArtwork{main, wide}, url + "?variant=portrait-v2", url},
		{"只有竖图", []models.AVArtwork{main}, original, ""},
		{"多个同尺寸候选不改竖图", []models.AVArtwork{main, other, wide}, original, url},
		{"不把剧照当横图", []models.AVArtwork{main, {ID: uuid.New(), Kind: "still"}}, original, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if p, w := tvAVCovers(id, "", cover, tc.arts, tvAVCoverOptions{}); p != tc.portrait || w != tc.landscape {
				t.Fatal(p, w)
			}
		})
	}
	if p, w := tvAVCovers(id, "local.jpg", cover, []models.AVArtwork{wide, main}, tvAVCoverOptions{hasOriginal: true}); p != "/api/v1/videos/"+id.String()+"/thumbnail" || w != p+"?variant=original" {
		t.Fatal("旧刮削缩略图与原图", p, w)
	}
}

func TestTVAVWesternCovers(t *testing.T) {
	id := uuid.New()
	for _, site := range []string{"stashdb", "theporndb"} {
		t.Run(site, func(t *testing.T) {
			wide := models.AVArtwork{ID: uuid.New(), Kind: "cover", Site: site, Width: 1280, Height: 720}
			portrait := models.AVArtwork{ID: uuid.New(), Kind: "poster", Site: site, Width: 480, Height: 720}
			wantWide := avPosterURL(id, "", wide.ID.String())
			wantPortrait := avPosterURL(id, "", portrait.ID.String())
			if p, w := tvAVCovers(id, "", wide.ID.String(), []models.AVArtwork{wide}, tvAVCoverOptions{}); p != wantWide || w != wantWide {
				t.Fatalf("不应从单张横图裁出竖图 %s %s", p, w)
			}
			if p, w := tvAVCovers(id, "", portrait.ID.String(), []models.AVArtwork{wide, portrait}, tvAVCoverOptions{}); p != wantPortrait || w != wantWide {
				t.Fatalf("已选竖图不能被同高横图覆盖 %s %s", p, w)
			}
			portrait.OriginalID = wide.ID.String()
			if p, w := tvAVCovers(id, "", wide.ID.String(), []models.AVArtwork{wide, portrait}, tvAVCoverOptions{}); p != wantPortrait || w != wantWide {
				t.Fatalf("应保留明确配对的竖图 %s %s", p, w)
			}
		})
	}
}
