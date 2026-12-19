package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"video-server/internal/models"
	"video-server/internal/services"
)

type fc2CheckRepo struct{ avAdminSessionRepo }

func (r *fc2CheckRepo) GetAVScraperConfig(context.Context) (models.AVScraperSiteConfig, error) {
	return models.AVScraperSiteConfig{EnabledSites: []string{"javdb"}, CategorySiteOrder: map[string][]string{"fc2": {"javdb"}}}, nil
}

func TestAdminCheckFC2Sources(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" || r.URL.Query().Get("q") != "FC2-PPV-123456" {
			t.Errorf("不应请求 %v", r.URL)
		}
		w.WriteHeader(401)
		w.Write([]byte("private"))
	}))
	defer srv.Close()
	svc := services.NewScraperService(&fc2CheckRepo{}, "", "", "", "", time.Second)
	svc.ConfigureAVScraper(srv.URL, "test", time.Second)
	api := &API{scrapeSvc: svc}
	for _, body := range []string{`{"code":"FC2-PPV-123456"}`, `{"code":"ABC-123"}`, "{}", "{"} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/admin/av-scrape/fc2/check", strings.NewReader(body))
		api.AdminCheckFC2Sources(c)
		var response struct {
			Code int `json:"code"`
			Data struct {
				Results []services.FC2SourceCheck `json:"results"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(rec.Body.String(), "private") {
			t.Fatal("检测结果不可缓存且不得回显原文")
		}
		if strings.Contains(body, "FC2") {
			results := response.Data.Results
			if response.Code != 0 || len(results) != 1 || results[0].Site != "javdb" || results[0].Status != "需要登录" || results[0].Fields == nil {
				t.Error(rec.Body.String())
			}
		} else if response.Code == 0 {
			t.Error("无效请求不应成功", body)
		}
	}
}
