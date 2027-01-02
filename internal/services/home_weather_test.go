package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type weatherTransport func(*http.Request) (*http.Response, error)

func (f weatherTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func weatherOK(body string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}
}

func TestHomeWeatherSearch(t *testing.T) {
	w := NewHomeWeather()
	calls := 0
	w.client.Transport = weatherTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "geocoding-api.open-meteo.com" {
			t.Errorf("unexpected upstream")
		}
		switch r.URL.Query().Get("name") {
		case "海淀区":
			return weatherOK(`{"generationtime_ms":0.1}`), nil
		case "海淀":
			return weatherOK(`{"results":[{"name":"海淀"}]}`), nil
		default:
			return nil, errors.New("unexpected name")
		}
	})
	for i := 0; i < 2; i++ {
		d, err := w.Cities(context.Background(), " 海淀区 ")
		if err != nil || !strings.Contains(string(d.Payload), "海淀") {
			t.Fatal(d, err)
		}
	}
	if calls != 2 {
		t.Errorf("calls=%d", calls)
	}
	for _, q := range []string{" ", "A", "a\nb", strings.Repeat("天", 49)} {
		if _, err := w.Cities(context.Background(), q); !errors.Is(err, ErrWeatherInput) {
			t.Error(q)
		}
	}
}

func TestHomeWeatherForecast(t *testing.T) {
	w := NewHomeWeather()
	now := time.Unix(1800000000, 0)
	w.now = func() time.Time { return now }
	ctx := context.Background()
	for _, lat := range []float64{math.NaN(), math.Inf(1), 91, -91} {
		if _, err := w.Forecast(ctx, lat, 0); !errors.Is(err, ErrWeatherInput) {
			t.Error(lat)
		}
	}
	var count atomic.Int32
	w.client.Transport = weatherTransport(func(r *http.Request) (*http.Response, error) {
		if count.Add(1) > 1 {
			return weatherOK(`{"timezone":"Asia/Shanghai","current":{}}`), nil
		}
		if r.URL.Host != "api.open-meteo.com" || r.URL.Query().Get("longitude") != "116.398" || r.URL.Query().Get("timeformat") != "unixtime" {
			t.Error(r.URL)
		}
		series := func(n int, keys string) map[string][]int {
			d := map[string][]int{}
			for _, key := range strings.Fields(keys) {
				d[key] = make([]int, n)
			}
			return d
		}
		body, _ := json.Marshal(map[string]any{"timezone": "Asia/Shanghai",
			"current": map[string]int{"time": 1800000000, "temperature_2m": 0, "weather_code": 0, "relative_humidity_2m": 60, "apparent_temperature": -3, "wind_speed_10m": 0, "is_day": 0},
			"hourly":  series(168, "time temperature_2m precipitation_probability weather_code"),
			"daily":   series(7, "time temperature_2m_max temperature_2m_min weather_code sunrise sunset")})
		return weatherOK(string(body)), nil
	})
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, err := w.Forecast(ctx, 39.9, 116.3978)
			if err != nil || d.Stale || d.FetchedAt != now.Unix() {
				t.Error(err, d.Stale)
			}
		}()
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatal(count.Load())
	}
	now = now.Add(16 * time.Minute)
	d, err := w.Forecast(ctx, 39.9, 116.3978)
	if err != nil || !d.Stale || d.FetchedAt != 1800000000 {
		t.Fatal("expected original stale response", err)
	}
	if _, err = w.Forecast(ctx, 30, 120); err == nil {
		t.Fatal("cross-city cache")
	}
	now = now.Add(6 * time.Hour)
	if _, err = w.Forecast(ctx, 39.9, 116.3978); err == nil {
		t.Fatal("expired weather")
	}
}
