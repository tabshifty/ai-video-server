package repository

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"video-server/internal/models"
)

func TestDramaProgressMigration(t *testing.T) {
	up := readMigrationForTest(t, "0059_drama_watch_progress.up.sql")
	down := readMigrationForTest(t, "0059_drama_watch_progress.down.sql")
	assertSQLPattern(t, up, `(?is)primary\s+key\s*\(\s*user_id\s*,\s*drama_id\s*\)`)
	assertSQLPattern(t, up, `(?is)user_id\s+UUID\s+NOT\s+NULL\s+REFERENCES\s+users\(id\)\s+ON\s+DELETE\s+CASCADE`)
	assertSQLPattern(t, up, `(?is)video_id\s+UUID\s+NOT\s+NULL\s*,`)
	assertSQLPattern(t, down, `(?is)drop\s+table\s+if\s+exists\s+drama_watch_progress`)
}

// 独立临时表不接触业务数据；验证 SQL 的就绪过滤、集归属、账号隔离和删除回退。
func TestDramaPlaybackPostgres(t *testing.T) {
	dsn := os.Getenv("DRAMA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("设置 DRAMA_TEST_DATABASE_URL 后验证真实 PostgreSQL 短剧查询")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `CREATE TEMP TABLE dramas(id UUID PRIMARY KEY,title TEXT,cover_path TEXT,updated_at TIMESTAMPTZ);
 CREATE TEMP TABLE videos(id UUID PRIMARY KEY,title TEXT,status TEXT,type TEXT,duration_seconds INT,thumbnail_path TEXT,created_at TIMESTAMPTZ);
 CREATE TEMP TABLE drama_episodes(drama_id UUID,video_id UUID,episode_no INT,title TEXT);
 CREATE TEMP TABLE drama_watch_progress(user_id UUID,drama_id UUID,video_id UUID,watch_seconds INT,completed BOOLEAN,updated_at TIMESTAMPTZ DEFAULT clock_timestamp(),PRIMARY KEY(user_id,drama_id));`)
	if err != nil {
		t.Fatal(err)
	}
	drama, empty, video, failed, user, other := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO dramas VALUES($1,'有内容','',now()),($2,'空剧','',now());`, drama, empty)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO videos VALUES($1,'第三集','ready','drama',30,'thumb',now()),($2,'第一集','failed','drama',30,'thumb',now());`, video, failed)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO drama_episodes VALUES($1,$2,3,''),($1,$3,1,'');`, drama, video, failed)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewVideoRepository(pool)
	cards, total, err := repo.ListPlayableDramas(ctx, 1, 24)
	if err != nil || total != 1 || len(cards) != 1 || cards[0].ID != drama {
		t.Fatalf("catalog=%+v total=%d err=%v", cards, total, err)
	}
	episodes, err := repo.ListPlayableDramaEpisodes(ctx, drama)
	if err != nil || len(episodes) != 1 || episodes[0].EpisodeNo != 3 {
		t.Fatalf("episodes=%+v err=%v", episodes, err)
	}
	if err := repo.SaveDramaProgress(ctx, user, drama, models.DramaProgress{VideoID: video, WatchSeconds: 80}); err != nil {
		t.Fatal(err)
	}
	p, err := repo.GetDramaProgress(ctx, user, drama)
	if err != nil || p == nil || p.WatchSeconds != 30 {
		t.Fatalf("progress=%+v err=%v", p, err)
	}
	p, err = repo.GetDramaProgress(ctx, other, drama)
	if err != nil || p != nil {
		t.Fatalf("cross-account progress=%+v err=%v", p, err)
	}
	if err := repo.SaveDramaProgress(ctx, user, empty, models.DramaProgress{VideoID: video}); err != ErrDramaEpisodeNotFound {
		t.Fatalf("foreign episode err=%v", err)
	}
	if err := repo.SaveDramaProgress(ctx, user, drama, models.DramaProgress{VideoID: failed}); err != ErrDramaEpisodeNotFound {
		t.Fatalf("failed episode err=%v", err)
	}
	if err := repo.SaveDramaProgress(ctx, user, drama, models.DramaProgress{VideoID: video, WatchSeconds: 4, Completed: true}); err != nil {
		t.Fatal(err)
	}
	p, err = repo.GetDramaProgress(ctx, user, drama)
	if err != nil || p == nil || p.WatchSeconds != 4 || !p.Completed {
		t.Fatalf("last received=%+v err=%v", p, err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM drama_episodes WHERE video_id=$1`, video); err != nil {
		t.Fatal(err)
	}
	p, err = repo.GetDramaProgress(ctx, user, drama)
	if err != nil || p == nil || p.VideoID != video {
		t.Fatalf("deleted episode must retain identity: %+v err=%v", p, err)
	}
}
