package cloud

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestDrivePlaylist(t *testing.T) {
	base := "https://115.com/a/stream.m3u8"
	p, err := parseMedia(base, "#EXTM3U\n#EXT-X-TARGETDURATION:10\n#EXTINF:10,\nclip.ts?secret=1\n#EXT-X-ENDLIST")
	if err != nil || len(p.Parts) != 1 || strings.Contains(p.Text, "secret") || !strings.Contains(p.Text, "0.ts") {
		t.Fatal(p, err)
	}
	for _, raw := range []string{"https://115.com.bad.org/x", "http://115.com/x", "https://evil.org/", "//127.0.0.1/x", "https://evil.com@115.com/x"} {
		if _, err := parseMedia(base, "#EXTM3U\n#EXTINF:10,\n"+raw); err == nil {
			t.Fatal(raw)
		}
	}
	if _, err := parseMedia(base, "#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,URI=\"a\"\na.ts"); err == nil {
		t.Fatal("key escaped")
	}
}

func TestDriveSelectionScope(t *testing.T) {
	d := NewDrive(nil)
	owner := uuid.New()
	d.files["valid"] = selection{owner: owner, until: time.Now().Add(time.Minute)}
	d.files["expired"] = selection{owner: owner, until: time.Now().Add(-time.Minute)}
	if _, ok := d.Selected(owner, "valid"); !ok {
		t.Fatal("选择失效")
	}
	if _, ok := d.Selected(uuid.New(), "valid"); ok {
		t.Fatal("跨管理员复用")
	}
	if _, ok := d.Selected(owner, "expired"); ok {
		t.Fatal("复用过期选择")
	}
}

func TestDriveAttachmentSelection(t *testing.T) {
	d := NewDrive(nil)
	owner := uuid.New()
	f := DriveFile{ID: "7", Account: "1", Pick: "p", Parent: "0", Name: "字幕.srt", Other: true}
	d.files["attachment"] = selection{file: f, owner: owner, until: time.Now().Add(time.Minute)}
	if _, ok := d.Selected(owner, "attachment"); ok || f.Valid() {
		t.Fatal("附件可以被选为视频")
	}
	if _, ok := d.RecycleSelection(owner, "attachment"); !ok {
		t.Fatal("未关联附件不能回收")
	}
	if _, ok := d.RecycleSelection(uuid.New(), "attachment"); ok {
		t.Fatal("跨管理员回收")
	}
	f.Folder = true
	if f.Recyclable() {
		t.Fatal("目录可回收")
	}
	f.Folder = false
	for _, f.Parent = range []string{"", "7", "invalid"} {
		if f.Recyclable() {
			t.Fatal("无效父目录可回收")
		}
	}
}

func TestDriveFileFingerprint(t *testing.T) {
	f := DriveFile{SHA: strings.Repeat("a", 40)}
	if f.verifySHA(strings.Repeat("b", 40)) == nil {
		t.Fatal("接受了与所选文件不一致的内容指纹")
	}
	if f.verifySHA(strings.Repeat("A", 40)) != nil || f.verifySHA("") != nil {
		t.Fatal("应兼容大小写、上游未提供指纹")
	}
	f.SHA = ""
	if f.verifySHA(strings.Repeat("c", 40)) != nil || len(f.SHA) != 40 {
		t.Fatal("应补齐文件指纹")
	}
}
