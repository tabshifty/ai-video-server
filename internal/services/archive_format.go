package services

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gabriel-vasile/mimetype"

	"video-server/internal/models"
)

func classifyArchiveFile(path string) (mediaKind, mimeType, videoType, reason string) {
	videoType = "short"
	if strings.TrimSpace(path) == "" {
		return "other", "", videoType, "empty_path"
	}
	ext := strings.ToLower(filepath.Ext(path))
	if isAllowedArchiveVideoExt(path) {
		return "video", detectArchiveMIME(path), videoType, ""
	}
	if isAllowedArchiveImageExt(path) {
		return "image", detectArchiveImageMIME(path), videoType, ""
	}
	detected, err := mimetype.DetectFile(path)
	if err == nil {
		mimeType = strings.ToLower(strings.TrimSpace(detected.String()))
	}
	if mimeType == "" {
		mimeType = detectArchiveMIME(path)
	}
	if isAllowedImageMIME(mimeType) {
		return "image", mimeType, videoType, ""
	}
	if isArchiveExt(ext) || strings.Contains(mimeType, "zip") || strings.Contains(mimeType, "rar") || strings.Contains(mimeType, "7z") {
		return "archive", mimeType, videoType, ""
	}
	return "other", mimeType, videoType, ""
}

func isAllowedArchiveVideoExt(name string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(name)))
	switch ext {
	case ".mp4", ".mov", ".mkv", ".avi", ".wmv", ".flv", ".webm", ".m4v", ".ts", ".mts", ".m2ts", ".mpeg", ".mpg", ".vob", ".3gp", ".ogv":
		return true
	default:
		return false
	}
}

func isAllowedArchiveImageExt(name string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(name)))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".tif", ".tiff", ".heic", ".heif":
		return true
	default:
		return false
	}
}

func detectArchiveImageMIME(path string) string {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(path))) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".bmp":
		return "image/bmp"
	case ".tif", ".tiff":
		return "image/tiff"
	case ".heic":
		return "image/heic"
	case ".heif":
		return "image/heif"
	default:
		return ""
	}
}

func detectArchiveMIME(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".zip":
		return "application/zip"
	case ".rar":
		return "application/x-rar-compressed"
	case ".7z":
		return "application/x-7z-compressed"
	default:
		return ""
	}
}

func isArchiveExt(ext string) bool {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".zip", ".rar", ".7z":
		return true
	default:
		return false
	}
}

func deriveArchiveFileTitle(relativePath string) string {
	relativePath = filepath.ToSlash(strings.TrimSpace(relativePath))
	if relativePath == "" {
		return "untitled"
	}
	base := filepath.Base(relativePath)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	base = strings.Join(strings.Fields(base), " ")
	if base == "" {
		return "untitled"
	}
	return base
}

func isArchivePasswordRelatedError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrArchivePasswordRequired) {
		return true
	}
	msg := strings.ToLower(strings.Join(strings.Fields(err.Error()), " "))
	for _, marker := range []string{
		"bad password",
		"wrong password",
		"incorrect password",
		"invalid password",
		"password incorrect",
		"password required",
		"password is required",
		"need password",
		"unable to get password",
		"enter password",
		"bad passphrase",
		"wrong passphrase",
		"incorrect passphrase",
		"passphrase required",
		"passphrase is required",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

func isArchiveUnsupportedMethodError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrArchiveUnsupportedMethod) {
		return true
	}
	msg := strings.ToLower(strings.Join(strings.Fields(err.Error()), " "))
	for _, marker := range []string{
		"unsupported method",
		"not implemented",
		"unsupported compression method",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

// condenseArchiveUnsupportedMethodDiagnostic 把 7zz 的多行 Unsupported Method 报告
// 收敛成可读归因：7zz 对 18GB 级归档会为每个条目打印一行 ERROR，并附带完整版权横幅和
// 归档绝对路径，直接写入 last_error 会既超长又无法指明根因。
func condenseArchiveUnsupportedMethodDiagnostic(detail string) string {
	const marker = "ERROR: Unsupported Method"
	lower := strings.ToLower(detail)
	if !strings.Contains(lower, "unsupported method") {
		return detail
	}

	failingCount := 0
	for _, line := range strings.Split(detail, "\n") {
		if strings.Contains(strings.ToLower(strings.TrimSpace(line)), "unsupported method") {
			failingCount++
		}
	}

	parts := []string{
		marker,
		fmt.Sprintf("该归档使用了当前解压工具不支持的压缩算法（%d 个条目受影响）", failingCount),
		"可尝试更新解压工具，或改用 unrar / unar 进行 RAR 兼容解压",
	}
	if index := strings.Index(detail, marker); index >= 0 {
		firstLine := strings.TrimSpace(strings.SplitN(detail[index:], "\n", 2)[0])
		if firstLine != "" && !strings.EqualFold(firstLine, marker) {
			parts = append(parts, "示例条目: "+strings.TrimSpace(strings.TrimPrefix(firstLine, marker)))
		}
	}
	return strings.Join(parts, "；")
}

func archiveCommandError(operation string, runErr error, output string) error {
	detail := sanitizeArchiveText(output)
	combinedErr := runErr
	if detail != "" {
		combinedErr = fmt.Errorf("%w: %s", runErr, detail)
	}
	if isArchiveUnsupportedMethodError(combinedErr) {
		if condensed := condenseArchiveUnsupportedMethodDiagnostic(detail); condensed != "" {
			return fmt.Errorf("%w: %s", ErrArchiveUnsupportedMethod, condensed)
		}
		return ErrArchiveUnsupportedMethod
	}
	if isArchivePasswordRelatedError(combinedErr) {
		if detail != "" {
			return fmt.Errorf("%w: %s", ErrArchivePasswordRequired, detail)
		}
		return fmt.Errorf("%w: %v", ErrArchivePasswordRequired, runErr)
	}
	hasHeaderError, hasDataError := false, false
	for _, line := range strings.Split(strings.ToLower(detail), "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimSpace(strings.TrimPrefix(line, "errors:"))
		line = strings.TrimSpace(strings.TrimPrefix(line, "error:"))
		hasHeaderError = hasHeaderError || strings.HasPrefix(line, "headers error")
		hasDataError = hasDataError || strings.HasPrefix(line, "crc ") || strings.HasPrefix(line, "data error") || strings.HasPrefix(line, "checksum error")
	}
	if hasHeaderError && !hasDataError {
		return fmt.Errorf("%w：可能是格式兼容问题或文件损坏；兼容工具仍失败时请检查源文件完整性和分卷是否齐全", ErrArchiveHeaders)
	}
	return fmt.Errorf("%s: %w", operation, combinedErr)
}

func sanitizeArchiveText(value string) string {
	return strings.TrimSpace(strings.ToValidUTF8(value, "\uFFFD"))
}

func sanitizeArchiveError(err error) string {
	if err == nil {
		return ""
	}
	return sanitizeArchiveText(err.Error())
}

func normalizeArchiveEncodingRequestedModeValue(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case archiveEncodingUTF8:
		return archiveEncodingUTF8
	case archiveEncodingGBK:
		return archiveEncodingGBK
	default:
		return archiveEncodingAuto
	}
}

func normalizeArchiveEncodingModeValue(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case archiveEncodingUTF8:
		return archiveEncodingUTF8
	case archiveEncodingGBK:
		return archiveEncodingGBK
	default:
		return ""
	}
}

func archiveEncodingRequestedModeForFormat(format, requestedMode string) string {
	if strings.ToLower(strings.TrimSpace(format)) != "zip" {
		return archiveEncodingAuto
	}
	return normalizeArchiveEncodingRequestedModeValue(requestedMode)
}

func archiveBatchFailureStatus(batch models.ArchiveImportBatch, requestedMode string, err error) string {
	if isArchivePasswordRelatedError(err) || errors.Is(err, ErrArchivePasswordRequired) {
		return "needs_password"
	}
	if !errors.Is(err, ErrArchiveEncodingRequired) {
		return "failed"
	}
	current := normalizeArchiveEncodingRequestedModeValue(requestedMode)
	previous := normalizeArchiveEncodingRequestedModeValue(batch.EncodingRequestedMode)
	if current == archiveEncodingAuto {
		return "needs_encoding"
	}
	if previous != archiveEncodingAuto && previous != current {
		return "failed"
	}
	return "needs_encoding"
}

func detectArchiveFormat(filename string) (string, error) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	switch ext {
	case ".zip":
		return "zip", nil
	case ".rar":
		return "rar", nil
	case ".7z":
		return "7z", nil
	default:
		return "", ErrArchiveUnsupportedFormat
	}
}

// archiveFormatSignatures are the leading bytes of the supported archives.
// RAR has two signatures: 4.x starts "Rar!\x1a\x07\x00" and 5.x extends it
// with "\x01\x00".
var archiveFormatSignatures = []struct {
	format string
	magic  []byte
}{
	{format: "zip", magic: []byte("PK\x03\x04")},
	{format: "zip", magic: []byte("PK\x05\x06")},
	{format: "zip", magic: []byte("PK\x07\x08")},
	{format: "rar", magic: []byte("Rar!\x1a\x07\x00")},
	{format: "rar", magic: []byte("Rar!\x1a\x07\x01\x00")},
	{format: "7z", magic: []byte("7z\xbc\xaf\x27\x1c")},
}

// detectArchiveFormatByContent identifies an archive from its leading bytes.
// 115 sometimes delivers files without a name extension and an admin may fix
// the extension by hand, so the stored name cannot decide the format alone.
func detectArchiveFormatByContent(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	header := make([]byte, 8)
	read, readErr := io.ReadFull(file, header)
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		return "", readErr
	}
	header = header[:read]
	for _, signature := range archiveFormatSignatures {
		if bytes.HasPrefix(header, signature.magic) {
			return signature.format, nil
		}
	}
	return "", ErrArchiveUnsupportedFormat
}

// detectArchiveFormatForFile prefers the actual content and falls back to the
// name, so a mislabeled or extensionless archive still extracts with the right
// tool.
func detectArchiveFormatForFile(filename, path string) (string, error) {
	if strings.TrimSpace(path) != "" {
		if format, err := detectArchiveFormatByContent(path); err == nil {
			return format, nil
		}
	}
	return detectArchiveFormat(filename)
}
