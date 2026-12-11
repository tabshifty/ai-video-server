package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAdminVideosRejectsInvalidCollectionID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, value := range []string{"bad-id", "1234"} {
		t.Run(value, func(t *testing.T) {
			rec := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(rec)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/videos?collection_id="+value, nil)
			// 非法参数必须在访问仓储前被拒绝。
			api := &API{}
			api.AdminVideos(ctx)
			if !strings.Contains(rec.Body.String(), "视频合集ID格式错误") {
				t.Fatalf("unexpected response: %s", rec.Body.String())
			}
		})
	}
}
