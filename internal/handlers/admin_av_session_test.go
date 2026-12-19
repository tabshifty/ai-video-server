package handlers

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/services"
)

type avAdminSessionRepo struct {
	*repository.VideoRepository
	sealed string
}

func (r *avAdminSessionRepo) GetAVScraperConfig(context.Context) (models.AVScraperSiteConfig, error) {
	return models.AVScraperSiteConfig{}, nil
}

func (r *avAdminSessionRepo) GetAVSession(context.Context, string) (string, error) {
	return r.sealed, nil
}

func (r *avAdminSessionRepo) SetAVSession(_ context.Context, _, value string) error {
	r.sealed = value
	return nil
}

func TestAdminAVSessionNoEcho(t *testing.T) {
	repo := &avAdminSessionRepo{}
	svc := services.NewScraperService(repo, "", "", "", "", time.Second)
	cipher, err := services.NewPasswordVaultCipher("session-test")
	if err != nil {
		t.Fatal(err)
	}
	svc.ConfigureAVSessionCipher(cipher)
	api := &API{scrapeSvc: svc}
	for _, tc := range []struct {
		method, site, payload, source string
		code                          int
	}{
		{"PUT", "javdb", `{"cookie":"sid=private"}`, "saved", 0},
		{"GET", "javdb", "", "saved", 0},
		{"PUT", "javdb", `{"cookie":"private"}`, "", 1},
		{"POST", "javdb", `{"code":"invalid"}`, "", 1},
		{"PUT", "dmm", `{"cookie":"sid=private"}`, "", 1},
		{"DELETE", "javdb", "", "none", 0},
	} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(tc.method, "/", strings.NewReader(tc.payload))
		c.Params = gin.Params{{Key: "site", Value: tc.site}}
		api.AdminAVSession(c)
		var response apiEnvelope
		if json.Unmarshal(rec.Body.Bytes(), &response) != nil || response.Code != tc.code || tc.source != "" && response.Data["source"] != tc.source {
			t.Errorf("%s 状态不符", tc.method)
		}
		if rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(rec.Body.String(), "private") || repo.sealed != "" && strings.Contains(rec.Body.String(), repo.sealed) {
			t.Error("会话响应必须脱敏且不可缓存")
		}
	}
}
