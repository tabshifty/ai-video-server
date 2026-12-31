package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

// Qualities 已按画质从高到低排序。优先用独立的默认音轨，混流只取最低档。
func skipQuality(qs []Quality) (string, string) {
	for i := len(qs) - 1; i >= 0; i-- {
		q := qs[i]
		if len(q.audio) == 0 {
			continue
		}
		for j, a := range q.audio {
			if a.preferred {
				return q.ID, "a" + strconv.Itoa(j+1)
			}
		}
		return q.ID, "a1"
	}
	return qs[len(qs)-1].ID, ""
}

// 只标记取样清单。登录探针和其他后台任务仍走原有账号保护。
type skipPlaylistKey struct{}

// SkipPlaylist 保留账号和 HTTP 错误类型，供后台决定是否暂停整个分析队列。
func (d *Drive) SkipPlaylist(ctx context.Context, f DriveFile) (DirectPlaylist, bool, error) {
	ctx = context.WithValue(ctx, skipPlaylistKey{}, true)
	qs, err := d.Qualities(ctx, f)
	if err != nil {
		return DirectPlaylist{}, false, err
	}
	if len(qs) == 0 {
		return DirectPlaylist{}, false, errMedia
	}
	q, track := skipQuality(qs)
	p, err := d.DirectTrack(ctx, f, q, track)
	return p, track != "", err
}

func skipClient() *http.Client {
	return &http.Client{
		Transport:     &http.Transport{ResponseHeaderTimeout: 30 * time.Second, DisableCompression: true, MaxConnsPerHost: 1, IdleConnTimeout: time.Minute, ForceAttemptHTTP2: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

var skipHTTP = skipClient()

// ReadSkipPart 只携带签发清单时的浏览器标识。失败时保留已读长度用于统计，不传出含签名的错误。
func (d *Drive) ReadSkipPart(ctx context.Context, p DirectPlaylist, i int, remaining int64, limiter *rate.Limiter) ([]byte, error) {
	return skipPart(ctx, skipHTTP, p, i, remaining, limiter)
}

func skipPart(ctx context.Context, client *http.Client, p DirectPlaylist, i int, remaining int64, limiter *rate.Limiter) ([]byte, error) {
	if i < 0 || i >= len(p.Parts) || !directPart(p.Parts[i]) || p.Agent == "" {
		return nil, errMedia
	}
	if remaining < 1 {
		return nil, ErrSkipBudget
	}
	limit := min(remaining, maxSegmentBytes)
	timeout := 30 * time.Second
	if limiter != nil {
		timeout += time.Duration(float64(limit) / float64(limiter.Limit()) * float64(time.Second))
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.Parts[i], nil)
	if err != nil {
		return nil, errMedia
	}
	req.Header.Set("User-Agent", p.Agent)
	req.Header.Set("Accept-Encoding", "identity")
	res, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, context.DeadlineExceeded
		}
		return nil, mediaFailure("分片网络请求失败")
	}
	defer func() { _ = res.Body.Close() }()
	if skipResourceStatus(res.StatusCode) {
		body, _ := io.ReadAll(io.LimitReader(res.Body, min(limit, 8192)))
		return body, skipResourceFailure(res.StatusCode, body)
	}
	if res.StatusCode != http.StatusOK {
		return nil, mediaStatus(res.StatusCode)
	}
	if res.ContentLength > limit {
		if res.ContentLength > maxSegmentBytes {
			return nil, ErrSegmentTooLarge
		}
		return nil, ErrSkipBudget
	}
	var reader io.Reader = res.Body
	if limiter != nil {
		reader = &pacedSkipReader{ctx, limiter, res.Body}
	}
	// 未提供长度时也不能为检测溢出多读一个超出日预算的字节。
	data, err := io.ReadAll(io.LimitReader(reader, min(remaining, maxSegmentBytes+1)))
	size := int64(len(data))
	if size > limit {
		return data, ErrSegmentTooLarge
	}
	if err == nil && size == remaining && res.ContentLength < 0 {
		return data, ErrSkipBudget
	}
	if err != nil || size < 188 || size%188 != 0 || data[0] != 0x47 || (res.ContentLength >= 0 && res.ContentLength != size) {
		if warn := skipResponseError(data); warn != nil {
			return data, warn
		}
		return data, errMedia
	}
	return data, nil
}

// 一个任务的所有分片共享令牌桶。在读取响应体的过程中限速，取消时立即停止等待。
type pacedSkipReader struct {
	ctx     context.Context
	limiter *rate.Limiter
	body    io.Reader
}

func (r *pacedSkipReader) Read(p []byte) (int, error) {
	n, err := r.body.Read(p[:min(len(p), r.limiter.Burst())])
	if n > 0 {
		if wait := r.limiter.WaitN(r.ctx, n); wait != nil {
			return n, wait
		}
	}
	return n, err
}

var (
	// ErrSkipBudget 仅表示剩余的取样预算不足以继续读取。
	ErrSkipBudget  = errors.New("取样流量不足")
	errSkipWarning = mediaFailure("115 提示账号或访问异常")
)

// 只检查非媒体响应的少量文本，绝不把原文、签名或登录信息带出取流层。
func skipResponseError(data []byte) error {
	prefix := data[:min(len(data), 8192)]
	// JSON 消息有时以 Unicode 转义返回，只解码已知的错误描述字段。
	var msg struct {
		Message  string `json:"message"`
		Msg      string `json:"msg"`
		Error    string `json:"error"`
		ErrorMsg string `json:"error_msg"`
	}
	text := strings.ToLower(string(prefix))
	if strings.Contains(text, `\u`) && json.Unmarshal(prefix, &msg) == nil {
		text += msg.Message + msg.Msg + msg.Error + msg.ErrorMsg
	}
	for _, mark := range []string{"账号异常", "帐号异常", "账号存在异常", "帐号存在异常", "账号已被", "账号被冻结", "账号已封禁", "登录失效", "登录已过期", "请重新登录", "访问过于频繁", "请求过于频繁", "访问频繁", "操作过于频繁", "操作频繁", "安全验证", "验证码", "风控", "风险验证", "captcha", "too many requests"} {
		if strings.Contains(text, mark) {
			return errSkipWarning
		}
	}
	return nil
}

func skipResourceStatus(status int) bool {
	return status == 401 || status == 403 || status >= 500
}

// 清单和分片可能仅对本集不可用。拒绝响应中有明确验证提示时优先保护账号。
func skipResourceFailure(status int, body []byte) error {
	if warning := skipResponseError(body); warning != nil {
		return errors.Join(warning, mediaStatus(status))
	}
	return mediaStatus(status)
}

// SkipRisk 只按明确的账号信号暂停取样，单个媒体资源拒绝访问只记录单集失败。
func SkipRisk(err error) string {
	switch {
	case errors.Is(err, errDriveAccount), errors.Is(err, errDriveLogin), errors.Is(err, ErrLoginRequired):
		return "115 登录会话不可用或账号不匹配"
	case errors.Is(err, errSkipWarning):
		return PlaybackFailureReason(errSkipWarning)
	case HTTPStatus(err) == 429:
		return "115 限制请求频率（HTTP 429）"
	}
	return ""
}
