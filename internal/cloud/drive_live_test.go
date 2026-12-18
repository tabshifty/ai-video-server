package cloud

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestDriveReadOnlyLive(t *testing.T) {
	base := os.Getenv("DRIVE_TEST_CDP")
	if base == "" {
		t.Skip("仅显式指定测试浏览器时读取")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	d := NewDrive(NewClient(base, ""))
	owner := uuid.New()
	for _, q := range []string{"", "mp4"} {
		page, err := d.Browse(ctx, owner, "0", q, 1)
		if err != nil {
			t.Fatal(err)
		}
		t.Log("rows", len(page.Items))
		if q == "" {
			continue
		}
		for _, file := range page.Items {
			if file.Folder {
				continue
			}
			if err := d.Check(ctx, file); err != nil {
				t.Error(err)
			}
			p, _, err := d.Read(ctx, file, -1)
			if err != nil {
				t.Fatal(err)
			}
			t.Log("parts", len(p.Parts))
			for _, index := range []int{0, len(p.Parts) / 2} {
				_, part, err := d.Read(ctx, file, index)
				if err != nil {
					t.Fatal(err)
				}
				t.Log("bytes", len(part))
			}
			return
		}
		t.Fatal("未找到视频")
	}
}
