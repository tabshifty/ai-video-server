package handlers

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"video-server/internal/services"
)

func TestHomeWeatherLAN(t *testing.T) {
	router := gin.New()
	registerHomeWeather(router.Group("/api/v1"), services.NewHomeWeather())
	for _, c := range []struct {
		peer, forwarded, path string
		status                int
	}{
		{"192.168.1.14:2207", "", "forecast?lat=NaN&lon=0", 200},
		{"[::1]:2207", "", "cities?q=", 200},
		{"[::ffff:192.168.1.14]:2207", "", "forecast?lat=1&lon=181", 200},
		{"192.168.1.10:2207", "10.0.0.5", "cities?q=ab", 403},
		{"203.0.113.5:3000", "", "cities?q=ab", 403},
	} {
		r := httptest.NewRequest("GET", "/api/v1/weather/"+c.path, nil)
		r.RemoteAddr = c.peer
		if c.forwarded != "" {
			r.Header.Set("X-Forwarded-For", c.forwarded)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, r)
		if rec.Code != c.status || (rec.Code == 200 && !strings.Contains(rec.Body.String(), `"code":400`)) {
			t.Errorf("%s %d %s", c.path, rec.Code, rec.Body.String())
		}
	}
}
