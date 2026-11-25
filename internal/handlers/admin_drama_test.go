package handlers

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"video-server/internal/services"
)

func TestDramaPayloadNormalize(t *testing.T) {
	p := dramaPayload{
		Title:  "  夜色正浓  ",
		Tags:   []string{" 都市 ", "都市", "", " 逆袭"},
		Status: "",
	}
	if err := p.normalize(); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if p.Title != "夜色正浓" {
		t.Fatalf("title = %q", p.Title)
	}
	if p.Status != "ongoing" {
		t.Fatalf("status = %q, want ongoing", p.Status)
	}
	if len(p.Tags) != 2 || p.Tags[0] != "都市" || p.Tags[1] != "逆袭" {
		t.Fatalf("tags = %#v", p.Tags)
	}
}

func TestDramaPayloadNormalizeRejects(t *testing.T) {
	cases := []struct {
		name    string
		payload dramaPayload
	}{
		{name: "空标题", payload: dramaPayload{Title: "   "}},
		{name: "非法状态", payload: dramaPayload{Title: "剧", Status: "draft"}},
		{name: "年份越界", payload: dramaPayload{Title: "剧", Year: intPtr(1800)}},
		{name: "标签过多", payload: dramaPayload{Title: "剧", Tags: repeatTags(maxDramaTags + 1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.payload.normalize(); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestDramaBindingFromSession(t *testing.T) {
	dramaID := uuid.New()
	session := services.ChunkSession{Extra: map[string]any{
		"drama_id":   dramaID.String(),
		"episode_no": float64(3),
	}}
	gotID, gotNo, err := dramaBindingFromSession(session)
	if err != nil {
		t.Fatalf("binding: %v", err)
	}
	if gotID != dramaID || gotNo != 3 {
		t.Fatalf("binding = %v/%d", gotID, gotNo)
	}
}

func TestDramaBindingFromSessionRejects(t *testing.T) {
	for _, session := range []services.ChunkSession{
		{Extra: map[string]any{"episode_no": float64(1)}},
		{Extra: map[string]any{"drama_id": uuid.NewString(), "episode_no": float64(0)}},
		{Extra: map[string]any{"drama_id": "not-a-uuid", "episode_no": float64(1)}},
	} {
		if _, _, err := dramaBindingFromSession(session); err == nil {
			t.Fatalf("expected error for %#v", session.Extra)
		}
	}
}

func TestDramaCoverExtWhitelist(t *testing.T) {
	for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp"} {
		if !dramaCoverExts[ext] {
			t.Fatalf("%s should be allowed", ext)
		}
	}
	if dramaCoverExts[".gif"] {
		t.Fatal("gif must be rejected")
	}
}

func intPtr(v int) *int { return &v }

func repeatTags(n int) []string {
	tags := make([]string, 0, n)
	for i := 0; i < n; i++ {
		tags = append(tags, fmt.Sprintf("标签%d", i))
	}
	return tags
}
