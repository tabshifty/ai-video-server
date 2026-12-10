package services

import (
	"archive/zip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPasswordZipExtractsExactEntry(t *testing.T) {
	for _, tt := range []struct {
		name, filename, other string
		windows, gbk          bool
	}{
		{name: "Windows中文名称", filename: "第一组/测试视频.jpg", other: "第一组/其他.jpg", windows: true, gbk: true},
		{name: "方括号按字面匹配", filename: "第一组/测试[01].jpg", other: "第一组/测试0.jpg"},
		{name: "星号不串联其他条目", filename: "第一组/测试*.jpg", other: "第一组/测试2.jpg"},
		{name: "问号不串联其他条目", filename: "第一组/测试?.jpg", other: "第一组/测试2.jpg"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			archive := makeEncryptedZipFixture(t, []string{tt.filename, tt.other}, tt.windows, tt.gbk)
			out := filepath.Join(t.TempDir(), "out")
			mode, err := (&ArchiveImportService{}).extractArchive(context.Background(), "zip", archive, out, "test-password", archiveEncodingAuto)
			if err != nil {
				t.Fatalf("extractArchive() = %v", err)
			}
			wantMode := archiveEncodingUTF8
			if tt.gbk {
				wantMode = archiveEncodingGBK
			}
			if mode != wantMode {
				t.Fatalf("mode = %q, want %q", mode, wantMode)
			}
			for i, name := range []string{tt.filename, tt.other} {
				data, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
				if err != nil || string(data) != fmt.Sprintf("entry-%d", i) {
					t.Fatalf("entry %q = %q, %v", name, data, err)
				}
			}
			assertNoZipTemporaryFiles(t, out)
		})
	}
}

func TestPasswordZipWrongPasswordCleansOutput(t *testing.T) {
	archive := makeEncryptedZipFixture(t, []string{"第一组/测试视频.jpg"}, true, true)
	out := filepath.Join(t.TempDir(), "out")
	_, err := (&ArchiveImportService{}).extractArchive(context.Background(), "zip", archive, out, "wrong-password", archiveEncodingAuto)
	if !errors.Is(err, ErrArchivePasswordRequired) {
		t.Fatalf("extractArchive() = %v, want password error", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("failed extraction left output: %v", err)
	}
	assertNoZipTemporaryFiles(t, filepath.Dir(out))
}

func TestPasswordZipCRCFailureCleansFallback(t *testing.T) {
	archive := makeEncryptedZipFixture(t, []string{"第一组/测试视频.jpg"}, true, true)
	reader, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	offset, err := reader.File[0].DataOffset()
	size := reader.File[0].CompressedSize64
	reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	data[offset+int64(size)-1] ^= 1
	if err := os.WriteFile(archive, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	_, err = (&ArchiveImportService{}).extractArchive(context.Background(), "zip", archive, out, "test-password", archiveEncodingAuto)
	if err == nil || isArchivePasswordRelatedError(err) || !strings.Contains(strings.ToLower(err.Error()), "crc") {
		t.Fatalf("extractArchive() = %v, want CRC error", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("failed extraction left output: %v", err)
	}
	assertNoZipTemporaryFiles(t, filepath.Dir(out))
}

func TestPasswordZipCancellationDoesNotFallback(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "unzip"), []byte("#!/bin/sh\nexec /bin/sleep 30\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root)
	archive, out := filepath.Join(root, "input.zip"), filepath.Join(root, "out")
	if err := writeTestZipArchive(archive, []testZipArchiveEntry{{Name: "photo.jpg", Body: "body"}}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := (&ArchiveImportService{}).extractArchive(ctx, "zip", archive, out, "test-password", archiveEncodingAuto)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("extractArchive() = %v, want DeadlineExceeded", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("cancelled extraction left output: %v", err)
	}
	assertNoZipTemporaryFiles(t, root)
}

func makeEncryptedZipFixture(t *testing.T, names []string, windows, gbk bool) string {
	t.Helper()
	zipExe, err := exec.LookPath("zip")
	if err != nil {
		t.Skip("真实密码 ZIP 回归需要 zip")
	}
	if _, err := exec.LookPath("unzip"); err != nil {
		t.Skip("真实密码 ZIP 回归需要 unzip")
	}
	root := t.TempDir()
	args := []string{"-q", "-P", "test-password", "source.zip"}
	for i := range names {
		name := fmt.Sprintf("source-%d.txt", i)
		if err := os.WriteFile(filepath.Join(root, name), []byte(fmt.Sprintf("entry-%d", i)), 0o600); err != nil {
			t.Fatal(err)
		}
		args = append(args, name)
	}
	cmd := exec.Command(zipExe, args...)
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("zip fixture: %v: %s", err, output)
	}
	source, err := zip.OpenReader(filepath.Join(root, "source.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	path := filepath.Join(root, "fixture.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	writer := zip.NewWriter(file)
	for i, entry := range source.File {
		header := entry.FileHeader
		header.Name, header.Extra = names[i], nil
		header.Flags |= 0x800
		if gbk {
			header.Name = mustEncodeGBKString(t, names[i])
			header.Flags &^= 0x800
			// 模拟 Windows 工具同时保存原始 GBK 名称与 Unicode 路径扩展。
			payload := append([]byte{1, 0, 0, 0, 0}, []byte(names[i])...)
			binary.LittleEndian.PutUint32(payload[1:5], crc32.ChecksumIEEE([]byte(header.Name)))
			header.Extra = make([]byte, 4)
			binary.LittleEndian.PutUint16(header.Extra[:2], 0x7075)
			binary.LittleEndian.PutUint16(header.Extra[2:4], uint16(len(payload)))
			header.Extra = append(header.Extra, payload...)
		}
		if windows {
			header.CreatorVersion &= 0xff
		}
		raw, err := entry.OpenRaw()
		if err != nil {
			t.Fatal(err)
		}
		dest, err := writer.CreateRaw(&header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(dest, raw); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertNoZipTemporaryFiles(t *testing.T, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Name(), ".archive-zip-entry-") {
			t.Errorf("temporary ZIP left behind: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
