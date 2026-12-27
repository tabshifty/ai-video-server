package repository

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/tvskip"
)

func TestTVSkipLifecycle(t *testing.T) {
	ctx := context.Background()
	db := cloudVideoTestPool(t)
	r := NewVideoRepository(db)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	id, user := uuid.New(), uuid.New()
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'skip','skip@x','')", user)
	must(err)
	must(r.CreateSeries(ctx, SeriesInfo{ID: id, Title: "测试剧"}))
	file := func(n string) *cloud.DriveFile {
		return &cloud.DriveFile{Account: "115", ID: n, Name: "剧集.mp4", Pick: "pick", Duration: 2000}
	}
	add := func(n int, f *cloud.DriveFile) {
		t.Helper()
		must(r.SaveEpisode(ctx, user, id, EpisodeInput{Season: 1, Number: n}, f))
	}
	add(1, file("100"))
	add(2, nil)
	add(3, file("300"))
	read := func() TVSkipSeason { t.Helper(); v, e := r.TVSkipStatus(ctx, id, 1); must(e); return v }
	detail := func(i int) []tvskip.Segment {
		t.Helper()
		v, e := r.ViewerDetail(ctx, user, id)
		must(e)
		return v.Episodes[i].SkipSegments
	}
	control := func(a string) error { return r.ChangeTVSkip(ctx, id, TVSkipChange{Action: a, Season: 1}) }
	idle := func() {
		t.Helper()
		if _, e := r.ClaimTVSkip(ctx); !errors.Is(e, pgx.ErrNoRows) {
			t.Fatalf("意外领取 %v", e)
		}
	}
	claim := func(file string) TVSkipJob {
		t.Helper()
		job, e := r.ClaimTVSkip(ctx)
		must(e)
		if job.File.ID != file || job.File.Duration != 2000 {
			t.Fatal("领取错误")
		}
		return job
	}
	fp := tvskip.Fingerprint{DurationMS: 2000200, Head: []byte("sample")}
	finish := func(j TVSkipJob) { t.Helper(); must(r.FinishTVSkip(ctx, j.Ticket, fp, 1234, 101, "")) }
	next := func() TVSkipMatch {
		t.Helper()
		m, e := r.NextTVSkipMatch(ctx)
		must(e)
		if string(m.Current.Head) != "sample" {
			t.Fatal("指纹丢失")
		}
		return m
	}
	intro := tvskip.Segment{Kind: tvskip.Intro, StartMS: 200, EndMS: 70000, Automatic: true}
	results := []tvskip.Segment{intro}
	if v := read(); v.Enabled || len(v.Items) != 2 || v.Items[0].Status != "idle" {
		t.Fatal(v)
	}
	idle()
	must(control("enable"))
	first := claim("100")
	idle()
	must(control("pause"))
	finish(first)
	idle()
	if control("retry") == nil {
		t.Fatal("暂停期间重试")
	}
	m := next()
	if len(m.Peers) != 0 || m.HasPrevious {
		t.Fatal("单集不能猜测上集")
	}
	must(r.SaveTVSkipMatch(ctx, m, nil))
	must(control("enable"))
	third := claim("300")
	finish(third)
	for range 2 {
		m = next()
		if len(m.Peers) != 1 || m.HasPrevious {
			t.Fatal("跨越缺集")
		}
		must(r.SaveTVSkipMatch(ctx, m, results))
	}
	ep := read().Items[0]
	if ep.DurationMS != 2000200 || ep.Status != "ready" || ep.Bytes != 1234 || ep.ElapsedMS != 101 || len(detail(0)) != 1 || len(detail(1)) != 0 {
		t.Fatal(ep)
	}
	edit := TVSkipChange{Season: 1, Action: "set", EpisodeID: ep.EpisodeID, Revision: ep.Revision, Segments: []tvskip.Segment{}}
	must(r.ChangeTVSkip(ctx, id, edit))
	if err = r.ChangeTVSkip(ctx, id, edit); !errors.Is(err, ErrSeriesConflict) {
		t.Fatal("旧版本不应覆盖校正", err)
	}
	if !read().Items[0].Manual || len(detail(0)) != 0 {
		t.Fatal("手动禁用失效")
	}
	edit.Revision = read().Items[0].Revision
	edit.Action = "reset"
	edit.Segments = nil
	must(r.ChangeTVSkip(ctx, id, edit))
	if read().Items[0].Manual || len(detail(0)) != 1 {
		t.Fatal("恢复失败")
	}
	add(2, file("200"))
	second := claim("200")
	must(r.FinishTVSkip(ctx, second.Ticket, tvskip.Fingerprint{}, 90, 10, "读取失败"))
	idle()
	if read().Items[1].Status != "failed" {
		t.Fatal(read())
	}
	must(control("retry"))
	second = claim("200")
	_, err = db.Exec(ctx, "UPDATE tv_skip_samples SET lease_until=now()-interval '1 second' WHERE ticket=$1", second.Ticket)
	must(err)
	lease := claim("200")
	finish(second)
	if read().Items[1].Status != "running" {
		t.Fatal("过期写入")
	}
	finish(lease)
	if len(detail(0)) > 0 || len(detail(2)) > 0 {
		t.Fatal("返回过期标记")
	}
	var prior TVSkipMatch
	for range 3 {
		m = next()
		if len(m.Peers) != 2 || m.HasPrevious != (m.Ticket != first.Ticket) {
			t.Fatal("补集后相邻关系错误")
		}
		if m.Ticket == third.Ticket {
			prior = m
			if m.PeerTickets[0] != lease.Ticket.String() {
				t.Fatal("上集错位")
			}
		}
		must(r.SaveTVSkipMatch(ctx, m, results))
	}
	if _, e := r.NextTVSkipMatch(ctx); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal(e)
	}
	ep = read().Items[1]
	if ep.Bytes != 1324 || ep.ElapsedMS != 111 {
		t.Fatalf("重试费用未累计 %+v", ep)
	}
	must(r.ChangeTVSkip(ctx, id, TVSkipChange{Action: "set", Season: 1, EpisodeID: ep.EpisodeID, Revision: ep.Revision, Segments: results}))
	show, err := r.ViewerDetail(ctx, user, id)
	must(err)
	before := show.Episodes[1]
	_, err = r.ViewerStartAtRevision(ctx, user, id, before.ID, *before.VideoID, before.Revision)
	must(err)
	must(r.RepairEpisode(ctx, id, ep.EpisodeID, EpisodeRepair{Action: "replace", Revision: before.Revision}, file("201")))
	if _, err = r.ViewerStartAtRevision(ctx, user, id, before.ID, *before.VideoID, before.Revision); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("换源后的旧详情不应再开播", err)
	}
	finish(lease)
	must(r.SaveTVSkipMatch(ctx, prior, results))
	if len(detail(2)) != 0 || len(detail(1)) != 0 || read().Items[1].Manual {
		t.Fatal("换绑仍沿用过期标记")
	}
	job := claim("201")
	if active, err := r.TVSkipActive(ctx, job.Ticket); err != nil || !active {
		t.Fatal("新来源任务缺失", err)
	}
	must(r.RepairEpisode(ctx, id, ep.EpisodeID, EpisodeRepair{Action: "replace", Revision: read().Items[1].Revision}, file("202")))
	if active, err := r.TVSkipActive(ctx, job.Ticket); err != nil || active {
		t.Fatal("换源后旧票据仍有效", err)
	}
	finish(job)
	claim("202")
	for _, dir := range []string{"down", "up"} {
		b, e := os.ReadFile("../../migrations/0086_tv_skip." + dir + ".sql")
		must(e)
		_, e = db.Exec(ctx, string(b))
		must(e)
	}
	idle()
}

func TestTVSkipValidate(t *testing.T) {
	s := func(k string, a, b int64) tvskip.Segment { return tvskip.Segment{Kind: k, StartMS: a, EndMS: b} }
	i, r, c := s("intro", 100, 200), s("recap", 0, 100), s("credits", 9000, 10000)
	for _, in := range [][]tvskip.Segment{nil, {i, i}, {s("other", 1, 50)}, {s("intro", -1, 50)}, {s("intro", 50, 50)}, {i, s("recap", 10, 101)}, {s("credits", 1, 50), i}, {s("credits", 900, 10001)}, {s("credits", 0, 10000)}, {s("intro", 500, 8000)}} {
		if validTVSkips(in, 10000) {
			t.Errorf("接受非法片段 %v", in)
		}
	}
	in := []tvskip.Segment{c, i, r}
	if !validTVSkips(in, 10000) || in[0] != r || in[2] != c || !validTVSkips([]tvskip.Segment{}, 0) || validTVSkips(in, 0) {
		t.Fatal("校验及排序")
	}
}

func TestTVSkipConcurrentClaims(t *testing.T) {
	ctx := context.Background()
	db := cloudVideoTestPool(t)
	r := NewVideoRepository(db)
	id, user := uuid.New(), uuid.New()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'skip','skip@x','')", user)
	check(err)
	check(r.CreateSeries(ctx, SeriesInfo{ID: id, Title: "并发领取"}))
	for n, name := range []string{"111", "222", "333"} {
		check(r.SaveEpisode(ctx, user, id, EpisodeInput{Season: 1, Number: n + 1}, &cloud.DriveFile{Account: "115", ID: name, Name: "视频.mp4", Pick: "pick", Duration: 2000}))
	}
	check(r.ChangeTVSkip(ctx, id, TVSkipChange{Season: 1, Action: "enable"}))
	const count = 8
	start := make(chan struct{})
	result := make(chan error, count)
	for range count {
		go func() { <-start; _, err := r.ClaimTVSkip(ctx); result <- err }()
	}
	close(start)
	var wins int
	for range count {
		if err = <-result; err == nil {
			wins++
		} else if !errors.Is(err, pgx.ErrNoRows) {
			t.Error(err)
		}
	}
	if wins != 1 {
		t.Fatalf("并发领取得到 %d 个任务", wins)
	}
}
