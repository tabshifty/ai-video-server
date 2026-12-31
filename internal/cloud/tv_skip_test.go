package cloud

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"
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
		data, err := skipPart(context.Background(), client, p, index, int64(limit), nil)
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

func TestTVSkipRisk(t *testing.T) {
	for _, e := range []error{skipResponseError([]byte(`{"msg":"\u8d26\u53f7\u5f02\u5e38"}`)), mediaStatus(429), errDriveAccount, errDriveLogin, ErrLoginRequired, skipResponseError([]byte("{\"message\":\"账号异常，请完成验证\"}"))} {
		if SkipRisk(e) == "" {
			t.Fatal(e)
		}
	}
	for _, status := range []int{401, 403} {
		err := mediaStatus(status)
		if SkipRisk(err) != "" || !RiskStop(err) {
			t.Fatalf("单集拒绝不能暂停分析，其他后台请求仍需保护 %d", status)
		}
		p := DirectPlaylist{Agent: "Test", Parts: []string{"https://cpats2.115.com/sample.ts"}}
		for _, body := range []string{"forbidden", "请完成安全验证"} {
			client := skipClient()
			client.Transport = skipTransport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			_, e := skipPart(context.Background(), client, p, 0, 4096, nil)
			var code mediaStatusCode
			if !errors.As(e, &code) || int(code) != status || (SkipRisk(e) != "") != (body != "forbidden") {
				t.Fatal("分片权限与显式验证混淆", status, body, e)
			}
		}
	}
	for _, e := range []error{context.Canceled, mediaStatus(500), errMedia, io.ErrUnexpectedEOF} {
		if SkipRisk(e) != "" {
			t.Fatal(e)
		}
	}
}

func TestTVSkipRate(t *testing.T) {
	l := rate.NewLimiter(10000, 100)
	payload := bytes.Repeat([]byte{0x47}, 1100)
	r := &pacedSkipReader{context.Background(), l, bytes.NewReader(payload)}
	start := time.Now()
	b, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(b, payload) || time.Since(start) < 90*time.Millisecond {
		t.Fatal(err, len(b), time.Since(start))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r = &pacedSkipReader{ctx, l, bytes.NewReader(payload)}
	if _, err = r.Read(payload); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestTVSkipCloudBudgetAndWarning(t *testing.T) {
	p := DirectPlaylist{Agent: "test", Parts: []string{"https://cpats2.115.com/video.ts?secret=abc"}}
	for _, tc := range []struct {
		status       int
		body         string
		length       int64
		risk, budget bool
	}{
		{429, "", -1, true, false}, {200, "请完成安全验证", -1, true, false}, {200, "", 300, false, true},
		{200, strings.Repeat("a", 300), -1, false, true}, {500, "", -1, false, false},
	} {
		client := skipClient()
		client.Transport = skipTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: tc.status, ContentLength: tc.length, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})
		b, e := skipPart(context.Background(), client, p, 0, 188, rate.NewLimiter(10000, 1024))
		if len(b) > 188 || e == nil || (SkipRisk(e) != "") != tc.risk || errors.Is(e, ErrSkipBudget) != tc.budget {
			t.Error(tc, e)
		}
	}
}
