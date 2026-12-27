package services

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// FollowLogRotation 只跟随启动时已由 launchd 等重定向到配置日志的输出。
func FollowLogRotation(ctx context.Context, mode, serverLogPath string) {
	outputs := logOutputs(mode, serverLogPath, os.Stdout, os.Stderr)
	if len(outputs) == 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				for i := range outputs {
					outputs[i].reopenIfRotated()
				}
			}
		}
	}()
}

type logOutput struct {
	path    string
	stream  *os.File
	current os.FileInfo
}

func logOutputs(mode, serverLogPath string, streams ...*os.File) []logOutput {
	path := serverLogPath
	if mode == "worker" {
		path = filepath.Join(filepath.Dir(serverLogPath), "worker.log")
	} else if mode != "server" {
		return nil
	}
	target, err := os.Lstat(path)
	if err != nil || !target.Mode().IsRegular() {
		return nil
	}
	var outputs []logOutput
	for _, stream := range streams {
		if info, err := stream.Stat(); err == nil && os.SameFile(info, target) {
			outputs = append(outputs, logOutput{path, stream, info})
		}
	}
	return outputs
}

func (out *logOutput) reopenIfRotated() {
	target, err := os.Lstat(out.path)
	if err != nil || !target.Mode().IsRegular() || os.SameFile(out.current, target) {
		return
	}
	// 轮转期间可能暂时没有新文件。由 newsyslog 创建并设置权限，失败时保留旧输出供下次重试。
	next, err := os.OpenFile(out.path, os.O_WRONLY|os.O_APPEND|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return
	}
	defer next.Close()
	if info, err := next.Stat(); err != nil || !os.SameFile(info, target) {
		return
	}
	if info, err := out.stream.Stat(); err != nil || !os.SameFile(info, out.current) {
		return
	}
	// 原子替换描述符，已有的 Gin、slog 及标准错误写入者继续使用原来的 *os.File。
	if unix.Dup2(int(next.Fd()), int(out.stream.Fd())) == nil {
		out.current = target
	}
}
