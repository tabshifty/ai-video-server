package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"

	"github.com/google/uuid"
	"video-server/internal/cloud"
)

type EmbeddedTrack struct {
	Index int    `json:"index"`
	Codec string `json:"codec_name"`
	Tags  struct {
		Language string `json:"language"`
		Title    string `json:"title"`
	} `json:"tags"`
	Output string `json:"output"`
}

const maxExtractSource = 128 << 20

func probeTracks(ctx context.Context, src io.Reader, size int64) ([]EmbeddedTrack, error) {
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "pipe", "-select_streams", "s", "-show_entries", "stream=index,codec_name:stream_tags=language,title", "-of", "json", "pipe:0")
	cmd.Stdin = io.LimitReader(src, 12<<20)
	var result struct{ Streams []EmbeddedTrack }
	out, err := cmd.Output()
	if err != nil || json.Unmarshal(out, &result) != nil {
		return nil, errors.New("文件头无法解析，请在 TV 切到原画查看内嵌轨道")
	}
	for i, t := range result.Streams {
		if size > maxExtractSource {
			continue
		}
		switch t.Codec {
		case "hdmv_pgs_subtitle":
			result.Streams[i].Output = "sup"
		case "ass", "ssa":
			result.Streams[i].Output = "ass"
		case "subrip", "webvtt", "mov_text", "text":
			result.Streams[i].Output = "vtt"
		}
	}
	return result.Streams, nil
}

type subtitleBuffer struct {
	bytes.Buffer
	limit int
}

func (b *subtitleBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, errors.New("字幕过大")
	}
	return b.Buffer.Write(p)
}

func extractTrack(ctx context.Context, src io.Reader, size int64, t EmbeddedTrack) ([]byte, error) {
	codec, mux, limit := "webvtt", "webvtt", maxSubtitleUploadSize
	switch t.Output {
	case "sup":
		codec, mux, limit = "copy", "sup", 128<<20
	case "ass":
		codec, mux = "ass", "ass"
	case "vtt":
	default:
		return nil, errors.New("当前轨道请在 TV 原画模式选择")
	}
	input := &io.LimitedReader{R: src, N: size}
	buf := &subtitleBuffer{limit: limit}
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-xerror", "-protocol_whitelist", "pipe", "-i", "pipe:0", "-map", "0:"+strconv.Itoa(t.Index), "-c:s", codec, "-f", mux, "pipe:1")
	cmd.Stdin = input
	cmd.Stdout = buf
	if err := cmd.Run(); err != nil || buf.Len() == 0 || input.N != 0 {
		return nil, errors.New("无法完整提取该轨道，请切换原画播放")
	}
	return buf.Bytes(), nil
}

func (s *SubtitleService) CloudEmbedded(ctx context.Context, d *cloud.Drive, id uuid.UUID, file cloud.DriveFile, action string, index *int) ([]EmbeddedTrack, error) {
	failed := errors.New("无法读取 115 原片，请检查登录状态及原文件")
	if err := d.InspectVideo(ctx, &file); err != nil {
		return nil, failed
	}
	src, err := d.Original(ctx, file)
	if err != nil {
		return nil, failed
	}
	length := src.Size
	if length > 12<<20 {
		length = 12 << 20
	}
	head, err := src.Open(ctx, 0, length-1)
	if err != nil {
		return nil, failed
	}
	tracks, err := probeTracks(ctx, head, src.Size)
	head.Close()
	if err == nil {
		if e := s.repo.RecordSubtitleProbe(ctx, id, file, len(tracks)); e != nil {
			return nil, errors.New("保存探测结果失败，请刷新后重试")
		}
	}
	if err != nil || action == "probe" {
		return tracks, err
	}
	for _, t := range tracks {
		if index == nil || t.Index != *index || t.Output == "" {
			continue
		}
		key := sidecarKey(file, cloud.DriveFile{ID: fmt.Sprintf("embedded:%d", t.Index)})
		skip, err := s.repo.SkipSidecar(ctx, id, key, true)
		if err != nil {
			return nil, failed
		}
		if skip {
			return tracks, nil
		}
		body, err := src.Open(ctx, 0, src.Size-1)
		if err != nil {
			return nil, failed
		}
		defer body.Close()
		data, err := extractTrack(ctx, body, src.Size, t)
		if err != nil {
			return nil, err
		}
		label := fmt.Sprintf("内嵌 %d · %s %s", t.Index, t.Tags.Language, t.Tags.Title)
		_, err = s.saveReader(ctx, id, "track."+t.Output, int64(len(data)), bytes.NewReader(data), t.Tags.Language, label, false, &sidecarBinding{video: file, key: key, manual: true, embeddedIndex: &t.Index})
		if err != nil {
			return nil, errors.New("保存字幕失败，请检查轨道格式")
		}
		return tracks, nil
	}
	return nil, errors.New("该轨道仅支持原画选轨")
}
