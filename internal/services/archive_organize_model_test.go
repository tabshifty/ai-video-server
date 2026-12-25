package services

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestArchiveOrganizeModel(t *testing.T) {
	svc := &ArchiveImportService{}
	item := ArchiveOrganizationItem{ID: "private-id", Name: "私有目录", Groups: []string{"private-group"}, Videos: 4, Images: 2, labels: []string{"图片", "视频"}, depth: 1, Action: "review"}
	items := []ArchiveOrganizationItem{item}
	if got := svc.organizer.advise(context.Background(), items); got != "disabled" {
		t.Fatal(got)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		var req struct {
			Model    string
			Keep     *int `json:"keep_alive"`
			Messages []struct{ Content string }
		}
		if err != nil || json.Unmarshal(raw, &req) != nil || r.URL.Path != "/api/chat" || r.Method != "POST" || req.Model != "qwen3.5:4b" || req.Keep == nil || *req.Keep != 0 || len(req.Messages) != 2 || !strings.Contains(req.Messages[1].Content, `"视频":4`) {
			t.Error("本机模型请求格式错误")
		}
		if strings.Contains(string(raw), "private-") || strings.Contains(string(raw), "私有目录") {
			t.Error("泄漏目录名称或内部编号")
		}
		io.WriteString(w, `{"done":true,"done_reason":"stop","message":{"content":"{\"1\":{\"action\":\"合并\",\"why\":\"按介质拆分\"}}"}}`)
	}))
	defer srv.Close()
	svc.SetArchiveOllamaPort(srv.Listener.Addr().(*net.TCPAddr).Port)
	o := svc.organizer
	if status := o.advise(context.Background(), items); status != "used" || items[0].Advice == nil || items[0].Advice.Action != "合并" || items[0].Action != "review" {
		t.Fatal("模型不应改变保护规则", status, items)
	}
	if _, err := mergeOrganizeItems(ArchiveWorkspaceDraft{}, items, []string{item.ID}); err == nil {
		t.Fatal("模型绕过保护")
	}
	o.slot <- struct{}{}
	if status := o.advise(context.Background(), items); status != "busy" {
		t.Fatal(status)
	}
	<-o.slot
	if status := o.advise(context.Background(), make([]ArchiveOrganizationItem, 13)); status != "limit" {
		t.Fatal(status)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if status := o.advise(ctx, []ArchiveOrganizationItem{item}); status != "unavailable" {
		t.Fatal(status)
	}
}

func TestArchiveOrganizeInvalidAdvice(t *testing.T) {
	for _, tc := range []struct{ name, reason, content string }{
		{"缺少编号", "stop", `{"1":{"action":"合并","why":"可归组"}}`},
		{"错误编号", "stop", `{"1":{"action":"合并","why":"可归组"},"3":{"action":"复核","why":"主题"}}`},
		{"非法动作", "stop", `{"1":{"action":"合并","why":"可归组"},"2":{"action":"入库","why":"主题"}}`},
		{"生成中断", "length", `{"1":{"action":"合并","why":"可归组"},"2":{"action":"复核","why":"主题"}}`},
		{"未按格式输出", "stop", "非结构化文本"},
		{"重定向", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.name == "重定向" {
					if r.URL.Path != "/api/chat" {
						t.Error("不应跟随重定向")
						return
					}
					http.Redirect(w, r, "/redirect", http.StatusTemporaryRedirect)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"done": true, "done_reason": tc.reason, "message": map[string]string{"content": tc.content}})
			}))
			defer srv.Close()
			svc := &ArchiveImportService{}
			svc.SetArchiveOllamaPort(srv.Listener.Addr().(*net.TCPAddr).Port)
			items := []ArchiveOrganizationItem{{Action: "merge"}, {Action: "review"}}
			if status := svc.organizer.advise(context.Background(), items); status != "unavailable" || items[0].Advice != nil || items[1].Advice != nil {
				t.Fatal("应整体回退", status, items)
			}
		})
	}
}
