package cloud

import (
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestShareLink(t *testing.T) {
	for _, tc := range []struct {
		raw, pass string
		ok        bool
	}{
		{"https://115cdn.com/s/sabc123?password=1234", "", true},
		{"https://115.com/s/sabc123", "ab12", true},
		{"https://115.com.evil.test/s/sabc123", "ab12", false},
		{"https://user@115.com/s/sabc123", "ab12", false},
		{"https://115.com/s/sabc123?password=1234", "0000", false},
		{"https://115.com/s/../x", "ab12", false},
		{"https://115.com/s/sabc123", "", false},
	} {
		s, err := ParseShare(tc.raw, tc.pass)
		if (err == nil) != tc.ok {
			t.Errorf("校验结果不符合预期 %v", tc.ok)
		}
		b, err := json.Marshal(s)
		if err != nil || string(b) != "{}" {
			t.Fatal("分享凭据可序列化")
		}
	}
}

func TestShareIdentity(t *testing.T) {
	entry := ShareEntry{Name: "01.mkv", Size: 100, SHA: strings.Repeat("a", 40)}
	got := DriveFile{Name: entry.Name, Size: 100, SHA: entry.SHA}
	if !entry.matches(got) {
		t.Fatal("未命中实际结果")
	}
	got.SHA = strings.Repeat("b", 40)
	if entry.matches(got) {
		t.Fatal("仅按同名同大小错误认领")
	}
	got.SHA = ""
	if entry.matches(got) {
		t.Fatal("缺少文件指纹仍认领")
	}
}

func TestDriveSafeIntegerOn115Page(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("需要 Node.js 运行网页脚本")
	}
	script := "const Number=()=>0; const safe=" + safeDriveInteger + "; if(!safe(0)||!safe(9007199254740991)||[-1,1.2,9007199254740992,NaN,Infinity,'2'].some(safe)) process.exit(1)"
	if err := exec.Command(node, "-e", script).Run(); err != nil {
		t.Fatal(err)
	}
}

func TestShareFolderFingerprint(t *testing.T) {
	video := ShareEntry{ID: "12", Name: "03.mkv", Size: 100, SHA: strings.Repeat("a", 40)}
	dir := ShareEntry{ID: "2", Name: "第二季", Folder: true}
	root := ShareEntry{ID: "1", Name: "示例剧", Folder: true}
	first := []ShareEntry{{ID: "5", Name: "海报.jpg"}, dir}
	second := []ShareEntry{video}
	check := func() (string, error) {
		return shareFingerprint(root, func(id string, page int) ([]ShareEntry, int, error) {
			switch id {
			case root.ID:
				return first, len(first), nil
			case dir.ID:
				return second, len(second), nil
			default:
				t.Fatal("越过所选目录")
			}
			return nil, 0, nil
		})
	}
	want, err := check()
	if want == "" || err != nil {
		t.Fatal(want, err)
	}
	// 转存后顺序与编号会变化。附件无关，视频必须一一匹配。
	first = []ShareEntry{dir}
	second[0].ID = "132"
	second[0].SHA = strings.ToUpper(video.SHA)
	if got, e := check(); got != want || e != nil {
		t.Fatal("结果编号或附件不影响匹配", e)
	}
	second[0].SHA = strings.Repeat("b", 40)
	if got, _ := check(); got == want {
		t.Fatal("误认同名、同大小的其他视频")
	}
	second[0].SHA = ""
	if _, e := check(); e == nil {
		t.Fatal("缺少视频指纹仍可转存")
	}
	second = nil
	if _, e := check(); e == nil {
		t.Fatal("空目录仍可转存")
	}
	second = []ShareEntry{root}
	if _, e := check(); e == nil {
		t.Fatal("目录逃逸")
	}
	if _, e := shareFingerprint(root, func(string, int) ([]ShareEntry, int, error) { return nil, 0, errors.New("账号已变化") }); e == nil {
		t.Fatal("忽略登录失败")
	}
}

func TestShareResultScope(t *testing.T) {
	e := ShareEntry{ID: "1", Name: "01.mkv", Size: 1, SHA: strings.Repeat("a", 40)}
	f := DriveFile{Account: "11", Parent: "23", ID: "3", Name: e.Name, Size: e.Size, SHA: e.SHA, Pick: "test"}
	p := Page{Total: 1, Items: []DriveFile{f}}
	if _, err := uniqueShareResult(p, "11", "23", e); err != nil {
		t.Fatal(err)
	}
	for _, candidate := range []Page{{Total: 1}, {Total: 2, Items: []DriveFile{f, f}}, {Total: 2, Items: []DriveFile{f}}} {
		if _, err := uniqueShareResult(candidate, "11", "23", e); err == nil {
			t.Fatal("多份或不完整结果仍可确认")
		}
	}
	if _, err := uniqueShareResult(p, "11", "43", e); err == nil {
		t.Fatal("错误目标目录")
	}
	if _, err := uniqueShareResult(p, "21", "23", e); err == nil {
		t.Fatal("错误账号")
	}
}
