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
func (s *CloudDownloadService) guardedDownload(ctx context.Context, task models.CloudDownloadTask, pick string, target localDownloadTarget, ticket uuid.UUID) (retErr error) {
	stage, reason, status := "核对下载文件", "", 0
	var transferErr error
	defer func() {
		if s.logger == nil || (reason == "" && retErr == nil) || ctx.Err() == context.Canceled {
			return
		}
		cause := errors.Join(transferErr, retErr)
		switch {
		case errors.Is(cause, syscall.ENOSPC):
			reason = "本地磁盘空间不足"
		case errors.Is(cause, os.ErrPermission):
			reason = "本地目录或文件权限不足"
		case errors.Is(cause, syscall.EWOULDBLOCK):
			reason = "续传文件已被占用"
		case reason == "":
			reason = stage + "失败"
		}
		fields := cloudFailureFields(ctx, s.client.Guard, "单个下载任务", stage, reason, status)
		s.logWarn("115 本地下载中断", append(fields, "task_id", task.ID, "retry_count", task.RetryCount)...)
	}()
	if target.size == nil || *target.size <= 0 || task.CloudFileID == "" || task.CloudUserID == "" || pick == "" {
		reason = "无法核对文件身份或大小，已保护性暂停，请从网盘核实文件"
		return s.block(ctx, task.ID, models.CloudBlockedNeedsAttention, reason)
	}
	f := cloud.DriveFile{ID: task.CloudFileID, Account: task.CloudUserID, Pick: pick, Name: target.name, Size: *target.size}
	if s.downloadDir == "" || filepath.Base(f.Name) != f.Name || f.Name == "." || f.Name == ".." || f.Name == "" {
		reason = "下载文件名或目录无效"
		return s.fail(ctx, task.ID, reason)
	}
	stage = "打开本地续传文件"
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
		reason = "本地续传文件异常，请核对下载目录"
		return s.fail(ctx, task.ID, reason)
	}
	stage = "更新下载状态"
	if err = s.repo.SetStatus(ctx, task.ID, models.CloudDownloadDownloading, "", ""); err != nil {
		return err
	}
	stage = "续传原文件"
	err = s.client.Download(ctx, f, info.Size(), file)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		reason = "本轮下载超时，保留进度等待续传"
	}
	if errors.Is(err, cloudguard.ErrBudget) || ctx.Err() != nil {
		return nil
	} // 协调器重投后从已校验的同一文件继续
	if err != nil {
		var transfer *cloud.DownloadError
		if errors.As(err, &transfer) {
			stage = transfer.Stage
		}
		transferErr = err
		reason, status = cloud.PlaybackFailureReason(err), cloud.HTTPStatus(err)
		return s.block(ctx, task.ID, models.CloudBlockedNeedsAttention, "受保护下载中断，已保留续传进度，请检查文件和登录状态后重试")
	}
	stage = "同步本地文件"
	if err = file.Sync(); err != nil {
		return err
	}
	stage = "发布本地文件"
	path, err := publishGuarded(s.downloadDir, tmp, f.Name, task.ID, f.Size)
	if err != nil {
		return err
	}
	stage = "保存下载结果"
	if err = s.completeDownload(ctx, task.ID, path); err != nil {
		return err
	}
	stage = "清理续传文件"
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
