package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"video-server/internal/repository"
	"video-server/internal/services"
	"video-server/internal/utils"
)

func TestAdminOperationPermissions(t *testing.T) {
	api := &API{jwtSecret: uuid.NewString()}
	router := gin.New()
	api.Register(router)
	// 与合集清理的路由测试相同，只覆盖角色校验，不依赖外部 Redis。
	claims := utils.JWTClaims{UserID: uuid.NewString(), Role: "user", TokenType: utils.TokenTypeAccess,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute))}}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(api.jwtSecret))
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []struct{ method, path string }{
		{"GET", "/password-vault"}, {"GET", "/password-vault/1/password"},
		{"GET", "/upload/limits"}, {"GET", "/tasks"}, {"POST", "/tasks/1/retry"},
		{"GET", "/system/cleanup/preview"}, {"POST", "/system/cleanup"},
		{"DELETE", "/system/orphan-files/latest"},
	} {
		for _, tc := range []struct {
			authorization string
			want          int
		}{{"", 401}, {"Bearer " + token, 403}} {
			req := httptest.NewRequest(route.method, "/api/v1/admin"+route.path, nil)
			req.Header.Set("Authorization", tc.authorization)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			var result struct{ Code int }
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Code != tc.want {
				t.Fatalf("%s %s 应拒绝访问，期望 %d，实际 %d", route.method, route.path, tc.want, result.Code)
			}
		}
	}
}

func TestPasswordVaultNoStore(t *testing.T) {
	cipher, err := services.NewPasswordVaultCipher(uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	api := &API{repo: repository.NewVideoRepository(adminMediaTestDB(t)), passwordVaultCipher: cipher}
	// 仅在独立测试库使用随机样本。即使失败，也不输出请求、应答或内容。
	sample := uuid.NewString()
	input, err := json.Marshal(gin.H{"name": "隔离样本", "password": sample})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("POST", "/", bytes.NewReader(input))
	api.AdminCreatePasswordVaultEntry(c)
	var created struct{ Data struct{ ID string } }
	if json.Unmarshal(rec.Body.Bytes(), &created) != nil || created.Data.ID == "" || bytes.Contains(rec.Body.Bytes(), []byte(sample)) {
		t.Fatal("创建记录的返回内容不符合约定")
	}
	id := uuid.MustParse(created.Data.ID)
	stored, err := api.repo.GetPasswordVaultCiphertext(context.Background(), id)
	if err != nil || stored == "" || stored == sample {
		t.Fatal("密码库未按约定保存密文")
	}
	for _, detail := range []bool{false, true} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("GET", "/", nil)
		if detail {
			c.Params = gin.Params{{Key: "id", Value: created.Data.ID}}
			api.AdminPasswordVaultPassword(c)
		} else {
			api.AdminPasswordVaultEntries(c)
		}
		var resp struct {
			Code int
			Data struct {
				Password string
				Total    int `json:"total_count"`
			}
		}
		if json.Unmarshal(rec.Body.Bytes(), &resp) != nil || resp.Code != 0 || rec.Header().Get("Cache-Control") != "no-store" || bytes.Contains(rec.Body.Bytes(), []byte(stored)) {
			t.Fatal("密码库响应或缓存标头不符合约定")
		}
		if detail && resp.Data.Password != sample || !detail && (resp.Data.Total != 1 || bytes.Contains(rec.Body.Bytes(), []byte(sample))) {
			t.Fatal("密码库列表或单项读取内容不符合约定")
		}
	}
}
