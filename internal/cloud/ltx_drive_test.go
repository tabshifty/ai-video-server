package cloud

import (
	"testing"

	"github.com/google/uuid"
)

func TestLTXPreviewOnly(t *testing.T) {
	d := NewDrive(nil)
	owner := uuid.New()
	f := DriveFile{ID: "67", Name: "abc.mp4", Account: "65", Pick: "private"}
	key := d.PreviewToken(owner, f)
	if v, ok := d.PreviewFile(owner, key); !ok || v.ID != f.ID {
		t.Fatal("管理员无法预览")
	}
	if _, ok := d.PreviewFile(uuid.New(), key); ok {
		t.Fatal("跨账号预览")
	}
	if _, ok := d.Selected(owner, key); ok {
		t.Fatal("仅预览令牌不能绑定")
	}
	if _, ok := d.RecycleSelection(owner, key); ok {
		t.Fatal("仅预览令牌不能回收")
	}
}
