package services_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"video-server/internal/cloud"
	"video-server/internal/handlers"
	"video-server/internal/repository"
	"video-server/internal/services"
	"video-server/internal/utils"
)

// 测试令牌仍经项目正常签发和校验。仅替代 Redis 的令牌撤销记录查询。
type testTokenStore struct{}

func (testTokenStore) DialHook(next redis.DialHook) redis.DialHook { return next }
func (testTokenStore) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}
func (testTokenStore) ProcessHook(redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, c redis.Cmder) error {
		if n, ok := c.(*redis.IntCmd); ok && c.Name() == "exists" {
			n.SetVal(0)
			return nil
		}
		return errors.New("测试仅支持令牌撤销检查")
	}
}

func TestLTXDrivePlayback(t *testing.T) {
	services.CheckLTXDrivePlayback(t, func(db *pgxpool.Pool, downloads *services.CloudDownloadService, drive *cloud.Drive, admin uuid.UUID) services.LTXTestRequest {
		repo := repository.NewVideoRepository(db)
		viewer := uuid.New()
		if _, err := db.Exec(context.Background(), "INSERT INTO users(id,username,email,password_hash,role) VALUES($1,'ltx-view','ltx-view@test.local','unused','user')", viewer); err != nil {
			t.Fatal(err)
		}
		var cache *redis.Client
		if socket := os.Getenv("LTX_TEST_REDIS_SOCKET"); socket != "" {
			cache = redis.NewClient(&redis.Options{Network: "unix", Addr: socket})
		} else {
			cache = redis.NewClient(&redis.Options{Addr: "127.0.0.1:0"})
			cache.AddHook(testTokenStore{})
		}
		t.Cleanup(func() { _ = cache.Close() })
		key := uuid.NewString()
		api := handlers.NewAPI(repo, nil, nil, nil, nil, services.NewAppService(repo), nil, nil, nil, nil, nil, nil, slog.Default(), cache, "", "", "", key, "", "", time.Hour, time.Hour, 0, t.TempDir(), t.TempDir(), "", "", false, handlers.ImageGenerationConfig{}, nil)
		api.SetDrive(drive, repository.NewCloudDownloadRepository(db))
		api.SetCloudDownloadService(downloads)
		router := gin.New()
		api.Register(router)
		tokens := map[string]string{}
		for role, uid := range map[string]uuid.UUID{"admin": admin, "user": viewer} {
			token, _, _, err := utils.GenerateToken(key, uid, role, utils.TokenTypeAccess, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			tokens[role] = token
		}
		return func(role, method, path, body string, want int) []byte {
			t.Helper()
			w := httptest.NewRecorder()
			req := httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			if role != "" {
				req.Header.Set("Authorization", "Bearer "+tokens[role])
			}
			router.ServeHTTP(w, req)
			if w.Code != 200 {
				t.Fatalf("%s %s HTTP %d", method, path, w.Code)
			}
			if want == 0 && strings.Contains(path, "/cloud/") {
				return w.Body.Bytes()
			}
			var res struct {
				Code int
				Msg  string
				Data json.RawMessage
			}
			if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || res.Code != want {
				t.Fatalf("%s %s 得到 %d 期望 %d，%s %v", method, path, res.Code, want, res.Msg, err)
			}
			return res.Data
		}
	})
}
