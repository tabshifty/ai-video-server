package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sync/singleflight"
	"golang.org/x/time/rate"
)

var ErrWeatherInput = errors.New("天气参数无效")
var ErrWeatherBusy = errors.New("天气查询过于频繁")

type WeatherResult struct {
	Payload   json.RawMessage `json:"payload"`
	FetchedAt int64           `json:"fetched_at"`
	Stale     bool            `json:"stale"`
}

type HomeWeather struct {
	client *http.Client
	now    func() time.Time
	limit  *rate.Limiter
	group  singleflight.Group
	mu     sync.Mutex
	cache  map[string]WeatherResult
}

func NewHomeWeather() *HomeWeather {
	return &HomeWeather{
		client: &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		now:    time.Now, limit: rate.NewLimiter(rate.Every(12*time.Second), 20),
		cache: make(map[string]WeatherResult),
	}
}

func (w *HomeWeather) get(ctx context.Context, endpoint string, params url.Values) (json.RawMessage, error) {
	if !w.limit.Allow() {
		return nil, ErrWeatherBusy
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := w.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("天气上游暂不可用")
	}
	const maxBytes = 256 << 10
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || len(b) > maxBytes || !json.Valid(b) {
		return nil, errors.New("天气数据不完整")
	}
	return b, nil
}

// 同一城市并发只发一次上游请求，单个遥控器退出不影响其他请求。
func (w *HomeWeather) cached(ctx context.Context, key string, ttl, maxAge time.Duration, load func(context.Context) (json.RawMessage, error)) (WeatherResult, error) {
	done := w.group.DoChan(key, func() (any, error) {
		w.mu.Lock()
		old, found := w.cache[key]
		w.mu.Unlock()
		age := w.now().Sub(time.Unix(old.FetchedAt, 0))
		if found && age >= 0 && age < ttl {
			return old, nil
		}
		fetchCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		b, err := load(fetchCtx)
		if err != nil {
			if found && age >= 0 && age < maxAge {
				old.Stale = true
				return old, nil
			}
			return nil, err
		}
		value := WeatherResult{Payload: b, FetchedAt: w.now().Unix()}
		w.mu.Lock()
		if !found && len(w.cache) >= 256 {
			var oldest string
			for k, v := range w.cache {
				if oldest == "" || v.FetchedAt < w.cache[oldest].FetchedAt {
					oldest = k
				}
			}
			delete(w.cache, oldest)
		}
		w.cache[key] = value
		w.mu.Unlock()
		return value, nil
	})
	select {
	case <-ctx.Done():
		return WeatherResult{}, ctx.Err()
	case res := <-done:
		if res.Err != nil {
			return WeatherResult{}, res.Err
		}
		return res.Val.(WeatherResult), nil
	}
}

func (w *HomeWeather) Cities(ctx context.Context, q string) (WeatherResult, error) {
	q = strings.TrimSpace(q)
	n := utf8.RuneCountInString(q)
	if n < 2 || n > 48 || !utf8.ValidString(q) || strings.IndexFunc(q, unicode.IsControl) >= 0 {
		return WeatherResult{}, ErrWeatherInput
	}
	return w.cached(ctx, "cities:"+strings.ToLower(q), 24*time.Hour, 72*time.Hour, func(ctx context.Context) (json.RawMessage, error) {
		names := []string{q}
		for _, suffix := range []string{"市", "区", "县"} {
			if s, ok := strings.CutSuffix(q, suffix); ok && utf8.RuneCountInString(s) >= 2 {
				names = append(names, s)
			}
		}
		for _, name := range names {
			data, err := w.get(ctx, "https://geocoding-api.open-meteo.com/v1/search", url.Values{"name": {name}, "count": {"30"}, "language": {"zh"}})
			if err != nil {
				return nil, err
			}
			var result struct {
				Results    []json.RawMessage `json:"results"`
				Generation *float64          `json:"generationtime_ms"`
			}
			if json.Unmarshal(data, &result) != nil || (result.Results == nil && result.Generation == nil) {
				return nil, errors.New("地名响应不完整")
			}
			if len(result.Results) > 0 {
				return data, nil
			}
		}
		return json.RawMessage(`{"results":[]}`), nil
	})
}

func (w *HomeWeather) Forecast(ctx context.Context, lat, lon float64) (WeatherResult, error) {
	if math.IsNaN(lat) || math.IsNaN(lon) || math.Abs(lat) > 90 || math.Abs(lon) > 180 {
		return WeatherResult{}, ErrWeatherInput
	}
	x, y := strconv.FormatFloat(lat, 'f', 3, 64), strconv.FormatFloat(lon, 'f', 3, 64)
	return w.cached(ctx, "forecast:"+x+","+y, 15*time.Minute, 6*time.Hour, func(ctx context.Context) (json.RawMessage, error) {
		data, err := w.get(ctx, "https://api.open-meteo.com/v1/forecast", url.Values{
			"latitude": {x}, "longitude": {y}, "timezone": {"auto"}, "timeformat": {"unixtime"}, "forecast_days": {"7"},
			"current": {"temperature_2m,apparent_temperature,weather_code,is_day,wind_speed_10m,precipitation,relative_humidity_2m"},
			"hourly":  {"temperature_2m,precipitation_probability,weather_code"},
			"daily":   {"weather_code,temperature_2m_min,temperature_2m_max,sunrise,sunset"},
		})
		if err != nil {
			return nil, err
		}
		if !validWeather(data) {
			return nil, errors.New("预报数据不完整")
		}
		return data, nil
	})
}

func validWeather(raw []byte) bool {
	var d struct {
		Timezone      string
		Current       map[string]*float64
		Hourly, Daily map[string][]*float64
	}
	if json.Unmarshal(raw, &d) != nil || d.Timezone == "" {
		return false
	}
	for _, k := range []string{"time", "temperature_2m", "apparent_temperature", "weather_code", "is_day", "wind_speed_10m", "relative_humidity_2m"} {
		if d.Current[k] == nil {
			return false
		}
	}
	for _, series := range []struct {
		data map[string][]*float64
		keys []string
		min  int
	}{
		{d.Hourly, []string{"time", "temperature_2m", "weather_code", "precipitation_probability"}, 48},
		{d.Daily, []string{"time", "weather_code", "temperature_2m_min", "temperature_2m_max", "sunrise", "sunset"}, 7},
	} {
		n := len(series.data["time"])
		if n < series.min {
			return false
		}
		for _, k := range series.keys {
			if len(series.data[k]) != n {
				return false
			}
			if k == "sunrise" || k == "sunset" || k == "precipitation_probability" {
				continue
			}
			for _, v := range series.data[k] {
				if v == nil {
					return false
				}
			}
		}
	}
	return true
}
