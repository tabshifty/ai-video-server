package cloud

import (
	"encoding/json"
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
