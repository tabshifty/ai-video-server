package cloud

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestShareTransferLive 仅在明确指定受控样本时运行，默认只读。写入需单独开启。
// 样本为一个目录，其中恰有一个视频，目录及其全部附件应已获准转存。
func TestShareTransferLive(t *testing.T) {
	raw, base := os.Getenv("TV_TEST_SHARE"), os.Getenv("DRIVE_TEST_CDP")
	if raw == "" || base == "" {
		t.Skip("未指定受控分享和测试浏览器")
	}
	d := NewDrive(NewClient(base, ""))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	link, err := ParseShare(raw, "")
	if err != nil {
		t.Fatal(err)
	}
	page, err := d.Folders(ctx, "0", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	account := page.Account
	top, total, err := d.ShareItems(ctx, account, link, "0", 1)
	if err != nil || total != 1 || len(top) != 1 || !top[0].Folder {
		t.Fatal("测试分享须只含一个目录", err)
	}
	members, n, err := d.ShareItems(ctx, account, link, top[0].ID, 1)
	if err != nil || n != len(members) {
		t.Fatal("样本目录不完整", err)
	}
	var video ShareEntry
	for _, m := range members {
		if m.Folder {
			t.Fatal("不转存包含更多子目录的测试样本")
		}
		if videoName.MatchString(m.Name) {
			if video.ID != "" {
				t.Fatal("样本包含多个视频")
			}
			video = m
		}
	}
	if video.Size <= 0 || len(video.SHA) != 40 {
		t.Fatal("没有可验证的视频")
	}
	t.Logf("只读检查通过，目录内 1 个视频、%d 个附件，视频 %d 字节", n-1, video.Size)
	t.Log("目标为本人网盘根目录的「电视剧关联测试」，仅在显式写入模式下执行转存")
	mode := os.Getenv("TV_TEST_TRANSFER")
	if mode != "create" && mode != "check" && mode != "single" && mode != "folder" {
		return
	}
	const root = "电视剧关联测试"
	var target string
	for i := 1; i <= 200; i++ {
		for _, f := range page.Items {
			if f.Name == root {
				if target != "" {
					t.Fatal("同名测试目录不唯一")
				}
				target = f.ID
			}
		}
		if page.Total <= i*50 {
			break
		}
		if i == 200 {
			t.Fatal("未能完整核对测试目录")
		}
		page, err = d.Folders(ctx, "0", account, i+1)
		if err != nil {
			t.Fatal(err)
		}
	}
	if mode == "create" {
		if target != "" {
			t.Fatal("已存在测试目录，不重复提交")
		}
		dir, err := d.CreateFolder(ctx, account, "0", root)
		if err != nil {
			t.Fatal(err)
		}
		target = dir.ID
	}
	if target == "" {
		t.Fatal("未找到已授权的测试目录")
	}
	for _, sample := range []struct {
		kind, label string
		entry       ShareEntry
	}{{"single", "单文件", video}, {"folder", "目录", top[0]}} {
		if mode != "create" && mode != "check" && mode != sample.kind {
			continue
		}
		expected, err := d.ShareFingerprint(ctx, account, link, sample.entry)
		if err != nil {
			t.Fatal(err)
		}
		dir := ""
		list, err := d.Folders(ctx, target, account, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range list.Items {
			if f.Name == sample.label {
				dir = f.ID
			}
		}
		if dir == "" && mode != "check" {
			f, err := d.CreateFolder(ctx, account, target, sample.label)
			if err != nil {
				t.Fatal(err)
			}
			dir = f.ID
			time.Sleep(1500 * time.Millisecond)
		}
		if mode == sample.kind || mode == "create" {
			if err = d.ReceiveShare(ctx, account, dir, link, sample.entry); err != nil {
				t.Fatal(err)
			}
			t.Log(sample.label, "转存已提交")
		}
		if dir == "" {
			t.Fatal("未找到结果目录")
		}
		var got DriveFile
		for i := 0; i < 5; i++ {
			got, err = d.VerifyTransfer(ctx, account, dir, sample.entry, expected)
			if err == nil {
				break
			}
			time.Sleep(2 * time.Second)
		}
		if err != nil {
			t.Fatal(err)
		}
		if got.Folder {
			contents, err := d.BrowseAccount(ctx, uuid.Nil, got.ID, "", 1, account, false)
			if err != nil || len(contents.Items) != 1 || !video.matches(contents.Items[0]) {
				t.Fatal("子目录未唯一匹配样本", err)
			}
			got = contents.Items[0]
		}
		if err = d.InspectVideo(ctx, &got); err != nil {
			t.Fatal(err)
		}
		if !video.matches(got) {
			t.Fatal("核验后文件不一致")
		}
		t.Log(sample.label, "真实文件核验通过")
		_, data, err := d.Read(ctx, got, 0)
		if err != nil || len(data) == 0 {
			t.Errorf("%s 在线预览暂不可用", sample.label)
			continue
		}
		t.Logf("%s取到首段 %d 字节", sample.label, len(data))
	}
}
