package services

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGuardedPublish(t *testing.T) {
	dir := t.TempDir()
	tmp := filepath.Join(dir, ".transfer.part")
	existing := filepath.Join(dir, "原片.mp4")
	for name, content := range map[string]string{tmp: "123", existing: "456"} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range []struct {
		name string
		size int64
	}{{"../x", 3}, {"错误大小", 4}} {
		if _, err := publishGuarded(dir, tmp, v.name, 3, v.size); err == nil {
			t.Fatal(v)
		}
	}
	for i := 0; i < 2; i++ {
		p, err := publishGuarded(dir, tmp, "原片.mp4", 3, 3)
		if err != nil || p == existing {
			t.Fatal(err, p)
		}
		for name, want := range map[string]string{existing: "456", p: "123"} {
			if b, e := os.ReadFile(name); e != nil || string(b) != want {
				t.Fatal(name, e)
			}
		}
	}
}
