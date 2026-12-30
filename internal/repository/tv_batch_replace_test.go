package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"video-server/internal/cloud"
)

func TestTVBatchReplace(t *testing.T) {
	ctx := context.Background()
	db := cloudVideoTestPool(t)
	r := NewVideoRepository(db)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	owner, series := uuid.New(), uuid.New()
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'owner','owner@test','x')", owner)
	check(err)
	check(r.CreateSeries(ctx, SeriesInfo{ID: series, Title: "示例剧"}))
	file := func(n, edition int) cloud.DriveFile {
		return cloud.DriveFile{
			Account: "115", ID: fmt.Sprint(edition*1000 + n), Name: fmt.Sprintf("示例剧.S01E%02d.%dp.mkv", n, 1080*edition),
			Size: int64(edition) * 1024000, Parent: "12", Pick: "private-pick", SeenAt: time.Now(), Duration: 3000,
		}
	}
	for n := 1; n <= 4; n++ {
		old := file(n, 1)
		check(r.SaveEpisode(ctx, owner, series, EpisodeInput{Season: 1, Number: n, Title: "保留手工标题"}, &old))
	}
	detail := func() []SeriesEpisode {
		t.Helper()
		d, e := r.SeriesDetail(ctx, series)
		check(e)
		return d.Episodes
	}
	before := detail()
	session, err := r.ViewerStart(ctx, owner, series, before[0].ID, *before[0].VideoID)
	check(err)
	progress := func(seq, seconds int) {
		t.Helper()
		check(r.ViewerProgress(ctx, owner, series, ViewerReport{Session: session, Sequence: seq, Seconds: seconds, Duration: 3000}))
	}
	progress(1, 740)
	id, err := r.CreateTVBatch(ctx, owner, series, 1)
	check(err)
	g, err := r.AddTVGroup(ctx, owner, id, TVFolder{Key: "files", Account: "115", Source: "drive", Name: "新目录"})
	check(err)
	files := []TVFile{{File: file(1, 2)}, {File: file(2, 2)}, {File: file(3, 2)}, {File: file(4, 2)}, {File: file(5, 2)}, {File: file(1, 3)}, {File: file(1, 1)}}
	check(r.AddTVFiles(ctx, owner, id, g, files))
	read := func() TVBatch {
		t.Helper()
		b, e := r.TVBatch(ctx, owner, id)
		check(e)
		return b
	}
	b := read()
	target := b.Rows[0].ReplaceTarget
	if target == nil || target.EpisodeID != before[0].ID || target.Name != file(1, 1).Name || target.Size != file(1, 1).Size || b.Rows[0].Size != file(1, 2).Size {
		t.Fatalf("文件对比不完整 %+v", target)
	}
	if b.Rows[4].ReplaceTarget != nil || b.Rows[6].ReplaceTarget != nil || b.Rows[5].ReplaceTarget == nil {
		t.Fatal("空位或已占用文件不得参与换源，同集多版本需能手选")
	}
	raw, err := json.Marshal(b)
	check(err)
	if strings.Contains(string(raw), "private-pick") || strings.Contains(string(raw), "file_id") {
		t.Fatal("泄露文件凭据或网盘编号")
	}
	unexpected := func(context.Context, *cloud.DriveFile) error {
		t.Fatal("不应请求 115")
		return nil
	}
	n, err := r.PublishTVBatch(ctx, owner, id, b.Revision, []uuid.UUID{b.Rows[0].ID}, unexpected)
	check(err)
	if n != 0 {
		t.Fatal("普通发布覆盖了已有来源")
	}
	item := func(i int) TVReplacement {
		row := b.Rows[i]
		return TVReplacement{ID: row.ID, EpisodeID: row.ReplaceTarget.EpisodeID, Revision: row.ReplaceTarget.Revision}
	}
	for _, pair := range [][]TVReplacement{nil, {item(0), item(0)}, {item(0), item(5)}, {{ID: uuid.New(), EpisodeID: target.EpisodeID, Revision: target.Revision}}} {
		if _, e := r.ReplaceTVBatch(ctx, owner, id, b.Revision, pair, unexpected); !errors.Is(e, ErrSeriesConflict) {
			t.Fatalf("未拒绝无效选择 %v", e)
		}
	}
	if _, e := r.ReplaceTVBatch(ctx, uuid.New(), id, b.Revision, []TVReplacement{item(0)}, unexpected); e == nil {
		t.Fatal("允许跨管理员提交")
	}
	check(r.ClaimDriveRecycle(ctx, owner, files[2].File))
	other := file(4, 3)
	inspect := func(ctx context.Context, f *cloud.DriveFile) error {
		switch f.ID {
		case files[0].File.ID:
			return r.RepairEpisode(ctx, series, before[3].ID, EpisodeRepair{Action: "replace", Revision: before[3].Revision}, &other)
		case files[1].File.ID:
			return errors.New("模拟核验失败")
		case files[2].File.ID, files[3].File.ID:
			return nil
		default:
			return unexpected(ctx, f)
		}
	}
	choices := []TVReplacement{item(0), item(1), item(2), item(3)}
	n, err = r.ReplaceTVBatch(ctx, owner, id, b.Revision, choices, inspect)
	check(err)
	if n != 1 {
		t.Fatalf("应只换成功一集，实际 %d", n)
	}
	after := detail()
	if len(after) != 4 || after[0].File != files[0].File.Name || after[0].ID != before[0].ID || *after[0].VideoID != *before[0].VideoID || after[0].Title != before[0].Title {
		t.Fatal("换源错误或分集身份、标题变更")
	}
	if after[1].File != before[1].File || after[2].File != before[2].File || after[3].File != other.Name {
		t.Fatal("未保护核验失败、回收中或被并发换绑的旧来源")
	}
	progress(2, 990)
	view, err := r.ViewerDetail(ctx, owner, series)
	check(err)
	if view.ResumeSeconds != 740 {
		t.Fatal("未保留进度或接受了旧会话回报")
	}
	if _, err = r.ReplaceTVBatch(ctx, owner, id, b.Revision, choices, unexpected); !errors.Is(err, ErrSeriesConflict) {
		t.Fatal("接受了过期批次")
	}
	b = read()
	if !b.Rows[0].Published || b.Rows[0].ReplaceTarget != nil || b.Rows[1].Failure == "" || b.Rows[2].Failure == "" || b.Rows[3].Failure == "" || b.Rows[5].Published {
		t.Fatal("未记录逐集结果或提交了未选行")
	}
	n, err = r.ReplaceTVBatch(ctx, owner, id, b.Revision, []TVReplacement{item(1)}, func(context.Context, *cloud.DriveFile) error { return nil })
	check(err)
	if n != 1 || detail()[1].File != files[1].File.Name || read().Rows[1].Failure != "" {
		t.Fatal("单独重试失败")
	}
}

func TestTVBatchReplaceWatchedSeason(t *testing.T) {
	ctx := context.Background()
	db := cloudVideoTestPool(t)
	r := NewVideoRepository(db)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	owner, series := uuid.New(), uuid.New()
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'tv','tv@test','x')", owner)
	check(err)
	check(r.CreateSeries(ctx, SeriesInfo{ID: series, Title: "山海"}))
	id, err := r.CreateTVBatch(ctx, owner, series, 0)
	check(err)
	group, err := r.AddTVGroup(ctx, owner, id, TVFolder{Key: "dir:80", Directory: "80", Name: "山海", Account: "115", Source: "drive"})
	check(err)
	read := func() TVBatch {
		t.Helper()
		b, e := r.TVBatch(ctx, owner, id)
		check(e)
		return b
	}
	b := read()
	check(r.EditTVBatch(ctx, owner, id, TVEdits{Revision: b.Revision, Groups: b.Groups}))
	check(r.ControlTVScan(ctx, owner, id, group, read().Revision, "watch"))
	files := []TVFile{}
	for i, pos := range []EpisodeInput{{Season: 1, Number: 1}, {Season: 1, Number: 2}, {Season: 2, Number: 1}} {
		f := cloud.DriveFile{ID: fmt.Sprint(100 + i), Name: fmt.Sprintf("山海.S%02dE%02d.720p.mp4", pos.Season, pos.Number), Account: "115", Pick: "old", Duration: 2000, Parent: "12", SeenAt: time.Now()}
		check(r.SaveEpisode(ctx, owner, series, pos, &f))
		f.ID, f.Name, f.Parent, f.Pick = fmt.Sprint(200+i), strings.Replace(f.Name, "720p", "2160p", 1), "80", "new"
		files = append(files, TVFile{File: f})
	}
	before, err := r.SeriesDetail(ctx, series)
	check(err)
	first := before.Episodes[0]
	sid, err := r.ViewerStart(ctx, owner, series, first.ID, *first.VideoID)
	check(err)
	check(r.ViewerProgress(ctx, owner, series, ViewerReport{Session: sid, Sequence: 1, Seconds: 2000, Duration: 2000, Completed: true}))
	scan, err := r.ClaimTVScan(ctx)
	check(err)
	if !scan.Auto {
		t.Fatal("应为已启用自动追更的目录")
	}
	noInspect := func(context.Context, *cloud.DriveFile) error {
		t.Fatal("追更或跨季选择不应触发换源")
		return nil
	}
	check(r.FinishTVScan(ctx, scan, nil, files, noInspect))
	b = read()
	var items []TVReplacement
	for _, row := range b.Rows {
		if row.Published || row.ReplaceTarget == nil || row.Conflict == "" {
			t.Fatalf("追更应保留冲突供管理员选择 %+v", row.TVDecision)
		}
		items = append(items, TVReplacement{ID: row.ID, EpisodeID: row.ReplaceTarget.EpisodeID, Revision: row.ReplaceTarget.Revision})
	}
	if len(items) != 3 {
		t.Fatalf("候选数 %d", len(items))
	}
	if _, err = r.ReplaceTVBatch(ctx, owner, id, b.Revision, items, noInspect); !errors.Is(err, ErrSeriesConflict) {
		t.Fatal("允许跨季提交")
	}
	n, err := r.ReplaceTVBatch(ctx, owner, id, b.Revision, items[:2], func(context.Context, *cloud.DriveFile) error { return nil })
	check(err)
	after, err := r.SeriesDetail(ctx, series)
	check(err)
	if n != 2 || after.Episodes[0].File != files[0].File.Name || after.Episodes[1].File != files[1].File.Name || after.Episodes[2].File != before.Episodes[2].File {
		t.Fatal("整季换源范围错误")
	}
	view, err := r.ViewerDetail(ctx, owner, series)
	check(err)
	if !view.Episodes[0].Completed || view.Episodes[0].ID != first.ID {
		t.Fatal("换源丢失已看状态")
	}
	var excluded int
	check(db.QueryRow(ctx, "SELECT count(*) FROM tv_episode_exclusions WHERE series_id=$1 AND file_id IN ('100','101')", series).Scan(&excluded))
	if excluded != 2 {
		t.Fatal("未排除换下的旧文件")
	}
}
