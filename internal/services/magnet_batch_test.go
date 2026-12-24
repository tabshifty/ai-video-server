package services

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"video-server/internal/cloud"
	"video-server/internal/models"
)

func TestMagnetBatchOnlyCloud(t *testing.T) {
	repo := &fakeCloudRepo{createCreated: true, nextCreatedID: 32}
	queue := &fakeCloudEnqueuer{}
	svc := newCloudTestService(repo, nil, queue, t.TempDir())
	svc.batchRepo = &fakeIngestBatchRepo{}
	raw := "magnet:?xt=urn:btih:" + strings.Repeat("a", 40)
	input := models.CloudIngestBatchInput{CloudOnly: true, MagnetMode: "smart", VideoType: "movie", TitleMode: "filename", Links: []models.CloudIngestBatchLink{{Link: raw}, {Link: raw}, {Link: testED2KLink("片.mp4", strings.Repeat("b", 32))}}, Target: models.CloudTarget{ID: "0", Account: "42", Path: "我的云盘"}}
	batch, res, err := svc.SubmitIngestBatch(context.Background(), input, nil)
	if err != nil || batch.MagnetMode != "smart" || res.Summary.Submitted != 1 || res.Summary.Duplicate != 1 || res.Summary.Invalid != 1 || len(queue.ids) != 1 || repo.lastCreate.MagnetState != "pending" || !repo.lastCreate.CloudOnly || repo.lastCreate.Target != input.Target {
		t.Fatal(err, res, repo.lastCreate)
	}
	session := &fakeCloudSession{
		submitResult: cloud.SubmitResult{State: true},
		waitTask:     &cloud.Task{Name: "目录", Status: "finished", FileID: "199", WPPathID: "0"},
	}
	svc.ensureSession = func(context.Context) (cloudSession, cloud.State, error) {
		return session, cloud.State{UserID: "42"}, nil
	}
	if err = svc.Process(context.Background(), repo.task.ID); err != nil || repo.task.Status != "completed" ||
		repo.task.CloudFileID != "199" || session.submittedDir != "0" || session.triggered != 0 || repo.triggerClaims != 0 {
		t.Fatal("云端任务不能触发本地传输", err, repo.task)
	}
	input.CloudOnly = false
	input.Target = models.CloudTarget{}
	if _, _, err = svc.SubmitIngestBatch(context.Background(), input, nil); err == nil {
		t.Fatal("磁力链批次不能落盘")
	}
}

type magnetTestDrive map[string]cloud.Page

func (d magnetTestDrive) BrowseAccount(ctx context.Context, owner uuid.UUID, dir, q string, page int, account string, other bool) (cloud.Page, error) {
	p, ok := d[dir]
	if !ok || account != "42" {
		return p, errors.New("未知目录")
	}
	return p, nil
}
func TestMagnetScan(t *testing.T) {
	task := models.CloudDownloadTask{CloudFileID: "10", CloudParentID: "1", CloudUserID: "42"}
	d := magnetTestDrive{"10": {Items: []cloud.DriveFile{{ID: "11", Name: "子目录", Folder: true}, {ID: "21", Name: "sample.mp4", Account: "42", Pick: "s"}, {ID: "22", Name: "字幕.srt", Account: "42", Pick: "a"}}}, "11": {Items: []cloud.DriveFile{{ID: "23", Name: "电影.mkv", Account: "42", Pick: "v"}}}}
	files, err := scanMagnet(context.Background(), d, task)
	if err != nil || len(files) != 2 || !files[0].Suspect || files[1].Suspect || files[1].Path != "子目录/电影.mkv" {
		t.Fatal(files, err)
	}
	for _, tc := range []struct {
		mode        string
		count, want int
	}{{"only", 2, 0}, {"smart", 2, 1}, {"smart", 3, 0}, {"all", 3, 2}} {
		set := append(files, files[1])[:tc.count]
		if got := magnetAutoFiles(tc.mode, set); len(got) != tc.want {
			t.Fatal(tc, got)
		}
	}
	delete(d, "11")
	if files, err = scanMagnet(context.Background(), d, task); err == nil || len(files) != 0 {
		t.Fatal("不能从不完整扫描中自动发布")
	}
	task.CloudFileID = task.CloudParentID
	if _, err := scanMagnet(context.Background(), d, task); err == nil {
		t.Fatal("不得扫描共享父目录")
	}
}

func TestMagnetScanBoundaries(t *testing.T) {
	ctx := context.Background()
	task := models.CloudDownloadTask{CloudFileID: "123", CloudFileCategory: 1, CloudUserID: "42", DeclaredName: "主片.mp4"}
	if _, err := scanMagnet(ctx, nil, task); err == nil {
		t.Fatal("缺少提取码的正片不能按无视频处理")
	}
	task.DeclaredName = "说明.txt"
	if files, err := scanMagnet(ctx, nil, task); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
	task.CloudFileCategory = 0
	main := cloud.DriveFile{Account: "42", ID: "24", Pick: "pick", Name: "主片.mp4", Size: 1 << 30}
	tiny := main
	tiny.ID, tiny.Name, tiny.Size = "25", "01.mp4", 8<<20
	d := magnetTestDrive{"123": {Items: []cloud.DriveFile{main, tiny}}}
	files, err := scanMagnet(ctx, d, task)
	if err != nil || len(files) != 2 || !files[1].Suspect || len(magnetAutoFiles("smart", files)) != 1 {
		t.Fatal(files, err)
	}
	d["123"] = cloud.Page{Items: []cloud.DriveFile{main}, Total: 51}
	if files, err = scanMagnet(ctx, d, task); err == nil || len(files) > 0 {
		t.Fatal("翻页重复不能误判为单片")
	}
	task.Target.ID = task.CloudFileID
	if _, err = scanMagnet(ctx, d, task); err == nil {
		t.Fatal("不能自动扫描保存目录")
	}
}
