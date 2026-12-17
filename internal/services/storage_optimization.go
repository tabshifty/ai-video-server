package services

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"

	"video-server/internal/models"
	"video-server/pkg/ffmpeg"
)

// StorageEstimate 仅估算两档编码的空间收益。画质不过关时实际节省为零。
type StorageEstimate struct {
	ConvertsSDR bool   `json:"converts_sdr"`
	Revision    string `json:"revision"`
	InputBytes  int64  `json:"input_bytes"`
	MinSaving   int64  `json:"min_saving"`
	MaxSaving   int64  `json:"max_saving"`
	Codec       string `json:"codec"`
	Rates       []int  `json:"rates_kbps"`
	RetryLimit  int    `json:"max_retry_kbps"`
}

func (s *TranscodeService) storageEstimate(p ffmpeg.VideoProbe, typ string, size int64) (StorageEstimate, error) {
	var preview StorageEstimate
	if s.Legacy {
		return preview, fmt.Errorf("旧编码策略下不能优化存量文件")
	}
	if p.Width <= 0 || p.Height <= 0 || p.Rotation%90 != 0 || p.FPS <= 0 {
		return preview, fmt.Errorf("无法确认视频尺寸、方向或帧率，保留原文件")
	}
	if p.Duration < 1800 {
		return preview, fmt.Errorf("仅支持至少 30 分钟的长视频")
	}
	if p.VideoTracks != 1 || p.OtherTracks != 0 || p.AudioTrackCount > 1 {
		return preview, fmt.Errorf("含封面、附加轨道或内嵌字幕，保留原文件")
	}
	if protectedColor(p) && normalizeVideoType(typ) != "short" {
		return preview, fmt.Errorf("高位深或广色域视频保留原画，暂不支持二次压缩")
	}
	d, e := s.chooseCompression(p, typ, false)
	if e != nil {
		return preview, e
	}
	if (!d.compatible && d.opts.SDRFilter == "") || d.opts.CopyVideo || len(d.trialRates) == 0 {
		return preview, fmt.Errorf("播放兼容性未确认或预计收益不足，保留原文件")
	}
	if p.AudioTrackCount > 0 && (!d.opts.CopyAudio || p.AudioKbps <= 0 || p.AudioStreamIndex == nil) {
		return preview, fmt.Errorf("无法确认无损保留音轨，已跳过")
	}
	saving := func(k int) int64 { return size - int64(float64(k+p.AudioKbps)*125*p.Duration) }
	preview = StorageEstimate{ConvertsSDR: d.opts.SDRFilter != "", InputBytes: size, Codec: d.profile.PlaybackCodec, Rates: d.trialRates, RetryLimit: d.retryLimit,
		MaxSaving: saving(d.trialRates[0]), MinSaving: saving(d.retryLimit)}
	if !savesEnough(size, size-preview.MinSaving) {
		return StorageEstimate{}, fmt.Errorf("预计节省不足 10%%")
	}
	return preview, nil
}

func (s *TranscodeService) PreviewStorage(ctx context.Context, v models.Video) (StorageEstimate, error) {
	var empty StorageEstimate
	if v.Status != "ready" || SourcePlaybackPathFromMetadata(v.Metadata) != "" || CheckVideoOwnedPath(s.storageRoot, v.ID, v.TranscodedPath) != nil {
		return empty, fmt.Errorf("只支持可播放且存储在独占目录的普通主文件")
	}
	var meta struct {
		Compression struct {
			Mode      string `json:"mode"`
			Optimized string `json:"optimized_from"`
			Retryable bool   `json:"retryable"`
		} `json:"compression"`
		Cleanup json.RawMessage `json:"transcode_cleanup"`
	}
	if len(v.Metadata) > 0 && json.Unmarshal(v.Metadata, &meta) != nil {
		return empty, fmt.Errorf("无法确认当前视频的压缩记录")
	}
	if len(meta.Cleanup) > 0 {
		return empty, fmt.Errorf("请等待上一次文件清理完成")
	}
	if meta.Compression.Mode == "hardware" || meta.Compression.Mode == "compatibility" || (meta.Compression.Optimized != "" && !meta.Compression.Retryable) {
		return empty, fmt.Errorf("此文件已有压缩或优化记录，跳过重复处理")
	}
	stat, e := os.Lstat(v.TranscodedPath)
	if e != nil || !stat.Mode().IsRegular() || stat.Size() <= 0 {
		return empty, fmt.Errorf("无法读取主播放文件")
	}
	p, e := ffmpeg.Probe(ctx, v.TranscodedPath)
	if e != nil {
		return empty, fmt.Errorf("无法探测主播放文件")
	}
	preview, e := s.storageEstimate(p, v.Type, stat.Size())
	if e != nil {
		return empty, e
	}
	preview.Revision = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("space-v2|%s|%s|%s|%d|%d|%s|%v|%d|%t", v.ID, v.Type, v.TranscodedPath, stat.Size(), stat.ModTime().UnixNano(), preview.Codec, preview.Rates, preview.RetryLimit, preview.ConvertsSDR))))
	return preview, nil
}

func (s *TranscodeService) OptimizeStorage(ctx context.Context, v models.Video, preview StorageEstimate, progress func(TranscodeProgress)) (TranscodeResult, error) {
	result, err := s.prepare(ctx, v.ID, v.TranscodedPath, v.Type, false, &preview, progress)
	if err == nil {
		result.Metadata["compression"].(map[string]any)["optimized_from"] = preview.Revision
	}
	return result, err
}
