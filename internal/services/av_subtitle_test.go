package services

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"video-server/internal/repository"
)

const sampleAVSRT = "1\n00:00:00,100 --> 00:00:01,000\n你好。\n\n2\n00:00:01,200 --> 00:00:02,000\n谢谢。\n"

func TestAVSubtitleValidation(t *testing.T) {
	if n, err := validateAVSRT([]byte(sampleAVSRT), 3); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	for _, text := range []string{"", "1\nnot time\n你好", strings.Replace(sampleAVSRT, "你好", "あ", 1), strings.Replace(sampleAVSRT, "01,200", "00,800", 1), strings.Replace(sampleAVSRT, "02,000", "04,000", 1), strings.Replace(sampleAVSRT, "2\n", "3\n", 1)} {
		if _, err := validateAVSRT([]byte(text), 3); err == nil {
			t.Errorf("应拒绝 %q", text)
		}
	}
	a := avStream{Type: "audio", Index: 1}
	j := avStream{Type: "audio", Index: 2, Tags: map[string]string{"language": "jpn"}}
	if x, err := avAudioStream([]avStream{a, j}); err != nil || x.Index != 2 {
		t.Fatal(x, err)
	}
	if _, err := avAudioStream([]avStream{a, a}); err == nil {
		t.Fatal("多条未标注音轨不能猜测")
	}
}

type avFixture struct {
	t    *testing.T
	ctx  context.Context
	root string
	db   *pgxpool.Pool
	q    *AVSubtitleQueue
}

func newAVFixture(t *testing.T) *avFixture {
	dsn := os.Getenv("AV_SUBTITLE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("需要独立的 AV_SUBTITLE_TEST_DATABASE_URL")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "avtrial_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	f := &avFixture{t: t, ctx: ctx, db: db, root: t.TempDir()}
	f.exec("CREATE SCHEMA " + schema)
	t.Cleanup(func() { defer db.Close(); f.exec("DROP SCHEMA " + schema + " CASCADE") })
	f.exec(`CREATE TABLE videos(id uuid primary key, title text, type text, status text, original_path text, duration_seconds int, updated_at timestamptz default now(), pending_delete_at timestamptz);
 CREATE TABLE video_cloud_sources(video_id uuid,localized boolean);`)
	for _, name := range []string{"0016_video_subtitles", "0095_av_subtitle_jobs"} {
		b, err := os.ReadFile("../../migrations/" + name + ".up.sql")
		if err != nil {
			t.Fatal(err)
		}
		f.exec(string(b))
	}
	f.q = &AVSubtitleQueue{storageRoot: f.root, repo: repository.NewVideoRepository(db), spool: f.root, logger: slog.Default()}
	return f
}
func (f *avFixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(f.ctx, sql, args...); err != nil {
		f.t.Fatal(err)
	}
}
func (f *avFixture) video(typ string, seconds int) uuid.UUID {
	id := uuid.New()
	f.exec("INSERT INTO videos(id,title,type,status,original_path,duration_seconds) VALUES($1,'测试',$2,'ready',$3,$4)", id, typ, filepath.Join(f.root, "input.m4a"), seconds)
	return id
}
func (f *avFixture) submit(ids []uuid.UUID, sub *uuid.UUID) []repository.AVSubtitleSubmission {
	f.t.Helper()
	v, err := f.q.repo.EnqueueAVSubtitles(f.ctx, ids, sub)
	if err != nil {
		f.t.Fatal(err)
	}
	return v
}
func (f *avFixture) tick() {
	f.t.Helper()
	if err := f.q.repo.WithAVSubtitleWork(f.ctx, func(w repository.AVSubtitleWork) error { return f.q.step(f.ctx, w) }); err != nil {
		f.t.Fatal(err)
	}
}
func (f *avFixture) state(id uuid.UUID) string {
	f.t.Helper()
	jobs, err := f.q.repo.AVSubtitleJobs(f.ctx, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, j := range jobs {
		if j.ID == id {
			return j.State
		}
	}
	f.t.Fatal("未找到任务")
	return ""
}
func (f *avFixture) clip(input string, seconds int) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		f.t.Skip("需要 ffmpeg")
	}
	args := []string{"-v", "error", "-nostdin"}
	if input == "" {
		args = append(args, "-f", "lavfi", "-i", "anullsrc=r=16000:cl=mono")
	} else {
		args = append(args, "-i", input)
	}
	b, e := exec.Command("ffmpeg", append(args, "-t", fmt.Sprint(seconds), "-c:a", "aac", filepath.Join(f.root, "input.m4a"))...).CombinedOutput()
	if e != nil {
		f.t.Fatal(e, string(b))
	}
}

func TestAVSubtitleQueuePostgres(t *testing.T) {
	f := newAVFixture(t)
	f.clip("", 4)
	ctx := f.ctx
	a, b, cloud := f.video("av", 4), f.video("av", 4), f.video("av", 4)
	f.exec("INSERT INTO video_cloud_sources VALUES ($1,false)", cloud)
	ids := []uuid.UUID{a, b, f.video("movie", 4), cloud, f.video("short", 4), f.video("episode", 4)}
	res := f.submit(ids, nil)
	for i, x := range res {
		if (i < 2) != (x.JobID != nil) {
			t.Fatalf("范围错误 %d %+v", i, x)
		}
	}
	if f.submit(ids[:1], nil)[0].Skipped == "" {
		t.Fatal("重复提交成功")
	}
	if err := f.q.repo.CancelAVSubtitle(ctx, *res[1].JobID); err != nil || f.state(*res[1].JobID) != "cancelled" {
		t.Fatal(err)
	}
	if _, err := f.q.repo.EnqueueAVSubtitles(ctx, ids, res[1].JobID); err == nil {
		t.Fatal("不允许批量替换")
	}
	var action string
	state := "new"
	content := sampleAVSRT
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("缺少 M6 鉴权")
		}
		action = filepath.Base(r.URL.Path)
		switch action {
		case "start":
			state = "uploading"
		case "chunk":
			if r.Header.Get("X-Offset") != "0" {
				t.Error("offset")
			}
			fmt.Fprintf(w, `{"state":"uploading","received":%d}`, r.ContentLength)
			return
		case "commit":
			state = "queued"
		case "ack":
			state = "delivered"
		case "cancel":
			state = "cancelled"
		case "result":
			fmt.Fprint(w, content)
			return
		}
		fmt.Fprintf(w, `{"state":"%s","sha256":"%x","size":%d}`, state, sha256.Sum256([]byte(content)), len(content))
	}))
	defer mock.Close()
	f.q.m6 = &avM6{base: mock.URL, token: "test", client: mock.Client()}
	f.tick()
	if state != "queued" || f.state(*res[0].JobID) != "running" {
		t.Fatal(state)
	}
	files, _ := filepath.Glob(filepath.Join(f.root, "*.wav"))
	if len(files) > 0 {
		t.Fatal("音频残留")
	}
	// 重建调度器，不依赖内存状态。
	restarted := *f.q
	f.q = &restarted
	state = "complete"
	f.tick()
	f.tick()
	if f.state(*res[0].JobID) != "completed" || action != "ack" {
		t.Fatal(state, action)
	}
	tracks, err := f.q.repo.ListVideoSubtitles(ctx, a)
	if err != nil || len(tracks) != 1 || !tracks[0].IsDefault {
		t.Fatal(tracks, err)
	}
	old := tracks[0]
	if f.submit(ids[:1], nil)[0].Skipped == "" {
		t.Fatal("批量不得覆盖字幕")
	}
	manual := uuid.New()
	f.exec(`UPDATE video_subtitles SET is_default=false WHERE id=$1`, old.ID)
	f.exec(`INSERT INTO video_subtitles (id,video_id,source_type,status,is_default,label) VALUES($1,$2,'uploaded','ready',true,'人工')`, manual, a)
	if f.submit(ids[:1], &manual)[0].Skipped == "" {
		t.Fatal("手工字幕被当成替换目标")
	}
	retry := func() uuid.UUID {
		state = "new"
		j := f.submit(ids[:1], &old.ID)[0]
		if j.JobID == nil {
			t.Fatal(j.Skipped)
		}
		f.tick()
		return *j.JobID
	}
	id := retry()
	if err = f.q.repo.CancelAVSubtitle(ctx, id); err != nil {
		t.Fatal(err)
	}
	f.tick()
	f.tick()
	if f.state(id) != "cancelled" || state != "cancelled" {
		t.Fatal("取消未送达", state)
	}
	id = retry()
	content = "bad"
	state = "complete"
	f.tick()
	f.tick()
	if f.state(id) != "failed" {
		t.Fatal("空字幕未阻止")
	}
	if data, e := os.ReadFile(old.StoredPath); e != nil || string(data) != sampleAVSRT {
		t.Fatal("失败时丢失原稿", e)
	}
	id = retry()
	content = strings.Replace(sampleAVSRT, "你好", "早上好", 1)
	state = "complete"
	f.exec("UPDATE videos SET updated_at=now() WHERE id=$1", a)
	f.tick()
	f.tick()
	if f.state(id) != "failed" {
		t.Fatal("源变化时错误关联")
	}
	id = retry()
	state = "complete"
	f.tick()
	f.tick()
	tracks, err = f.q.repo.ListVideoSubtitles(ctx, a)
	if err != nil || len(tracks) != 2 || tracks[0].ID != manual || !tracks[0].IsDefault || tracks[1].ID != old.ID || tracks[1].IsDefault || tracks[1].StoredPath == old.StoredPath || f.state(id) != "completed" {
		t.Fatal("更新目标或默认选择有误", tracks, err)
	}
	if _, e := os.Stat(old.StoredPath); !os.IsNotExist(e) {
		t.Fatal("旧文件未清理")
	}
	// 删除视频后仍需将已接收的任务取消，不能遗留未领取的中文结果。
	state = "new"
	orphan := f.submit([]uuid.UUID{b}, nil)[0]
	f.tick()
	if state != "queued" || orphan.JobID == nil {
		t.Fatal("未提交待取消任务")
	}
	f.exec("DELETE FROM videos WHERE id=$1", b)
	f.tick()
	f.tick()
	if state != "cancelled" {
		t.Fatal("M6 未收到删除片源的取消请求")
	}

}

func TestAVSubtitleM6Fixture(t *testing.T) {
	input := os.Getenv("AV_SUBTITLE_TEST_AUDIO")
	if input == "" {
		t.Skip("只有指定测试音轨才调用真实 M6")
	}
	f := newAVFixture(t)
	f.clip(input, 50)
	m, err := newAVM6(os.Getenv("AV_SUBTITLE_TEST_TOKEN_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	f.q.m6 = m
	v := f.video("av", 50)
	item := f.submit([]uuid.UUID{v}, nil)[0]
	if item.JobID == nil {
		t.Fatal(item.Skipped)
	}
	t.Log("测试任务", item.JobID)
	deadline := time.Now().Add(8 * time.Minute)
	prev := ""
	for time.Now().Before(deadline) {
		f.tick()
		jobs, err := f.q.repo.AVSubtitleJobs(f.ctx, &v)
		if err != nil || len(jobs) != 1 {
			t.Fatal(err)
		}
		j := jobs[0]
		if j.Stage != prev {
			t.Log(j.Stage, j.Message)
			prev = j.Stage
		}
		switch j.State {
		case "completed":
			f.tick()
			tracks, err := f.q.repo.ListVideoSubtitles(f.ctx, v)
			if err != nil || len(tracks) != 1 || !tracks[0].IsDefault || tracks[0].LanguageCode != "zh-CN" {
				t.Fatal("关联失败", err)
			}
			data, err := os.ReadFile(tracks[0].StoredPath)
			if err != nil {
				t.Fatal(err)
			}
			count, err := validateAVSRT(data, 50)
			if err != nil {
				t.Fatal(err)
			}
			t.Log("已关联并验证中文字幕条数", count)
			return
		case "failed", "cancelled":
			t.Fatal(j.Message)
		}
		time.Sleep(2 * time.Second)
	}
	t.Fatal("等待超时")
}
