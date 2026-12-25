package services

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlainZipProvidedPasswordAvoidsExternalTool(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root)
	src, out := filepath.Join(root, "input.zip"), filepath.Join(root, "out")
	if err := writeTestZipArchive(src, []testZipArchiveEntry{{Name: "文件.jpg", Body: "zip"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&ArchiveImportService{}).extractArchive(context.Background(), "zip", src, out, "用于内层的密码", "auto"); err != nil {
		t.Fatal(err)
	}
	if b, e := os.ReadFile(filepath.Join(out, "文件.jpg")); e != nil || string(b) != "zip" {
		t.Fatalf("明文输出 %q %v", b, e)
	}
}

func TestBatchPasswordZipUsesOneProcess(t *testing.T) {
	src := makeEncryptedZipFixture(t, []string{"dir/a.jpg", "中文.mp4", "a[2].jpg"}, false, false)
	root := t.TempDir()
	realUnzip, err := exec.LookPath("unzip")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REAL_UNZIP", realUnzip)
	if err := os.WriteFile(filepath.Join(root, "unzip"), []byte("#!/bin/sh\necho call >> \"$CALLS\"\nexec \"$REAL_UNZIP\" \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	calls := filepath.Join(root, "calls")
	t.Setenv("PATH", root)
	t.Setenv("CALLS", calls)
	out := filepath.Join(root, "out")
	if _, err := (&ArchiveImportService{}).extractArchive(context.Background(), "zip", src, out, "test-password", "auto"); err != nil {
		t.Fatal(err)
	}
	for i, n := range []string{"dir/a.jpg", "中文.mp4", "a[2].jpg"} {
		if b, e := os.ReadFile(filepath.Join(out, n)); e != nil || string(b) != fmt.Sprintf("entry-%d", i) {
			t.Fatalf("批量输出 %q %v", b, e)
		}
	}
	if b, e := os.ReadFile(calls); e != nil || strings.Count(string(b), "call") != 1 {
		t.Fatalf("unzip 调用 %q %v", b, e)
	}
}

func TestArchiveZipPlanBudgetIncludesNestedAndImplicitDirectories(t *testing.T) {
	dir := t.TempDir()
	entry := archiveZipExtractEntry{file: &zip.File{FileHeader: zip.FileHeader{UncompressedSize64: 2}}, targetPath: filepath.Join(dir, "子目录", "图片.jpg")}
	check := func(u archiveUsage, wantError bool) {
		t.Helper()
		total, err := planZipUsage(context.Background(), []archiveZipExtractEntry{entry}, dir, u)
		if (err != nil) != wantError {
			t.Fatalf("预算 %+v 实际 %+v 错误 %v", u, total, err)
		}
		if !wantError && (total.bytes != u.bytes+2 || total.entries != u.entries+2) {
			t.Fatalf("计量错误 %+v", total)
		}
	}
	check(archiveUsage{archiveMaxBytes - 2, archiveMaxEntries - 2}, false)
	check(archiveUsage{archiveMaxBytes - 1, 0}, true)
	check(archiveUsage{0, archiveMaxEntries - 1}, true)
	entry.file.UncompressedSize64 = ^uint64(0)
	check(archiveUsage{}, true)
}

func TestArchiveZipProgressCanCancelDuringCopy(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	root := t.TempDir()
	src, out := filepath.Join(root, "input.zip"), filepath.Join(root, "out")
	if err := writeTestZipArchive(src, []testZipArchiveEntry{{Name: "目录/视频.mp4", Body: strings.Repeat("x", 512*1024)}}); err != nil {
		t.Fatal(err)
	}
	var partial bool
	ctx = withArchiveProgress(ctx, func(done, total, entries, count int64) {
		if count != 2 || total != 512*1024 {
			t.Fatalf("预检总数有误 %d/%d", total, count)
		}
		if done > 0 && done < total {
			partial = true
			cancel()
		}
	})
	_, err := (&ArchiveImportService{}).extractArchive(ctx, "zip", src, out, "", "auto")
	if !partial || !errors.Is(err, context.Canceled) {
		t.Fatalf("未在复制中取消 %v %v", partial, err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("取消遗留半成品 %v", err)
	}
}

func TestArchiveWrongBatchPasswordCleanup(t *testing.T) {
	src := makeEncryptedZipFixture(t, []string{"first.jpg", "next.jpg"}, false, false)
	out := filepath.Join(t.TempDir(), "out")
	_, err := (&ArchiveImportService{}).extractArchive(context.Background(), "zip", src, out, "wrong password", "auto")
	if !errors.Is(err, ErrArchivePasswordRequired) {
		t.Fatalf("批量密码错误分类 %v", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("遗留半成品 %v", err)
	}
}

func TestArchiveExternalOutputBudget(t *testing.T) {
	var d archiveDiagnostic
	body := strings.Repeat("X", 1<<20)
	if n, err := d.Write([]byte(body)); n != len(body) || err != nil || len(d.String()) != 64*1024 {
		t.Fatal("未限制诊断内容或中断外部命令输出")
	}
	dir := t.TempDir()
	state := &archiveExtractState{usage: archiveUsage{entries: archiveMaxEntries}}
	err := state.external(context.Background(), dir, func(ctx context.Context) error {
		return os.WriteFile(filepath.Join(dir, "text"), []byte("ok"), 0600)
	})
	if err == nil || !strings.Contains(err.Error(), "条目") {
		t.Fatalf("未拒绝过多条目 %v", err)
	}
}

func TestArchiveNestedAttemptLimitIncludesFailed(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"1.zip", "2.zip"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("PK\x03\x04broken"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	state := &archiveExtractState{nestedAttempts: archiveNestedExtractMaxArchives - 1}
	(&ArchiveImportService{}).extractNestedArchives(context.Background(), dir, "", "auto", 1, state)
	if state.nestedAttempts != archiveNestedExtractMaxArchives || state.nestedArchives != 0 {
		t.Fatalf("失败未计入嵌套尝试次数 %+v", state)
	}
}

func extractZipArchive(archivePath, extractedDir, requestedMode string) (string, error) {
	return (&ArchiveImportService{}).extractZip(context.Background(), archivePath, extractedDir, "", requestedMode, &archiveExtractState{})
}

func TestArchiveZipBatchLayoutMismatchFallsBack(t *testing.T) {
	src := makeEncryptedZipFixture(t, []string{"1.mp4", "2.jpg"}, false, false)
	root := t.TempDir()
	// 模拟外部工具的批量输出顺序与归档清单不一致。长度相同，CRC 可发现错位。
	script := `#!/bin/sh
case "$6" in
    "") printf entry-1entry-0 ;;
    1.mp4) printf entry-0 ;;
    2.jpg) printf entry-1 ;;
    *) exit 11 ;;
esac
`
	if err := os.WriteFile(filepath.Join(root, "unzip"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root)
	out := filepath.Join(root, "out")
	if _, err := (&ArchiveImportService{}).extractArchive(context.Background(), "zip", src, out, "test-password", "auto"); err != nil {
		t.Fatal(err)
	}
	for i, n := range []string{"1.mp4", "2.jpg"} {
		if got, e := os.ReadFile(filepath.Join(out, n)); e != nil || string(got) != fmt.Sprintf("entry-%d", i) {
			t.Fatalf("回退文件 %q %v", got, e)
		}
	}
}

func TestArchiveZipProgressIncludesNested(t *testing.T) {
	root := t.TempDir()
	inner := filepath.Join(root, "inner.zip")
	if err := writeTestZipArchive(inner, []testZipArchiveEntry{{Name: "file.jpg", Body: "1234"}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(inner)
	if err != nil {
		t.Fatal(err)
	}
	outer := filepath.Join(root, "outer.zip")
	if err := writeTestZipArchive(outer, []testZipArchiveEntry{{Name: "inner.zip", Body: string(data)}}); err != nil {
		t.Fatal(err)
	}
	var done, total archiveUsage
	ctx := withArchiveProgress(context.Background(), func(b, bt, n, nt int64) { done = archiveUsage{b, n}; total = archiveUsage{bt, nt} })
	if _, err := (&ArchiveImportService{}).extractArchive(ctx, "zip", outer, filepath.Join(root, "out"), "", "auto"); err != nil {
		t.Fatal(err)
	}
	if done != total || total.entries != 3 || total.bytes != int64(len(data)+4) {
		t.Fatalf("嵌套进度 %+v %+v", done, total)
	}
}
