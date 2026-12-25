package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func (s *ArchiveImportService) extractArchive(ctx context.Context, format, archivePath, extractedDir, password, requestedMode string) (string, error) {
	return s.extractArchiveDepth(ctx, format, archivePath, extractedDir, password, requestedMode, 0, &archiveExtractState{})
}

func (s *ArchiveImportService) extractArchiveDepth(ctx context.Context, format, archivePath, extractedDir, password, requestedMode string, depth int, state *archiveExtractState) (mode string, err error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := s.clearArchiveExtractedDir(extractedDir); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			if cleanupErr := os.RemoveAll(extractedDir); cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("清理解压半成品失败: %w", cleanupErr))
			}
		}
	}()

	if state == nil {
		state = &archiveExtractState{}
	}
	format = strings.ToLower(strings.TrimSpace(format))
	switch format {
	case "zip":
		mode, err = s.extractZip(ctx, archivePath, extractedDir, password, archiveEncodingRequestedModeForFormat(format, requestedMode), state)
	case "rar", "7z":
		err = state.external(ctx, extractedDir, func(child context.Context) error {
			return s.extractRarLikeArchive(child, format, archivePath, extractedDir, password)
		})
	default:
		return "", ErrArchiveUnsupportedFormat
	}
	if err != nil {
		return "", err
	}
	if depth < archiveNestedExtractMaxDepth {
		s.extractNestedArchives(ctx, extractedDir, password, requestedMode, depth+1, state)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return mode, nil
}

// extractNestedArchives expands archives found in an already extracted batch.
// A failed nested archive is left in place so the batch still records it as a
// skipped entry instead of discarding the successfully extracted top level.
func (s *ArchiveImportService) extractNestedArchives(ctx context.Context, extractedDir, password, requestedMode string, depth int, state *archiveExtractState) {
	if state == nil || state.nestedAttempts >= archiveNestedExtractMaxArchives {
		return
	}
	candidates, err := nestedArchiveCandidates(ctx, extractedDir)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("scan nested archives failed", "dir", extractedDir, "error", err)
		}
		return
	}
	for _, archivePath := range candidates {
		if ctx.Err() != nil || state.nestedAttempts >= archiveNestedExtractMaxArchives {
			return
		}
		format, err := detectArchiveFormatByContent(archivePath)
		if err != nil {
			continue
		}
		targetDir, err := nestedArchiveTargetDir(archivePath)
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("choose nested archive target failed", "path", archivePath, "error", err)
			}
			continue
		}
		state.nestedAttempts++
		if state.usage.entries >= archiveMaxEntries {
			return
		}
		// 每个成功展开的子包还会生成一个承载目录。
		state.usage.entries++
		if _, err := s.extractArchiveDepth(ctx, format, archivePath, targetDir, password, requestedMode, depth, state); err != nil {
			state.usage.entries--
			state.usage.report(ctx, state.usage)
			if s.logger != nil {
				s.logger.Warn("nested archive extraction failed", "path", archivePath, "error", err)
			}
			continue
		}
		state.nestedArchives++
		if err := os.Remove(archivePath); err != nil && !os.IsNotExist(err) && s.logger != nil {
			s.logger.Warn("remove extracted nested archive failed", "path", archivePath, "error", err)
		}
	}
}

func nestedArchiveCandidates(ctx context.Context, extractedDir string) ([]string, error) {
	candidates := make([]string, 0, 8)
	err := filepath.WalkDir(extractedDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() || !isArchiveExt(filepath.Ext(path)) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		candidates = append(candidates, path)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return candidates, nil
}

func nestedArchiveTargetDir(archivePath string) (string, error) {
	base := strings.TrimSpace(filepath.Base(archivePath))
	base = strings.TrimSuffix(base, filepath.Ext(base))
	if base == "" || base == "." || base == string(filepath.Separator) {
		base = "archive"
	}
	parent := filepath.Dir(archivePath)
	for attempt := 0; attempt < 1000; attempt++ {
		name := base
		if attempt == 1 {
			name += "_extracted"
		} else if attempt > 1 {
			name += fmt.Sprintf("_extracted_%d", attempt)
		}
		candidate := filepath.Join(parent, name)
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("no available nested archive target directory for %s", archivePath)
}

// extractRarLikeArchive 优先使用 7zip，RAR 兼容性错误可尝试原生工具。
// CRC、密码与取消错误直接返回；7z 不交给仅支持 RAR 的工具。
func (s *ArchiveImportService) extractRarLikeArchive(ctx context.Context, format, archivePath, extractedDir, password string) error {
	err := s.extractWithSevenZip(ctx, archivePath, extractedDir, password)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if format == "rar" && (errors.Is(err, ErrArchiveUnsupportedMethod) || errors.Is(err, ErrArchiveHeaders) || errors.Is(err, exec.ErrNotFound)) {
		fallbackErr := s.extractRarArchiveWithAlternativeTool(ctx, archivePath, extractedDir, password)
		if fallbackErr == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !errors.Is(err, exec.ErrNotFound) || !errors.Is(fallbackErr, exec.ErrNotFound) {
			return errors.Join(err, fallbackErr)
		}
	}
	if errors.Is(err, exec.ErrNotFound) {
		return s.extractWithBsdtar(ctx, archivePath, extractedDir)
	}
	return err
}

func (s *ArchiveImportService) extractRarArchiveWithAlternativeTool(ctx context.Context, archivePath, extractedDir, password string) error {
	var failures []error
	for _, name := range []string{"unrar", "unar"} {
		if err := ctx.Err(); err != nil {
			return err
		}
		exe := findArchiveExtractorCommand(name)
		if exe == "" {
			continue
		}
		if err := s.clearArchiveExtractedDir(extractedDir); err != nil {
			return err
		}
		args := []string{"-quiet", "-force-overwrite", "-no-directory", "-output-directory", extractedDir, "-password", password, archivePath}
		if name == "unrar" {
			passwordArg := "-p-" // 无密码也禁止等待交互输入。
			if password != "" {
				passwordArg = "-p" + password
			}
			args = []string{"x", "-y", "-o+", passwordArg, "--", archivePath, filepath.Clean(extractedDir) + string(os.PathSeparator)}
		}
		err := runArchiveExtractor(ctx, exe, args, archivePath)
		if err == nil {
			return nil
		}
		failures = append(failures, fmt.Errorf("%s 兼容解压失败: %w", name, err))
		if isArchivePasswordRelatedError(err) || ctx.Err() != nil {
			break
		}
	}
	if len(failures) == 0 {
		return fmt.Errorf("未安装 RAR 兼容解压工具，请安装 unrar 或 unar 后重试: %w", exec.ErrNotFound)
	}
	return errors.Join(failures...)
}

func (s *ArchiveImportService) clearArchiveExtractedDir(extractedDir string) error {
	if err := os.RemoveAll(extractedDir); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("clear archive extraction dir: %w", err)
	}
	if err := os.MkdirAll(extractedDir, 0o755); err != nil {
		return fmt.Errorf("create archive extraction dir: %w", err)
	}
	return nil
}

func (s *ArchiveImportService) extractWithBsdtar(ctx context.Context, archivePath, extractedDir string) error {
	return runArchiveExtractor(ctx, "bsdtar", []string{"-xf", archivePath, "-C", extractedDir}, archivePath)
}

func (s *ArchiveImportService) extractWithSevenZip(ctx context.Context, archivePath, extractedDir, password string) error {
	exe := findArchiveExtractorCommand("7zz", "7z")
	if exe == "" {
		return exec.ErrNotFound
	}
	args := []string{"x", "-y", "-o" + extractedDir}
	if strings.TrimSpace(password) != "" {
		args = append(args, "-p"+password)
	}
	args = append(args, archivePath)
	return runArchiveExtractor(ctx, exe, args, archivePath)
}

func runArchiveExtractor(ctx context.Context, exe string, args []string, archivePath string) error {
	cmd := exec.CommandContext(ctx, exe, args...)
	var output archiveDiagnostic
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return archiveCommandError(fmt.Sprintf("extract %s with %s", archivePath, exe), err, output.String())
	}
	return nil
}

func findArchiveExtractorCommand(names ...string) string {
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil && strings.TrimSpace(path) != "" {
			return path
		}
	}
	return ""
}

// ExtractArchiveTo exposes the archive extractor to other import flows so they
// reuse the same 7zip/unrar/zip fallbacks instead of shelling out separately.
func (s *ArchiveImportService) ExtractArchiveTo(ctx context.Context, format, archivePath, extractedDir, password string) error {
	_, err := s.extractArchive(ctx, format, archivePath, extractedDir, password, archiveEncodingAuto)
	return err
}
