package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"video-server/internal/models"
	"video-server/internal/repository"
)

type avAudio struct {
	Bytes   int64   `json:"bytes"`
	Seconds float64 `json:"seconds"`
	Offset  float64 `json:"offset"`
	SHA     string  `json:"sha256"`
}
type avMedia struct {
	path, stamp     string
	track           int
	seconds, offset float64
}
type avStream struct {
	Index int               `json:"index"`
	Type  string            `json:"codec_type"`
	Start string            `json:"start_time"`
	Tags  map[string]string `json:"tags"`
}

func avAudioStream(streams []avStream) (avStream, error) {
	var all, jp []avStream
	for _, v := range streams {
		if v.Type != "audio" {
			continue
		}
		all = append(all, v)
		switch strings.ToLower(v.Tags["language"]) {
		case "ja", "jpn", "jp":
			jp = append(jp, v)
		}
	}
	if len(all) == 1 {
		return all[0], nil
	}
	if len(jp) == 1 {
		return jp[0], nil
	}
	return avStream{}, avSubtitleError("无音轨或无法确定唯一日语音轨")
}
func underAVRoot(root, path string) bool {
	if root == "" {
		return false
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	base, err = filepath.Abs(base)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(base, path)
	return err == nil && filepath.IsLocal(rel) && rel != "."
}
func (q *AVSubtitleQueue) media(ctx context.Context, w repository.AVSubtitleWork) (avMedia, error) {
	var m avMedia
	file, err := filepath.Abs(w.Path)
	if err != nil {
		return m, err
	}
	p, err := filepath.EvalSymlinks(file)
	if err != nil {
		return m, avSubtitleError("本地原片不可读，请检查存储盘")
	}
	// 旧片库使用迁移前的根目录。仅接受服务端数据库记录与受管目录组合。
	if !underAVRoot(q.storageRoot, p) && !underAVRoot(q.uploadRoot, p) &&
		!(q.storageRoot == "/Volumes/large/videos" && underAVRoot(filepath.Join("/Volumes/large/video-server-storage/videos", w.VideoID.String()), p)) {
		return m, avSubtitleError("片源不在本地视频目录")
	}
	info, err := os.Stat(p)
	if err != nil || !info.Mode().IsRegular() {
		return m, avSubtitleError("本地原片不可用")
	}
	var data struct {
		Streams []avStream
		Format  struct {
			Start    string `json:"start_time"`
			Duration string
		}
	}
	probe, stop := context.WithTimeout(ctx, 90*time.Second)
	defer stop()
	b, err := exec.CommandContext(probe, "ffprobe", "-v", "error", "-protocol_whitelist", "file", "-show_entries", "format=duration,start_time:stream=index,codec_type,start_time:stream_tags=language", "-of", "json", p).Output()
	if err != nil || json.Unmarshal(b, &data) != nil {
		return m, avSubtitleError("无法读取本地原片的音轨信息")
	}
	stream, err := avAudioStream(data.Streams)
	if err != nil {
		return m, err
	}
	m.path = p
	m.track = stream.Index
	start, _ := strconv.ParseFloat(data.Format.Start, 64)
	pos, _ := strconv.ParseFloat(stream.Start, 64)
	m.offset = pos - start
	m.seconds, err = strconv.ParseFloat(data.Format.Duration, 64)
	if err != nil || !(m.seconds > 1 && m.seconds <= 43200 && math.Abs(m.seconds-float64(w.Duration)) <= 2 && math.Abs(m.offset) < 10) {
		return m, avSubtitleError("片源时长或音轨时间与视频记录不符")
	}
	m.stamp = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d|%d|%f|%f", p, info.Size(), info.ModTime().UnixNano(), m.track, m.offset, m.seconds))))
	if w.Stamp != "" && m.stamp != w.Stamp {
		return m, repository.ErrAVSubtitleConflict
	}
	return m, nil
}

func (q *AVSubtitleQueue) sendAudio(ctx context.Context, w repository.AVSubtitleWork) error {
	if err := q.repo.AVSubtitleProgress(ctx, w.ID, "extract", ""); err != nil {
		return err
	}
	src, err := q.media(ctx, w)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(q.spool, w.ID.String()+"-*.wav")
	if err != nil {
		return avSubtitleError("无法创建临时音频，请检查磁盘空间")
	}
	defer os.Remove(f.Name())
	defer f.Close()
	sub, cancel := context.WithTimeout(ctx, 40*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(sub, "ffmpeg", "-nostdin", "-threads", "2", "-v", "error", "-protocol_whitelist", "file", "-i", src.path, "-map", "0:"+strconv.Itoa(src.track),
		"-vn", "-sn", "-dn", "-map_metadata", "-1", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", "-f", "wav", "-y", f.Name())
	if err = cmd.Run(); err != nil {
		return avSubtitleError("提取日语音频失败，请检查片源及存储空间")
	}
	hash := sha256.New()
	n, err := io.Copy(hash, f)
	if err != nil || n <= 100 || n > 1500000000 || math.Abs(float64(n)/32000+src.offset-src.seconds) > 2.01 {
		return avSubtitleError("音频校验未通过，请检查时长和音轨")
	}
	w.Stamp = src.stamp
	w.AudioSHA = fmt.Sprintf("%x", hash.Sum(nil))
	if _, err = q.media(ctx, w); err != nil {
		return err
	}
	if err = q.repo.BindAVAudio(ctx, w); err != nil {
		return err
	}
	return q.m6.upload(ctx, w.ID, f, avAudio{n, src.seconds, src.offset, w.AudioSHA}, func(percent int) error {
		return q.repo.AVSubtitleProgress(ctx, w.ID, "upload", fmt.Sprintf("已传输 %d%%", percent))
	})
}

var avTime = regexp.MustCompile(`^(\d{2}):([0-5]\d):([0-5]\d),(\d{3}) --> (\d{2}):([0-5]\d):([0-5]\d),(\d{3})$`)
var avInvalidText = regexp.MustCompile(`[ぁ-ヿｦ-ﾟ�<>\x00]`)

func avTimeMS(values []string) int {
	var n int
	for i, s := range values {
		x, _ := strconv.Atoi(s)
		if i == 3 {
			return n*1000 + x
		}
		n = n*60 + x
	}
	return 0
}
func validateAVSRT(data []byte, duration float64) (int, error) {
	invalid := avSubtitleError("中文字幕格式、语言或时间轴校验失败")
	if len(data) == 0 || len(data) > maxSubtitleUploadSize || !utf8.Valid(data) {
		return 0, invalid
	}
	text := strings.TrimSpace(strings.ReplaceAll(strings.TrimPrefix(string(data), "\ufeff"), "\r\n", "\n"))
	if !strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		return 0, invalid
	}
	cues := strings.Split(text, "\n\n")
	last := 0
	for i, block := range cues {
		line := strings.SplitN(block, "\n", 3)
		if len(line) != 3 || line[0] != strconv.Itoa(i+1) || strings.TrimSpace(line[2]) == "" || avInvalidText.MatchString(line[2]) {
			return 0, invalid
		}
		match := avTime.FindStringSubmatch(line[1])
		if match == nil {
			return 0, invalid
		}
		a, b := avTimeMS(match[1:5]), avTimeMS(match[5:])
		if a < last || b <= a || b > int(math.Round(duration*1000))+1 {
			return 0, invalid
		}
		last = b
	}
	return len(cues), nil
}

func (q *AVSubtitleQueue) publish(ctx context.Context, w repository.AVSubtitleWork, s avRemoteStatus) error {
	if err := q.repo.AVSubtitleProgress(ctx, w.ID, "receive", ""); err != nil {
		return err
	}
	data, err := q.m6.result(ctx, w.ID, s)
	if err != nil {
		return err
	}
	src, err := q.media(ctx, w)
	if err != nil {
		return err
	}
	count, err := validateAVSRT(data, src.seconds)
	if err != nil {
		return err
	}
	dir := filepath.Join(q.storageRoot, "subtitles", w.VideoID.String(), "uploaded")
	if err = os.MkdirAll(dir, 0755); err != nil {
		return avSubtitleError("字幕目录不可写")
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	real, err = filepath.Abs(real)
	if err != nil || !underAVRoot(q.storageRoot, real) {
		return avSubtitleError("字幕目录不在存储盘内")
	}
	sid := uuid.New()
	dest := filepath.Join(dir, sid.String()+".srt")
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return avSubtitleError("无法保存中文字幕")
	}
	_, err = io.Copy(f, bytes.NewReader(data))
	if err == nil {
		err = f.Sync()
	}
	closed := f.Close()
	if err != nil || closed != nil {
		os.Remove(dest)
		return avSubtitleError("写入中文字幕失败")
	}
	metadata, _ := json.Marshal(map[string]any{"ai_job": w.ID, "sha256": s.SHA256, "audio_digest": w.AudioSHA, "track": src.track,
		"source_version": w.Version, "engine": "Haas JA 1.5 + WhisperSeg + Cohere Transcribe 2", "pipeline": "A", "cues": count})
	sub := models.VideoSubtitle{ID: sid, VideoID: w.VideoID, SourceType: "uploaded", Status: "ready", LanguageCode: "zh-CN", Label: "简体中文 · AI",
		Format: "srt", MIMEType: "application/x-subrip", StoredPath: dest, FileSize: int64(len(data)), IsDefault: true, Metadata: metadata}
	old, err := q.repo.PublishAVSubtitle(ctx, w, sub, s.SHA256)
	if err != nil {
		// 提交应答丢失时先确认数据库没有引用新文件。
		if q.repo.AVSubtitleUnreferenced(ctx, dest) {
			os.Remove(dest)
		}
		return err
	}
	if old != "" && filepath.Dir(old) == dir && old != dest && filepath.Ext(old) == ".srt" && q.repo.AVSubtitleUnreferenced(ctx, old) {
		os.Remove(old)
	}
	return nil
}
