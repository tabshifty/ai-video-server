package cloud

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOriginalIdentity(t *testing.T) {
	f := DriveFile{ID: "21", Size: 123, Pick: "chosen"}
	valid := `{"21":{"file_size":"123","pick_code":"chosen","url":{"url":"https://a.115cdn.net/file"}}}`
	if _, err := parseOriginal(f, []byte(valid)); err != nil {
		t.Fatal(err)
	}
	for from, to := range map[string]string{"chosen": "other", "123": "124", "21": "22", "https": "http", "a.115cdn.net": "a.115cdn.net.example.com"} {
		if _, err := parseOriginal(f, []byte(strings.ReplaceAll(valid, from, to))); err == nil {
			t.Fatal(from)
		}
	}
}
func TestOriginalRequiresExactRange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=2-4" || r.Header.Get("Cookie") != "cdn=test" || r.UserAgent() != "test" {
			t.Error("上游请求头不匹配")
		}
		if r.URL.Path != "/ignored" {
			total := 10
			if r.URL.Path == "/changed" {
				total++
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 2-4/%d", total))
			w.WriteHeader(206)
		}
		w.Write([]byte("abc"))
	}))
	defer server.Close()
	for _, path := range []string{"/ok", "/ignored", "/changed"} {
		src := OriginalSource{Size: 10, addr: server.URL + path, ua: "test", cookie: "cdn=test"}
		body, err := src.Open(context.Background(), 2, 4)
		if body != nil {
			body.Close()
		}
		if (err == nil) != (path == "/ok") {
			t.Fatal(path)
		}
	}
}
