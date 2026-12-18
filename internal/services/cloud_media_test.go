package services

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

type cloudBatchRecorder struct {
	fakeIngestBatchRepo
	saved cloud.DriveFile
}

func (b *cloudBatchRecorder) FinishCloud(_ context.Context, _ models.CloudDownloadTask, file cloud.DriveFile) error {
	b.saved = file
	return nil
}

func TestCloudMediaDoesNotStartLocalDownload(t *testing.T) {
	for _, forum := range []bool{true, false} {
		ctx := context.Background()
		var postID *uuid.UUID
		if forum {
			id := uuid.New()
			postID = &id
		}
		link := testED2KLink("movie.mp4", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
		repo := &fakeCloudRepo{createCreated: true, nextCreatedID: 9, forumLinks: []string{link}}
		batchRepo := &cloudBatchRecorder{}
		session := &fakeCloudSession{findTask: &cloud.Task{Name: "movie.mp4", Size: 1, Percent: 100, PickCode: "pick", DeleteFileID: "123", FileCategory: 1}}
		svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, t.TempDir())
		svc.batchRepo = batchRepo
		svc.ensureSession = func(context.Context) (cloudSession, cloud.State, error) {
			return session, cloud.State{LoggedIn: true, UserID: "1"}, nil
		}
		input := models.CloudIngestBatchInput{PostID: postID, CloudOnly: true, TitleMode: "filename", VideoType: "movie", Links: []models.CloudIngestBatchLink{{Link: link}, {Link: link}}}
		b, result, err := svc.SubmitIngestBatch(ctx, input, nil)
		if err != nil || !result.Items[0].Attached || result.Items[1].Status != models.CloudBatchDuplicate || !repo.task.CloudOnly || repo.task.IngestBatchID == nil || *repo.task.IngestBatchID != b.ID || repo.task.PostID != postID {
			t.Fatalf("未原子创建云端任务 %v %+v", err, result)
		}
		repo.task.Status = models.CloudDownloadSubmitting
		if err = svc.Process(ctx, repo.task.ID); err != nil || batchRepo.saved.ID != "123" || session.triggered != 0 || repo.triggerClaims != 0 || len(repo.localPaths) != 0 {
			t.Fatalf("云端任务进入本地流程 %v", err)
		}
		repo.createCreated = false
		if _, r, e := svc.SubmitIngestBatch(ctx, input, nil); e != nil || r.Items[0].Attached {
			t.Fatal("已有任务被改换处理方式")
		}
		if forum {
			repo.forumLinks = nil
			if _, _, e := svc.SubmitIngestBatch(ctx, input, nil); e == nil {
				t.Fatal("允许了非帖子资源")
			}
		}
		input.VideoType = "short"
		if _, _, e := svc.SubmitIngestBatch(ctx, input, nil); e == nil {
			t.Fatal("允许短视频云端入库")
		}
	}
}

type testCloudSegments struct {
	part      []byte
	fail      bool
	truncated bool
}

func (t testCloudSegments) Read(_ context.Context, _ cloud.DriveFile, n int) (*cloud.Playlist, []byte, error) {
	if n == 0 && t.fail {
		return nil, nil, errors.New("失效")
	}
	duration := "4"
	if t.truncated {
		duration = "12"
	}
	return &cloud.Playlist{Text: "#EXTM3U\n#EXTINF:" + duration + ",\n0.ts\n#EXT-X-ENDLIST", Parts: []string{"sample"}}, t.part, nil
}

func TestCloudMediaEncode(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("缺少 " + tool)
		}
	}
	sample, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=s=320x180:r=24:d=4", "-f", "lavfi", "-i", "sine=duration=4", "-c:v", "libx264", "-c:a", "aac", "-f", "mpegts", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, reader := range []testCloudSegments{{part: sample, fail: true}, {part: sample, truncated: true}, {part: sample}} {
		fail := reader.fail || reader.truncated
		p, e := encodeCloud(context.Background(), reader, cloud.DriveFile{}, filepath.Join(t.TempDir(), "test.mp4"), func() error { return nil })
		if fail && e == nil || !fail && (e != nil || p.Width != 320 || p.Duration < 3.9) {
			t.Fatalf("输出校验失败 %v %v", fail, e)
		}
	}
}
