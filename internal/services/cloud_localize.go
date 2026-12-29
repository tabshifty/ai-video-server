package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/repository"
	"video-server/pkg/ffmpeg"
)

// 每个 worker 串行处理显式请求的转本地任务。播放流量优先，后台只占一个取片槽。
func RunCloudLocalizer(ctx context.Context, repo *repository.VideoRepository, d *cloud.Drive, root string, logger *slog.Logger) {
	for ctx.Err() == nil {
		if !d.Guard().Wait(ctx) {
			return
		}
		id, attempt, err := repo.ClaimCloudCopy(ctx)
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
				logger.Warn("读取云端转本地任务失败", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Second):
				continue
			}
		}
		if err := localizeVideo(ctx, repo, d, root, id, attempt); err != nil {
			logger.Warn("转本地未完成，保留云端视频", "video_id", id, "error", err)
			if ctx.Err() == nil {
				_ = repo.TouchCloudCopy(ctx, id, attempt, true)
			}
		}
	}
}

type segmentReader interface {
	Read(context.Context, cloud.DriveFile, int) (*cloud.Playlist, []byte, error)
}

func localizeVideo(parent context.Context, repo *repository.VideoRepository, d segmentReader, root string, id, attempt uuid.UUID) error {
	ctx, cancel := context.WithTimeout(parent, 12*time.Hour)
	defer cancel()
	f, err := repo.CloudSource(ctx, id)
	if err != nil {
		return err
	}
	dir := filepath.Join(root, "videos", id.String())
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	path := filepath.Join(dir, "cloud-"+attempt.String()+".mp4")
	published := false
	defer func() {
		if !published {
			_ = os.Remove(path)
		}
	}()
	next := time.Now()
	probe, err := encodeCloud(ctx, d, f, path, func() error {
		if time.Now().Before(next) {
			return nil
		}
		next = time.Now().Add(time.Minute)
		return repo.TouchCloudCopy(ctx, id, attempt, false)
	})
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if err = repo.PublishCloudCopy(ctx, id, attempt, path, info.Size(), int(probe.Duration+0.5), probe.Width, probe.Height); err != nil {
		// 连接在提交时断开也可能已经生效。保留文件，避免删除已切换的播放源。
		published = errors.Is(err, repository.ErrCloudPublishUncertain)
		return err
	}
	published = true
	return nil
}

// 仅接受完整点播清单。ffmpeg 只读取管道，不接触上游网址、凭证或本地输入路径。
func encodeCloud(ctx context.Context, d segmentReader, f cloud.DriveFile, path string, heartbeat func() error) (ffmpeg.VideoProbe, error) {
	var empty ffmpeg.VideoProbe
	manifest, _, err := d.Read(ctx, f, -1)
	if err != nil {
		return empty, err
	}
	if !strings.Contains(manifest.Text, "#EXT-X-ENDLIST") || len(manifest.Parts) == 0 {
		return empty, errors.New("需要完整点播清单")
	}
	var expected float64
	var count int
	for _, line := range strings.Split(manifest.Text, "\n") {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), "#EXTINF:")
		if !ok {
			continue
		}
		seconds, _, _ := strings.Cut(value, ",")
		duration, err := strconv.ParseFloat(seconds, 64)
		if err != nil || duration <= 0 || math.IsNaN(duration) || math.IsInf(duration, 0) {
			return empty, errors.New("分片时长无效")
		}
		expected += duration
		count++
	}
	if count != len(manifest.Parts) {
		return empty, errors.New("分片时长不完整")
	}
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-xerror", "-protocol_whitelist", "pipe", "-f", "mpegts", "-i", "pipe:0", "-map", "0:v:0", "-map", "0:a:0?", "-c:v", "libx264", "-preset", "veryfast", "-crf", "19", "-pix_fmt", "yuv420p", "-c:a", "aac", "-video_track_timescale", ffmpeg.MP4VideoTimescale, "-movflags", "+faststart", "-n", path)
	input, err := cmd.StdinPipe()
	if err != nil {
		return empty, err
	}
	if err = cmd.Start(); err != nil {
		return empty, err
	}
	for i := range manifest.Parts {
		if err = heartbeat(); err != nil {
			break
		}
		p, buf, e := readLocalPart(ctx, d, f, i, heartbeat)
		if e != nil {
			err = e
			break
		}
		if p.Text != manifest.Text {
			err = errors.New("清单变化，取消转本地")
			break
		}
		if _, err = input.Write(buf); err != nil {
			break
		}
	}
	input.Close()
	end := cmd.Wait()
	if err != nil {
		return empty, err
	}
	if end != nil {
		return empty, fmt.Errorf("本地转码失败: %w", end)
	}
	probe, err := ffmpeg.Probe(ctx, path)
	if err != nil {
		return empty, err
	}
	if probe.Width <= 0 || probe.Height <= 0 || probe.Duration <= 0 {
		return empty, errors.New("输出视频无效")
	}
	if math.Abs(probe.Duration-expected) > 2 {
		return empty, errors.New("输出时长与播放清单不符")
	}
	return probe, ffmpeg.CheckSegments(ctx, path, probe)
}

// 本地转码沿用网页端混流。按分片计费和控制平均速率，分片之间让行，避免丢弃已读数据。
func readLocalPart(ctx context.Context, d segmentReader, f cloud.DriveFile, i int, heartbeat func() error) (*cloud.Playlist, []byte, error) {
	live, ok := d.(*cloud.Drive)
	if !ok || live.Guard() == nil {
		return d.Read(ctx, f, i)
	}
	const ceiling = 32 << 20
	l, err := live.Guard().Take(ctx, "转本地", ceiling, heartbeat)
	if err != nil {
		return nil, nil, err
	}
	start := time.Now()
	p, data, err := d.Read(ctx, f, i)
	n := int64(len(data))
	if err != nil {
		if cloud.RiskStop(err) {
			live.Observe(ctx, err)
		}
		// 浏览器中断时已接收字节数未知，按本次上限保守计费。
		return nil, nil, errors.Join(err, l.End(ceiling))
	}
	if l.BytesPerSecond > 0 {
		until := start.Add(time.Duration(n) * time.Second / time.Duration(l.BytesPerSecond))
		for time.Now().Before(until) {
			delay := time.Until(until)
			if delay > 10*time.Second {
				delay = 10 * time.Second
			}
			select {
			case <-ctx.Done():
				return nil, nil, errors.Join(ctx.Err(), l.End(n))
			case <-time.After(delay):
			}
			if !l.Active(ctx) {
				break
			}
			if e := heartbeat(); e != nil {
				return nil, nil, errors.Join(e, l.End(n))
			}
		}
	}
	return p, data, l.End(n)
}
