package services

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLogRotationFollowsOnlyOriginalFiles(t *testing.T) {
	for _, mode := range []string{"server", "worker"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, mode+".log")
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			open := func(name string) *os.File {
				f, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
				check(err)
				t.Cleanup(func() { f.Close() })
				return f
			}
			stdout, stderr := open(path), open(path)
			reader, pipe, err := os.Pipe()
			check(err)
			defer reader.Close()
			defer pipe.Close()
			other := open(filepath.Join(dir, "other.log"))
			outputs := logOutputs(mode, filepath.Join(dir, "server.log"), stdout, stderr, other, pipe)
			if len(outputs) != 2 {
				t.Fatalf("只应跟随已重定向到目标日志的两个输出，实际 %d", len(outputs))
			}
			refresh := func() {
				for i := range outputs {
					outputs[i].reopenIfRotated()
				}
			}
			write := func(f *os.File, text string) { _, err := f.WriteString(text); check(err) }
			verify := func(name, expected string) {
				t.Helper()
				b, err := os.ReadFile(name)
				check(err)
				if string(b) != expected {
					t.Fatalf("%s 日志为 %q，期望 %q", name, b, expected)
				}
			}
			write(stdout, "旧文件")
			check(os.Rename(path, path+".0"))
			refresh()
			write(stderr, "延迟重建")
			check(os.Symlink(other.Name(), path))
			refresh()
			write(stdout, "跳过符号链接")
			check(os.Remove(path))
			check(os.WriteFile(path, []byte("轮转标记"), 0600))
			refresh()
			write(stdout, "请求")
			write(stderr, "错误")
			write(pipe, "管道")
			write(other, "其他")
			verify(path+".0", "旧文件延迟重建跳过符号链接")
			verify(path, "轮转标记请求错误")
			verify(other.Name(), "其他")
			check(os.Remove(path))
			check(os.WriteFile(path, nil, 0600))
			refresh()
			write(stderr, "再次轮转")
			verify(path, "再次轮转")
		})
	}
}
