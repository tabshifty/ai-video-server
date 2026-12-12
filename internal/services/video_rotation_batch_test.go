package services

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/pkg/ffmpeg"
)

func TestRotationBatchPostgresFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("需要 FFmpeg")
	}
	pool := localMigratedTestDB(t, "ROTATION_BATCH_TEST_DSN", "rotation_batch_test_")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	repo := repository.NewVideoRepository(pool)
	root := t.TempDir()
	runFFmpeg := func(args ...string) string {
		t.Helper()
		out, err := exec.CommandContext(ctx, "ffmpeg", append([]string{"-v", "error"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("FFmpeg: %v %s", err, out)
		}
		return string(out)
	}
	sample := filepath.Join(root, "sample.mp4")
	runFFmpeg("-f", "lavfi", "-i", "testsrc2=size=128x72:rate=5", "-f", "lavfi", "-i", "sine=frequency=440",
		"-t", "1", "-c:v", "libx264", "-c:a", "aac", "-shortest", sample)
	hash := func(path string) string {
		return runFFmpeg("-i", path, "-map", "0:v:0", "-map", "0:a:0", "-c", "copy", "-f", "streamhash", "-")
	}
	originalHash := hash(sample)
	insert := func(ext, rotation string) (uuid.UUID, string) {
		t.Helper()
		id := uuid.New()
		dir := filepath.Join(root, "videos", id.String())
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "playback"+ext)
		runFFmpeg("-display_rotation", rotation, "-i", sample, "-map", "0", "-c", "copy", path)
		if _, err := pool.Exec(ctx, "INSERT INTO videos(id,title,type,status,transcoded_path) VALUES($1,'旋转样本','movie','ready',$2)", id, path); err != nil {
			t.Fatal(err)
		}
		return id, path
	}
	plain, plainPath := insert(".mp4", "0")
	tagged, taggedPath := insert(".mp4", "90")
	unsupported, unsupportedPath := insert(".mkv", "0")
	stale, stalePath := insert(".mp4", "0")
	failed, failedPath := insert(".mp4", "0")
	if _, err := pool.Exec(ctx, "UPDATE videos SET original_path=$2 WHERE id=$1", unsupported, taggedPath); err != nil {
		t.Fatal(err)
	}
	service := NewVideoRotationService(repo, root)
	batchID, owner := uuid.New(), uuid.New()
	preview := func(id uuid.UUID) models.RotationBatch {
		t.Helper()
		items, err := repo.PendingRotationBatchPreviews(ctx, 10)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range items {
			if err = service.PreviewBatchItem(ctx, item); err != nil {
				t.Fatal(err)
			}
		}
		result, _, _, err := repo.RotationBatchDetail(ctx, id, owner, "", 1, 10)
		if err != nil || result.PreviewedAt == nil {
			t.Fatalf("预检 %v: %v", result, err)
		}
		return result
	}
	if err := repo.CreateRotationBatch(ctx, batchID, owner, []uuid.UUID{plain, tagged, unsupported, stale, failed}, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	if result := preview(batchID); result.Counts.Ready != 4 || result.Counts.Skipped != 1 {
		t.Fatalf("兼容性统计错误 %v", result.Counts)
	}
	changed := time.Now().Add(-time.Hour)
	if err := os.Chtimes(stalePath, changed, changed); err != nil {
		t.Fatal(err)
	}

	var cleanupJob uuid.UUID
	execute := func(id uuid.UUID, simulateFailure bool) models.RotationBatch {
		t.Helper()
		if err := repo.ConfirmRotationBatch(ctx, id, owner, 90); err != nil {
			t.Fatal(err)
		}
		for range 16 {
			jobID, err := service.AdvanceBatch(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if jobID != uuid.Nil {
				job, err := repo.RotationByID(ctx, jobID)
				if err != nil || job.Mode != "lossless" || job.Angle != 90 {
					t.Fatalf("无损任务 %v: %v", job, err)
				}
				// 用重建的服务模拟 worker 恢复，已持久化的当前项保持同一个任务 ID。
				restarted := NewVideoRotationService(repo, root)
				if duplicate, err := restarted.AdvanceBatch(ctx, id); err != nil || duplicate != uuid.Nil {
					t.Fatalf("恢复时重复受理 %v: %v", duplicate, err)
				}
				blockedOutput := simulateFailure && job.VideoID == failed
				if blockedOutput {
					if err = os.Mkdir(job.OutputPath, 0700); err != nil {
						t.Fatal(err)
					}
				}
				err = restarted.Process(ctx, jobID)
				switch {
				case blockedOutput:
					if err == nil {
						t.Fatal("应记录写入失败")
					}
					if err = os.Remove(job.OutputPath); err != nil {
						t.Fatal(err)
					}
				case job.VideoID == tagged:
					if err == nil {
						t.Fatal("共享引用仍存在，应保留待清理状态")
					}
					cleanupJob = jobID
				case err != nil:
					t.Fatal(err)
				}
			}
			result, _, _, err := repo.RotationBatchDetail(ctx, id, owner, "", 1, 10)
			if err != nil {
				t.Fatal(err)
			}
			if result.FinishedAt != nil {
				return result
			}
		}
		t.Fatal("批次未结束")
		return models.RotationBatch{}
	}

	result := execute(batchID, true)
	if result.Counts.Succeeded != 1 || result.Counts.Cleanup != 1 || result.Counts.Skipped != 2 || result.Counts.Failed != 1 {
		t.Fatalf("批次结果错误 %v", result.Counts)
	}
	for id, input := range map[uuid.UUID]string{unsupported: unsupportedPath, stale: stalePath, failed: failedPath} {
		video, err := repo.GetVideoByID(ctx, id)
		if err != nil || video.TranscodedPath != input {
			t.Fatalf("跳过或失败的视频播放文件已改变 %v: %v", video.TranscodedPath, err)
		}
		if _, err := os.Stat(input); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, "UPDATE videos SET original_path='' WHERE id=$1", unsupported); err != nil {
		t.Fatal(err)
	}
	if err := service.Process(ctx, cleanupJob); err != nil {
		t.Fatal(err)
	}
	retry := uuid.New()
	if err := repo.CreateRotationBatch(ctx, retry, owner, nil, batchID); err != nil {
		t.Fatal(err)
	}
	if result := preview(retry); result.Angle != 90 || result.Counts.Ready != 1 || result.Counts.Total != 1 {
		t.Fatalf("重试预检错误 %v", result)
	}
	if result := execute(retry, false); result.Counts.Succeeded != 1 {
		t.Fatalf("重试结果错误 %v", result.Counts)
	}
	for _, item := range []struct {
		id    uuid.UUID
		input string
		want  int
	}{{plain, plainPath, 270}, {tagged, taggedPath, 0}, {failed, failedPath, 270}} {
		video, err := repo.GetVideoByID(ctx, item.id)
		if err != nil {
			t.Fatal(err)
		}
		out, err := ffmpeg.ProbeRotation(ctx, video.TranscodedPath)
		if err != nil || out.Rotation != item.want {
			t.Fatalf("合成旋转标记错误 %v: %v", out, err)
		}
		if hash(video.TranscodedPath) != originalHash {
			t.Fatal("成功项的音视频媒体流发生变化")
		}
		if _, err = os.Stat(item.input); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("旧文件应已清理: %v", err)
		}
	}
}
