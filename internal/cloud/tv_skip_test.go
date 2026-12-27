package cloud

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestTVSkipQuality(t *testing.T) {
	qs := []Quality{{ID: "mid", audio: []audioRendition{{}, {preferred: true}}}, {ID: "low"}}
	if q, a := skipQuality(qs); q != "mid" || a != "a2" {
		t.Fatal(q, a)
	}
	qs[0].audio = nil
	if q, a := skipQuality(qs); q != "low" || a != "" {
		t.Fatal(q, a)
	}
}

type skipTransport func(*http.Request) (*http.Response, error)

func (f skipTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTVSkipPart(t *testing.T) {
	p := DirectPlaylist{Agent: "Test", Parts: []string{"https://cpats2.115.com/video.ts?secret=abc", "https://other.example/test", "http://cpats2.115.com/test"}}
	requests, status := 0, 200
	payload := bytes.Repeat([]byte{0x47}, 188)
	client := skipClient()
	client.Transport = skipTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		if req.UserAgent() != p.Agent || req.Header.Get("Accept-Encoding") != "identity" || len(req.Header) != 2 {
			t.Fatal("不应携带其他信息")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": []string{p.Parts[1]}}, ContentLength: int64(len(payload)), Body: io.NopCloser(bytes.NewReader(payload))}, nil
	})
	read := func(index, limit int, want bool) {
		t.Helper()
		data, err := skipPart(context.Background(), client, p, index, int64(limit))
		if (err == nil) != want || err != nil && strings.Contains(err.Error(), "secret") || want && !bytes.Equal(payload, data) {
			t.Fatal("取片或脱敏错误")
		}
	}
	for _, i := range []int{-1, 1, 2, 3} {
		read(i, 400, false)
	}
	if requests != 0 {
		t.Fatal("未校验分片来源")
	}
	read(0, 188, true)
	read(0, 187, false)
	status = 302
	read(0, 4096, false)
	if requests != 3 {
		t.Fatal("不允许重定向")
	}
	status = 200
	payload[0] = 0
	read(0, 4096, false)
}
