package services

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseDramaEpisodeNo(t *testing.T) {
	t.Parallel()

	cases := map[string]int{
		"01.mp4":      1,
		"第12集.mp4":    12,
		"EP03.mkv":    3,
		"S01E07.mp4":  7,
		"夜色正浓 08.mp4": 8,
		"第 5 话.mp4":   5,
		"trailer.mp4": 0,
		"1080p.mp4":   0,
		"12345.mp4":   0,
		"":            0,
	}
	for name, want := range cases {
		if got := ParseDramaEpisodeNo(name); got != want {
			t.Fatalf("ParseDramaEpisodeNo(%q) = %d, want %d", name, got, want)
		}
	}
}

func TestCollectDramaImportFilesFiltersNonVideo(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write := func(name string, size int) {
		path := root + "/" + name
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("01.mp4", 10)
	write("sub/02.mkv", 10)
	write("03.jpg", 10)
	write("__MACOSX/04.mp4", 10)
	write("._05.mp4", 10)
	write("empty.mp4", 0)

	files, err := collectDramaImportFiles(root)
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("files = %v, want 2 videos", files)
	}
}
