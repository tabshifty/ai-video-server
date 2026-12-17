package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/services"
)

func TestStorageOptimizationRejectsMissingRevision(t *testing.T) {
	api := &API{transcode: services.NewTranscodeService(t.TempDir())}
	for _, body := range []string{`{}`, `{"revision":"abc"}`, `{"revision":"` + strings.Repeat("z", 64) + `"}`} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Params = gin.Params{{Key: "id", Value: uuid.NewString()}}
		c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		api.AdminStorageOptimization(c)
		if !strings.Contains(rec.Body.String(), "重新预估") {
			t.Fatal(rec.Body.String())
		}
	}
}
