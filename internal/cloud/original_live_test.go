package cloud

import (
	"context"
	"io"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestOriginalLive(t *testing.T) {
	base := os.Getenv("DRIVE_TEST_CDP")
	if base == "" {
		t.Skip("仅在指定浏览器时探测原画")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	d := NewDrive(NewClient(base, ""))
	page, err := d.Browse(ctx, uuid.New(), "0", "mp4", 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range page.Items {
		if !f.Valid() || f.Size < 100000000 {
			continue
		}
		if d.Check(ctx, f) != nil {
			t.Fatal("身份校验失败")
		}
		for i, pos := range []int64{0, f.Size / 2, f.Size/2 + 4096, f.Size - 4096} {
			if i == 2 {
				d = NewDrive(NewClient(base, ""))
			}
			src, err := d.Original(ctx, f)
			if err != nil || src.Size != f.Size {
				t.Fatal("取源失败")
			}
			body, err := src.Open(ctx, pos, pos+4095)
			if err != nil {
				t.Fatal("读取范围失败", i)
			}
			n, err := io.Copy(io.Discard, body)
			body.Close()
			if n != 4096 || err != nil {
				t.Fatal("范围不完整", i)
			}
			t.Log("范围校验通过", i, n)
		}
		return
	}
	t.Fatal("缺少样本")
}
