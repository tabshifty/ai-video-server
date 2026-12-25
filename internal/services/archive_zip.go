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
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

type archiveZipExtractEntry struct {
	file       *zip.File
	targetPath string
	isDir      bool
}

func (s *ArchiveImportService) extractZip(ctx context.Context, archivePath, extractedDir, password, requestedMode string, state *archiveExtractState) (string, error) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return "", fmt.Errorf("open zip archive: %w", err)
	}
	defer reader.Close()
	if int64(len(reader.File)) > archiveMaxEntries-state.usage.entries {
		return "", fmt.Errorf("累计解压条目超过 %d 个", archiveMaxEntries)
	}
	encrypted := zipArchiveHasEncryptedEntries(reader.File)
	if encrypted && password == "" {
		return "", ErrArchivePasswordRequired
	}
	entries, mode, err := planZipExtractEntries(reader.File, extractedDir, requestedMode)
	if err != nil {
		return "", err
	}
	total, err := planZipUsage(ctx, entries, extractedDir, state.usage)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(extractedDir, 0755); err != nil {
		return "", err
	}
	if err := checkArchiveFreeSpace(extractedDir, total.bytes-state.usage.bytes); err != nil {
		return "", err
	}
	state.usage.report(ctx, total)
	// 只有实际加密的归档才交给 unzip，外层明文 ZIP 的密码仍会传给嵌套包。
	if encrypted {
		err = s.extractEncryptedZip(ctx, archivePath, extractedDir, password, entries, state.usage, total)
	} else {
		err = extractPlainZip(ctx, entries, state.usage, total)
		if errors.Is(err, zip.ErrAlgorithm) && findArchiveExtractorCommand("7zz", "7z") != "" {
			if err = s.clearArchiveExtractedDir(extractedDir); err != nil {
				return "", err
			}
			err = state.external(ctx, extractedDir, func(child context.Context) error { return s.extractWithSevenZip(child, archivePath, extractedDir, "") })
			return archiveEncodingUTF8, err
		}
	}
	if err != nil {
		return "", err
	}
	state.usage = total
	total.report(ctx, total)
	return normalizeArchiveEncodingModeValue(mode), nil
}

// 同时计入 ZIP 清单里省略的中间目录。先对无符号长度做边界检查，避免整型溢出。
func planZipUsage(ctx context.Context, entries []archiveZipExtractEntry, dir string, total archiveUsage) (archiveUsage, error) {
	dirs := make(map[string]bool)
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		parent := filepath.Dir(e.targetPath)
		if e.isDir {
			parent = e.targetPath
		} else {
			if !e.file.Mode().IsRegular() {
				return total, fmt.Errorf("压缩包包含链接或特殊文件")
			}
			if e.file.UncompressedSize64 > uint64(archiveMaxBytes-total.bytes) {
				return total, fmt.Errorf("累计解压容量超过 1 TiB")
			}
			total.bytes += int64(e.file.UncompressedSize64)
			total.entries++
		}
		for parent != filepath.Clean(dir) && !dirs[parent] {
			dirs[parent] = true
			total.entries++
			parent = filepath.Dir(parent)
		}
		if err := total.check(); err != nil {
			return total, err
		}
	}
	return total, nil
}

func extractPlainZip(ctx context.Context, entries []archiveZipExtractEntry, done, total archiveUsage) error {
	// 提前判定不支持的算法，避免处理了大半个包才重新走外部工具。
	for _, entry := range entries {
		if !entry.isDir && entry.file.Method != zip.Store && entry.file.Method != zip.Deflate {
			return zip.ErrAlgorithm
		}
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.isDir {
			if err := os.MkdirAll(entry.targetPath, 0755); err != nil {
				return err
			}
			done.entries++
			continue
		}
		rc, err := entry.file.Open()
		if err != nil {
			return fmt.Errorf("open zip entry: %w", err)
		}
		err = writeZipEntry(ctx, entry, rc, &done, total, false)
		closeErr := rc.Close()
		if err != nil {
			return fmt.Errorf("extract zip entry: %w", err)
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

type archiveProgressWriter struct {
	file  *os.File
	ctx   context.Context
	done  *archiveUsage
	total archiveUsage
}

func (w archiveProgressWriter) Write(b []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	before := w.done.bytes
	n, err := w.file.Write(b)
	w.done.bytes += int64(n)
	if before>>18 != w.done.bytes>>18 {
		w.done.report(w.ctx, w.total)
	}
	if err == nil && before>>28 != w.done.bytes>>28 {
		err = checkArchiveFreeSpace(filepath.Dir(w.file.Name()), w.total.bytes-w.done.bytes)
	}
	return n, err
}

var errZipStreamLayout = errors.New("ZIP 输出长度或 CRC 与条目清单不一致")

func writeZipEntry(ctx context.Context, e archiveZipExtractEntry, src io.Reader, done *archiveUsage, total archiveUsage, stream bool) error {
	if err := os.MkdirAll(filepath.Dir(e.targetPath), 0755); err != nil {
		return err
	}
	// 文件系统可能忽略大小写或将不同 Unicode 写法视为同名。
	out, err := os.OpenFile(e.targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
	if os.IsExist(err) {
		return fmt.Errorf("%w: %s", ErrArchiveEntryNameConflict, e.file.Name)
	}
	if err != nil {
		return err
	}
	var dst io.Writer = archiveProgressWriter{out, ctx, done, total}
	sum := crc32.NewIEEE()
	// Go ZIP 读取器自带 CRC 检查，外部工具的连续输出需要逐项核对。
	if stream {
		src = io.LimitReader(src, int64(e.file.UncompressedSize64))
		dst = io.MultiWriter(dst, sum)
	}
	n, err := io.Copy(dst, src)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if uint64(n) != e.file.UncompressedSize64 || (stream && sum.Sum32() != e.file.CRC32) {
		return errZipStreamLayout
	}
	done.entries++
	done.report(ctx, total)
	return nil
}

// 批量模式只读 unzip 的标准输出，由 Go 按已校验的目标路径及长度拆分。
// 名称匹配、顺序或 CRC 有歧义时，使用原有的逐条目匹配及兼容改名。
func (s *ArchiveImportService) extractEncryptedZip(ctx context.Context, src, dir, password string, entries []archiveZipExtractEntry, done, total archiveUsage) error {
	if len(entries) > 1 {
		err := unzipStream(ctx, src, password, entries, done, total, "")
		if !errors.Is(err, errZipStreamLayout) {
			return err
		}
		if err := s.clearArchiveExtractedDir(dir); err != nil {
			return err
		}
		done.report(ctx, total)
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.isDir {
			if err := os.MkdirAll(entry.targetPath, 0755); err != nil {
				return err
			}
		} else {
			err := unzipStream(ctx, src, password, []archiveZipExtractEntry{entry}, done, total, entry.file.Name)
			if err != nil {
				var exitErr *exec.ExitError
				if !errors.As(err, &exitErr) || exitErr.ExitCode() != 11 {
					return err
				}
				// 退出码 11 表示找不到该条目，清除本次尝试创建的空文件。
				if removeErr := os.Remove(entry.targetPath); removeErr != nil && !os.IsNotExist(removeErr) {
					return removeErr
				}
				if err := extractZipEntryWithPortableName(ctx, entry, password, done, total); err != nil {
					return err
				}
			}
			done.bytes += int64(entry.file.UncompressedSize64)
		}
		done.entries++
	}
	return nil
}

func unzipStream(ctx context.Context, src, password string, entries []archiveZipExtractEntry, done, total archiveUsage, rawName string) error {
	args := []string{"-p", "-qq", "-P", password, src}
	if rawName != "" {
		// unzip 自行解释通配符，exec 不经过 shell 也要转义。
		pattern := strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`, `]`, `\]`).Replace(rawName)
		args = append(args, pattern)
	}
	cmd := exec.CommandContext(ctx, "unzip", args...)
	var stderr archiveDiagnostic
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	for _, entry := range entries {
		if err = ctx.Err(); err != nil {
			break
		}
		if entry.isDir {
			err = os.MkdirAll(entry.targetPath, 0755)
			done.entries++
		} else {
			err = writeZipEntry(ctx, entry, pipe, &done, total, true)
		}
		if err != nil {
			break
		}
	}
	if err == nil {
		var extra [1]byte
		if n, e := pipe.Read(extra[:]); n != 0 || e != io.EOF {
			err = errZipStreamLayout
		}
	}
	_ = pipe.Close()
	runErr := cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil && !errors.Is(err, errZipStreamLayout) {
		return err
	}
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			switch exitErr.ExitCode() {
			case 82:
				return ErrArchivePasswordRequired
			case 2:
				if strings.Contains(strings.ToLower(stderr.String()), "bad crc") {
					detail := strings.ReplaceAll(stderr.String(), "(may instead be incorrect password)", "")
					return fmt.Errorf("extract zip entry with unzip: %w: %s", runErr, sanitizeArchiveText(detail))
				}
			}
		}
		if err == nil || exitErr == nil || exitErr.ExitCode() >= 0 {
			return archiveCommandError("extract zip entry with unzip", runErr, stderr.String())
		}
	}
	return err
}

func zipArchiveHasEncryptedEntries(files []*zip.File) bool {
	for _, file := range files {
		if file.Flags&0x1 != 0 {
			return true
		}
	}
	return false
}

func planZipExtractEntries(files []*zip.File, extractedDir, requestedMode string) ([]archiveZipExtractEntry, string, error) {
	effectiveMode := ""
	entries := make([]archiveZipExtractEntry, 0, len(files))
	seenPaths := make(map[string]struct{}, len(files))
	for _, file := range files {
		decodedName, usedMode, err := decodeArchiveZipEntryName(file.Name, requestedMode)
		if err != nil {
			return nil, "", fmt.Errorf("decode zip entry name: %w", err)
		}
		targetPath, relativePath, err := safeArchiveTargetPath(extractedDir, decodedName)
		if err != nil {
			return nil, "", err
		}
		if _, ok := seenPaths[relativePath]; ok {
			return nil, "", fmt.Errorf("%w: %s", ErrArchiveEntryNameConflict, relativePath)
		}
		seenPaths[relativePath] = struct{}{}
		if usedMode == archiveEncodingGBK {
			effectiveMode = archiveEncodingGBK
		} else if effectiveMode == "" {
			effectiveMode = archiveEncodingUTF8
		}
		entries = append(entries, archiveZipExtractEntry{
			file:       file,
			targetPath: targetPath,
			isDir:      file.FileInfo().IsDir(),
		})
	}
	return entries, effectiveMode, nil
}

func decodeArchiveZipEntryName(rawName, requestedMode string) (string, string, error) {
	requestedMode = normalizeArchiveEncodingRequestedModeValue(requestedMode)
	rawName = strings.ReplaceAll(rawName, `\`, `/`)
	switch requestedMode {
	case archiveEncodingUTF8:
		if !utf8.ValidString(rawName) {
			return "", "", ErrArchiveEncodingRequired
		}
		return rawName, archiveEncodingUTF8, nil
	case archiveEncodingGBK:
		decoded, err := decodeArchiveGBKString([]byte(rawName))
		if err != nil {
			return "", "", ErrArchiveEncodingRequired
		}
		return decoded, archiveEncodingGBK, nil
	default:
		if utf8.ValidString(rawName) {
			return rawName, archiveEncodingUTF8, nil
		}
		decoded, err := decodeArchiveGBKString([]byte(rawName))
		if err != nil {
			return "", "", ErrArchiveEncodingRequired
		}
		return decoded, archiveEncodingGBK, nil
	}
}

func decodeArchiveGBKString(raw []byte) (string, error) {
	decoded, _, err := transform.String(simplifiedchinese.GBK.NewDecoder(), string(raw))
	if err != nil {
		return "", err
	}
	if !utf8.ValidString(decoded) {
		return "", ErrArchiveEncodingRequired
	}
	return decoded, nil
}

func safeArchiveTargetPath(baseDir, name string) (string, string, error) {
	cleaned := filepath.Clean(strings.TrimSpace(name))
	if cleaned == "." || !filepath.IsLocal(cleaned) {
		return "", "", ErrArchiveNestedArchive
	}
	target := filepath.Join(baseDir, cleaned)
	rel, err := filepath.Rel(baseDir, target)
	if err != nil {
		return "", "", err
	}
	if !filepath.IsLocal(rel) {
		return "", "", ErrArchiveNestedArchive
	}
	return target, filepath.ToSlash(rel), nil
}

// extractZipEntryWithPortableName 避开 unzip 对 Windows/GBK 名称的隐式转码。
// 仅复制当前条目的原始压缩数据，不解密、不重压缩，也不修改原归档。
func extractZipEntryWithPortableName(ctx context.Context, planned archiveZipExtractEntry, password string, done, total archiveUsage) error {
	entry, targetPath := planned.file, planned.targetPath
	if entry.CompressedSize64 > archiveMaxBytes {
		return fmt.Errorf("单条目兼容副本过大")
	}
	if err := checkArchiveFreeSpace(filepath.Dir(targetPath), int64(entry.CompressedSize64)+int64(entry.UncompressedSize64)); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(targetPath), ".archive-zip-entry-*.zip")
	if err != nil {
		return fmt.Errorf("create zip entry fallback: %w", err)
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	header := entry.FileHeader
	header.Name = "entry"
	header.Comment = ""
	// 旧 Unicode 路径字段可能覆盖新名称；AES 等其它扩展字段必须保留。
	header.Extra = nil
	for extra := entry.Extra; len(extra) >= 4; {
		size := 4 + int(binary.LittleEndian.Uint16(extra[2:4]))
		if size > len(extra) {
			return fmt.Errorf("read zip entry extra: %w", zip.ErrFormat)
		}
		if binary.LittleEndian.Uint16(extra[:2]) != 0x7075 {
			header.Extra = append(header.Extra, extra[:size]...)
		}
		extra = extra[size:]
	}
	raw, err := entry.OpenRaw()
	if err != nil {
		return fmt.Errorf("read raw zip entry: %w", err)
	}
	writer := zip.NewWriter(temp)
	dest, err := writer.CreateRaw(&header)
	if err != nil {
		return fmt.Errorf("create raw zip entry: %w", err)
	}
	if _, err := io.Copy(dest, archiveContextReader{ctx: ctx, reader: raw}); err != nil {
		return fmt.Errorf("copy raw zip entry: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("finish zip entry fallback: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close zip entry fallback: %w", err)
	}
	return unzipStream(ctx, temp.Name(), password, []archiveZipExtractEntry{planned}, done, total, header.Name)
}

type archiveContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r archiveContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}
