package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"video-server/internal/repository"
)

// AVSubtitleQueue 单独调度有状态的 M6 作业，不占用转码或下载队列的并发槽。
type AVSubtitleQueue struct {
	repo                           *repository.VideoRepository
	m6                             *avM6
	storageRoot, uploadRoot, spool string
	logger                         *slog.Logger
}

func NewAVSubtitleQueue(repo *repository.VideoRepository, root, uploads, tokenFile string, logger *slog.Logger) (*AVSubtitleQueue, error) {
	if tokenFile == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		tokenFile = filepath.Join(home, "deploy", "ai-video-subtitles", "access")
	}
	m, err := newAVM6(tokenFile)
	if err != nil {
		return nil, err
	}
	spool := filepath.Join(filepath.Dir(tokenFile), "admin-audio")
	if err = os.MkdirAll(spool, 0700); err != nil {
		return nil, err
	}
	return &AVSubtitleQueue{repo: repo, m6: m, storageRoot: filepath.Clean(root), uploadRoot: uploads, spool: spool, logger: logger}, nil
}

func (q *AVSubtitleQueue) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := q.repo.WithAVSubtitleWork(ctx, func(w repository.AVSubtitleWork) error { return q.step(ctx, w) }); err != nil && ctx.Err() == nil {
			q.logger.Warn("AV 字幕调度暂时中断", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

func (q *AVSubtitleQueue) step(ctx context.Context, w repository.AVSubtitleWork) error {
	// 本轮独占调度锁。清理上次崩溃留下的同任务临时音轨。
	if files, err := filepath.Glob(filepath.Join(q.spool, w.ID.String()+"-*.wav")); err == nil {
		for _, file := range files {
			_ = os.Remove(file)
		}
	}
	if w.Cleanup != "" {
		err := q.m6.cleanup(ctx, w.ID, w.Cleanup, w.ResultSHA)
		if err != nil && ctx.Err() == nil {
			q.logger.Warn("M6 字幕回执待重试", "job", w.ID, "err", err)
		}
		return q.repo.AVSubtitleCleaned(ctx, w.ID, err == nil)
	}
	if w.State == "cancelling" {
		return q.repo.StopAVSubtitle(ctx, w.ID, "")
	}
	work, stop := context.WithCancel(ctx)
	defer stop()
	// 提取时 FFmpeg 可能运行数分钟。取消、删除或停机时中断子进程及传输。
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-work.Done():
				return
			case <-t.C:
				active, err := q.repo.AVSubtitleRunning(work, w.ID)
				if err != nil || !active {
					stop()
					return
				}
			}
		}
	}()
	err := q.advance(work, w)
	if err == nil || work.Err() != nil {
		return nil
	}
	if errors.Is(err, errAVOffline) {
		return q.repo.AVSubtitleProgress(ctx, w.ID, "waiting", errAVOffline.Error())
	}
	// 不通过管理接口暴露路径、上游响应或数据库错误。
	q.logger.Warn("AV 字幕任务未完成", "job", w.ID, "err", err)
	msg := "处理失败，请检查片源和 M6 后重试"
	var safe avSubtitleError
	if errors.Is(err, repository.ErrAVSubtitleConflict) || errors.Is(err, errAVProtocol) || errors.As(err, &safe) {
		msg = err.Error()
	}
	return q.repo.StopAVSubtitle(ctx, w.ID, msg)
}

type avSubtitleError string

func (e avSubtitleError) Error() string { return string(e) }

func (q *AVSubtitleQueue) advance(ctx context.Context, w repository.AVSubtitleWork) error {
	ok, err := q.repo.AVSourceMatches(ctx, w)
	if err != nil {
		return err
	}
	if !ok {
		return repository.ErrAVSubtitleConflict
	}
	s, err := q.m6.state(ctx, w.ID, "state", nil, 0)
	if err != nil {
		return err
	}
	switch s.State {
	case "new", "uploading":
		return q.sendAudio(ctx, w)
	case "queued":
		return q.repo.AVSubtitleProgress(ctx, w.ID, "queued", "")
	case "running":
		note := ""
		if s.Parts > 0 && s.Stage == "haas" {
			note = fmt.Sprintf("已处理 %d / %d 段", s.Processed, s.Parts)
		}
		return q.repo.AVSubtitleProgress(ctx, w.ID, s.Stage, note)
	case "complete":
		if w.Stamp == "" || w.AudioSHA == "" {
			return errAVProtocol
		}
		return q.publish(ctx, w, s)
	case "failed":
		if s.Stage == "translate" {
			return avSubtitleError("M6 翻译失败，请检查翻译服务后重试")
		}
		return avSubtitleError("M6 识别失败，请检查音频后重试")
	case "cancel", "cancelled":
		return avSubtitleError("M6 已取消任务")
	default:
		return errAVProtocol
	}
}
