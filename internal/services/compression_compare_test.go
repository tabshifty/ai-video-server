package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"video-server/pkg/ffmpeg"
)

// TestCompressionComparison 只读显式指定的隔离样本，按文件名前缀区分业务类型。
func TestCompressionComparison(t *testing.T) {
	dir := os.Getenv("TRANSCODE_SAMPLE_DIR")
	if dir == "" {
		t.Skip("设置 TRANSCODE_SAMPLE_DIR 后运行硬件对照测试")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type measurement struct {
		size int64

		path string
	}
	type sample struct {
		id        uuid.UUID
		path, typ string
		probe     ffmpeg.VideoProbe
		result    [2]measurement
	}
	var items []*sample
	for _, f := range entries {
		if !f.Type().IsRegular() || strings.HasPrefix(f.Name(), ".") {
			continue
		}
		path := filepath.Join(dir, f.Name())
		p, e := ffmpeg.Probe(ctx, path)
		if e != nil || p.Width <= 0 {
			t.Errorf("无法读取样本 %s", f.Name())
			continue
		}
		typ, _, _ := strings.Cut(f.Name(), "-")
		switch typ {
		case "short", "drama", "av", "movie":
		default:
			typ = "movie"
		}
		items = append(items, &sample{id: uuid.New(), path: path, typ: typ, probe: p})
	}
	if len(items) == 0 {
		t.Fatal("没有可用样本")
	}
	for i := range [2]bool{} {
		s := NewTranscodeService(root)
		s.Legacy = i == 0
		started := time.Now()
		var wg sync.WaitGroup
		limit := make(chan struct{}, 2)
		for _, item := range items {
			limit <- struct{}{}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-limit }()
				start := time.Now()
				res, e := s.Process(ctx, item.id, item.path, item.typ, nil)
				if e != nil {
					t.Errorf("基线=%t %s 失败 %v", s.Legacy, filepath.Base(item.path), e)
					return
				}
				elapsed := time.Since(start).Seconds()
				n, e := RequiredRegularFileSize(res.TranscodedPath)
				if e != nil {
					t.Error(e)
					return
				}
				item.result[i] = measurement{n, res.TranscodedPath}
				m := res.Metadata["compression"].(map[string]any)
				t.Logf("基线=%t %s %v 输出 %d 字节，耗时 %.2fs，%.2fx，编码 %v ms，采样 %+v", s.Legacy, filepath.Base(item.path), m["mode"], n, elapsed, item.probe.Duration/elapsed, m["encode_ms"], m["samples"])
			}()
		}
		wg.Wait()
		t.Logf("基线=%t 批次耗时 %.2fs", s.Legacy, time.Since(started).Seconds())
	}
	var base, total int64
	failed := 0
	for _, item := range items {
		a, b := item.result[0], item.result[1]
		if a.size == 0 || b.size == 0 {
			failed++
			continue
		}
		base += a.size
		total += b.size
		if protectedColor(item.probe) {
			continue
		}
		for _, m := range item.result {
			score, e := ffmpeg.VMAF(ctx, item.path, m.path, item.probe.Duration*.4, 2, false, classifyResolutionTier(item.probe.Width, item.probe.Height) == resolutionTier4K)
			if e != nil {
				t.Error(e)
				continue
			}
			t.Logf("%s %d 字节 中段 VMAF %.2f", filepath.Base(item.path), m.size, score)
		}
	}
	if base > 0 {
		t.Logf("可比 %d，缺测 %d，基线 %d，新策略 %d，节省 %.2f%%", len(items)-failed, failed, base, total, 100*float64(base-total)/float64(base))
	}
}
