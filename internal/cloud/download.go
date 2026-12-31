package cloud

import (
	"context"
	"errors"
	"io"
	"time"

	"video-server/internal/cloudguard"
)

// DownloadError 仅补充由服务端指定的阶段，错误原文不用于日志。
type DownloadError struct {
	Stage string
	cause error
}

func (e *DownloadError) Error() string { return e.Stage + "失败" }
func (e *DownloadError) Unwrap() error { return e.cause }

// Download streams an authenticated, identified item (including archives).
// Every range reuses OriginalSource's strict identity, size and 206 checks.
func (c *Client) Download(ctx context.Context, f DriveFile, pos int64, w io.Writer) error {
	if !f.regular() || f.Size <= 0 || c.Guard == nil {
		return errors.New("缺少可核对的网盘文件身份或大小")
	}
	var src *OriginalSource
	if pos < 0 || pos > f.Size {
		return errors.New("本地续传长度异常")
	}
	for pos < f.Size {
		if !c.Guard.Wait(ctx) {
			return ctx.Err()
		}
		if src == nil || src.Expired() {
			session, state, err := c.EnsureSession(ctx)
			if err != nil {
				return &DownloadError{"验证 115 登录", err}
			}
			if state.UserID != f.Account {
				session.Close()
				return &DownloadError{"核对文件账号", errDriveAccount}
			}
			src, err = loadOriginal(ctx, session, f)
			session.Close()
			if err != nil {
				c.observe(ctx, err)
				return &DownloadError{"获取原文件地址", err}
			}
		}
		// Bound read duration even at the lowest configured rate.
		state, err := c.Guard.State(ctx)
		if err != nil {
			return &DownloadError{"读取账号保护设置", err}
		}
		chunk := int64(8 << 20)
		if cfg := state.Config; cfg.Enabled {
			chunk = min(chunk, int64(cfg.Mbps*125000/cfg.Concurrency)*45, int64(cfg.DailyGB)*1e9-state.Used-state.Reserved)
			if chunk <= 0 {
				return cloudguard.ErrBudget
			}
		}
		end := min(pos+chunk, f.Size)
		r, err := src.Open(ctx, pos, end-1)
		if errors.Is(err, cloudguard.ErrWait) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(5 * time.Second):
				continue
			}
		}
		if err != nil {
			return &DownloadError{"请求原文件分段", err}
		}
		n, err := io.CopyN(w, r, end-pos)
		pos += n
		if e := r.Close(); e != nil {
			return &DownloadError{"结束原文件分段", e}
		}
		if errors.Is(err, cloudguard.ErrWait) {
			continue
		}
		if err != nil {
			return &DownloadError{"传输原文件分段", err}
		}
	}
	return nil
}
