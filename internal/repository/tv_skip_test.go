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
		_, err := db.Exec(ctx, "UPDATE tv_skip_guard SET last_end=NULL")
		must(err)
		job, e := r.ClaimTVSkip(ctx)
		must(e)
		if job.File.ID != file || job.File.Duration != 2000 {
			t.Fatal("领取错误")
		}
		return job
	}
	fp := tvskip.Fingerprint{DurationMS: 2000200, Head: []byte("sample")}
	finish := func(j TVSkipJob) {
		t.Helper()
		must(r.EndTVSkip(ctx, j.Ticket, TVSkipResult{Fingerprint: fp, Bytes: 1234, ElapsedMS: 101}))
	}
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
	must(r.EndTVSkip(ctx, second.Ticket, TVSkipResult{Bytes: 90, ElapsedMS: 10, Failure: "读取失败"}))
	idle()
	if read().Items[1].Status != "failed" {
		t.Fatal(read())
	}
	must(control("retry"))
	second = claim("200")
	_, err = db.Exec(ctx, "UPDATE tv_skip_samples SET lease_until=now()-interval '1 second' WHERE ticket=$1", second.Ticket)
	must(err)
	_, err = db.Exec(ctx, "UPDATE cloud_guard_leases SET expires=now(); UPDATE tv_skip_guard SET active_until=now()-interval '6 minutes'")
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
	for _, name := range []string{"0087_tv_skip_guard.down", "0086_tv_skip.down", "0086_tv_skip.up", "0087_tv_skip_guard.up"} {
		b, e := os.ReadFile("../../migrations/" + name + ".sql")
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

func TestTVSkipGuard(t *testing.T) {
	ctx := context.Background()
	db := cloudVideoTestPool(t)
	r := NewVideoRepository(db)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) { t.Helper(); _, e := db.Exec(ctx, sql, args...); check(e) }
	guard := func() TVSkipGuard { t.Helper(); g, e := r.TVSkipGuard(ctx); check(e); return g }
	g := guard()
	if g.Config != (TVSkipConfig{DailyGB: 3, DailyEpisodes: 10, Mbps: 5, IntervalMinutes: 5, PausePlaying: true, PreferLocal: true}) {
		t.Fatal(g)
	}
	cfg := g.Config
	cfg.DailyEpisodes = 1
	check(r.SaveTVSkipConfig(ctx, cfg))
	id, user := uuid.New(), uuid.New()
	exec("INSERT INTO users(id,username,email,password_hash) VALUES($1,'skip','skip@x','')", user)
	check(r.CreateSeries(ctx, SeriesInfo{ID: id, Title: "保护测试"}))
	for i, f := range []string{"123", "456"} {
		check(r.SaveEpisode(ctx, user, id, EpisodeInput{Season: 1, Number: i + 1}, &cloud.DriveFile{Account: "115", ID: f, Name: "剧.mp4", Pick: "pick", Size: 1000}))
	}
	check(r.ChangeTVSkip(ctx, id, TVSkipChange{Season: 1, Action: "enable"}))
	blocked := func() {
		t.Helper()
		if _, e := r.ClaimTVSkip(ctx); !errors.Is(e, pgx.ErrNoRows) {
			t.Fatal("不应领取", e)
		}
	}
	check(r.TouchTVPlayback(ctx))
	blocked()
	if !guard().Playing {
		t.Fatal("心跳未生效")
	}
	exec("UPDATE tv_skip_guard SET playing_until=now()-interval '1 second'")
	exec(`INSERT INTO cloud_download_tasks(protocol,info_hash,source_url,status,cloud_user_id,cloud_file_id,local_path,declared_size)
	VALUES ('ed2k','a','test','completed','115','123','match.mp4',1000),
	('ed2k','b','test','completed','116','123','wrong.mp4',1000),
	('ed2k','c','test','completed','115','123','wrong-size.mp4',1001)`)
	j, e := r.ClaimTVSkip(ctx)
	check(e)
	if j.LocalPath != "match.mp4" {
		t.Fatalf("本地来源错误 %s", j.LocalPath)
	}
	if g := guard(); g.Attempts != 1 || g.Reserved != TVSkipMaxBytes {
		t.Fatal(g)
	}
	check(r.TouchTVPlayback(ctx))
	if active, err := r.TVSkipActive(ctx, j.Ticket); err != nil || active {
		t.Fatal("未礼让播放", err)
	}
	check(r.EndTVSkip(ctx, j.Ticket, TVSkipResult{Deferred: true, Bytes: 345}))
	exec("UPDATE tv_skip_guard SET playing_until=NULL")
	blocked()
	shared, err := r.CloudGuard().State(ctx)
	if err != nil || shared.Used != 345 || shared.Reserved != 0 {
		t.Fatal(shared, err)
	}
	if g := guard(); g.Used != 345 || g.Reserved != 0 || g.Attempts != 1 {
		t.Fatal(g)
	}
	cfg.DailyEpisodes = 10
	cfg.PreferLocal = false
	check(r.SaveTVSkipConfig(ctx, cfg))
	blocked()
	exec("UPDATE tv_skip_guard SET last_end=now()-interval '6 minutes',used_bytes=2999999999")
	j, e = r.ClaimTVSkip(ctx)
	check(e)
	if j.Budget != 1 || j.LocalPath != "" {
		t.Fatal(j.Budget)
	}
	check(r.EndTVSkip(ctx, j.Ticket, TVSkipResult{Insufficient: true, Deferred: true}))
	exec("UPDATE tv_skip_guard SET last_end=NULL")
	blocked()
	// 调高限额以后可重新领取，不能因分片放不下把整日清零。
	cfg.DailyGB = 4
	check(r.SaveTVSkipConfig(ctx, cfg))
	j, e = r.ClaimTVSkip(ctx)
	check(e)
	if g := guard(); g.Used != 2999999999 || g.Attempts != 3 {
		t.Fatal(g)
	}
	check(r.EndTVSkip(ctx, j.Ticket, TVSkipResult{Bytes: 1, Deferred: true}))
	cfg.DailyGB = 3
	check(r.SaveTVSkipConfig(ctx, cfg))
	exec("UPDATE tv_skip_guard SET last_end=NULL")
	blocked()
	exec("UPDATE tv_skip_guard SET usage_day=usage_day-1")
	j, e = r.ClaimTVSkip(ctx)
	check(e)
	if j.Budget != TVSkipMaxBytes || guard().Attempts != 1 {
		t.Fatal(guard())
	}
	check(r.EndTVSkip(ctx, j.Ticket, TVSkipResult{Risk: "触发频率限制", Deferred: true}))
	exec("UPDATE tv_skip_guard SET last_end=NULL,usage_day=usage_day-1")
	check(r.SaveTVSkipConfig(ctx, cfg))
	blocked()
	g = guard()
	if g.Risk == "" || g.Attempts != 0 {
		t.Fatal(g)
	}
	if r.ResumeTVSkip(ctx, uuid.New()) == nil {
		t.Fatal("过期确认解除了风控")
	}
	check(r.ResumeTVSkip(ctx, g.RiskID))
	cfg.PausePlaying = false
	check(r.SaveTVSkipConfig(ctx, cfg))
	check(r.TouchTVPlayback(ctx))
	blocked() // 任一层要求让行都不能领取。
	exec(`UPDATE cloud_guard SET config=config||'{"pause_playing":false}'`)
	j, e = r.ClaimTVSkip(ctx)
	check(e)
	if active, err := r.TVSkipActive(ctx, j.Ticket); err != nil || !active {
		t.Fatal("未尊重播放让行设置", err)
	}
	// 进程退出时即使换绑已级联删除取样，冷却和预扣仍保留。
	exec("DELETE FROM tv_skip_samples WHERE ticket=$1", j.Ticket)
	blocked()
	exec("UPDATE tv_skip_guard SET active_until=now()-interval '1 minute'")
	blocked()
	exec("UPDATE cloud_guard_leases SET expires=now(); UPDATE tv_skip_guard SET active_until=now()-interval '6 minutes'")
	next, e := NewVideoRepository(db).ClaimTVSkip(ctx)
	check(e)
	check(r.EndTVSkip(ctx, j.Ticket, TVSkipResult{Bytes: 5, Deferred: true}))
	if g := guard(); g.Used != TVSkipMaxBytes || g.Reserved != TVSkipMaxBytes || g.Attempts != 2 {
		t.Fatal(g)
	}
	exec("DELETE FROM tv_skip_samples WHERE ticket=$1", next.Ticket)
	check(r.EndTVSkip(ctx, next.Ticket, TVSkipResult{Bytes: 123, Risk: "账号异常"}))
	if g := guard(); g.Used != TVSkipMaxBytes+123 || g.Risk == "" || g.Reserved != 0 {
		t.Fatal(g)
	}
}
