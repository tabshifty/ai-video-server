package cloud

import (
	"testing"

	"github.com/google/uuid"
)

func TestSplitLTXFilename(t *testing.T) {
	for _, tc := range []struct{ name, clean, variant string }{
		{"ABC-001.mp4", "ABC-001.mp4", ""},
		{"ABC-001【JA0.13.0-LTX/D】.mp4", "ABC-001【LTX】.mp4", "【JA0.13.0-LTX/D】"},
		{"ABC-001【ja0.13.0-ltx/d】_LTX_BD_98T.mp4", "ABC-001【LTX】.mp4", "【JA0.13.0-LTX/D】BD"},
		{"ABC-001【JA0.13.0-LTX/XYZ-456】.mp4", "ABC-001【JA0.13.0-LTX/XYZ-456】.mp4", ""},
		{"ABC-001_LTX_98T.mp4", "ABC-001.mp4", ""},
		{"ABC-001_2-ltx-bd-98t.MKV", "ABC-001_2.MKV", "BD"},
		{"ABC-001_LTX_60FPS.VFI_98T.mp4", "ABC-001.mp4", "60FPSVFI"},
		{"ABC-001-ltx-60fps-vfi-98t", "ABC-001", "60FPSVFI"},
		{"ABC-001_LTX_60FPS_98T.mp4", "ABC-001.mp4", "60FPS"},
		{"ABC-001_98T.mp4", "ABC-001_98T.mp4", ""},
		{"ABC-001_LTX_98T_CD1.mp4", "ABC-001_LTX_98T_CD1.mp4", ""},
		{"ABC-001_XYZ-98T.mp4", "ABC-001_XYZ-98T.mp4", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if name, variant := SplitLTXFilename(tc.name); name != tc.clean || variant != tc.variant {
				t.Errorf("文件名 %q，版本 %q", name, variant)
			}
		})
	}
}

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
