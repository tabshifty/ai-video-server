package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/time/rate"

	"video-server/internal/cloud"
	"video-server/internal/repository"
)

func skipTestList(n int) cloud.DirectPlaylist {
	p := cloud.DirectPlaylist{Parts: make([]string, n), Text: "#EXTM3U\n"}
	for i := range p.Parts {
		p.Text += fmt.Sprintf("#EXTINF:10.12,\n%d.ts\n", i)
	}
	p.Text += "#EXT-X-ENDLIST\n"
	return p
}

func TestTVSkipWindows(t *testing.T) {
	p := skipTestList(301)
	w, ms, err := skipWindows(p, 3046)
	if err != nil || ms != 3046120 || w[0].first != 0 || w[0].last != 30 || w[1].first != 271 || w[1].last != 301 || w[1].offset != 2742520 {
		t.Fatal(w, ms, err)
	}
	for _, s := range []string{"NaN", "0", "-3", "Inf", "invalid", "61", "1\n#EXT-X-DISCONTINUITY", "10\n#EXTINF:1"} {
		bad := p
		bad.Text = strings.Replace(p.Text, "10.12", s, 1)
		if _, _, err := skipWindows(bad, 0); err == nil {
			t.Fatal(s)
		}
	}
	if _, _, err := skipWindows(p, 3050); err == nil {
		t.Fatal("时长偏差")
	}
	if _, _, err := skipWindows(skipTestList(70), 0); err == nil {
		t.Fatal("短分集")
	}
	p.Parts = p.Parts[1:]
	if _, _, err := skipWindows(p, 0); err == nil {
		t.Fatal("分片不完整")
	}
}

func TestTVSkipDecode(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("未安装 ffmpeg")
	}
	data, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=160x90:r=25", "-f", "lavfi", "-i", "sine=frequency=600:sample_rate=44100", "-t", "12", "-c:v", "mpeg2video", "-c:a", "aac", "-f", "mpegts", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, audio := range []bool{false, true} {
		ctx := context.Background()
		s, err := decodeTVSkip(ctx, bytes.NewReader(data), audio)
		if err != nil || len(s.PCM) < 11*22050 || audio != (len(s.Gray) == 0) || !audio && len(s.Gray) != 60*80*48 {
			t.Fatal(err, len(s.PCM), len(s.Gray))
		}
	}
	if _, err = decodeTVSkip(context.Background(), strings.NewReader("not ts"), false); err == nil {
		t.Fatal("非法数据")
	}
}

type badSkipSource struct {
	calls int
	err   error
}

func (b *badSkipSource) SkipPlaylist(context.Context, cloud.DriveFile) (cloud.DirectPlaylist, bool, error) {
	return skipTestList(201), false, nil
}
func (b *badSkipSource) ReadSkipPart(context.Context, cloud.DirectPlaylist, int, int64, *rate.Limiter) ([]byte, error) {
	b.calls++
	if b.err != nil {
		return nil, b.err
	}
	return []byte("bad"), errors.New("https://example.com/PRIVATE")
}

func TestTVSkipReadFailure(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("未安装 ffmpeg")
	}
	b := &badSkipSource{}
	result := analyzeTVSkip(context.Background(), b, repository.TVSkipJob{Mbps: 5, Budget: repository.TVSkipMaxBytes}, "")
	size, reason := result.Bytes, result.Failure
	if size != 3 || b.calls != 1 || reason == "" || strings.Contains(reason, "PRIVATE") {
		t.Fatal(size, b.calls, reason)
	}
	job := repository.TVSkipJob{Mbps: 5, Budget: 1024}
	b.err = cloud.ErrSkipBudget
	result = analyzeTVSkip(context.Background(), b, job, "")
	if !result.Deferred || !result.Insufficient || result.Failure != "" {
		t.Fatal("剩余预算不足未转回排队")
	}
	job.Budget = repository.TVSkipMaxBytes
	result = analyzeTVSkip(context.Background(), b, job, "")
	if result.Deferred || result.Failure == "" {
		t.Fatal("单集超限不应无限重试")
	}
	b.err = cloud.ErrLoginRequired
	result = analyzeTVSkip(context.Background(), b, job, "")
	if result.Risk == "" {
		t.Fatal("分片访问异常未暂停")
	}
}

// 仅用本地合成的静音音轨跑完领取、失败重试、提取、匹配与播放查询。
type testSkipAudio struct {
	data  []byte
	calls int
}

func (a *testSkipAudio) SkipPlaylist(context.Context, cloud.DriveFile) (cloud.DirectPlaylist, bool, error) {
	p := skipTestList(72)
	p.Text = strings.ReplaceAll(p.Text, "10.12", "10.00")
	return p, true, nil
}
func (a *testSkipAudio) ReadSkipPart(_ context.Context, _ cloud.DirectPlaylist, i int, _ int64, _ *rate.Limiter) ([]byte, error) {
	if i >= 30 && i < 42 {
		return nil, errors.New("读到了正片中部")
	}
	if i >= 42 {
		i -= 42
	}
	a.calls++
	// 模拟完整的 30 个连续分片，保留原始传输包边界。
	at := func(j int) int { return len(a.data) / 188 * j / 30 * 188 }
	return a.data[at(i):at(i+1)], nil
}

func TestTVSkipWorker(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("未安装 ffmpeg")
	}
	db := avTestDB(t)
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	r := repository.NewVideoRepository(db)
	id, user := uuid.New(), uuid.New()
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'show','show@x','')", user)
	check(err)
	check(r.CreateSeries(ctx, repository.SeriesInfo{ID: id, Title: "测试剧"}))
	check(r.SaveEpisode(ctx, user, id, repository.EpisodeInput{Season: 1, Number: 1}, &cloud.DriveFile{Account: "115", ID: "456", Name: "电视剧.mp4", Pick: "pick"}))
	change := func(action string) {
		t.Helper()
		check(r.ChangeTVSkip(ctx, id, repository.TVSkipChange{Season: 1, Action: action}))
	}
	change("enable")
	bad := &badSkipSource{}
	if err = processTVSkip(ctx, r, bad, ""); err == nil || strings.Contains(err.Error(), "PRIVATE") {
		t.Fatal("未脱敏", err)
	}
	if err = processTVSkip(ctx, r, bad, ""); !errors.Is(err, pgx.ErrNoRows) || bad.calls != 1 {
		t.Fatal("不能自动重试", err)
	}
	change("retry")
	_, err = db.Exec(ctx, "UPDATE tv_skip_guard SET last_end=NULL")
	check(err)
	audio := &testSkipAudio{}
	audio.data, err = exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono", "-t", "300", "-c:a", "aac", "-f", "mpegts", "pipe:1").Output()
	check(err)
	check(processTVSkip(ctx, r, audio, ""))
	check(processTVSkip(ctx, r, audio, ""))
	if err = processTVSkip(ctx, r, audio, ""); !errors.Is(err, pgx.ErrNoRows) || audio.calls != 60 {
		t.Fatal("缓存没有复用", err, audio.calls)
	}
	status, err := r.TVSkipStatus(ctx, id, 1)
	check(err)
	ep := status.Items[0]
	if ep.Status != "ready" || ep.Bytes != int64(len(audio.data)*2+3) || ep.Error != "" || ep.DurationMS != 720000 || len(ep.Segments) > 0 {
		t.Fatal(ep)
	}
	show, err := r.ViewerDetail(ctx, user, id)
	check(err)
	if show.Episodes[0].Duration != 720 {
		t.Fatal("未使用取样时长")
	}
}

type guardedSkipSource struct {
	onPlaylist func(context.Context) error
	count      int
}

func (g *guardedSkipSource) SkipPlaylist(ctx context.Context, _ cloud.DriveFile) (cloud.DirectPlaylist, bool, error) {
	g.count++
	return cloud.DirectPlaylist{}, false, g.onPlaylist(ctx)
}
func (g *guardedSkipSource) ReadSkipPart(context.Context, cloud.DirectPlaylist, int, int64, *rate.Limiter) ([]byte, error) {
	return nil, errors.New("不应读分片")
}

func TestTVSkipGuardInterruption(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("未安装 ffmpeg")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	db := avTestDB(t)
	r := repository.NewVideoRepository(db)
	id, user := uuid.New(), uuid.New()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	_, err := db.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'test','guard@x','')", user)
	check(err)
	check(r.CreateSeries(ctx, repository.SeriesInfo{ID: id, Title: "播放中断"}))
	check(r.SaveEpisode(ctx, user, id, repository.EpisodeInput{Season: 1, Number: 1}, &cloud.DriveFile{Account: "115", ID: "123", Name: "剧.mp4", Pick: "pick"}))
	check(r.ChangeTVSkip(ctx, id, repository.TVSkipChange{Season: 1, Action: "enable"}))
	src := &guardedSkipSource{onPlaylist: func(sample context.Context) error {
		check(r.TouchTVPlayback(ctx))
		<-sample.Done()
		return cloud.ErrLoginRequired
	}}
	check(processTVSkip(ctx, r, src, ""))
	status, err := r.TVSkipStatus(ctx, id, 1)
	check(err)
	if status.Items[0].Status != "queued" || status.Items[0].Error != "" {
		t.Fatal(status)
	}
	_, err = db.Exec(ctx, "UPDATE tv_skip_guard SET last_end=NULL,playing_until=NULL")
	check(err)
	src.onPlaylist = func(context.Context) error { return cloud.ErrLoginRequired }
	if processTVSkip(ctx, r, src, "") == nil {
		t.Fatal("账号异常应暂停")
	}
	_, err = db.Exec(ctx, "UPDATE tv_skip_guard SET last_end=NULL")
	check(err)
	if !errors.Is(processTVSkip(ctx, r, src, ""), pgx.ErrNoRows) || src.count != 2 {
		t.Fatal("保护状态仍在读取")
	}
	g, err := r.TVSkipGuard(ctx)
	check(err)
	if g.Risk == "" || g.Attempts != 2 || g.Reserved != 0 {
		t.Fatal(g)
	}
}

func TestTVSkipLocal(t *testing.T) {
	for _, app := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(app); err != nil {
			t.Skip(app)
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "剧集.mp4")
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=96x64:r=5", "-f", "lavfi", "-i", "anullsrc=r=11025:cl=mono", "-t", "720", "-c:a", "aac", "-c:v", "mpeg4", path)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	job := repository.TVSkipJob{LocalPath: path, File: cloud.DriveFile{Size: info.Size(), Duration: 720}}
	src := &guardedSkipSource{onPlaylist: func(context.Context) error { return cloud.ErrLoginRequired }}
	out := analyzeTVSkip(context.Background(), src, job, dir)
	if src.count != 0 || out.Failure != "" || out.Bytes != 0 || !out.Fingerprint.Visual || out.Fingerprint.TailMS != 420000 {
		t.Fatal(src.count, out.Failure, out.Bytes, out.Fingerprint.TailMS)
	}
	if _, ok := localTVSkip(context.Background(), job, t.TempDir()); ok {
		t.Fatal("允许跨目录")
	}
	job.File.Size++
	if _, ok := localTVSkip(context.Background(), job, dir); ok {
		t.Fatal("来源大小不符")
	}
}
