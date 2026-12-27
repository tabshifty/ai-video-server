package services

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

type driveDownloadSession struct {
	fakeCloudSession
	t         *testing.T
	inspected cloud.DriveFile
	checkErr  error
}

func (s *fakeCloudSession) CheckDriveFile(context.Context, *cloud.DriveFile) error {
	return errors.New("未配置网盘文件")
}

func (s *driveDownloadSession) CheckDriveFile(_ context.Context, file *cloud.DriveFile) error {
	s.inspected = *file
	return s.checkErr
}

func (s *driveDownloadSession) Quota(context.Context) (cloud.Quota, error) {
	s.t.Error("选取已有文件不应调用 115 离线下载")
	return cloud.Quota{}, nil
}

func (s *driveDownloadSession) WaitForTask(context.Context, string, time.Duration, func(cloud.Task)) (*cloud.Task, error) {
	s.t.Error("选取已有文件不应调用 115 离线下载")
	return nil, nil
}

func TestDriveIngestLocalTransfer(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name          string
		account       string
		checkErr      error
		retry, resume bool
	}{
		{name: "首次", account: "17"},
		{name: "重试", account: "17", retry: true},
		{name: "进程恢复", account: "17", retry: true, resume: true},
		{name: "换号", account: "99"},
		{name: "文件已变更", account: "17", checkErr: errors.New("invalid")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			batch := uuid.New()
			task := models.CloudDownloadTask{
				ID: 42, Protocol: "drive", Source: "manual", Status: "pending",
				CloudFileID: "81", CloudParentID: "9", CloudFileCategory: 1, CloudUserID: "17",
				PickCode: "private", DeclaredName: "同名.mp4", DeclaredSize: int64Ptr(5), IngestBatchID: &batch,
			}
			if tc.retry {
				task.RetryCount++
			}
			writeDownloadFile(t, dir, task.DeclaredName, 5)
			if tc.resume {
				now := time.Now()
				task.DownloadTriggeredAt = &now
				task.Status = "downloading"
				writeDownloadFile(t, dir, "115-42-同名.mp4", 5)
			}
			repo := &fakeCloudRepo{task: task, triggerClaimed: true}
			session := &driveDownloadSession{t: t, checkErr: tc.checkErr}
			session.triggerHook = func() { writeDownloadFile(t, dir, session.triggeredName, 5) }
			svc := newCloudTestService(repo, &session.fakeCloudSession, &fakeCloudEnqueuer{}, dir)
			imports := &fakeBatchAutoImporter{}
			svc.batchImporter = imports
			svc.ensureSession = func(context.Context) (cloudSession, cloud.State, error) {
				return session, cloud.State{LoggedIn: true, UserID: tc.account}, nil
			}
			if err := svc.Process(ctx, task.ID); err != nil {
				t.Fatal(err)
			}
			if session.submitted+session.finds+session.deleteCalls != 0 {
				t.Fatal("调用了离线任务")
			}
			if tc.account != "17" || tc.checkErr != nil {
				if session.triggered != 0 || len(imports.taskIDs) > 0 || repo.task.Status != "failed" {
					t.Fatal("未阻止失效的文件")
				}
				if _, err := svc.ForceRetry(ctx, task.ID); !errors.Is(err, models.ErrCloudDownloadNotRetryable) {
					t.Fatalf("不允许强制重提 %v", err)
				}
				return
			}
			if session.inspected.ID != "81" || session.inspected.Pick != "private" || !strings.HasPrefix(filepath.Base(repo.task.LocalPath), "115-42-") || repo.task.Status != "completed" || len(imports.taskIDs) != 1 || imports.taskIDs[0] != 42 {
				t.Fatalf("未正确校验、落盘或自动入库 %s %s %v", repo.task.Status, repo.task.LocalPath, imports.taskIDs)
			}
			if tc.resume && session.triggered != 0 || !tc.resume && session.triggered != 1 {
				t.Fatalf("本地下载次数 %d", session.triggered)
			}
		})
	}
}

func (f *fakeIngestBatchRepo) CreateDriveTask(_ context.Context, b models.CloudIngestBatch, file cloud.DriveFile, title string) (models.CloudDownloadTask, bool, error) {
	f.attachTitle = append(f.attachTitle, title)
	return models.CloudDownloadTask{ID: int64(len(f.attachTitle)), Protocol: "drive", IngestBatchID: &b.ID}, true, nil
}

func TestDriveIngestBatch(t *testing.T) {
	ctx := context.Background()
	queue := &fakeCloudEnqueuer{}
	batches := &fakeIngestBatchRepo{}
	svc := &CloudDownloadService{batchRepo: batches, enqueuer: queue}
	first := cloud.DriveFile{Account: "17", ID: "11", Name: "同名.mp4", Pick: "p"}
	second := first
	second.ID = "12"
	files := []cloud.DriveFile{first, {}, second, first, {Name: "目录.mp4", Folder: true}, {Account: "17", ID: "13", Name: "非视频.rar", Pick: "p"}}
	input := models.CloudIngestBatchInput{TitleMode: "filename", VideoType: "short", Tags: []string{" 旅行 "}, CollectionIDs: []uuid.UUID{uuid.New()}, Links: make([]models.CloudIngestBatchLink, len(files))}
	input.Links[0].Title = " 山 "
	input.Links[2].Title = "海"
	for _, change := range []func(*models.CloudIngestBatchInput){
		func(in *models.CloudIngestBatchInput) { in.VideoType = "movie" },
		func(in *models.CloudIngestBatchInput) { in.VideoType = "av" },
		func(in *models.CloudIngestBatchInput) { in.CloudOnly = true },
		func(in *models.CloudIngestBatchInput) { in.PreIngest = true },
		func(in *models.CloudIngestBatchInput) { in.TitleMode = "uniform" },
		func(in *models.CloudIngestBatchInput) { in.Links = make([]models.CloudIngestBatchLink, 51) },
	} {
		in := input
		change(&in)
		if _, _, err := svc.SubmitDriveIngestBatch(ctx, in, make([]cloud.DriveFile, len(in.Links)), uuid.New()); !errors.Is(err, models.ErrCloudIngestBatchInvalidInput) {
			t.Fatalf("未拒绝非法预设 %v", err)
		}
	}
	owner := uuid.New()
	batch, result, err := svc.SubmitDriveIngestBatch(ctx, input, files, owner)
	if err != nil || result.Summary.Submitted != 2 || result.Summary.Invalid != 3 || result.Summary.Duplicate != 1 || len(queue.ids) != 2 || strings.Join(batches.attachTitle, "/") != "山/海" {
		t.Fatalf("选片或提交不符 %+v %v", result, err)
	}
	if batch.CreatedBy == nil || *batch.CreatedBy != owner || batch.VideoType != "short" || batch.Tags[0] != "旅行" || batch.CollectionIDs[0] != input.CollectionIDs[0] {
		t.Fatal("批次预设丢失")
	}
}
