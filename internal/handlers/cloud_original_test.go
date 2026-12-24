package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"video-server/internal/cloud"
)

func TestOriginalRange(t *testing.T) {
	for _, test := range []struct {
		raw        string
		start, end int64
		valid      bool
	}{
		{"", 0, 99, true},
		{"bytes=1-2", 1, 2, true},
		{"bytes=-5", 95, 99, true},
		{"bytes=90-", 90, 99, true},
		{"bytes=98-200", 98, 99, true},
		{"bytes=100-", 0, 0, false},
		{"bytes=1-0", 0, 0, false},
		{"bytes=-0", 0, 0, false},
		{"bytes=1-2,4-5", 0, 0, false},
		{"bytes=--3", 0, 0, false},
	} {
		a, b, ok := originalRange(test.raw, 100)
		if ok != test.valid || ok && (a != test.start || b != test.end) {
			t.Error(test.raw, a, b, ok)
		}
	}
}

func TestCloudQualityFailure(t *testing.T) {
	msg := cloudQualityFailure(context.DeadlineExceeded, errors.New("https://private.invalid/?token=secret"))
	if msg != "在线转码不可用（上游请求超时），原画不可用（取流请求未完成）" {
		t.Fatal(msg)
	}
	if msg := cloudQualityFailure(context.DeadlineExceeded, context.DeadlineExceeded); msg != "在线转码和原画均不可用（上游请求超时）" {
		t.Fatal(msg)
	}
}

func TestCloudQualitiesBrowserUnavailable(t *testing.T) {
	browser := httptest.NewServer(http.NotFoundHandler())
	defer browser.Close()
	a := API{drive: cloud.NewDrive(cloud.NewClient(browser.URL, ""))}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/qualities.json", nil)
	a.cloudQualities(c, cloud.DriveFile{ID: "1", Name: "test.mp4", Account: "account", Pick: "secret"})
	var result struct {
		Code int
		Msg  string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusBadGateway || result.Code != 502 || result.Msg != "在线转码和原画均不可用（115 浏览器会话不可用，请检查登录）" {
		t.Fatalf("非预期响应 %d %+v", w.Code, result)
	}
}
