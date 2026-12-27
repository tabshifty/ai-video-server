package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestAdminCleanupPreview(t *testing.T) {
	api := &API{uploadTempDir: t.TempDir()}
	sample := filepath.Join(api.uploadTempDir, "过期暂存")
	if err := os.WriteFile(sample, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-26 * time.Hour)
	if err := os.Chtimes(sample, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(api.uploadTempDir, "新上传"), []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("GET", "/admin/system/cleanup/preview", nil)
	api.AdminPreviewSystemCleanup(c)
	var preview struct {
		Data struct {
			Count    int   `json:"candidate_count"`
			Bytes    int64 `json:"total_bytes"`
			Revision string
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &preview); err != nil || preview.Data.Count != 1 || preview.Data.Bytes != 3 || preview.Data.Revision == "" || strings.Contains(rec.Body.String(), api.uploadTempDir) {
		t.Fatal(rec.Body)
	}
	if err := os.WriteFile(sample, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(sample, old, old); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"{}", `{"older_than_hours":24,"revision":"` + preview.Data.Revision + `"}`} {
		rec = httptest.NewRecorder()
		c, _ = gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("POST", "/admin/system/cleanup", strings.NewReader(body))
		api.AdminSystemCleanup(c)
		if strings.Contains(rec.Body.String(), `"code":0`) {
			t.Fatal("预览过期时未阻止清理")
		}
		if _, err := os.Stat(sample); err != nil {
			t.Fatal(err)
		}
	}
}
