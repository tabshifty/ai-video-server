package cloud

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"time"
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

func (d *Drive) SkipPlaylist(ctx context.Context, f DriveFile) (DirectPlaylist, bool, error) {
	qs, err := d.Qualities(ctx, f)
	if err != nil || len(qs) == 0 {
		return DirectPlaylist{}, false, errMedia
	}
	q, track := skipQuality(qs)
	p, err := d.DirectTrack(ctx, f, q, track)
	return p, track != "", err
}

func skipClient() *http.Client {
	return &http.Client{
		Timeout:       30 * time.Second,
		Transport:     &http.Transport{DisableCompression: true, MaxConnsPerHost: 1, IdleConnTimeout: time.Minute, ForceAttemptHTTP2: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

var skipHTTP = skipClient()

// ReadSkipPart 只携带签发清单时的浏览器标识。失败时保留已读长度用于统计，不传出含签名的错误。
func (d *Drive) ReadSkipPart(ctx context.Context, p DirectPlaylist, i int, remaining int64) ([]byte, error) {
	return skipPart(ctx, skipHTTP, p, i, remaining)
}

func skipPart(ctx context.Context, client *http.Client, p DirectPlaylist, i int, remaining int64) ([]byte, error) {
	if i < 0 || i >= len(p.Parts) || !directPart(p.Parts[i]) || p.Agent == "" || remaining < 1 {
		return nil, errMedia
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.Parts[i], nil)
	if err != nil {
		return nil, errMedia
	}
	req.Header.Set("User-Agent", p.Agent)
	req.Header.Set("Accept-Encoding", "identity")
	res, err := client.Do(req)
	if err != nil {
		return nil, errMedia
	}
	defer func() { _ = res.Body.Close() }()
	limit := min(remaining, maxSegmentBytes)
	if res.StatusCode != http.StatusOK || res.ContentLength > limit {
		return nil, errMedia
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	size := int64(len(data))
	if err != nil || size > limit || size < 188 || size%188 != 0 || data[0] != 0x47 || (res.ContentLength >= 0 && res.ContentLength != size) {
		return data, errMedia
	}
	return data, nil
}
