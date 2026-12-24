package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/cloud"
	"video-server/internal/models"
)

func TestMagnetBatchLifecycle(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	tasks := NewCloudDownloadRepository(pool)
	batches := NewCloudIngestBatchRepository(pool)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	b, err := batches.Create(ctx, models.CloudIngestBatch{MagnetMode: "smart", CloudOnly: true, TitleMode: "filename", VideoType: "movie", Tags: []string{"测试"}, ActorNames: []string{"演员"}, SkipMovieScrape: true})
	check(err)
	hash := strings.Repeat("b", 40)
	task, fresh, err := tasks.CreateOrGet(ctx, models.CloudDownloadTask{Protocol: "magnet", CloudOnly: true, IngestBatchID: &b.ID, MagnetState: "pending", InfoHash: hash, SourceURL: "magnet:?xt=urn:btih:" + hash, Status: "queued"})
	check(err)
	if !fresh || task.MagnetState != "pending" {
		t.Fatal(task)
	}
	if _, _, err := r.ClaimMagnetScan(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("未完成任务不应扫描", err)
	}
	check(tasks.CompleteMagnet(ctx, task.ID, models.CloudDownloadTask{CloudUserID: "42", CloudFileID: "19", DeclaredName: "目录"}))
	id, lease, err := r.ClaimMagnetScan(ctx)
	check(err)
	if id != task.ID {
		t.Fatal(id)
	}
	if _, _, err := r.ClaimMagnetScan(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("重复认领", err)
	}
	check(r.FinishMagnetScan(ctx, id, lease, nil, "目录读取失败"))
	check(r.RetryMagnetScan(ctx, id))
	_, next, err := r.ClaimMagnetScan(ctx)
	check(err)
	if err := r.FinishMagnetScan(ctx, id, lease, nil, "过期回执"); err == nil {
		t.Fatal("过期回执覆盖")
	}
	f := cloud.DriveFile{ID: "777", Name: "片名.mp4", Account: "42", Pick: "private-pick", SHA: strings.Repeat("a", 40), Size: 123, SeenAt: time.Now()}
	other := f
	other.ID = "888"
	check(r.FinishMagnetScan(ctx, id, next, []MagnetFile{{Path: "1/片名.mp4", File: f}, {Path: "2/片名.mp4", File: other, Suspect: true}}, ""))
	members, err := r.MagnetMembers(ctx, b.ID)
	check(err)
	if len(members) != 1 || len(members[0].Files) != 2 || members[0].Files[0].Linked || !members[0].Files[1].Suspect {
		t.Fatal(members)
	}
	raw, err := json.Marshal(members)
	check(err)
	if strings.Contains(string(raw), f.Pick) || strings.Contains(string(raw), f.SHA) {
		t.Fatal("泄露内部标识")
	}
	key := members[0].Files[0].ID
	file, preset, err := r.MagnetSelection(ctx, key)
	check(err)
	if file.ID != f.ID || file.Name != f.Name || preset.MagnetMode != "smart" || !preset.SkipMovieScrape {
		t.Fatal(file, preset)
	}
	vid, dup, err := r.PublishMagnet(ctx, nil, file, preset)
	check(err)
	if dup || vid == uuid.Nil {
		t.Fatal(vid, dup)
	}
	detail, err := r.GetVideoDetail(ctx, vid, uuid.New())
	check(err)
	if !detail.CloudOnly || len(detail.Tags) != 1 || len(detail.Actors) != 1 {
		t.Fatal(detail)
	}
	var jobs int
	check(pool.QueryRow(ctx, "SELECT count(*) FROM movie_jobs WHERE video_id=$1", vid).Scan(&jobs))
	if jobs != 0 {
		t.Fatal("未关闭自动刮削")
	}
	members, err = r.MagnetMembers(ctx, b.ID)
	check(err)
	for _, entry := range members[0].Files {
		if !entry.Linked {
			t.Fatal("未识别重复", entry)
		}
	}
	summaries, err := batches.ListSummaries(ctx, 50)
	check(err)
	if len(summaries) != 1 || summaries[0].MagnetMode != "smart" {
		t.Fatal(summaries)
	}
	check(r.RetryMagnetScan(ctx, id))
	if _, _, err = r.MagnetSelection(ctx, key); err == nil {
		t.Fatal("已重新扫描的选择仍能提交")
	}
	for _, direction := range []string{"down", "up"} {
		migration, err := os.ReadFile("../../migrations/0070_magnet_batches." + direction + ".sql")
		check(err)
		_, err = pool.Exec(ctx, string(migration))
		check(err)
	}
	task, err = tasks.GetByID(ctx, id)
	check(err)
	if !task.CloudOnly || task.Status != "completed" || task.MagnetState != "" {
		t.Fatal("回滚再升级不得重复处理旧任务", task)
	}
	detail, err = r.GetVideoDetail(ctx, vid, uuid.New())
	check(err)
	if !detail.CloudOnly {
		t.Fatal("回滚扫描数据不得删除已有云盘来源")
	}
}
