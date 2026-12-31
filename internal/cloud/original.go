package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/SheltonZhu/115driver/pkg/crypto/m115"
	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"

	"video-server/internal/cloudguard"
)

// OriginalSource 只在服务端内存中使用。每份地址和 CDN 凭据必须配套使用。
type OriginalSource struct {
	client           *Client
	Size             int64
	addr, ua, cookie string
	expires          time.Time
}

func (src *OriginalSource) Expired() bool {
	return !time.Now().Before(src.expires)
}

type originalCache struct {
	entries map[string]*OriginalSource
	loads   singleflight.Group
}

func driveKey(f DriveFile) string { return f.Account + ":" + f.ID + ":" + f.Pick }

func (d *Drive) Original(ctx context.Context, f DriveFile) (*OriginalSource, error) {
	if !f.Valid() {
		return nil, errMedia
	}
	return d.originalFile(ctx, f)
}

func (d *Drive) originalFile(ctx context.Context, f DriveFile) (*OriginalSource, error) {
	key := driveKey(f)
	var src *OriginalSource
	err := d.session(ctx, f.Account, func(s *Session, _ string) error {
		v, e, _ := d.original.loads.Do(key, func() (any, error) {
			d.mu.Lock()
			cached := d.original.entries[key]
			d.mu.Unlock()
			if cached != nil && !cached.Expired() {
				return cached, nil
			}
			fresh, e := loadOriginal(ctx, s, f)
			if e != nil {
				return nil, e
			}
			d.mu.Lock()
			defer d.mu.Unlock()
			if d.original.entries == nil {
				d.original.entries = make(map[string]*OriginalSource)
			}
			for k, old := range d.original.entries {
				if old.Expired() || len(d.original.entries) >= 32 {
					delete(d.original.entries, k)
				}
			}
			d.original.entries[key] = fresh
			return fresh, nil
		})
		if e != nil {
			return e
		}
		src = v.(*OriginalSource)
		if f.Size > 0 && src.Size != f.Size {
			return mediaFailure("原文件大小已变化")
		}
		return nil
	})
	return src, err
}

func (d *Drive) InvalidateOriginal(f DriveFile, src *OriginalSource) {
	d.mu.Lock()
	defer d.mu.Unlock()
	key := driveKey(f)
	if d.original.entries[key] == src {
		delete(d.original.entries, key)
	}
}

// 仅接收本次取源 POST 的跳转，浏览器内的登录信息不会交给 CDN 或客户端。
func downloadRedirect(ctx context.Context, s *Session, encoded string) (string, string, error) {
	endpoint := fmt.Sprintf("https://proapi.115.com/app/chrome/downurl?t=%d", time.Now().Unix())
	if _, err := s.call(ctx, "Network.enable", map[string]any{}); err != nil {
		return "", "", errMedia
	}
	var id, link string
	s.onEvent = func(data []byte) {
		var ev struct {
			Method string
			Params struct {
				RequestID  string
				Request    struct{ URL, Method, PostData string }
				Headers    map[string]string
				StatusCode int
			}
		}
		if json.Unmarshal(data, &ev) != nil {
			return
		}
		p := ev.Params
		switch ev.Method {
		case "Network.requestWillBeSent":
			if p.Request.URL == endpoint && p.Request.Method == "POST" && p.Request.PostData == "data="+url.QueryEscape(encoded) {
				id = p.RequestID
			}
		case "Network.responseReceivedExtraInfo":
			if id != "" && p.RequestID == id && p.StatusCode == 302 {
				for k, v := range p.Headers {
					if strings.EqualFold(k, "location") && strings.HasPrefix(v, "https://dl.115cdn.net/") {
						link = v
					}
				}
			}
		}
	}
	defer func() { s.onEvent = nil }()
	var ua string
	expr := fmt.Sprintf(`(async()=>{await fetch(%s,{method:"POST",referrerPolicy:"no-referrer",credentials:"include",redirect:"manual",body:new URLSearchParams({data:%s}),signal:AbortSignal.timeout(10000)});return navigator.userAgent})()`, jsString(endpoint), jsString(encoded))
	if err := s.Evaluate(ctx, expr, &ua); err != nil {
		if RiskStop(err) {
			return "", "", err
		}
		return "", "", errMedia
	}
	if ua == "" || link == "" {
		return "", "", errMedia
	}
	return link, ua, nil
}

var originalClient = &http.Client{
	Timeout:       90 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func loadOriginal(ctx context.Context, s *Session, f DriveFile) (*OriginalSource, error) {
	key := m115.GenerateKey()
	raw, _ := json.Marshal(map[string]string{"pickcode": f.Pick})
	link, ua, err := downloadRedirect(ctx, s, m115.Encode(raw, key))
	if err != nil {
		if RiskStop(err) {
			return nil, err
		}
		return nil, mediaFailure("无法获取原文件下载地址")
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	get, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, errMedia
	}
	get.Header.Set("User-Agent", ua)
	rsp, err := originalClient.Do(get)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, context.DeadlineExceeded
		}
		return nil, mediaFailure("获取原文件地址时网络请求失败")
	}
	defer rsp.Body.Close()
	var result struct {
		State bool
		Data  string
	}
	if rsp.StatusCode != 200 {
		return nil, mediaStatus(rsp.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(rsp.Body, 1<<20)).Decode(&result) != nil || !result.State || result.Data == "" {
		return nil, errMedia
	}
	decoded, err := m115.Decode(result.Data, key)
	if err != nil {
		return nil, errMedia
	}
	src, err := parseOriginal(f, decoded)
	if err != nil {
		return nil, err
	}
	src.client = s.client
	src.ua = ua
	var pairs []string
	for _, c := range rsp.Cookies() {
		if strings.EqualFold(strings.TrimPrefix(c.Domain, "."), "115cdn.net") {
			pairs = append(pairs, c.Name+"="+c.Value)
		}
	}
	src.cookie = strings.Join(pairs, "; ")
	return src, nil
}

func parseOriginal(f DriveFile, decoded []byte) (*OriginalSource, error) {
	var items map[string]struct {
		URL  struct{ URL string }
		Size json.Number `json:"file_size"`
		Pick string      `json:"pick_code"`
	}
	if json.Unmarshal(decoded, &items) != nil {
		return nil, errMedia
	}
	info := items[f.ID]
	size, err := info.Size.Int64()
	if err != nil || size <= 0 || f.Size > 0 && size != f.Size || info.Pick != f.Pick {
		return nil, errMedia
	}
	u, err := url.Parse(info.URL.URL)
	if err != nil || u.User != nil || u.Scheme != "https" || u.Port() != "" || !strings.HasSuffix(u.Hostname(), ".115cdn.net") {
		return nil, errMedia
	}
	return &OriginalSource{Size: size, addr: u.String(), expires: time.Now().Add(4 * time.Minute)}, nil
}

func (src *OriginalSource) Open(ctx context.Context, start, end int64) (io.ReadCloser, error) {
	var lease *cloudguard.Lease
	if !playing(ctx) && src.client != nil && src.client.Guard != nil {
		var err error
		lease, err = src.client.Guard.Acquire(ctx, "原文件读取", end-start+1)
		if err != nil {
			return nil, err
		}
	}
	client := originalClient
	if lease != nil && lease.BytesPerSecond > 0 {
		// 字幕文件最大 128 MiB，默认限速下读取时间可能已超过原画的 90 秒。
		// 只给本次后台读取留出限速时间，仍受调用方的上下文截止时间约束。
		extra := min((end-start+1)/int64(lease.BytesPerSecond), int64(180))
		client = &http.Client{
			Timeout:   originalClient.Timeout + time.Duration(extra)*time.Second,
			Transport: originalClient.Transport, CheckRedirect: originalClient.CheckRedirect,
		}
	}
	body, err := src.open(ctx, start, end, client)
	if err != nil {
		src.client.observe(ctx, err)
		if lease != nil {
			return nil, errors.Join(err, lease.End(0))
		}
		return nil, err
	}
	if lease != nil {
		return lease.Reader(ctx, body), nil
	}
	return body, nil
}

func (src *OriginalSource) open(ctx context.Context, start, end int64, client *http.Client) (io.ReadCloser, error) {
	if start < 0 || end < start || end >= src.Size {
		return nil, errMedia
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.addr, nil)
	if err != nil {
		return nil, errMedia
	}
	req.Header.Set("User-Agent", src.ua)
	req.Header.Set("Cookie", src.cookie)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	req.Header.Set("Accept-Encoding", "identity")
	res, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, context.DeadlineExceeded
		}
		return nil, mediaFailure("原文件分段请求失败")
	}
	want := fmt.Sprintf("bytes %d-%d/%d", start, end, src.Size)
	if res.StatusCode != 206 || res.Header.Get("Content-Range") != want || res.ContentLength != end-start+1 {
		res.Body.Close()
		if res.StatusCode != 206 {
			return nil, mediaStatus(res.StatusCode)
		}
		return nil, mediaFailure("原文件响应范围或长度不匹配")
	}
	return res.Body, nil
}

func (f DriveFile) IsSubtitle() bool {
	if !f.regular() || f.Size <= 0 {
		return false
	}
	switch strings.ToLower(filepath.Ext(f.Name)) {
	case ".sup":
		return f.Size <= 128<<20
	case ".srt", ".ass", ".ssa", ".vtt":
		return f.Size <= 8<<20
	}
	return false
}

func (d *Drive) SelectedSubtitle(owner uuid.UUID, key string) (DriveFile, bool) {
	f, ok := d.selection(owner, key)
	return f, ok && f.IsSubtitle()
}

func (d *Drive) OpenSubtitle(ctx context.Context, f DriveFile) (io.ReadCloser, error) {
	if !f.IsSubtitle() {
		return nil, errMedia
	}
	if err := d.InspectVideo(ctx, &f); err != nil {
		return nil, err
	}
	src, err := d.originalFile(ctx, f)
	if err != nil {
		return nil, err
	}
	return src.Open(ctx, 0, f.Size-1)
}
