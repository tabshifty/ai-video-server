package services

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"

	"video-server/internal/models"
)

func TestArchiveImportShouldProcessInBatch(t *testing.T) {
	tests := []struct {
		name string
		file models.ArchiveImportFileListItem
		want bool
	}{
		{
			name: "pending video",
			file: models.ArchiveImportFileListItem{EntryType: "file", MediaKind: "video", Status: "pending"},
			want: true,
		},
		{
			name: "failed image retry",
			file: models.ArchiveImportFileListItem{EntryType: "file", MediaKind: "image", Status: "failed"},
			want: true,
		},
		{
			name: "processing video retry",
			file: models.ArchiveImportFileListItem{EntryType: "file", MediaKind: "video", Status: "processing"},
			want: true,
		},
		{
			name: "ready video",
			file: models.ArchiveImportFileListItem{EntryType: "file", MediaKind: "video", Status: "ready"},
			want: false,
		},
		{
			name: "existing image",
			file: models.ArchiveImportFileListItem{EntryType: "file", MediaKind: "image", Status: "existing"},
			want: false,
		},
		{
			name: "existing video",
			file: models.ArchiveImportFileListItem{EntryType: "file", MediaKind: "video", Status: "existing"},
			want: true,
		},
		{
			name: "skipped archive",
			file: models.ArchiveImportFileListItem{EntryType: "file", MediaKind: "archive", Status: "skipped"},
			want: false,
		},
		{
			name: "directory",
			file: models.ArchiveImportFileListItem{EntryType: "directory", MediaKind: "directory", Status: "skipped"},
			want: false,
		},
		{
			name: "other pending file",
			file: models.ArchiveImportFileListItem{EntryType: "file", MediaKind: "other", Status: "pending"},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldProcessArchiveFileInBatch(tt.file); got != tt.want {
				t.Fatalf("shouldProcessArchiveFileInBatch() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateArchiveBatchDeletionRejectsProcessing(t *testing.T) {
	t.Parallel()

	err := validateArchiveBatchDeletion(models.ArchiveImportBatch{Status: "processing"})
	if err != ErrArchiveBatchBusy {
		t.Fatalf("validateArchiveBatchDeletion() error = %v, want %v", err, ErrArchiveBatchBusy)
	}
}

func TestArchiveBatchCleanupPaths(t *testing.T) {
	t.Parallel()

	batch := models.ArchiveImportBatch{
		OriginalPath: filepath.Join("/tmp", "archive-imports", "batch-1", "original", "demo.zip"),
		ExtractedDir: filepath.Join("/tmp", "archive-imports", "batch-1", "extracted"),
	}
	got := archiveBatchCleanupPaths(batch)
	if len(got) != 2 {
		t.Fatalf("archiveBatchCleanupPaths() len = %d, want 2", len(got))
	}
	if got[0] != filepath.Join("/tmp", "archive-imports", "batch-1", "original") {
		t.Fatalf("archiveBatchCleanupPaths()[0] = %q", got[0])
	}
	if got[1] != filepath.Join("/tmp", "archive-imports", "batch-1", "extracted") {
		t.Fatalf("archiveBatchCleanupPaths()[1] = %q", got[1])
	}
}

func TestArchiveBatchCleanupPathsDedupes(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	originalDir := filepath.Join(root, "original")
	if err := os.MkdirAll(originalDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	batch := models.ArchiveImportBatch{
		OriginalPath: filepath.Join(originalDir, "demo.zip"),
		ExtractedDir: originalDir,
	}
	got := archiveBatchCleanupPaths(batch)
	if len(got) != 1 {
		t.Fatalf("archiveBatchCleanupPaths() len = %d, want 1", len(got))
	}
	if got[0] != originalDir {
		t.Fatalf("archiveBatchCleanupPaths()[0] = %q, want %q", got[0], originalDir)
	}
}

func TestArchiveVideoSourceFilenameUsesStableNameAndExt(t *testing.T) {
	t.Parallel()

	file := models.ArchiveImportFileListItem{
		ID:           uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		RelativePath: "Season 1/Show.S01E02.mkv",
		FilePath:     "/tmp/archive-video.mov",
	}

	if got := archiveVideoSourceFilename(file); got != "source-original.mkv" {
		t.Fatalf("archiveVideoSourceFilename() = %q", got)
	}
}

func TestCopyArchiveVideoSourceFileUsesStablePathOutsideWorkDir(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	workPath := filepath.Join(root, "archive-imports", "batch-1", "work", "clip.mp4")
	if err := os.MkdirAll(filepath.Dir(workPath), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	const body = "demo-video"
	if err := os.WriteFile(workPath, []byte(body), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	svc := &ArchiveImportService{storageRoot: root}
	file := models.ArchiveImportFileListItem{
		ID:           uuid.MustParse("33333333-3333-3333-3333-333333333333"),
		BatchID:      uuid.MustParse("44444444-4444-4444-4444-444444444444"),
		RelativePath: "nested/demo clip.mp4",
		FilePath:     workPath,
	}

	src, err := os.Open(workPath)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.copyArchiveVideoSourceFile(context.Background(), file.ID, file, src, info)
	if err != nil {
		t.Fatalf("copyArchiveVideoSourceFile() error = %v", err)
	}

	want := filepath.Join(root, "videos", file.ID.String(), "source-original.mp4")
	if got != want {
		t.Fatalf("copyArchiveVideoSourceFile() path = %q, want %q", got, want)
	}
	data, err := os.ReadFile(got)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(data) != body {
		t.Fatalf("copied file body = %q, want %q", string(data), body)
	}
	if _, err := os.Stat(workPath); err != nil {
		t.Fatalf("work file should remain for caller cleanup, stat error = %v", err)
	}
}

func TestArchiveFileTitleForScannedFileUsesBatchTitleOnlyForVideos(t *testing.T) {
	t.Parallel()

	batch := models.ArchiveImportBatch{
		Title:              "压缩包标题",
		DefaultTitlePrefix: "视频默认标题",
	}

	if got := archiveFileTitleForScannedFile("video", "第一组/clip-01.mp4", batch); got != "视频默认标题" {
		t.Fatalf("video title = %q, want batch title", got)
	}
	if got := archiveFileTitleForScannedFile("image", "第一组/cover image.jpg", batch); got != "cover image" {
		t.Fatalf("image title = %q, want filename-derived title", got)
	}
}

func TestArchiveFileTitleForScannedFileFallsBackToBatchTitleAndFilename(t *testing.T) {
	t.Parallel()

	if got := archiveFileTitleForScannedFile(
		"video",
		"clips/fallback-name.mp4",
		models.ArchiveImportBatch{Title: "批次标题"},
	); got != "批次标题" {
		t.Fatalf("video title with batch title = %q, want batch title", got)
	}
	if got := archiveFileTitleForScannedFile("video", "clips/fallback-name.mp4", models.ArchiveImportBatch{}); got != "fallback-name" {
		t.Fatalf("video title without batch title = %q, want filename-derived fallback", got)
	}
}

func TestScanArchiveEntriesAssignsShortVideoTypeToDirectories(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "nested", "sub"), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "nested", "sub", "note.txt"), []byte("demo"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	items, err := scanArchiveEntries(root, models.ArchiveImportBatch{Title: "批次标题"})
	if err != nil {
		t.Fatalf("scanArchiveEntries() error = %v", err)
	}

	var dirItem *archiveImportFileMeta
	for i := range items {
		if items[i].EntryType == "directory" && items[i].RelativePath == "nested/sub" {
			dirItem = &items[i]
			break
		}
	}
	if dirItem == nil {
		t.Fatal("expected to find directory entry nested/sub")
	}
	if dirItem.VideoType != "short" {
		t.Fatalf("directory video_type = %q, want %q", dirItem.VideoType, "short")
	}
}

func TestArchiveImportVideoTypeOrDefault(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "blank", in: "", want: "short"},
		{name: "spaces", in: "   ", want: "short"},
		{name: "normalizes case", in: " MOVIE ", want: "movie"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := archiveImportVideoTypeOrDefault(tt.in); got != tt.want {
				t.Fatalf("archiveImportVideoTypeOrDefault(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestArchiveFileTitleForProcessingBlankVideoUsesBatchTitle(t *testing.T) {
	t.Parallel()

	batch := models.ArchiveImportBatch{DefaultTitlePrefix: "视频默认标题"}
	file := models.ArchiveImportFileListItem{
		MediaKind:    "video",
		RelativePath: "第二组/demo.mp4",
		Title:        "",
	}
	if got := archiveFileTitleForProcessing(file, batch); got != "视频默认标题" {
		t.Fatalf("processing title = %q, want batch title", got)
	}

	file.Title = "单文件标题"
	if got := archiveFileTitleForProcessing(file, batch); got != "单文件标题" {
		t.Fatalf("processing explicit title = %q, want explicit title", got)
	}
}

func TestProcessFileReloadsMetadataAfterMarkingProcessing(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile("archive_import.go")
	if err != nil {
		t.Fatalf("ReadFile(archive_import.go) error = %v", err)
	}
	source := string(raw)
	const signature = "func (s *ArchiveImportService) processArchiveFile"
	start := strings.Index(source, signature)
	if start < 0 {
		t.Fatalf("%s not found", signature)
	}
	body := source[start+len(signature):]
	if end := strings.Index(body, "\nfunc "); end >= 0 {
		body = body[:end]
	}

	markIndex := strings.Index(body, "s.markArchiveFileProcessing(ctx, fileID)")
	titleIndex := strings.Index(body, "archiveFileTitleForProcessing(file, batch)")
	if markIndex < 0 || titleIndex < 0 || markIndex >= titleIndex {
		t.Fatalf("unexpected ProcessFile call order: mark=%d title=%d", markIndex, titleIndex)
	}
	reloadOffset := strings.Index(body[markIndex:], "s.getArchiveFile(ctx, fileID)")
	if reloadOffset < 0 {
		t.Fatal("ProcessFile does not reload file metadata after marking processing")
	}
	reloadIndex := markIndex + reloadOffset
	if reloadIndex >= titleIndex {
		t.Fatalf("metadata reload occurs after metadata consumption: reload=%d title=%d", reloadIndex, titleIndex)
	}
}

func TestArchiveFileTitleForUpdateBlankVideoUsesBatchTitle(t *testing.T) {
	t.Parallel()

	video := models.ArchiveImportFileListItem{
		MediaKind:    "video",
		RelativePath: "第三组/demo.mp4",
		Title:        "旧单文件标题",
	}
	if got := archiveFileTitleForUpdate("", video, "视频默认标题"); got != "视频默认标题" {
		t.Fatalf("blank video update title = %q, want batch title", got)
	}
	if got := archiveFileTitleForUpdate(" 新标题 ", video, "视频默认标题"); got != "新标题" {
		t.Fatalf("explicit video update title = %q, want trimmed input title", got)
	}

	image := models.ArchiveImportFileListItem{
		MediaKind:    "image",
		RelativePath: "第三组/cover.jpg",
		Title:        "图片原标题",
	}
	if got := archiveFileTitleForUpdate("", image, "视频默认标题"); got != "图片原标题" {
		t.Fatalf("blank image update title = %q, want existing image title", got)
	}
}

func TestNormalizeArchiveVideoImageCollectionIDs(t *testing.T) {
	t.Parallel()

	id := uuid.MustParse("55555555-5555-5555-8555-555555555555")
	got, err := normalizeArchiveVideoImageCollectionIDs([]uuid.UUID{id, id})
	if err != nil {
		t.Fatalf("normalizeArchiveVideoImageCollectionIDs() error = %v", err)
	}
	if len(got) != 1 || got[0] != id {
		t.Fatalf("normalizeArchiveVideoImageCollectionIDs() = %#v, want single %s", got, id)
	}

	empty, err := normalizeArchiveVideoImageCollectionIDs(nil)
	if err != nil {
		t.Fatalf("normalizeArchiveVideoImageCollectionIDs(nil) error = %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("normalizeArchiveVideoImageCollectionIDs(nil) = %#v, want empty", empty)
	}
}

func TestNormalizeArchiveVideoImageCollectionIDsAllowsMultiple(t *testing.T) {
	t.Parallel()

	got, err := normalizeArchiveVideoImageCollectionIDs([]uuid.UUID{
		uuid.MustParse("66666666-6666-4666-8666-666666666666"),
		uuid.MustParse("77777777-7777-4777-8777-777777777777"),
	})
	if err != nil || len(got) != 2 {
		t.Fatalf("normalizeArchiveVideoImageCollectionIDs() = %#v, error=%v; want two collections", got, err)
	}
}

func TestArchiveImageCollectionsForScannedFileOnlyAppliesToImages(t *testing.T) {
	t.Parallel()

	id := uuid.MustParse("88888888-8888-4888-8888-888888888888")
	if got := archiveImageCollectionsForScannedFile("video", []uuid.UUID{id}); len(got) != 0 {
		t.Fatalf("video default image collections = %#v, want empty", got)
	}
	got := archiveImageCollectionsForScannedFile("image", []uuid.UUID{id})
	if len(got) != 1 || got[0] != id {
		t.Fatalf("image default image collections = %#v, want %s", got, id)
	}
	got[0] = uuid.Nil
	next := archiveImageCollectionsForScannedFile("image", []uuid.UUID{id})
	if next[0] != id {
		t.Fatal("archiveImageCollectionsForScannedFile should return a copy")
	}
}

func TestClassifyArchiveFileRecognizesTransportStreamsAndHEIC(t *testing.T) {
	t.Parallel()

	for _, path := range []string{"season/video.ts", "season/video.m2ts", "season/video.mpeg"} {
		kind, _, _, reason := classifyArchiveFile(path)
		if kind != "video" || reason != "" {
			t.Fatalf("classifyArchiveFile(%q) = kind=%q reason=%q, want video", path, kind, reason)
		}
	}
	for _, path := range []string{"season/cover.heic", "season/cover.heif"} {
		kind, mime, _, reason := classifyArchiveFile(path)
		if kind != "image" || reason != "" || !strings.HasPrefix(mime, "image/he") {
			t.Fatalf("classifyArchiveFile(%q) = kind=%q mime=%q reason=%q, want HEIC image", path, kind, mime, reason)
		}
	}
}

func TestClassifyArchiveFileReturnsStableImageMIMEByExtension(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"cover.jpg":  "image/jpeg",
		"cover.png":  "image/png",
		"cover.webp": "image/webp",
		"cover.heic": "image/heic",
		"cover.heif": "image/heif",
	}
	for path, wantMIME := range tests {
		kind, gotMIME, _, reason := classifyArchiveFile(path)
		if kind != "image" || gotMIME != wantMIME || reason != "" {
			t.Errorf("classifyArchiveFile(%q) = kind=%q mime=%q reason=%q, want image/%s", path, kind, gotMIME, reason, wantMIME)
		}
	}
}

func TestArchiveVideoImageCollectionsForProcessingIgnoresInheritedBatchDefault(t *testing.T) {
	t.Parallel()

	defaultID := uuid.MustParse("99999999-9999-4999-8999-999999999999")
	got, err := archiveVideoImageCollectionsForProcessing(
		models.ArchiveImportFileListItem{MediaKind: "video", ImageCollectionIDs: []uuid.UUID{defaultID}},
		models.ArchiveImportBatch{DefaultImageCollectionIDs: []uuid.UUID{defaultID}},
	)
	if err != nil {
		t.Fatalf("archiveVideoImageCollectionsForProcessing() error = %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("inherited default image collections = %#v, want empty", got)
	}
}

func TestArchiveVideoImageCollectionsForProcessingKeepsExplicitVideoLink(t *testing.T) {
	t.Parallel()

	defaultID := uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	explicitID := uuid.MustParse("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
	got, err := archiveVideoImageCollectionsForProcessing(
		models.ArchiveImportFileListItem{MediaKind: "video", ImageCollectionIDs: []uuid.UUID{explicitID}},
		models.ArchiveImportBatch{DefaultImageCollectionIDs: []uuid.UUID{defaultID}},
	)
	if err != nil {
		t.Fatalf("archiveVideoImageCollectionsForProcessing() error = %v", err)
	}
	if len(got) != 1 || got[0] != explicitID {
		t.Fatalf("explicit video image collection = %#v, want %s", got, explicitID)
	}
}

func TestSanitizeArchiveTextReplacesInvalidUTF8(t *testing.T) {
	t.Parallel()

	input := "解压失败: " + string([]byte{0xc9, 0xcf}) + " 文件"
	got := sanitizeArchiveText(input)
	if !utf8.ValidString(got) {
		t.Fatalf("sanitizeArchiveText() should return valid UTF-8, got %q", got)
	}
	if !strings.Contains(got, "解压失败:") || !strings.Contains(got, "文件") {
		t.Fatalf("sanitizeArchiveText() should preserve valid text, got %q", got)
	}
	if strings.Contains(got, string([]byte{0xc9, 0xcf})) {
		t.Fatalf("sanitizeArchiveText() should remove raw invalid bytes, got %q", got)
	}
}

func TestSanitizeArchiveErrorReplacesInvalidUTF8(t *testing.T) {
	t.Parallel()

	got := sanitizeArchiveError(errors.New("外部命令报错: " + string([]byte{0xc9, 0xcf})))
	if !utf8.ValidString(got) {
		t.Fatalf("sanitizeArchiveError() should return valid UTF-8, got %q", got)
	}
	if !strings.Contains(got, "外部命令报错:") {
		t.Fatalf("sanitizeArchiveError() should preserve valid text, got %q", got)
	}
}

func TestDecodeArchiveZipEntryNameAutoPrefersUTF8(t *testing.T) {
	t.Parallel()

	const rawName = "第一组/测试视频.mp4"
	got, mode, err := decodeArchiveZipEntryName(rawName, archiveEncodingAuto)
	if err != nil {
		t.Fatalf("decodeArchiveZipEntryName() error = %v", err)
	}
	if got != rawName {
		t.Fatalf("decodeArchiveZipEntryName() name = %q, want %q", got, rawName)
	}
	if mode != archiveEncodingUTF8 {
		t.Fatalf("decodeArchiveZipEntryName() mode = %q, want %q", mode, archiveEncodingUTF8)
	}
}

func TestDecodeArchiveZipEntryNameAutoFallsBackToGBK(t *testing.T) {
	t.Parallel()

	const want = "第一组/测试视频.mp4"
	rawName := mustEncodeGBKString(t, want)

	got, mode, err := decodeArchiveZipEntryName(rawName, archiveEncodingAuto)
	if err != nil {
		t.Fatalf("decodeArchiveZipEntryName() error = %v", err)
	}
	if got != want {
		t.Fatalf("decodeArchiveZipEntryName() name = %q, want %q", got, want)
	}
	if mode != archiveEncodingGBK {
		t.Fatalf("decodeArchiveZipEntryName() mode = %q, want %q", mode, archiveEncodingGBK)
	}
}

func TestDecodeArchiveZipEntryNameExplicitUTF8RejectsGBKBytes(t *testing.T) {
	t.Parallel()

	rawName := mustEncodeGBKString(t, "第一组/测试视频.mp4")
	if _, _, err := decodeArchiveZipEntryName(rawName, archiveEncodingUTF8); !errors.Is(err, ErrArchiveEncodingRequired) {
		t.Fatalf("decodeArchiveZipEntryName() error = %v, want %v", err, ErrArchiveEncodingRequired)
	}
}

func TestArchiveBatchFailureStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		batch         models.ArchiveImportBatch
		requestedMode string
		err           error
		want          string
	}{
		{
			name:          "password errors prefer needs password",
			requestedMode: archiveEncodingAuto,
			err:           ErrArchivePasswordRequired,
			want:          "needs_password",
		},
		{
			name:          "auto decode failure asks for encoding",
			requestedMode: archiveEncodingAuto,
			err:           ErrArchiveEncodingRequired,
			want:          "needs_encoding",
		},
		{
			name:          "first explicit decode failure still retryable",
			batch:         models.ArchiveImportBatch{EncodingRequestedMode: archiveEncodingAuto},
			requestedMode: archiveEncodingUTF8,
			err:           ErrArchiveEncodingRequired,
			want:          "needs_encoding",
		},
		{
			name:          "second distinct explicit decode failure is final",
			batch:         models.ArchiveImportBatch{EncodingRequestedMode: archiveEncodingUTF8},
			requestedMode: archiveEncodingGBK,
			err:           ErrArchiveEncodingRequired,
			want:          "failed",
		},
		{
			name:          "non encoding failures fail directly",
			requestedMode: archiveEncodingAuto,
			err:           errors.New("boom"),
			want:          "failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := archiveBatchFailureStatus(tt.batch, tt.requestedMode, tt.err); got != tt.want {
				t.Fatalf("archiveBatchFailureStatus() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIsArchivePasswordRelatedErrorRequiresExplicitDiagnostic(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		msg  string
		want bool
	}{
		{name: "wrong password", msg: "ERROR: Wrong password : video.mp4", want: true},
		{name: "password required", msg: "passphrase required for archive", want: true},
		{name: "encrypted file unsupported", msg: "zip: encrypted file not supported", want: false},
		{name: "headers error", msg: "ERROR: Headers Error", want: false},
		{name: "encrypted diagnostic without password signal", msg: "encrypted metadata header is corrupt", want: false},
		{name: "crc error", msg: "CRC Failed", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isArchivePasswordRelatedError(errors.New(tt.msg)); got != tt.want {
				t.Fatalf("isArchivePasswordRelatedError(%q) = %v, want %v", tt.msg, got, tt.want)
			}
		})
	}
}

func TestArchiveCommandErrorPreservesPasswordDiagnostic(t *testing.T) {
	t.Parallel()

	err := archiveCommandError("extract archive with 7zz", errors.New("exit status 2"), "ERROR: Data Error in encrypted file. Wrong password?")
	if !errors.Is(err, ErrArchivePasswordRequired) {
		t.Fatalf("archiveCommandError() error = %v, want ErrArchivePasswordRequired", err)
	}
	if !strings.Contains(err.Error(), "Data Error in encrypted file") {
		t.Fatalf("archiveCommandError() error = %v, want original diagnostic", err)
	}
}

func TestArchiveCommandErrorPreservesNonPasswordDiagnostic(t *testing.T) {
	t.Parallel()

	err := archiveCommandError("extract archive with 7zz", errors.New("exit status 2"), "ERROR: Headers Error")
	if errors.Is(err, ErrArchivePasswordRequired) {
		t.Fatalf("archiveCommandError() error = %v, must not require password", err)
	}
	if !strings.Contains(err.Error(), "Headers Error") {
		t.Fatalf("archiveCommandError() error = %v, want original diagnostic", err)
	}
}

func TestArchiveCommandErrorClassifiesUnsupportedMethodWithoutPasswordHint(t *testing.T) {
	t.Parallel()

	output := strings.Join([]string{
		"ERROR: Unsupported Method : 1/www.98T.la@001.mp4",
		"ERROR: Unsupported Method : 1/www.98T.la@002.mp4",
		"Sub items Errors: 49 Archives with Errors: 1",
	}, "\n")
	err := archiveCommandError("extract archive with /opt/homebrew/bin/7zz", errors.New("exit status 2"), output)
	if !errors.Is(err, ErrArchiveUnsupportedMethod) {
		t.Fatalf("archiveCommandError() error = %v, want ErrArchiveUnsupportedMethod", err)
	}
	if errors.Is(err, ErrArchivePasswordRequired) {
		t.Fatalf("archiveCommandError() error = %v, must not require password", err)
	}
	if !strings.Contains(err.Error(), "压缩算法") {
		t.Fatalf("archiveCommandError() error = %v, want Chinese compression-method cause", err)
	}
	if !strings.Contains(err.Error(), "unar") {
		t.Fatalf("archiveCommandError() error = %v, want unar fallback hint", err)
	}
	if strings.Contains(err.Error(), "Unsupported Method : 1/www.98T.la@002.mp4") {
		t.Fatalf("archiveCommandError() error = %v, must not dump every failing entry", err)
	}
	if strings.Contains(err.Error(), "Copyright (c) 1999-2026 Igor Pavlov") {
		t.Fatalf("archiveCommandError() error = %v, must not include 7zz banner", err)
	}
	if !strings.Contains(err.Error(), "ERROR: Unsupported Method") {
		t.Fatalf("archiveCommandError() error = %v, want condensed unsupported-method marker", err)
	}
}

func TestArchiveCommandErrorKeepsUnsupportedMethodUnrelatedToPasswordMarkers(t *testing.T) {
	t.Parallel()

	err := archiveCommandError("extract archive with 7zz", errors.New("exit status 2"), "ERROR: Unsupported Method : 1/a.mp4\nCan not open encrypted archive. Wrong password?")
	if errors.Is(err, ErrArchivePasswordRequired) {
		t.Fatalf("archiveCommandError() error = %v, unsupported method must not be reported as password issue", err)
	}
	if !errors.Is(err, ErrArchiveUnsupportedMethod) {
		t.Fatalf("archiveCommandError() error = %v, want ErrArchiveUnsupportedMethod", err)
	}
}

func TestArchiveCommandErrorKeepsGenericErrorsUnchanged(t *testing.T) {
	t.Parallel()

	err := archiveCommandError("extract archive with 7zz", errors.New("exit status 2"), "ERROR: Headers Error\nCan not open the file as archive")
	if errors.Is(err, ErrArchiveUnsupportedMethod) {
		t.Fatalf("archiveCommandError() error = %v, must not be classified as unsupported method", err)
	}
	if !strings.Contains(err.Error(), "Headers Error") {
		t.Fatalf("archiveCommandError() error = %v, want original diagnostic", err)
	}
}

func TestExtractArchiveRetriesUnsupportedMethodWithUnar(t *testing.T) {
	root := t.TempDir()
	fakeBinDir := filepath.Join(root, "bin")
	extractedDir := filepath.Join(root, "out")
	archivePath := filepath.Join(root, "modern.rar")
	if err := os.MkdirAll(fakeBinDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(archivePath, []byte("not a real archive"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	sevenZipScript := `#!/bin/sh
set -eu
output_dir=""
for arg in "$@"; do
  case "$arg" in
    -o*) output_dir="${arg#-o}" ;;
  esac
done
mkdir -p "$output_dir"
printf 'ERROR: Unsupported Method : 1/movie.mp4\nERROR: Unsupported Method : 1/movie2.mp4\nSub items Errors: 2 Archives with Errors: 1\n' >&2
exit 2
`
	if err := os.WriteFile(filepath.Join(fakeBinDir, "7zz"), []byte(sevenZipScript), 0o755); err != nil {
		t.Fatalf("WriteFile(7zz) error = %v", err)
	}
	unarScript := `#!/bin/sh
set -eu
output_dir=""
while [ $# -gt 0 ]; do
  arg="$1"
  case "$arg" in
    -output-directory|-o) output_dir="$2"; shift ;;
  esac
  shift
done
mkdir -p "$output_dir"
printf 'unar-body' > "$output_dir/movie.mp4"
`
	if err := os.WriteFile(filepath.Join(fakeBinDir, "unar"), []byte(unarScript), 0o755); err != nil {
		t.Fatalf("WriteFile(unar) error = %v", err)
	}
	t.Setenv("PATH", fakeBinDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	if _, err := (&ArchiveImportService{}).extractArchive(context.Background(), "rar", archivePath, extractedDir, "", archiveEncodingAuto); err != nil {
		t.Fatalf("extractArchive() error = %v, want unar fallback success", err)
	}
	data, err := os.ReadFile(filepath.Join(extractedDir, "movie.mp4"))
	if err != nil {
		t.Fatalf("ReadFile(movie.mp4) error = %v", err)
	}
	if string(data) != "unar-body" {
		t.Fatalf("body = %q, want unar-body", string(data))
	}
}

func TestExtractArchiveSurfacesUnsupportedMethodWhenNoFallbackToolExists(t *testing.T) {
	root := t.TempDir()
	fakeBinDir := filepath.Join(root, "bin")
	extractedDir := filepath.Join(root, "out")
	archivePath := filepath.Join(root, "modern.rar")
	if err := os.MkdirAll(fakeBinDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(archivePath, []byte("not a real archive"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	sevenZipScript := `#!/bin/sh
printf 'ERROR: Unsupported Method : 1/movie.mp4\nSub items Errors: 1 Archives with Errors: 1\n' >&2
exit 2
`
	if err := os.WriteFile(filepath.Join(fakeBinDir, "7zz"), []byte(sevenZipScript), 0o755); err != nil {
		t.Fatalf("WriteFile(7zz) error = %v", err)
	}
	t.Setenv("PATH", fakeBinDir)

	_, err := (&ArchiveImportService{}).extractArchive(context.Background(), "rar", archivePath, extractedDir, "", archiveEncodingAuto)
	if !errors.Is(err, ErrArchiveUnsupportedMethod) {
		t.Fatalf("extractArchive() error = %v, want ErrArchiveUnsupportedMethod", err)
	}
	if !strings.Contains(err.Error(), "压缩算法") {
		t.Fatalf("extractArchive() error = %v, want Chinese compression-method cause", err)
	}
}

func TestExtractArchiveFallsBackToSevenZipForUnsupportedZipMethod(t *testing.T) {
	root := t.TempDir()
	fakeBinDir := filepath.Join(root, "bin")
	extractedDir := filepath.Join(root, "out")
	archivePath := filepath.Join(root, "modern.zip")
	if err := os.MkdirAll(fakeBinDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := writeTestZipArchive(archivePath, []testZipArchiveEntry{{Name: "video.mp4", Body: "fallback-body"}}); err != nil {
		t.Fatalf("writeTestZipArchive() error = %v", err)
	}
	data, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	data[8], data[9] = 99, 0
	centralOffset := bytes.Index(data, []byte{'P', 'K', 1, 2})
	if centralOffset < 0 {
		t.Fatal("central directory header not found")
	}
	data[centralOffset+10], data[centralOffset+11] = 99, 0
	if err := os.WriteFile(archivePath, data, 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	script := `#!/bin/sh
set -eu
output_dir=""
for arg in "$@"; do
  case "$arg" in
    -o*) output_dir="${arg#-o}" ;;
  esac
done
mkdir -p "$output_dir"
printf 'fallback-body' > "$output_dir/video.mp4"
`
	if err := os.WriteFile(filepath.Join(fakeBinDir, "7zz"), []byte(script), 0o755); err != nil {
		t.Fatalf("WriteFile(7zz) error = %v", err)
	}
	t.Setenv("PATH", fakeBinDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	mode, err := (&ArchiveImportService{}).extractArchive(context.Background(), "zip", archivePath, extractedDir, "", archiveEncodingAuto)
	if err != nil {
		t.Fatalf("extractArchive() error = %v", err)
	}
	if mode != archiveEncodingUTF8 {
		t.Fatalf("extractArchive() mode = %q, want %q", mode, archiveEncodingUTF8)
	}
	body, err := os.ReadFile(filepath.Join(extractedDir, "video.mp4"))
	if err != nil {
		t.Fatalf("ReadFile(video.mp4) error = %v", err)
	}
	if string(body) != "fallback-body" {
		t.Fatalf("fallback body = %q, want fallback-body", string(body))
	}
}

func TestExtractZipArchiveDetectsEncryptedEntryFromZipMetadata(t *testing.T) {
	t.Parallel()

	archivePath := filepath.Join(t.TempDir(), "encrypted.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	writer := zip.NewWriter(file)
	header := &zip.FileHeader{Name: "secret.txt", Method: zip.Store, Flags: 0x1}
	entry, err := writer.CreateHeader(header)
	if err != nil {
		t.Fatalf("CreateHeader() error = %v", err)
	}
	if _, err := entry.Write([]byte("encrypted")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("zip Close() error = %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("file Close() error = %v", err)
	}

	_, err = extractZipArchive(archivePath, filepath.Join(filepath.Dir(archivePath), "out"), archiveEncodingAuto)
	if !errors.Is(err, ErrArchivePasswordRequired) {
		t.Fatalf("extractZipArchive() error = %v, want ErrArchivePasswordRequired", err)
	}
}

func TestExtractZipArchiveDecodesGBKPaths(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	archivePath := filepath.Join(root, "gbk.zip")
	extractedDir := filepath.Join(root, "out")
	const decodedName = "第一组/测试视频.txt"
	if err := writeTestZipArchive(archivePath, []testZipArchiveEntry{
		{
			Name:    mustEncodeGBKString(t, decodedName),
			Body:    "demo-body",
			NonUTF8: true,
		},
	}); err != nil {
		t.Fatalf("writeTestZipArchive() error = %v", err)
	}

	mode, err := extractZipArchive(archivePath, extractedDir, archiveEncodingAuto)
	if err != nil {
		t.Fatalf("extractZipArchive() error = %v", err)
	}
	if mode != archiveEncodingGBK {
		t.Fatalf("extractZipArchive() mode = %q, want %q", mode, archiveEncodingGBK)
	}
	data, err := os.ReadFile(filepath.Join(extractedDir, "第一组", "测试视频.txt"))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(data) != "demo-body" {
		t.Fatalf("ReadFile() body = %q, want %q", string(data), "demo-body")
	}
}

func TestExtractArchivePrefersSevenZipForRarWithoutPassword(t *testing.T) {
	root := t.TempDir()
	fakeBinDir := filepath.Join(root, "bin")
	extractedDir := filepath.Join(root, "out")
	archivePath := filepath.Join(root, "sample.rar")
	if err := os.MkdirAll(fakeBinDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(archivePath, []byte("not a real archive"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	script := `#!/bin/sh
set -eu
case "$3" in
  -o*) output_dir="${3#-o}" ;;
  *) echo "missing output dir" >&2; exit 2 ;;
esac
mkdir -p "$output_dir"
printf 'sevenzip' > "$output_dir/marker.txt"
`
	if err := os.WriteFile(filepath.Join(fakeBinDir, "7zz"), []byte(script), 0o755); err != nil {
		t.Fatalf("WriteFile(7zz) error = %v", err)
	}
	t.Setenv("PATH", fakeBinDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	service := &ArchiveImportService{}
	if _, err := service.extractArchive(context.Background(), "rar", archivePath, extractedDir, "", archiveEncodingAuto); err != nil {
		t.Fatalf("extractArchive() error = %v", err)
	}
	data, err := os.ReadFile(filepath.Join(extractedDir, "marker.txt"))
	if err != nil {
		t.Fatalf("ReadFile(marker) error = %v", err)
	}
	if string(data) != "sevenzip" {
		t.Fatalf("marker = %q, want sevenzip", string(data))
	}
}

func TestExtractWithSevenZipIncludesStdoutInError(t *testing.T) {
	root := t.TempDir()
	fakeBinDir := filepath.Join(root, "bin")
	archivePath := filepath.Join(root, "sample.rar")
	outputDir := filepath.Join(root, "out")
	if err := os.MkdirAll(fakeBinDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(fakeBinDir, "7zz"), []byte("#!/bin/sh\nprintf 'ERRORS: Headers Error\\n'\nexit 2\n"), 0o755); err != nil {
		t.Fatalf("WriteFile(7zz) error = %v", err)
	}
	if err := os.WriteFile(archivePath, []byte("broken"), 0o644); err != nil {
		t.Fatalf("WriteFile(archive) error = %v", err)
	}
	t.Setenv("PATH", fakeBinDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	err := (&ArchiveImportService{}).extractWithSevenZip(context.Background(), archivePath, outputDir, "")
	if err == nil || !strings.Contains(err.Error(), "Headers Error") {
		t.Fatalf("extractWithSevenZip() error = %v, want stdout diagnostic", err)
	}
}

func TestExtractZipArchiveRejectsDecodedPathConflicts(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	archivePath := filepath.Join(root, "conflict.zip")
	extractedDir := filepath.Join(root, "out")
	const decodedName = "第一组/测试视频.txt"
	if err := writeTestZipArchive(archivePath, []testZipArchiveEntry{
		{
			Name: decodedName,
			Body: "utf8-body",
		},
		{
			Name:    mustEncodeGBKString(t, decodedName),
			Body:    "gbk-body",
			NonUTF8: true,
		},
	}); err != nil {
		t.Fatalf("writeTestZipArchive() error = %v", err)
	}

	_, err := extractZipArchive(archivePath, extractedDir, archiveEncodingAuto)
	if !errors.Is(err, ErrArchiveEntryNameConflict) {
		t.Fatalf("extractZipArchive() error = %v, want %v", err, ErrArchiveEntryNameConflict)
	}
}

func TestExtractZipArchiveWithPasswordUsesDecodedGBKPaths(t *testing.T) {
	root := t.TempDir()
	extractedDir := filepath.Join(root, "out")
	fakeBinDir := filepath.Join(root, "bin")
	logPath := filepath.Join(root, "unzip.log")
	const decodedName = "第一组/测试视频.txt"
	if err := os.MkdirAll(fakeBinDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	archivePath := makeEncryptedZipFixture(t, []string{decodedName}, true, true)
	if err := writeFakeUnzipScript(fakeBinDir, logPath, "entry-0"); err != nil {
		t.Fatalf("writeFakeUnzipScript() error = %v", err)
	}
	t.Setenv("PATH", fakeBinDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_UNZIP_LOG", logPath)

	svc := &ArchiveImportService{}
	mode, err := svc.extractArchive(context.Background(), "zip", archivePath, extractedDir, "secret", archiveEncodingAuto)
	if err != nil {
		t.Fatalf("extractArchive() error = %v", err)
	}
	if mode != archiveEncodingGBK {
		t.Fatalf("extractArchive() mode = %q, want %q", mode, archiveEncodingGBK)
	}

	data, err := os.ReadFile(filepath.Join(extractedDir, "第一组", "测试视频.txt"))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(data) != "entry-0" {
		t.Fatalf("extracted file body = %q, want %q", string(data), "entry-0")
	}

	rawHex, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile(log) error = %v", err)
	}
	wantHex := fmt.Sprintf("%x", []byte(mustEncodeGBKString(t, decodedName)))
	if strings.TrimSpace(string(rawHex)) != wantHex {
		t.Fatalf("raw unzip entry bytes = %q, want %q", strings.TrimSpace(string(rawHex)), wantHex)
	}
}

func TestPlanZipExtractEntriesDecodesGBKForPasswordPathPlanning(t *testing.T) {
	t.Parallel()

	const decodedName = "第一组/测试视频.txt"
	files := []*zip.File{
		{
			FileHeader: zip.FileHeader{
				Name:    mustEncodeGBKString(t, decodedName),
				NonUTF8: true,
			},
		},
	}

	entries, mode, err := planZipExtractEntries(files, t.TempDir(), archiveEncodingAuto)
	if err != nil {
		t.Fatalf("planZipExtractEntries() error = %v", err)
	}
	if mode != archiveEncodingGBK {
		t.Fatalf("planZipExtractEntries() mode = %q, want %q", mode, archiveEncodingGBK)
	}
	if len(entries) != 1 {
		t.Fatalf("planZipExtractEntries() len = %d, want 1", len(entries))
	}
	if !strings.HasSuffix(entries[0].targetPath, filepath.Join("第一组", "测试视频.txt")) {
		t.Fatalf("planZipExtractEntries() targetPath = %q", entries[0].targetPath)
	}
}

func TestValidateArchiveImportGroupSelection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files []models.ArchiveImportFileListItem
		want  string
		err   string
	}{
		{
			name: "accepts image selection",
			files: []models.ArchiveImportFileListItem{
				{MediaKind: "image", Status: "pending"},
			},
			want: "image",
		},
		{
			name: "rejects mixed media kinds",
			files: []models.ArchiveImportFileListItem{
				{MediaKind: "video", Status: "pending"},
				{MediaKind: "image", Status: "pending"},
			},
			err: "group selection cannot mix video and image files",
		},
		{
			name: "rejects frozen files",
			files: []models.ArchiveImportFileListItem{
				{MediaKind: "video", Status: "ready"},
			},
			err: "processed files can no longer move between groups",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validateArchiveImportGroupSelection(tt.files)
			if tt.err != "" {
				if err == nil || err.Error() != tt.err {
					t.Fatalf("validateArchiveImportGroupSelection() error = %v, want %q", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatalf("validateArchiveImportGroupSelection() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("validateArchiveImportGroupSelection() = %q, want %q", got, tt.want)
			}
		})
	}
}

type testZipArchiveEntry struct {
	Name    string
	Body    string
	NonUTF8 bool
}

func writeTestZipArchive(path string, entries []testZipArchiveEntry) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := zip.NewWriter(file)
	for _, entry := range entries {
		header := &zip.FileHeader{
			Name:    entry.Name,
			Method:  zip.Store,
			NonUTF8: entry.NonUTF8,
		}
		w, err := writer.CreateHeader(header)
		if err != nil {
			_ = writer.Close()
			return err
		}
		if _, err := w.Write([]byte(entry.Body)); err != nil {
			_ = writer.Close()
			return err
		}
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return file.Close()
}

func mustEncodeGBKString(t *testing.T, value string) string {
	t.Helper()

	encoded, _, err := transform.String(simplifiedchinese.GBK.NewEncoder(), value)
	if err != nil {
		t.Fatalf("transform.String() error = %v", err)
	}
	return encoded
}

func writeFakeUnzipScript(dir, logPath, body string) error {
	script := fmt.Sprintf(`#!/bin/sh
set -eu
if [ "$1" != "-p" ] || [ "$2" != "-qq" ] || [ "$3" != "-P" ]; then
  echo "unexpected unzip args: $*" >&2
  exit 2
fi
if [ "$4" != "secret" ]; then
  echo "unexpected password" >&2
  exit 2
fi
printf '%%s' "$6" | od -An -tx1 | tr -d ' \n' > "$FAKE_UNZIP_LOG"
printf %q
`, body)
	path := filepath.Join(dir, "unzip")
	return os.WriteFile(path, []byte(script), 0o755)
}

func TestArchiveImportApplyGroupToFileHonorsOverrides(t *testing.T) {
	t.Parallel()

	videoCollectionID := uuid.MustParse("cccccccc-cccc-4ccc-8ccc-cccccccccccc")
	groupVideoCollectionID := uuid.MustParse("dddddddd-dddd-4ddd-8ddd-dddddddddddd")
	imageCollectionID := uuid.MustParse("eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee")
	groupTitle := "分组标题"
	groupDescription := "分组说明"
	groupVideoType := "movie"
	file := models.ArchiveImportFileListItem{
		MediaKind:          "video",
		RelativePath:       "demo/clip.mp4",
		Title:              "旧标题",
		Description:        "文件级说明",
		Tags:               []string{"old"},
		VideoType:          "short",
		VideoCollectionIDs: []uuid.UUID{videoCollectionID},
		ImageCollectionIDs: nil,
	}
	batch := models.ArchiveImportBatch{
		DefaultTitlePrefix:        "批次标题",
		DefaultDescription:        "批次说明",
		DefaultTags:               []string{"batch-tag"},
		DefaultVideoCollectionIDs: []uuid.UUID{videoCollectionID},
	}
	group := models.ArchiveImportGroup{
		MediaKind:          "video",
		Title:              &groupTitle,
		Description:        &groupDescription,
		Tags:               []string{"group-tag"},
		VideoType:          &groupVideoType,
		VideoCollectionIDs: []uuid.UUID{groupVideoCollectionID},
		ImageCollectionIDs: []uuid.UUID{imageCollectionID},
	}
	overrides := archiveImportFieldOverrides{
		Title:              false,
		Description:        true,
		Tags:               false,
		VideoType:          false,
		VideoCollectionIDs: true,
		ImageCollectionIDs: false,
	}

	archiveImportApplyGroupToFile(&file, batch, &group, overrides)

	if file.Title != groupTitle {
		t.Fatalf("file.Title = %q, want %q", file.Title, groupTitle)
	}
	if file.Description != "文件级说明" {
		t.Fatalf("file.Description = %q, want file-level override", file.Description)
	}
	if len(file.Tags) != 1 || file.Tags[0] != "group-tag" {
		t.Fatalf("file.Tags = %#v, want group defaults", file.Tags)
	}
	if file.VideoType != "movie" {
		t.Fatalf("file.VideoType = %q, want %q", file.VideoType, "movie")
	}
	if len(file.VideoCollectionIDs) != 1 || file.VideoCollectionIDs[0] != videoCollectionID {
		t.Fatalf("file.VideoCollectionIDs = %#v, want file-level override", file.VideoCollectionIDs)
	}
	if len(file.ImageCollectionIDs) != 1 || file.ImageCollectionIDs[0] != imageCollectionID {
		t.Fatalf("file.ImageCollectionIDs = %#v, want group default image collection", file.ImageCollectionIDs)
	}
}

func TestExtractArchiveRecursivelyExpandsNestedArchives(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	level2Path := filepath.Join(root, "level2.zip")
	if err := writeTestZipArchive(level2Path, []testZipArchiveEntry{{Name: "episode.mp4", Body: "episode-body"}}); err != nil {
		t.Fatalf("write level2 archive: %v", err)
	}
	level2Bytes, err := os.ReadFile(level2Path)
	if err != nil {
		t.Fatalf("read level2 archive: %v", err)
	}
	level1Path := filepath.Join(root, "level1.zip")
	if err := writeTestZipArchive(level1Path, []testZipArchiveEntry{{Name: "level2.zip", Body: string(level2Bytes)}}); err != nil {
		t.Fatalf("write level1 archive: %v", err)
	}
	level1Bytes, err := os.ReadFile(level1Path)
	if err != nil {
		t.Fatalf("read level1 archive: %v", err)
	}
	outerPath := filepath.Join(root, "outer.zip")
	if err := writeTestZipArchive(outerPath, []testZipArchiveEntry{
		{Name: "top.mp4", Body: "top-body"},
		{Name: "level1.zip", Body: string(level1Bytes)},
	}); err != nil {
		t.Fatalf("write outer archive: %v", err)
	}

	extractedDir := filepath.Join(root, "out")
	if _, err := (&ArchiveImportService{}).extractArchive(context.Background(), "zip", outerPath, extractedDir, "", archiveEncodingAuto); err != nil {
		t.Fatalf("extractArchive() error = %v", err)
	}

	for path, want := range map[string]string{
		"top.mp4":                   "top-body",
		"level1/level2/episode.mp4": "episode-body",
	} {
		data, err := os.ReadFile(filepath.Join(extractedDir, filepath.FromSlash(path)))
		if err != nil {
			t.Fatalf("ReadFile(%q) error = %v", path, err)
		}
		if string(data) != want {
			t.Fatalf("ReadFile(%q) = %q, want %q", path, data, want)
		}
	}
	for _, path := range []string{"level1.zip", "level1/level2.zip"} {
		if _, err := os.Stat(filepath.Join(extractedDir, filepath.FromSlash(path))); !os.IsNotExist(err) {
			t.Fatalf("nested archive %q should be removed after extraction, stat error = %v", path, err)
		}
	}
}

func TestExtractArchiveKeepsFailedNestedArchiveWithoutFailingTopLevel(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	outerPath := filepath.Join(root, "outer.zip")
	if err := writeTestZipArchive(outerPath, []testZipArchiveEntry{
		{Name: "top.mp4", Body: "top-body"},
		{Name: "broken.zip", Body: "PK\x03\x04not-a-complete-zip"},
	}); err != nil {
		t.Fatalf("write outer archive: %v", err)
	}

	extractedDir := filepath.Join(root, "out")
	if _, err := (&ArchiveImportService{}).extractArchive(context.Background(), "zip", outerPath, extractedDir, "", archiveEncodingAuto); err != nil {
		t.Fatalf("extractArchive() error = %v, want top-level success", err)
	}
	if data, err := os.ReadFile(filepath.Join(extractedDir, "top.mp4")); err != nil || string(data) != "top-body" {
		t.Fatalf("top-level file = %q, error = %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(extractedDir, "broken.zip")); err != nil {
		t.Fatalf("failed nested archive should remain for batch reporting: %v", err)
	}
}

func TestDetectArchiveFormatByContentUsesMagicBytes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cases := []struct {
		name   string
		header string
		want   string
	}{
		{name: "download", header: "PK\x03\x04payload", want: "zip"},
		{name: "download.zip", header: "Rar!\x1a\x07\x00payload", want: "rar"},
		{name: "download.rar", header: "Rar!\x1a\x07\x01\x00payload", want: "rar"},
		{name: "download", header: "7z\xbc\xaf\x27\x1cpayload", want: "7z"},
	}
	for _, tt := range cases {
		path := filepath.Join(dir, tt.name)
		if err := os.WriteFile(path, []byte(tt.header), 0o644); err != nil {
			t.Fatalf("write %s: %v", tt.name, err)
		}
		format, err := detectArchiveFormatByContent(path)
		if err != nil {
			t.Fatalf("detectArchiveFormatByContent(%q) error = %v", tt.name, err)
		}
		if format != tt.want {
			t.Fatalf("detectArchiveFormatByContent(%q) = %q, want %q", tt.name, format, tt.want)
		}
	}

	videoPath := filepath.Join(dir, "demo.mkv")
	if err := os.WriteFile(videoPath, []byte("video-body"), 0o644); err != nil {
		t.Fatalf("write video: %v", err)
	}
	if _, err := detectArchiveFormatByContent(videoPath); !errors.Is(err, ErrArchiveUnsupportedFormat) {
		t.Fatalf("video content error = %v, want ErrArchiveUnsupportedFormat", err)
	}

	emptyPath := filepath.Join(dir, "empty")
	if err := os.WriteFile(emptyPath, nil, 0o644); err != nil {
		t.Fatalf("write empty: %v", err)
	}
	if _, err := detectArchiveFormatByContent(emptyPath); !errors.Is(err, ErrArchiveUnsupportedFormat) {
		t.Fatalf("empty content error = %v, want ErrArchiveUnsupportedFormat", err)
	}

	if _, err := detectArchiveFormatByContent(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing file should return an error")
	}
}

func TestDetectArchiveFormatForFilePrefersContentOverName(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	rarPath := filepath.Join(dir, "无后缀下载")
	if err := os.WriteFile(rarPath, []byte("Rar!\x1a\x07\x01\x00payload"), 0o644); err != nil {
		t.Fatalf("write rar: %v", err)
	}
	format, err := detectArchiveFormatForFile(filepath.Base(rarPath), rarPath)
	if err != nil || format != "rar" {
		t.Fatalf("extensionless rar = (%q, %v), want rar", format, err)
	}

	mislabeledPath := filepath.Join(dir, "mislabeled.zip")
	if err := os.WriteFile(mislabeledPath, []byte("Rar!\x1a\x07\x00payload"), 0o644); err != nil {
		t.Fatalf("write mislabeled: %v", err)
	}
	format, err = detectArchiveFormatForFile(filepath.Base(mislabeledPath), mislabeledPath)
	if err != nil || format != "rar" {
		t.Fatalf("mislabeled rar = (%q, %v), want rar", format, err)
	}

	// Content that is not a supported archive keeps the historical name rule.
	nameOnlyPath := filepath.Join(dir, "demo.7z")
	if err := os.WriteFile(nameOnlyPath, []byte("unknown"), 0o644); err != nil {
		t.Fatalf("write name-only: %v", err)
	}
	format, err = detectArchiveFormatForFile(filepath.Base(nameOnlyPath), nameOnlyPath)
	if err != nil || format != "7z" {
		t.Fatalf("name-only 7z = (%q, %v), want 7z", format, err)
	}
	if _, err := detectArchiveFormatForFile("demo.txt", nameOnlyPath); !errors.Is(err, ErrArchiveUnsupportedFormat) {
		t.Fatalf("unsupported name-only error = %v, want ErrArchiveUnsupportedFormat", err)
	}
}

func TestArchiveBatchRootPathOnlyAcceptsManagedBatchDir(t *testing.T) {
	t.Parallel()

	storageRoot := filepath.Join(string(filepath.Separator), "data", "storage")
	batchID := uuid.New()
	managedRoot := filepath.Join(storageRoot, "archive-imports", batchID.String())

	cases := []struct {
		name  string
		batch models.ArchiveImportBatch
		want  string
	}{
		{
			name: "standard layout",
			batch: models.ArchiveImportBatch{
				ID:           batchID,
				OriginalPath: filepath.Join(managedRoot, "original", "demo.zip"),
				ExtractedDir: filepath.Join(managedRoot, "extracted"),
			},
			want: managedRoot,
		},
		{
			name: "original directly in batch root",
			batch: models.ArchiveImportBatch{
				ID:           batchID,
				OriginalPath: filepath.Join(managedRoot, "demo.zip"),
				ExtractedDir: filepath.Join(managedRoot, "extracted"),
			},
			want: managedRoot,
		},
		{
			name: "unmanaged path",
			batch: models.ArchiveImportBatch{
				ID:           batchID,
				OriginalPath: filepath.Join(storageRoot, "uploads", "demo.zip"),
				ExtractedDir: filepath.Join(storageRoot, "uploads", "extracted"),
			},
			want: "",
		},
		{
			name: "nested under managed root",
			batch: models.ArchiveImportBatch{
				ID:           batchID,
				OriginalPath: filepath.Join(managedRoot, "nested", "original", "demo.zip"),
			},
			want: "",
		},
		{
			name:  "missing paths",
			batch: models.ArchiveImportBatch{ID: batchID},
			want:  "",
		},
	}
	for _, tt := range cases {
		if got := archiveBatchRootPath(storageRoot, tt.batch); got != tt.want {
			t.Fatalf("%s: archiveBatchRootPath() = %q, want %q", tt.name, got, tt.want)
		}
	}
	if got := archiveBatchRootPath("", models.ArchiveImportBatch{OriginalPath: filepath.Join(managedRoot, "original", "demo.zip")}); got != "" {
		t.Fatalf("empty storage root must not resolve: %q", got)
	}
}

func TestRemoveArchiveBatchFilesDeletesManagedBatchRoot(t *testing.T) {
	t.Parallel()

	storageRoot := t.TempDir()
	batchID := uuid.New()
	batchRoot := filepath.Join(storageRoot, "archive-imports", batchID.String())
	originalDir := filepath.Join(batchRoot, "original")
	extractedDir := filepath.Join(batchRoot, "extracted")
	nestedDir := filepath.Join(extractedDir, "第一季", "子目录")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatalf("mkdir extracted: %v", err)
	}
	if err := os.MkdirAll(originalDir, 0o755); err != nil {
		t.Fatalf("mkdir original: %v", err)
	}
	for path, body := range map[string]string{
		filepath.Join(originalDir, "demo.zip"): "archive-body",
		filepath.Join(nestedDir, "第一集.mp4"):    "video-body",
		filepath.Join(batchRoot, ".DS_Store"):  "finder-metadata",
	} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	batch := models.ArchiveImportBatch{
		ID:           batchID,
		OriginalPath: filepath.Join(originalDir, "demo.zip"),
		ExtractedDir: extractedDir,
	}

	if err := removeArchiveBatchFiles(storageRoot, batch); err != nil {
		t.Fatalf("removeArchiveBatchFiles() error = %v", err)
	}
	if _, err := os.Stat(batchRoot); !os.IsNotExist(err) {
		t.Fatalf("batch root still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(storageRoot, "archive-imports")); err != nil {
		t.Fatalf("managed root should remain: %v", err)
	}
}

func TestRemoveArchiveBatchFilesKeepsUnmanagedParent(t *testing.T) {
	t.Parallel()

	storageRoot := t.TempDir()
	outside := filepath.Join(storageRoot, "elsewhere")
	originalDir := filepath.Join(outside, "original")
	extractedDir := filepath.Join(outside, "extracted")
	if err := os.MkdirAll(filepath.Join(extractedDir, "nested"), 0o755); err != nil {
		t.Fatalf("mkdir extracted: %v", err)
	}
	if err := os.MkdirAll(originalDir, 0o755); err != nil {
		t.Fatalf("mkdir original: %v", err)
	}
	if err := os.WriteFile(filepath.Join(originalDir, "demo.zip"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	batch := models.ArchiveImportBatch{
		OriginalPath: filepath.Join(originalDir, "demo.zip"),
		ExtractedDir: extractedDir,
	}

	if err := removeArchiveBatchFiles(storageRoot, batch); err != nil {
		t.Fatalf("removeArchiveBatchFiles() error = %v", err)
	}
	if _, err := os.Stat(originalDir); !os.IsNotExist(err) {
		t.Fatalf("original dir still exists: %v", err)
	}
	if _, err := os.Stat(extractedDir); !os.IsNotExist(err) {
		t.Fatalf("extracted dir still exists: %v", err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("unmanaged parent must remain: %v", err)
	}
}

func TestRemoveArchiveBatchFilesKeepsLegacyStorageRoot(t *testing.T) {
	t.Parallel()

	storageRoot := t.TempDir()
	batchDir := filepath.Join(storageRoot, uuid.NewString())
	if err := os.MkdirAll(batchDir, 0o755); err != nil {
		t.Fatalf("mkdir batch: %v", err)
	}
	if err := os.WriteFile(filepath.Join(batchDir, "demo.zip"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write batch file: %v", err)
	}
	batch := models.ArchiveImportBatch{
		OriginalPath: filepath.Join(batchDir, "demo.zip"),
		ExtractedDir: batchDir,
	}

	if err := removeArchiveBatchFiles(storageRoot, batch); err != nil {
		t.Fatalf("removeArchiveBatchFiles() error = %v", err)
	}
	if _, err := os.Stat(batchDir); !os.IsNotExist(err) {
		t.Fatalf("legacy batch dir still exists: %v", err)
	}
	if _, err := os.Stat(storageRoot); err != nil {
		t.Fatalf("storage root must remain: %v", err)
	}
}

func TestArchiveBatchCleanupPathsIgnoresMissingAndRoot(t *testing.T) {
	t.Parallel()
	for _, batch := range []models.ArchiveImportBatch{
		{}, {OriginalPath: "demo.zip", ExtractedDir: "."},
		{OriginalPath: "/demo.zip", ExtractedDir: "/"},
	} {
		if paths := archiveBatchCleanupPaths(batch); len(paths) > 0 {
			t.Fatalf("无效路径进入清理列表 %v", paths)
		}
	}
}
