package services

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/cloudguard"
	"video-server/internal/models"
)

// A hidden, task-specific partial is never matched as a completed browser file.
func (s *CloudDownloadService) guardedDownload(ctx context.Context, task models.CloudDownloadTask, pick string, target localDownloadTarget, ticket uuid.UUID) error {
	if target.size == nil || *target.size <= 0 || task.CloudFileID == "" || task.CloudUserID == "" || pick == "" {
		return s.block(ctx, task.ID, models.CloudBlockedNeedsAttention, "无法核对文件身份或大小，已保护性暂停，请从网盘核实文件")
	}
	f := cloud.DriveFile{ID: task.CloudFileID, Account: task.CloudUserID, Pick: pick, Name: target.name, Size: *target.size}
	if s.downloadDir == "" || filepath.Base(f.Name) != f.Name || f.Name == "." || f.Name == ".." || f.Name == "" {
		return s.fail(ctx, task.ID, "下载文件名或目录无效")
	}
	if err := os.MkdirAll(s.downloadDir, 0755); err != nil {
		return err
	}
	key := sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%s/%s/%d", ticket, f.Account, f.ID, pick, f.Size)))
	tmp := filepath.Join(s.downloadDir, fmt.Sprintf(".guard-%x.part", key[:16]))
	file, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_APPEND|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	if err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > f.Size {
		return s.fail(ctx, task.ID, "本地续传文件异常，请核对下载目录")
	}
	if err = s.repo.SetStatus(ctx, task.ID, models.CloudDownloadDownloading, "", ""); err != nil {
		return err
	}
	err = s.client.Download(ctx, f, info.Size(), file)
	if errors.Is(err, cloudguard.ErrBudget) || ctx.Err() != nil {
		return nil
	} // 协调器重投后从已校验的同一文件继续
	if err != nil {
		return s.block(ctx, task.ID, models.CloudBlockedNeedsAttention, "受保护下载中断，已保留续传进度，请检查文件和登录状态后重试")
	}
	if err = file.Sync(); err != nil {
		return err
	}
	path, err := publishGuarded(s.downloadDir, tmp, f.Name, task.ID, f.Size)
	if err != nil {
		return err
	}
	if err = s.completeDownload(ctx, task.ID, path); err != nil {
		return err
	}
	return os.Remove(tmp)
}

// Link provides no-replace semantics even if a native download finishes concurrently.
func publishGuarded(root, tmp, name string, id, size int64) (string, error) {
	info, err := os.Lstat(tmp)
	if err != nil || !info.Mode().IsRegular() || info.Size() != size || filepath.Base(name) != name {
		return "", errors.New("下载文件核对失败")
	}
	for _, n := range []string{name, fmt.Sprintf("115-%d-%s", id, name)} {
		path := filepath.Join(root, n)
		if err = os.Link(tmp, path); err == nil {
			return path, nil
		}
		if other, e := os.Lstat(path); e == nil && os.SameFile(info, other) {
			return path, nil
		}
		if !os.IsExist(err) {
			return "", err
		}
	}
	return "", errors.New("下载目录有同名文件，请核对后继续")
}
