package queue

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"video-server/internal/repository"
	"video-server/internal/services"
)

func transcodeTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TRANSCODE_TEST_DSN")
	if dsn == "" {
		t.Skip("设置 TRANSCODE_TEST_DSN 运行隔离 PostgreSQL 集成测试")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConnConfig.Host != "127.0.0.1" && cfg.ConnConfig.Host != "localhost" {
		t.Fatal("仅允许本机测试库")
	}
	ctx := context.Background()
	admin, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	name := "transcode_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	cfg.MaxConns = 8
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, err := admin.Exec(context.Background(), "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
		admin.Close()
		if err != nil {
			t.Error(err)
		}
	})
	paths, err := filepath.Glob("../../migrations/*.up.sql")
	if err != nil || len(paths) == 0 {
		t.Fatal("缺少迁移", err)
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, strings.TrimPrefix(string(raw), "\ufeff")); err != nil {
			t.Fatalf("迁移 %s: %v", path, err)
		}
	}
	return pool
}

func TestTranscodeMissingPackets(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip(err)
	}
	pool := transcodeTestDB(t)
	ctx := context.Background()
	root := t.TempDir()
	src := filepath.Join(root, "upload.mov")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25:duration=10",
		"-c:v", "libx264", "-g", "25", "-movflags", "+faststart", src).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	good, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	bad := bytes.Clone(good)
	clear(bad[len(bad)/2:])
	if err = os.WriteFile(src, bad, 0600); err != nil {
		t.Fatal(err)
	}
	id, user := uuid.New(), uuid.New()
	if _, err = pool.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'t','t@test.com','x')", user); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO videos(id,user_id,title,type,status,original_path) VALUES($1,$2,'缺失数据','short','uploaded',$3)", id, user, src); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewVideoRepository(pool)
	p := NewProcessor(repo, services.NewTranscodeService(root), nil, nil, nil, slog.Default(), root)
	body, err := json.Marshal(TranscodePayload{VideoID: id.String(), InputPath: src})
	if err != nil {
		t.Fatal(err)
	}
	task := asynq.NewTask(TypeVideoTranscode, body)
	// 失败记录尚未落库时，队列必须保留重试机会。
	if _, err = pool.Exec(ctx, "ALTER TABLE transcoding_jobs ADD CONSTRAINT block_failure CHECK(status <> 'failed')"); err != nil {
		t.Fatal(err)
	}
	if err = p.HandleTranscode(ctx, task); err == nil || errors.Is(err, asynq.SkipRetry) {
		t.Fatalf("写库失败时不应停止重试，%v", err)
	}
	if _, err = pool.Exec(ctx, "ALTER TABLE transcoding_jobs DROP CONSTRAINT block_failure"); err != nil {
		t.Fatal(err)
	}
	if err = p.HandleTranscode(ctx, task); !errors.Is(err, asynq.SkipRetry) {
		t.Fatalf("已确认缺失的视频包不应触发自动重试，%v", err)
	}
	var state, msg string
	if err = pool.QueryRow(ctx, "SELECT status,error_message FROM transcoding_jobs WHERE video_id=$1 ORDER BY id DESC LIMIT 1", id).Scan(&state, &msg); err != nil {
		t.Fatal(err)
	}
	v, err := repo.GetVideoByID(ctx, id)
	if err != nil || v.Status != "failed" || v.TranscodedPath != "" || state != "failed" || !strings.Contains(msg, "重新上传") || !strings.Contains(msg, "秒") {
		t.Fatal(v, state, msg, err)
	}
	if data, err := os.ReadFile(src); err != nil || !bytes.Equal(data, bad) {
		t.Fatal("必须保留原件", err)
	}
	// 仅改合成样本的帧间隔，画面数据、声明时长和帧数都保留。
	collapsed := bytes.Clone(good)
	stts := bytes.Index(collapsed, []byte("stts"))
	if stts < 0 || stts+20 > len(collapsed) || binary.BigEndian.Uint32(collapsed[stts+12:]) < 8 {
		t.Fatal("合成样本缺少连续帧间隔")
	}
	binary.BigEndian.PutUint32(collapsed[stts+16:], 1)
	for _, tc := range []struct {
		name   string
		data   []byte
		reason string
	}{
		{"实际媒体数据截断", good[:len(good)/2], "截断"},
		{"索引缺失", []byte("\x00\x00\x00\x10ftypisom0000\x00\x00\x00\x10mdat12345678"), "moov"},
		{"视频时间轴压缩", collapsed, "时间轴"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(src, tc.data, 0600); err != nil {
				t.Fatal(err)
			}
			err := p.HandleTranscode(ctx, task)
			if !errors.Is(err, asynq.SkipRetry) || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("已确认原件损坏，%v", err)
			}
			var kind string
			if err := pool.QueryRow(ctx, "SELECT failure_kind FROM transcoding_jobs WHERE video_id=$1 AND status='failed' ORDER BY id DESC LIMIT 1", id).Scan(&kind); err != nil || kind != "source_damage" {
				t.Fatal(kind, err)
			}
		})
	}
	// 替换为带合法 free 填充的完整片源，手动重试仍应成功。
	good = append(good, 0, 0, 0, 0, 'f', 'r', 'e', 'e')
	good = append(good, make([]byte, 1<<20)...)
	if err = os.WriteFile(src, good, 0600); err != nil {
		t.Fatal(err)
	}
	if err = p.HandleTranscode(ctx, task); err != nil {
		t.Fatal(err)
	}
	if v, err = repo.GetVideoByID(ctx, id); err != nil || v.Status != "ready" {
		t.Fatal(v, err)
	}
}

func TestTranscodePublish(t *testing.T) {
	pool := transcodeTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	root := t.TempDir()
	id, user := uuid.New(), uuid.New()
	dir := filepath.Join(root, "videos", id.String())
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "video-avc.mp4")
	if out, e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=size=320x240:rate=24", "-t", "1", "-c:v", "libx264", src).CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	sql := func(q string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	sql("INSERT INTO users(id,username,email,password_hash) VALUES($1,'t','t@test.com','x')", user)
	sql("INSERT INTO videos(id,user_id,title,type,status,original_path,transcoded_path) VALUES($1,$2,'test','short','uploaded',$3,$3)", id, user, src)
	repo := repository.NewVideoRepository(pool)
	processor := NewProcessor(repo, services.NewTranscodeService(root), nil, nil, nil, slog.Default(), root)
	body, _ := json.Marshal(TranscodePayload{VideoID: id.String(), InputPath: src})
	task := asynq.NewTask(TypeVideoTranscode, body)
	unlock, e := repo.LockVideoFiles(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	if e = processor.HandleTranscode(ctx, task); e != repository.ErrVideoMutationBusy {
		t.Fatal(e)
	}
	unlock()
	sql("ALTER TABLE transcoding_jobs ADD CONSTRAINT prevent_publish CHECK(status <> 'success')")
	if e = processor.HandleTranscode(ctx, task); e == nil {
		t.Fatal("必须触发事务回滚")
	}
	video, e := repo.GetVideoByID(ctx, id)
	if e != nil || video.TranscodedPath != src || video.Status != "ready" {
		t.Fatal(video, e)
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 1 || files[0].Name() != "video-avc.mp4" {
		t.Fatal(files)
	}
	sql("ALTER TABLE transcoding_jobs DROP CONSTRAINT prevent_publish")
	sql("UPDATE videos SET status='uploaded' WHERE id=$1", id)
	if e = processor.HandleTranscode(ctx, task); e != nil {
		t.Fatal(e)
	}
	video, e = repo.GetVideoByID(ctx, id)
	if e != nil || video.Status != "ready" || video.TranscodedPath == src {
		t.Fatal(video, e)
	}
	if _, e = os.Stat(src); !os.IsNotExist(e) {
		t.Fatal("旧文件未清理", e)
	}
	if _, e = services.RequiredRegularFileSize(video.TranscodedPath); e != nil {
		t.Fatal(e)
	}
	if e = processor.HandleTranscode(ctx, task); e != nil {
		t.Fatal(e)
	}
	// 模拟发布成功、清理前进程退出，重投只清理未被其他视频引用的旧文件。
	old, shared := filepath.Join(dir, "orphan.mp4"), filepath.Join(dir, "shared.mp4")
	var pending []retiredFile
	for _, path := range []string{old, shared} {
		if e = os.WriteFile(path, []byte("old"), 0600); e != nil {
			t.Fatal(e)
		}
		st, e := os.Stat(path)
		if e != nil {
			t.Fatal(e)
		}
		pending = append(pending, retiredFile{path, st.Size(), st.ModTime().UnixNano()})
	}
	raw, _ := json.Marshal(pending)
	sql("INSERT INTO videos(id,user_id,title,type,status,original_path) VALUES($1,$2,'共享','short','uploaded',$3)", uuid.New(), user, shared)
	sql("UPDATE videos SET metadata=jsonb_set(metadata,'{transcode_cleanup}',$2::jsonb) WHERE id=$1", id, raw)
	if e = processor.HandleTranscode(ctx, task); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(old); !os.IsNotExist(e) {
		t.Fatal("未清理旧文件", e)
	}
	if _, e = os.Stat(shared); e != nil {
		t.Fatal("误删共享文件", e)
	}
	if _, e = os.Stat(video.TranscodedPath); e != nil {
		t.Fatal("误删正式文件", e)
	}

	rows, total, e := repo.AdminListTranscodingTasks(ctx, "", "", 1, 10)
	if e != nil || total != 2 || len(rows[0].Compression) == 0 || len(rows[1].Compression) != 0 {
		t.Fatalf("任务压缩数据串写 %+v %v", rows, e)
	}
	var n int
	if e = pool.QueryRow(ctx, "SELECT count(*) FROM transcoding_jobs WHERE status='success'").Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
}

// 以短 GOP 循环组成半小时正片，走真实预估、排队处理、硬编和数据库发布。
func TestStorageOptimization(t *testing.T) {
	if os.Getenv("TEST_VIDEO_HARDWARE") != "1" {
		t.Skip("需启用硬编对照测试")
	}
	pool := transcodeTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	id, user := uuid.New(), uuid.New()
	root := t.TempDir()
	dir := filepath.Join(root, "videos", id.String())
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	seed, src := filepath.Join(root, "seed.mp4"), filepath.Join(dir, "video-avc.mp4")
	run := func(args ...string) {
		t.Helper()
		if b, e := exec.CommandContext(ctx, "ffmpeg", append([]string{"-v", "error"}, args...)...).CombinedOutput(); e != nil {
			t.Fatal(e, string(b))
		}
	}
	run("-f", "lavfi", "-i", "testsrc2=size=320x180:rate=10", "-t", "5", "-c:v", "libx264", "-preset", "ultrafast", "-g", "1", "-crf", "0", seed)
	run("-stream_loop", "359", "-i", seed, "-c", "copy", src)
	if _, e := pool.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'u','u@test.com','x')", user); e != nil {
		t.Fatal(e)
	}
	if _, e := pool.Exec(ctx, `INSERT INTO videos(id,user_id,title,type,status,transcoded_path,thumbnail_path,duration_seconds,metadata) VALUES($1,$2,'测试','movie','ready',$3,'custom.jpg',1800,'{"note":"保留","thumbnail_source":"manual"}')`, id, user, src); e != nil {
		t.Fatal(e)
	}
	repo := repository.NewVideoRepository(pool)
	svc := services.NewTranscodeService(root)
	processor := NewProcessor(repo, svc, nil, nil, nil, slog.Default(), root)
	v, e := repo.GetVideoByID(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	estimate, e := svc.PreviewStorage(ctx, v)
	if e != nil {
		t.Fatal(e)
	}
	t.Log("预估", estimate)
	// 播放路径写入后再模拟任务更新失败，整个事务必须回滚。
	if e = repo.PublishStorageOptimization(ctx, v, 999999, "other.mp4", 123, map[string]any{"note": "错误"}); e == nil {
		t.Fatal("未回滚无效任务")
	}
	reverted, e := repo.GetVideoByID(ctx, id)
	if e != nil || reverted.TranscodedPath != src || !strings.Contains(string(reverted.Metadata), "保留") {
		t.Fatal(reverted, e)
	}

	other := uuid.New()
	if _, e = pool.Exec(ctx, `INSERT INTO videos(id,user_id,title,type,status,original_path) VALUES($1,$2,'共享','short','uploaded',$3)`, other, user, src); e != nil {
		t.Fatal(e)
	}
	if e = repo.PublishStorageOptimization(ctx, v, 999999, "other.mp4", 123, map[string]any{"note": "错误"}); e != repository.ErrSharedPlayback {
		t.Fatal("未拦截仍被引用的旧主文件", e)
	}
	if _, e = pool.Exec(ctx, "DELETE FROM videos WHERE id=$1", other); e != nil {
		t.Fatal(e)
	}
	makeTask := func(key string) *asynq.Task {
		b, _ := json.Marshal(TranscodePayload{VideoID: id.String(), OptimizeRevision: key})
		return asynq.NewTask(TypeVideoTranscode, b)
	}
	task := makeTask(estimate.Revision)
	if e = processor.HandleTranscode(ctx, makeTask("stale")); e != nil {
		t.Fatal(e)
	}
	if e = processor.HandleTranscode(ctx, task); e != nil {
		t.Fatal(e)
	}
	after, e := repo.GetVideoByID(ctx, id)
	if e != nil || after.Status != "ready" || after.ThumbnailPath != "custom.jpg" || !strings.Contains(string(after.Metadata), "保留") {
		t.Fatal(after, e)
	}
	t.Log(string(after.Metadata))
	if after.TranscodedPath == src {
		t.Fatal("测试样本未压缩")
	}
	if _, e = os.Stat(src); !os.IsNotExist(e) {
		t.Fatal("未清理旧主文件", e)
	}
	if st, e := os.Stat(after.TranscodedPath); e != nil || st.Size() > estimate.InputBytes*9/10 {
		t.Fatal(st, e)
	}
	if e = processor.HandleTranscode(ctx, task); e != nil {
		t.Fatal(e)
	}
	var n int
	if e = pool.QueryRow(ctx, "SELECT count(*) FROM transcoding_jobs WHERE status='success'").Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
}

// 高动态噪声让必要转换在常规档下无法达到画质门槛，实测硬件编码、成片复验与事务发布。
func TestPlaybackFallbackPublish(t *testing.T) {
	if os.Getenv("TEST_VIDEO_HARDWARE") != "1" {
		t.Skip("需启用硬编验证")
	}
	pool := transcodeTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	root := t.TempDir()
	id, user := uuid.New(), uuid.New()
	dir := filepath.Join(root, "videos", id.String())
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	seed, src := filepath.Join(root, "seed.mp4"), filepath.Join(dir, "source-original.mp4")
	tool, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		if out, e := exec.CommandContext(ctx, tool, append([]string{"-v", "error"}, args...)...).CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
	run("-f", "lavfi", "-i", "testsrc2=size=320x180:rate=10,noise=alls=80:allf=t+u:all_seed=31", "-t", "5", "-c:v", "libx265", "-crf", "8", "-pix_fmt", "yuv420p10le", "-preset", "ultrafast", "-x265-params", "colorprim=1:transfer=1:colormatrix=1:keyint=10", seed)
	run("-stream_loop", "60", "-i", seed, "-f", "lavfi", "-i", "sine=frequency=440", "-t", "301", "-c:v", "copy", "-tag:v", "hvc1", "-c:a", "aac", "-b:a", "80k", src)
	if _, err = pool.Exec(ctx, "INSERT INTO users(id,username,email,password_hash) VALUES($1,'f','f@test.com','x')", user); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO videos(id,user_id,title,type,status,original_path) VALUES($1,$2,'兼容测试','short','uploaded',$3)", id, user, src); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewVideoRepository(pool)
	processor := NewProcessor(repo, services.NewTranscodeService(root), nil, nil, nil, slog.Default(), root)
	body, _ := json.Marshal(TranscodePayload{VideoID: id.String(), InputPath: src})
	if err = processor.HandleTranscode(ctx, asynq.NewTask(TypeVideoTranscode, body)); err != nil {
		t.Fatal(err)
	}
	v, err := repo.GetVideoByID(ctx, id)
	if err != nil || v.Status != "ready" || v.OriginalPath != "" || v.TranscodedPath == "" {
		t.Fatal(v, err)
	}
	m := decodeMetadataMap(v.Metadata)["compression"].(map[string]any)
	if m["playback_fallback"] != true || m["codec"] != "h264" || m["mode"] != "compatibility" {
		t.Fatal(m)
	}
	samples := m["samples"].(map[string]any)
	if samples["direct_kbps"] == nil || len(samples["trials"].([]any)) != 1 || len(samples["final"].([]any)) != 2 {
		t.Fatal("必须保留首档试压和全部成片复验结果", samples)
	}
	if _, err = os.Stat(src); !os.IsNotExist(err) {
		t.Fatal("替换后原片未清理", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}
	run("-xerror", "-i", v.TranscodedPath, "-map", "0:v:0", "-map", "0:a:0", "-f", "null", "-")
	t.Log("兼容版已发布", v.Status, m)
}
