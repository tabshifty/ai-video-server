package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOpenAITextTranslatorTranslateScrapeContent(t *testing.T) {
	t.Parallel()

	var gotRequest openAIChatCompletionRequest
	var gotAuth string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotRequest); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		_ = json.NewEncoder(w).Encode(openAIChatCompletionResponse{
			Choices: []openAIChatCompletionChoice{{
				Message: openAIChatMessage{Content: `{"title_zh":"花与108位女孩","description_zh":"一部日本电影简介"}`},
			}},
		})
	}))
	defer server.Close()

	client := NewOpenAITextTranslator(TranslationConfig{
		APIURL:  server.URL + "/v1",
		APIKey:  "token-123",
		Model:   "generic",
		Timeout: time.Second,
	})

	got, err := client.TranslateScrapeContent(context.Background(), "A Flower and 108 Girls", "Japanese synopsis")
	if err != nil {
		t.Fatalf("TranslateScrapeContent returned error: %v", err)
	}

	if got.Title != "花与108位女孩" {
		t.Fatalf("unexpected title: %s", got.Title)
	}
	if got.Description != "一部日本电影简介" {
		t.Fatalf("unexpected description: %s", got.Description)
	}
	if gotAuth != "Bearer token-123" {
		t.Fatalf("unexpected auth header: %s", gotAuth)
	}
	if gotRequest.Model != "generic" {
		t.Fatalf("unexpected model: %s", gotRequest.Model)
	}
	if len(gotRequest.Messages) != 2 {
		t.Fatalf("unexpected messages length: %d", len(gotRequest.Messages))
	}
	if gotRequest.Messages[0].Role != "system" {
		t.Fatalf("unexpected first message role: %s", gotRequest.Messages[0].Role)
	}
	if gotRequest.Messages[1].Role != "user" {
		t.Fatalf("unexpected second message role: %s", gotRequest.Messages[1].Role)
	}
	if !strings.Contains(gotRequest.Messages[1].Content, `"title":"A Flower and 108 Girls"`) {
		t.Fatalf("request payload did not include title JSON: %s", gotRequest.Messages[1].Content)
	}
}

func TestOpenAITextTranslatorAcceptsGenericTitleAndDescriptionFields(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(openAIChatCompletionResponse{
			Choices: []openAIChatCompletionChoice{{
				Message: openAIChatMessage{Content: `{"title":"中文标题","description":"中文简介"}`},
			}},
		})
	}))
	defer server.Close()

	client := NewOpenAITextTranslator(TranslationConfig{
		APIURL:  server.URL + "/v1",
		Model:   "HY-MT1.5-1.8B",
		Timeout: time.Second,
	})

	got, err := client.TranslateScrapeContent(context.Background(), "日本語タイトル", "日本語紹介")
	if err != nil {
		t.Fatalf("TranslateScrapeContent returned error: %v", err)
	}
	if got.Title != "中文标题" {
		t.Fatalf("unexpected title: %s", got.Title)
	}
	if got.Description != "中文简介" {
		t.Fatalf("unexpected description: %s", got.Description)
	}
}

func TestHYTranslationRetry(t *testing.T) {
	for _, tc := range []struct{ name, first, retry, want string }{
		{"残留假名", "冬の旅 特别版", "冬日之旅 特别版", "冬日之旅 特别版"},
		{"空结果", "", "冬日之旅 特别版", "冬日之旅 特别版"},
		{"重试仍未翻译", "冬の旅", "冬の旅", ""},
		{"重试返回结构体", "冬の旅", "{\"title\":\"冬日之旅\"}", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req openAIChatCompletionRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				if len(req.Messages) != 1 || req.Messages[0].Role != "user" {
					t.Error("预期单条用户消息")
				}
				content := tc.retry
				if calls.Add(1) == 1 {
					content = fmt.Sprintf(`{"title":%q,"description":"不含花絮"}`, tc.first)
				} else if !strings.Contains(req.Messages[0].Content, "冬の旅 Special Edition") || strings.Contains(req.Messages[0].Content, "特典映像") {
					t.Error("只应重试原始标题")
				}
				json.NewEncoder(w).Encode(openAIChatCompletionResponse{Choices: []openAIChatCompletionChoice{{Message: openAIChatMessage{Content: content}}}})
			}))
			defer server.Close()
			got, err := NewOpenAITextTranslator(TranslationConfig{APIURL: server.URL, Model: "HY-MT1.5-7B"}).TranslateScrapeContent(context.Background(), "冬の旅 Special Edition", "特典映像なし")
			if err != nil || got.Title != tc.want || got.Description != "不含花絮" || calls.Load() != 2 {
				t.Fatalf("%+v %v calls=%d", got, err, calls.Load())
			}
		})
	}
}

func TestHYTranslationMalformedJSON(t *testing.T) {
	for _, tc := range []struct {
		retry   string
		wantErr bool
	}{
		{"直到姐姐离开。", false},
		{"姉が帰るまで。", true},
	} {
		t.Run(tc.retry, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				content := tc.retry
				if calls.Add(1) == 1 {
					content = `{"title":"多余内容","description":"直到姐姐离开。」}`
				}
				if err := json.NewEncoder(w).Encode(openAIChatCompletionResponse{Choices: []openAIChatCompletionChoice{{Message: openAIChatMessage{Content: content}}}}); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			got, err := NewOpenAITextTranslator(TranslationConfig{APIURL: server.URL}).TranslateScrapeContent(context.Background(), "", "姉が帰るまで。")
			if (err != nil) != tc.wantErr || calls.Load() != 2 || got.Title != "" || (!tc.wantErr && got.Description != tc.retry) {
				t.Fatalf("got=%+v err=%v calls=%d", got, err, calls.Load())
			}
		})
	}
}
