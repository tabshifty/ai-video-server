package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type avM6 struct {
	base, token string
	client      *http.Client
}

type avRemoteStatus struct {
	State            string
	Stage            string
	Received         int64
	Size             int
	SHA256           string
	Parts, Processed int
}

var errAVOffline = errors.New("M6 暂时无法连接，正在重试")
var errAVProtocol = errors.New("M6 拒绝请求或响应异常，请检查字幕服务和访问配置")

func newAVM6(file string) (*avM6, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	token := strings.TrimSpace(string(b))
	if _, err = hex.DecodeString(token); err != nil || len(token) != 64 {
		return nil, errors.New("字幕服务访问凭据格式错误")
	}
	return &avM6{base: "http://127.0.0.1:18089", token: token, client: &http.Client{
		Timeout: 100 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 2, IdleConnTimeout: time.Minute},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (m *avM6) call(ctx context.Context, id uuid.UUID, action string, payload []byte, offset int64) ([]byte, error) {
	method := http.MethodPost
	if action == "state" || action == "result" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, m.base+"/"+id.String()+"/"+action, bytes.NewReader(payload))
	if err != nil {
		return nil, errAVProtocol
	}
	req.Header.Set("Authorization", "Bearer "+m.token)
	if action == "chunk" {
		req.Header.Set("X-Offset", strconv.FormatInt(offset, 10))
	}
	res, err := m.client.Do(req)
	if err != nil {
		return nil, errAVOffline
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 || (res.StatusCode == 409 && action != "start") {
		return nil, errAVOffline
	}
	if res.StatusCode != 200 {
		return nil, errAVProtocol
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxSubtitleUploadSize+1))
	if err != nil {
		return nil, errAVOffline
	}
	if len(b) > maxSubtitleUploadSize {
		return nil, errAVProtocol
	}
	return b, nil
}
func (m *avM6) state(ctx context.Context, id uuid.UUID, action string, body []byte, offset int64) (avRemoteStatus, error) {
	var v avRemoteStatus
	b, err := m.call(ctx, id, action, body, offset)
	if err != nil {
		return v, err
	}
	if json.Unmarshal(b, &v) != nil || v.State == "" {
		return v, errAVProtocol
	}
	return v, nil
}
func (m *avM6) upload(ctx context.Context, id uuid.UUID, file *os.File, audio avAudio, progress func(int) error) error {
	data, err := json.Marshal(audio)
	if err != nil {
		return errAVProtocol
	}
	s, err := m.state(ctx, id, "start", data, 0)
	if err != nil {
		return err
	}
	if s.State != "uploading" {
		return nil
	}
	if s.Received < 0 || s.Received > audio.Bytes {
		return errAVProtocol
	}
	if _, err = file.Seek(s.Received, io.SeekStart); err != nil {
		return err
	}
	buf := make([]byte, 4<<20)
	last := -1
	for off := s.Received; off < audio.Bytes; {
		percent := int(off * 100 / audio.Bytes)
		if percent/5 != last {
			if err = progress(percent); err != nil {
				return err
			}
			last = percent / 5
		}
		chunk := buf[:min(len(buf), int(audio.Bytes-off))]
		if _, err = io.ReadFull(file, chunk); err != nil {
			return err
		}
		s, err = m.state(ctx, id, "chunk", chunk, off)
		if err != nil {
			return err
		}
		off += int64(len(chunk))
		if s.Received != off {
			return errAVProtocol
		}
	}
	_, err = m.state(ctx, id, "commit", nil, 0)
	return err
}

func (m *avM6) result(ctx context.Context, id uuid.UUID, s avRemoteStatus) ([]byte, error) {
	data, err := m.call(ctx, id, "result", nil, 0)
	if err != nil {
		return nil, err
	}
	if len(data) != s.Size || fmt.Sprintf("%x", sha256.Sum256(data)) != s.SHA256 {
		return nil, avSubtitleError("中文字幕校验失败")
	}
	return data, nil
}

// 本地发布与 M6 回执分别持久化，重试回执不会重复生成或关联。
func (m *avM6) cleanup(ctx context.Context, id uuid.UUID, action, sha string) error {
	s, err := m.state(ctx, id, "state", nil, 0)
	if err != nil {
		return err
	}
	switch s.State {
	case "delivered", "failed", "cancelled", "new":
		return nil
	case "complete":
		if action == "ack" && sha != s.SHA256 {
			return errAVProtocol
		}
		_, err = m.state(ctx, id, "ack", []byte(s.SHA256), 0)
	case "uploading", "queued", "running":
		if action != "cancel" {
			return errAVProtocol
		}
		_, err = m.state(ctx, id, "cancel", nil, 0)
	case "cancel":
		return nil
	default:
		return errAVProtocol
	}
	return err
}
