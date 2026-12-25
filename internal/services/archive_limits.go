package services

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

type archiveProgressKey struct{}

func withArchiveProgress(ctx context.Context, report func(doneBytes, totalBytes, doneEntries, totalEntries int64)) context.Context {
	return context.WithValue(ctx, archiveProgressKey{}, report)
}

// 以整个递归树为单位计量，解开后已移除的嵌套压缩包也计入累计写入量。
const (
	archiveMaxEntries  = 100_000
	archiveMaxBytes    = 1 << 40
	archiveDiskReserve = 1 << 30
)

type archiveUsage struct {
	bytes, entries int64
}

func (u archiveUsage) check() error {
	if u.entries > archiveMaxEntries {
		return fmt.Errorf("解压条目超过 %d 个（含目录）", archiveMaxEntries)
	}
	if u.bytes > archiveMaxBytes {
		return fmt.Errorf("累计解压容量超过 1 TiB")
	}
	return nil
}

func (u archiveUsage) report(ctx context.Context, total archiveUsage) {
	if report, _ := ctx.Value(archiveProgressKey{}).(func(int64, int64, int64, int64)); report != nil {
		report(u.bytes, total.bytes, u.entries, total.entries)
	}
}

func checkArchiveFreeSpace(dir string, need int64) error {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(dir, &fs); err != nil {
		return fmt.Errorf("查询解压目标可用空间失败: %w", err)
	}
	free := uint64(fs.Bavail) * uint64(fs.Bsize)
	if free < uint64(need)+archiveDiskReserve {
		return fmt.Errorf("解压目标可用空间不足，需写入 %d 字节、预留 1 GiB，当前可用 %d 字节", need, free)
	}
	return nil
}

// 7zz、unrar 等直接写入磁盘。定时核查目录增长和剩余空间，结束时再完整检查一次。
func (state *archiveExtractState) external(ctx context.Context, dir string, extract func(context.Context) error) error {
	if err := checkArchiveFreeSpace(dir, 0); err != nil {
		return err
	}
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- extract(child) }()
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		final := false
		select {
		case err := <-finished:
			if err != nil {
				return err
			}
			final = true
		case <-tick.C:
		}
		usage, err := state.usage.measure(ctx, dir, final)
		if err == nil {
			err = checkArchiveFreeSpace(dir, 0)
		}
		if err != nil {
			if !final {
				cancel()
				<-finished
			}
			return err
		}
		if final {
			state.usage = usage
			usage.report(ctx, usage)
			return nil
		}
		usage.report(ctx, archiveUsage{})
	}
}

func (u archiveUsage) measure(ctx context.Context, dir string, final bool) (archiveUsage, error) {
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if !final && os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if path == dir {
			return nil
		}
		u.entries++
		if !d.IsDir() {
			info, err := d.Info()
			if !final && os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("解压结果含链接或特殊文件")
			}
			if info.Size() > archiveMaxBytes {
				return fmt.Errorf("单个文件解压容量超过 1 TiB")
			}
			u.bytes += info.Size()
		}
		return u.check()
	})
	return u, err
}

// 持续排空命令输出，但只保存有限的诊断信息。
type archiveDiagnostic struct{ buf bytes.Buffer }

func (d *archiveDiagnostic) String() string { return d.buf.String() }

func (d *archiveDiagnostic) Write(b []byte) (int, error) {
	n := min(len(b), 64*1024-d.buf.Len())
	_, _ = d.buf.Write(b[:n])
	return len(b), nil
}
