package cloud

import (
	"strings"
	"testing"
)

func TestBuildTaskListExpressionUsesInfoHashFilter(t *testing.T) {
	t.Parallel()

	expr := buildTaskListExpression(0, 1, "ABC123def")
	if !strings.Contains(expr, `body.set('info_hash', "abc123def")`) {
		t.Fatalf("missing info_hash filter: %s", expr)
	}
	if strings.Contains(expr, "body.set('stat'") {
		t.Fatal("hash filter must not also send stat paging")
	}

	paged := buildTaskListExpression(12, 3, "")
	if !strings.Contains(paged, `body.set('stat', "12")`) || !strings.Contains(paged, `body.set('page', "3")`) {
		t.Fatalf("paged expression lost stat/page: %s", paged)
	}
	if strings.Contains(paged, "body.set('info_hash'") {
		t.Fatal("paged expression must not send info_hash")
	}
}

func TestDeleteTaskExpressionUsesInfoHash(t *testing.T) {
	t.Parallel()

	expr := buildDeleteTaskExpression("ABC123")
	if !strings.Contains(expr, "ac=task_del") {
		t.Fatalf("missing task_del endpoint: %s", expr)
	}
	if !strings.Contains(expr, `body.append('hash[0]', "abc123")`) {
		t.Fatalf("missing hash[0] parameter: %s", expr)
	}
}
