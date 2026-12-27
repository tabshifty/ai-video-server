package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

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

type badSkipSource struct{ calls int }

func (b *badSkipSource) SkipPlaylist(context.Context, cloud.DriveFile) (cloud.DirectPlaylist, bool, error) {
	return skipTestList(201), false, nil
}
func (b *badSkipSource) ReadSkipPart(context.Context, cloud.DirectPlaylist, int, int64) ([]byte, error) {
	b.calls++
	return []byte("bad"), errors.New("https://example.com/PRIVATE")
}

func TestTVSkipReadFailure(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("未安装 ffmpeg")
	}
	b := &badSkipSource{}
	_, size, reason := analyzeTVSkip(context.Background(), b, cloud.DriveFile{})
	if size != 3 || b.calls != 1 || reason == "" || strings.Contains(reason, "PRIVATE") {
		t.Fatal(size, b.calls, reason)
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
func (a *testSkipAudio) ReadSkipPart(_ context.Context, _ cloud.DirectPlaylist, i int, _ int64) ([]byte, error) {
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
	if err = processTVSkip(ctx, r, bad); err == nil || strings.Contains(err.Error(), "PRIVATE") {
		t.Fatal("未脱敏", err)
	}
	if err = processTVSkip(ctx, r, bad); !errors.Is(err, pgx.ErrNoRows) || bad.calls != 1 {
		t.Fatal("不能自动重试", err)
	}
	change("retry")
	audio := &testSkipAudio{}
	audio.data, err = exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono", "-t", "300", "-c:a", "aac", "-f", "mpegts", "pipe:1").Output()
	check(err)
	check(processTVSkip(ctx, r, audio))
	check(processTVSkip(ctx, r, audio))
	if err = processTVSkip(ctx, r, audio); !errors.Is(err, pgx.ErrNoRows) || audio.calls != 60 {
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
