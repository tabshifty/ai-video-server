package services

import (
	"context"
	"sync"
	"sync/atomic"
)

// 浏览器接收下载后自行调度。文件检查跟随 worker 生命周期，不占用提交任务的执行槽。
type browserFileWatch struct {
	ctx     context.Context
	active  sync.Map     // 任务 ID -> struct{}
	started atomic.Int64 // 已出现文件且尚未完成的任务数
	wg      sync.WaitGroup
}

// StartBrowserFileWatch 在启动队列消费者前调用，停止消费者后再结束文件检查。
func (s *CloudDownloadService) StartBrowserFileWatch(parent context.Context) func() {
	ctx, cancel := context.WithCancel(parent)
	w := &browserFileWatch{ctx: ctx}
	s.browserFiles = w
	return func() {
		cancel()
		w.wg.Wait()
	}
}

func (s *CloudDownloadService) watchingBrowserFile(id int64) bool {
	if s.browserFiles == nil {
		return false
	}
	_, ok := s.browserFiles.active.Load(id)
	return ok
}

func (s *CloudDownloadService) watchBrowserFile(id int64, target localDownloadTarget, triggerErr error) {
	w := s.browserFiles
	if _, watching := w.active.LoadOrStore(id, struct{}{}); watching {
		return
	}
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		defer w.active.Delete(id)
		stop := s.startHeartbeat(w.ctx, id)
		defer stop()
		if err := s.finishLocalDownload(w.ctx, id, target, triggerErr); err != nil {
			s.logWarn("115 浏览器下载结果保存失败，等待对账", "task_id", id, "error", err)
		}
	}()
}
