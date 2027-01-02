package handlers

import (
	"github.com/google/uuid"
	"testing"
)

func TestAVSubtitleAdminScope(t *testing.T) {
	id, other, empty := uuid.New(), uuid.New(), uuid.Nil
	if !(avSubmit{Videos: []uuid.UUID{id, other}}).valid() || !(avSubmit{Videos: []uuid.UUID{id}, Replace: &other}).valid() {
		t.Fatal("有效请求被拒绝")
	}
	for _, req := range []avSubmit{{}, {Videos: []uuid.UUID{empty}}, {Videos: []uuid.UUID{id, id}}, {Videos: []uuid.UUID{id, other}, Replace: &id}, {Videos: []uuid.UUID{id}, Replace: &empty}, {Videos: make([]uuid.UUID, 101)}} {
		if req.valid() {
			t.Fatalf("无效请求被接受 %+v", req)
		}
	}
}
