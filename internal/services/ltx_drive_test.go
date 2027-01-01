package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"video-server/internal/cloud"
	"video-server/internal/models"
)

type ltxDriveFake struct {
	entries       map[string]cloud.DriveFile
	createCalls   int
	unknownCreate bool
	free          int64
}

func (f *ltxDriveFake) Folders(_ context.Context, dir, account string, page int) (cloud.Page, error) {
	p := cloud.Page{Account: "56"}
	for _, it := range f.entries {
		if it.Parent == dir && it.Folder {
			p.Items = append(p.Items, it)
		}
	}
	p.Total = len(p.Items)
	return p, nil
}
func (f *ltxDriveFake) CreateFolder(_ context.Context, account, parent, name string) (cloud.DriveFile, error) {
	f.createCalls++
	if f.unknownCreate {
		return cloud.DriveFile{}, errors.New("timeout")
	}
	it := cloud.DriveFile{ID: fmt.Sprint(len(f.entries) + 1), Name: name, Parent: parent, Account: account, Folder: true}
	f.entries[it.ID] = it
	return it, nil
}
func (f *ltxDriveFake) InspectItem(_ context.Context, account, id string) (cloud.DriveFile, error) {
	item := f.entries[id]
	if account != item.Account || id != item.ID {
		return item, errors.New("wrong item")
	}
	return item, nil
}
func (f *ltxDriveFake) BrowseAccount(_ context.Context, owner uuid.UUID, dir, query string, page int, account string, others bool) (cloud.Page, error) {
	var out cloud.Page
	for _, it := range f.entries {
		if it.Parent == dir {
			out.Items = append(out.Items, it)
		}
	}
	out.Total = len(out.Items)
	return out, nil
}
func (f *ltxDriveFake) RemainingBytes(_ context.Context, account string) (int64, error) {
	return f.free, nil
}

func TestLTXTarget(t *testing.T) {
	ctx := context.Background()
	d := &ltxDriveFake{entries: map[string]cloud.DriveFile{}}
	target, e := resolveLTXTarget(ctx, d, "", false)
	if e != nil || target.Account != "56" || target.ID != "" || d.createCalls != 0 {
		t.Fatal(target, e)
	}
	if _, e = resolveLTXTarget(ctx, d, "12", true); e == nil || d.createCalls != 0 {
		t.Fatal("切换账号仍然创建目录")
	}
	target, e = resolveLTXTarget(ctx, d, "56", true)
	if e != nil || target.Path != "云盘链接/daily-ltx" || target.ID != "2" || d.createCalls != 2 {
		t.Fatal(target, e)
	}
	if _, e = resolveLTXTarget(ctx, d, "56", true); e != nil || d.createCalls != 2 {
		t.Fatal(e)
	}
	if e = checkLTXTarget(ctx, d, target); e != nil {
		t.Fatal(e)
	}
	d.entries["3"] = cloud.DriveFile{ID: "3", Parent: "1", Folder: true, Account: "56", Name: "daily-ltx"}
	if _, e = resolveLTXTarget(ctx, d, "56", true); e == nil || d.createCalls != 2 {
		t.Fatal("不能猜选或重复创建")
	}
	moved := d.entries["2"]
	moved.Parent = "0"
	d.entries["2"] = moved
	if checkLTXTarget(ctx, d, target) == nil {
		t.Fatal("目录已移动")
	}
	d.entries = map[string]cloud.DriveFile{}
	d.unknownCreate = true
	if _, e = resolveLTXTarget(ctx, d, "56", true); e == nil || d.createCalls != 3 {
		t.Fatal("未知结果不能重试")
	}
}

func TestLTXSelection(t *testing.T) {
	const gib = 1 << 30
	main := cloud.DriveFile{ID: "81", Name: "ABC-001.mp4", Size: 8 * gib}
	small := cloud.DriveFile{ID: "82", Name: "clip.mp4", Size: gib}
	for _, tc := range []struct {
		name     string
		second   string
		size     int64
		duration int
		want     bool
	}{
		{"嵌套正片", "sample.mp4", 8 * gib, 0, true},
		{"未知时长", "", 0, 0, true},
		{"最短时长", "", 0, 600, true},
		{"过短", "", 0, 599, false},
		{"三倍边界", "clip.mp4", 8*gib/3 + 1, 0, false},
		{"无冲突", "clip.mp4", gib, 0, true},
		{"分段", "ABC-001-CD2.mp4", gib, 0, false},
		{"不同番号", "DEF-111.mp4", gib, 0, false},
		{"另一版本", "ABC-001-4K.mp4", gib, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := main
			m.Duration = tc.duration
			candidates := []models.LTXDriveFile{ltxCandidate(m, "目录/"+m.Name, "ABC-1")}
			if tc.second != "" {
				s := small
				s.Name = tc.second
				s.Size = tc.size
				candidates = append(candidates, ltxCandidate(s, s.Name, "ABC-1"))
			}
			if got := pickLTXFile(candidates); (got != uuid.Nil) != tc.want || tc.want && got != candidates[0].ID {
				t.Fatalf("%v %v", got, candidates)
			}
		})
	}
	for _, name := range []string{"ABC-001 CD1.mp4", "ABC-001_02.mp4", "ABC-001_ABC-002.mkv", "预告 ABC-001.mp4", "DEF-001.mp4", "movie.mp4"} {
		f := main
		f.Name = name
		c := ltxCandidate(f, name, "ABC-1")
		if pickLTXFile([]models.LTXDriveFile{c}) != uuid.Nil {
			t.Error(name)
		}
	}
	main.Size = 300 << 20
	if pickLTXFile([]models.LTXDriveFile{ltxCandidate(main, main.Name, "ABC-1")}) == uuid.Nil {
		t.Fatal("下限应可选")
	}
	main.Size--
	if pickLTXFile([]models.LTXDriveFile{ltxCandidate(main, main.Name, "ABC-1")}) != uuid.Nil {
		t.Fatal("过小视频误选")
	}
}
func TestLTXTaggedCandidate(t *testing.T) {
	for _, tc := range []struct{ name, reason string }{
		{"【IPX-553】【JA0.13.0-LTX/D】【6.5G】【有水印】.mp4", ""},
		{"IPX-553【JA0.13.0-LTX/D】XYZ-456.mp4", ltxConflict},
		{"XYZ-456/IPX-553【JA0.13.0-LTX/D】.mp4", ltxConflict},
		{"XYZ-456【JA0.13.0-LTX/D】.mp4", ltxConflict},
		{"IPX-553【JA0.13.0-LTX/D】CD1.mp4", ltxParts},
		{"IPX-553_LTX_60FPS.VFI_98T.mp4", ""},
		{"IPX-553_2_LTX_98T.mp4", ltxParts},
		{"IPX-553_CD1_LTX_98T.mp4", ltxParts},
		{"IPX-553_XYZ-456_LTX_98T.mp4", ltxConflict},
		{"XYZ-456_LTX_98T.mp4", ltxConflict},
		{"预告 IPX-553_LTX_98T.mp4", ltxExtra},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := cloud.DriveFile{Name: tc.name, Size: 1 << 30, Duration: 1200}
			c := ltxCandidate(f, "目录/"+tc.name, "IPX-553")
			if c.Reason != tc.reason || c.File.Name != f.Name || c.Path != "目录/"+tc.name {
				t.Fatal(c)
			}
			if got := pickLTXFile([]models.LTXDriveFile{c}); (got != uuid.Nil) != (tc.reason == "") {
				t.Fatalf("选片结果异常 %v", got)
			}
		})
	}
}

func TestLTXNoGenericRetry(t *testing.T) {
	repo := &fakeCloudRepo{task: models.CloudDownloadTask{ID: 9, Status: "failed", Source: "ltx", CloudOnly: true}}
	session := &fakeCloudSession{findTask: &cloud.Task{InfoHash: strings.Repeat("a", 32)}}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, "")
	if _, err := svc.ForceRetry(context.Background(), 9); err == nil || session.deleteCalls != 0 {
		t.Fatal("通用强制重试不应删除 LTX 任务")
	}
	if _, err := svc.Retry(context.Background(), 9); err == nil || repo.bumpRetryCalls != 0 {
		t.Fatal("通用重试不能修改 LTX 任务")
	}
	repo.task.Status = "pending"
	if err := svc.Process(context.Background(), 9); err != nil || session.submitted != 0 {
		t.Fatal(err, session.submitted)
	}
}

type ltxTaskMemory struct {
	task  models.CloudDownloadTask
	files []models.LTXDriveFile
}

func (r *ltxTaskMemory) MarkLTXScanning(context.Context, int64, uuid.UUID) error { return nil }

func (r *ltxTaskMemory) RecordLTXQuota(context.Context, models.CloudTarget, cloud.Quota) error {
	return nil
}

func (r *ltxTaskMemory) UpdateLTXTask(ctx context.Context, prev models.CloudDownloadTask, next *models.CloudDownloadTask, files []models.LTXDriveFile, lease uuid.UUID) error {
	if prev.Status != r.task.Status {
		return errors.New("过期任务")
	}
	r.task = *next
	r.files = files
	return nil
}

func TestLTXPoll(t *testing.T) {
	ctx := context.Background()
	d := &ltxDriveFake{entries: map[string]cloud.DriveFile{}}
	target, err := resolveLTXTarget(ctx, d, "56", true)
	if err != nil {
		t.Fatal(err)
	}
	raw := "ed2k://|file|ABC-001.mp4|536870912|" + strings.Repeat("a", 32) + "|/"
	link, err := cloud.ParseLink(raw)
	if err != nil {
		t.Fatal(err)
	}
	sess := &fakeCloudSession{}
	state := cloud.State{LoggedIn: true, UserID: "56"}
	svc := &CloudDownloadService{ensureSession: func(context.Context) (cloudSession, cloud.State, error) { return sess, state, nil }}
	store := &ltxTaskMemory{task: models.CloudDownloadTask{ID: 3, Target: target, Source: "ltx", CloudOnly: true, Protocol: "ed2k", SourceURL: raw, DeclaredSize: link.SizeBytes, InfoHash: link.InfoHash, Status: "pending"}}
	run := func(want string, submitted int) {
		t.Helper()
		res, err := svc.pollLTX(ctx, store, d, store.task, "ABC-001", 1000, uuid.New())
		if err != nil || res.State != want || sess.submitted != submitted || sess.deleteCalls != 0 || sess.triggered != 0 {
			t.Fatal(res, err, sess)
		}
		if res.State == "ready" && (len(store.files) != 1 || res.CandidateID != store.files[0].ID) {
			t.Fatal(res, store.files)
		}
	}
	run("waiting", 0)
	sess.quota = cloud.Quota{Known: true, SurplusKnown: true, Surplus: 0}
	run("waiting", 0)
	sess.quota.Surplus = 1
	run("waiting", 0)
	d.free = 1 << 30
	state.UserID = "78"
	run("waiting", 0)
	state.UserID = "56"
	sess.findErr = errors.New("timeout")
	run("waiting", 0)
	sess.findErr = nil
	sess.submitErr = errors.New("timeout")
	run("downloading", 1)
	if sess.submittedDir != target.ID || store.task.Status != "submitting" {
		t.Fatal(sess, store.task.Status)
	}
	run("downloading", 1)
	sess.findTask = &cloud.Task{InfoHash: link.InfoHash, WPPathID: target.ID, Percent: 30}
	run("downloading", 1)
	if store.task.Status != "queued" || store.task.ProgressPercent == nil || *store.task.ProgressPercent != 30 {
		t.Fatal(store.task)
	}
	sess.findTask.Status = "finished"
	sess.findTask.DeleteFileID = "32"
	sess.findTask.FileCategory = 1
	run("scan_failed", 1)
	if store.task.Status != "completed" {
		t.Fatal(store.task)
	}
	sess.findErr = errors.New("任务记录已清理")
	d.entries["32"] = cloud.DriveFile{ID: "32", Parent: target.ID, Account: "56", Pick: "xyz", Name: link.Name, Size: *link.SizeBytes}
	run("ready", 1)
	original := store.files[0].File
	if _, err := verifyLTXFile(ctx, d, store.task, original); err != nil {
		t.Fatal(err)
	}
	moved := original
	moved.Parent = "1"
	d.entries["32"] = moved
	if _, err := verifyLTXFile(ctx, d, store.task, original); err == nil {
		t.Fatal("移动后仍允许发布")
	}
	run("scan_failed", 1)
	if len(store.files) > 0 {
		t.Fatal("留下失效候选")
	}
}

func TestLTXNoGenericTaskInfo(t *testing.T) {
	repo := &fakeCloudRepo{task: models.CloudDownloadTask{ID: 9, Source: "ltx", SourceURL: "secret", PickCode: "private", CloudOnly: true}}
	svc := &CloudDownloadService{repo: repo}
	imp := &CloudDownloadImportService{taskRepo: repo, repo: &fakeCloudImportRepo{}}
	for _, get := range []func(context.Context, int64) (models.CloudDownloadTask, error){svc.Get, imp.GetImportTask} {
		task, err := get(context.Background(), 9)
		if !errors.Is(err, models.ErrCloudDownloadNotFound) || task.SourceURL != "" || task.PickCode != "" {
			t.Error("通用入口泄露 LTX 任务")
		}
	}
}

type ltxBrokenPage struct{ *ltxDriveFake }

func (d ltxBrokenPage) BrowseAccount(ctx context.Context, owner uuid.UUID, dir, q string, page int, account string, other bool) (cloud.Page, error) {
	if page == 1 {
		return cloud.Page{Total: 51, Items: []cloud.DriveFile{d.entries["79"]}}, nil
	}
	return cloud.Page{}, errors.New("第二页读取超时")
}

func TestLTXDriveScopeAndResult(t *testing.T) {
	ctx := context.Background()
	d := &ltxDriveFake{entries: map[string]cloud.DriveFile{}}
	target, err := resolveLTXTarget(ctx, d, "56", true)
	if err != nil {
		t.Fatal(err)
	}
	task := models.CloudDownloadTask{ID: 7, Source: "ltx", CloudOnly: true, Status: "completed", Protocol: "magnet", Target: target, CloudUserID: "56", CloudParentID: target.ID, CloudFileID: "76"}
	folder := cloud.DriveFile{ID: "76", Parent: target.ID, Account: "56", Name: "ABC-001", Folder: true}
	video := cloud.DriveFile{ID: "79", Parent: "76", Account: "56", Name: "ABC-001.mp4", Pick: "abc", Size: 3 << 30}
	d.entries["76"] = folder
	d.entries["79"] = video
	memory := &ltxTaskMemory{task: task}
	result, err := scanLTXResult(ctx, memory, ltxBrokenPage{d}, task, task, "ABC-001", uuid.New())
	if err != nil || result.State != "scan_failed" || len(memory.files) != 0 {
		t.Fatal(result, err, memory.files)
	}
	for _, dir := range []string{"", "0", "1", target.ID} {
		wrong := task
		wrong.CloudFileID = dir
		if files, e := scanLTX(ctx, d, wrong, "ABC-001"); e == nil || len(files) > 0 {
			t.Fatal("越界扫描", dir)
		}
	}
	for _, name := range []string{"ABC-001 合集", "ABC-001 上集", "DEF-099", "ABC-001_2_LTX_98T", "DEF-099_LTX_98T"} {
		folder.Name = name
		d.entries["76"] = folder
		files, e := scanLTX(ctx, d, task, "ABC-001")
		if e != nil || len(files) != 1 || pickLTXFile(files) != uuid.Nil {
			t.Error("忽略目录中的分段或冲突", name, e)
		}
	}
	small := video
	small.Size = 1 << 30
	small.Name = "unknown.mp4"
	if pickLTXFile([]models.LTXDriveFile{ltxCandidate(video, video.Name, "ABC-001"), ltxCandidate(small, small.Name, "ABC-001")}) != uuid.Nil {
		t.Error("恰为三倍不能自动关联")
	}
	task.Protocol = "ed2k"
	task.CloudFileID = video.ID
	task.CloudFileCategory = 1
	task.DeclaredSize = &small.Size
	video.Parent = target.ID
	d.entries["79"] = video
	if _, e := scanLTX(ctx, d, task, "ABC-001"); e == nil {
		t.Error("单文件大小与任务回执不同")
	}
}
