package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/utils"
)

func TestResolveDramaResume(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	episodes := []models.DramaEpisode{{VideoID: a, EpisodeNo: 1, DurationSeconds: 30}, {VideoID: b, EpisodeNo: 3, DurationSeconds: 40}, {VideoID: c, EpisodeNo: 5, DurationSeconds: 50}}
	tests := []struct {
		name     string
		progress *models.DramaProgress
		id       uuid.UUID
		seconds  int
	}{
		{"首次", nil, a, 0},
		{"断点", &models.DramaProgress{VideoID: b, WatchSeconds: 12}, b, 12},
		{"完成后新集", &models.DramaProgress{VideoID: b, Completed: true}, c, 0},
		{"全部看完", &models.DramaProgress{VideoID: c, Completed: true}, a, 0},
		{"已删除", &models.DramaProgress{VideoID: uuid.New(), Completed: true}, a, 0},
		{"越界进度", &models.DramaProgress{VideoID: b, WatchSeconds: 90}, b, 39},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, seconds := resolveDramaResume(episodes, tt.progress)
			if id != tt.id || seconds != tt.seconds {
				t.Fatalf("got %s/%d want %s/%d", id, seconds, tt.id, tt.seconds)
			}
		})
	}
	if id, _ := resolveDramaResume(nil, nil); id != uuid.Nil {
		t.Fatal("empty episodes must not select a video")
	}
}

type fakeDramaPlayback struct {
	episodes   []models.DramaEpisode
	progress   *models.DramaProgress
	readUser   uuid.UUID
	savedUser  uuid.UUID
	savedDrama uuid.UUID
	saved      models.DramaProgress
	saveErr    error
}

func (f *fakeDramaPlayback) ListPlayableDramas(context.Context, int, int) ([]models.PlayableDrama, int, error) {
	return []models.PlayableDrama{}, 0, nil
}
func (f *fakeDramaPlayback) GetDrama(_ context.Context, id uuid.UUID) (models.Drama, error) {
	return models.Drama{ID: id, Title: "测试短剧"}, nil
}
func (f *fakeDramaPlayback) ListPlayableDramaEpisodes(context.Context, uuid.UUID) ([]models.DramaEpisode, error) {
	return f.episodes, nil
}
func (f *fakeDramaPlayback) GetDramaProgress(_ context.Context, user, drama uuid.UUID) (*models.DramaProgress, error) {
	f.readUser = user
	return f.progress, nil
}
func (f *fakeDramaPlayback) SaveDramaProgress(_ context.Context, user, drama uuid.UUID, p models.DramaProgress) error {
	f.savedUser = user
	f.savedDrama = drama
	f.saved = p
	return f.saveErr
}

func TestDramaPlaybackHandlersAccountScopeAndValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	user, other, drama, video := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	fake := &fakeDramaPlayback{episodes: []models.DramaEpisode{{VideoID: video, EpisodeNo: 3, Status: "ready", DurationSeconds: 30}, {VideoID: uuid.New(), EpisodeNo: 4, Status: "failed"}}, progress: &models.DramaProgress{VideoID: video, WatchSeconds: 9}}
	api := &API{dramaPlaybackRepo: fake}
	router := gin.New()
	// 模拟已经完成 JWT 验证后的身份；payload 内的 user_id 必须完全忽略。
	router.Use(func(c *gin.Context) {
		if c.GetHeader("X-Test-User") != "" {
			c.Set("auth_user_id", user)
		}
	})
	router.GET("/dramas/:id", api.PlayableDramaDetail)
	router.POST("/dramas/:id/progress", api.SaveDramaProgress)
	request := func(method, path, body string, authenticated bool) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if authenticated {
			req.Header.Set("X-Test-User", "yes")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	path := "/dramas/" + drama.String()
	result := request("GET", path, "", true)
	if result["code"] != float64(0) {
		t.Fatalf("detail: %+v", result)
	}
	data := result["data"].(map[string]any)
	if len(data["episodes"].([]any)) != 1 || data["resume_video_id"] != video.String() || data["resume_seconds"] != float64(9) || fake.readUser != user {
		t.Fatalf("visibility or account resume: %+v", data)
	}
	result = request("POST", path+"/progress", fmt.Sprintf(`{"video_id":%q,"watch_seconds":8,"completed":false,"user_id":%q}`, video, other), true)
	if result["code"] != float64(0) || fake.savedUser != user || fake.savedDrama != drama || fake.saved.VideoID != video {
		t.Fatalf("save scope: %+v fake=%+v", result, fake)
	}
	for _, body := range []string{`{}`, fmt.Sprintf(`{"video_id":%q,"watch_seconds":-1}`, video), `{"video_id":"invalid"}`} {
		if got := request("POST", path+"/progress", body, true); got["code"] == float64(0) {
			t.Fatalf("accepted invalid payload: %s", body)
		}
	}
	if got := request("GET", path, "", false); got["code"] != float64(401) {
		t.Fatalf("anonymous detail: %+v", got)
	}
	if got := request("POST", path+"/progress", `{}`, false); got["code"] != float64(401) {
		t.Fatalf("anonymous progress: %+v", got)
	}
	fake.saveErr = repository.ErrDramaEpisodeNotFound
	if got := request("POST", path+"/progress", fmt.Sprintf(`{"video_id":%q,"watch_seconds":8}`, video), true); got["code"] != float64(404) {
		t.Fatalf("deleted or foreign episode: %+v", got)
	}
}

func TestDramaRoutesRequireLoginButNotAdmin(t *testing.T) {
	user, drama := uuid.New(), uuid.New()
	fake := &fakeDramaPlayback{}
	api := &API{dramaPlaybackRepo: fake, jwtSecret: "test-drama-key"}
	router := gin.New()
	api.Register(router)
	claims := utils.JWTClaims{UserID: user.String(), Role: "user", TokenType: utils.TokenTypeAccess,
		RegisteredClaims: jwt.RegisteredClaims{Subject: user.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(api.jwtSecret))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/dramas", "/api/v1/dramas/" + drama.String()} {
		for _, authorized := range []bool{false, true} {
			req := httptest.NewRequest("GET", path, nil)
			if authorized {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			var out struct {
				Code int `json:"code"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			want := 401
			if authorized {
				want = 0
			}
			if out.Code != want {
				t.Fatalf("%s authorized=%v code=%d want=%d", path, authorized, out.Code, want)
			}
		}
	}
	req := httptest.NewRequest("POST", "/api/v1/dramas/"+drama.String()+"/progress", strings.NewReader(`{}`))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if !strings.Contains(w.Body.String(), `"code":401`) {
		t.Fatalf("anonymous progress route: %s", w.Body.String())
	}
}
