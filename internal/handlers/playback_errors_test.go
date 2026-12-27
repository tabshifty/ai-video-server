package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"video-server/internal/repository"
)

func adminMediaTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("CLOUD_VIDEO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("需要隔离 PostgreSQL")
	}
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	check(err)
	schema := "playlog_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	check(err)
	t.Cleanup(db.Close)
	exec := func(sql string, args ...any) { t.Helper(); _, e := db.Exec(ctx, sql, args...); check(e) }
	exec("CREATE SCHEMA " + schema)
	t.Cleanup(func() { exec("DROP SCHEMA " + schema + " CASCADE") })
	files, err := filepath.Glob("../../migrations/*.up.sql")
	check(err)
	for _, file := range files {
		b, e := os.ReadFile(file)
		check(e)
		exec(strings.TrimPrefix(string(b), "\ufeff"))
	}
	return db
}

func TestPlaybackErrors(t *testing.T) {
	db := adminMediaTestDB(t)
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) { t.Helper(); _, e := db.Exec(ctx, sql, args...); check(e) }
	video, user := uuid.New(), uuid.New()
	exec("INSERT INTO videos(id,title,type,status) VALUES($1,'深海测试','movie','ready')", video)
	api := &API{repo: repository.NewVideoRepository(db)}
	request := func(method, path, body string, valid bool) string {
		t.Helper()
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(method, path, strings.NewReader(body))
		c.Set("auth_user_id", user)
		if method == "POST" {
			api.RecordPlaybackError(c)
		} else {
			api.PlaybackErrors(c)
		}
		var result struct {
			Code int
			Msg  string
			Data json.RawMessage
		}
		check(json.Unmarshal(rec.Body.Bytes(), &result))
		if (result.Code == 0) != valid {
			t.Fatal(path, rec.Body.String())
		}
		return string(result.Data)
	}
	body := `{"video_id":"` + video.String() + `","entry":"long","device":"Sony TV","version":"0.1.161","position_ms":15100,"retries":2,"code":"ERROR_CODE_IO_BAD_HTTP_STATUS","cause":"InvalidResponseCodeException","http_status":502}`
	for _, bad := range []string{"https://cdn.invalid/?token=secret", "Cookie: sid=secret", "Authorization Bearer secret"} {
		request("POST", "/", strings.Replace(body, "Sony TV", bad, 1), false)
	}
	request("POST", "/", strings.Replace(body, "InvalidResponseCodeException", "https://secret", 1), false)
	request("POST", "/", strings.Replace(body, "15100", "-1", 1), false)
	request("POST", "/", body, true)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("GET", "/?token=secret", nil)
	c.Params = gin.Params{{Key: "id", Value: video.String()}}
	c.Set("auth_user_id", user)
	api.cloudPlaybackError(c, "CLOUD_DIRECT", 502, errors.New("https://example.invalid?token=secret"))
	now := time.Now()
	all := request("GET", "/?video="+url.QueryEscape("深海")+"&from="+url.QueryEscape(now.Add(-time.Hour).Format(time.RFC3339)), "", true)
	if strings.Contains(all, "secret") || !strings.Contains(all, "CLOUD_DIRECT") || !strings.Contains(all, "Sony TV") || !strings.Contains(all, "15100") {
		t.Fatal(all)
	}
	for _, q := range []string{"?device=sony", "?video=" + video.String() + "&entry=long", "?before=2"} {
		got := request("GET", "/"+q, "", true)
		if strings.Contains(got, "CLOUD_DIRECT") || !strings.Contains(got, "深海测试") {
			t.Fatal(got)
		}
	}
	for _, q := range []string{"?video=missing", "?device=%25", "?to=" + url.QueryEscape(now.Add(-time.Hour).Format(time.RFC3339))} {
		if got := request("GET", "/"+q, "", true); strings.Contains(got, "深海测试") {
			t.Fatal(got)
		}
	}
	request("GET", "/?from=oops", "", false)
	withDiagnostics := func(d string) string {
		return strings.TrimSuffix(body, "}") + `,"diagnostics":{` + d + `}}`
	}
	for _, invalid := range []string{
		`"video_decoder":"https://cdn.invalid/secret"`, `"audio_decoder":"c2.token.decoder"`,
		`"video_mime":"audio/mp4a-latm"`, `"audio_mime":"audio/authorization"`,
		`"video_codec":"avc1.123?cookie=secret"`, `"audio_codec":"Bearer.secret"`,
		`"width":-1`, `"height":40000`, `"frame_rate":1001`, `"channels":128`, `"sample_rate":-1`,
		`"diagnostic_code":"https://secret"`, `"diagnostic_code":2147483648`,
		`"failed_track":"secret"`, `"format_support":"secret"`,
	} {
		request("POST", "/", withDiagnostics(invalid), false)
	}
	diagnostics := `"video_decoder":"c2.vendor.avc.decoder","video_mime":"video/avc","video_codec":"avc1.640033","width":2160,"height":3840,"frame_rate":59.94,"audio_decoder":"OMX.vendor.aac","audio_mime":"audio/mp4a-latm","audio_codec":"mp4a.40.2","channels":2,"sample_rate":48000,"failed_track":"video","format_support":"exceeds","diagnostic_code":-1100`
	if !strings.Contains(request("POST", "/", withDiagnostics(diagnostics+`,"message":"secret"`), true), `"saved":true`) {
		t.Fatal("新诊断未入库")
	}
	result := request("GET", "/?entry=long", "", true)
	var page struct {
		Items []struct {
			Diagnostics map[string]any `json:"diagnostics"`
		} `json:"items"`
	}
	check(json.Unmarshal([]byte(result), &page))
	var want map[string]any
	check(json.Unmarshal([]byte("{"+diagnostics+"}"), &want))
	if len(page.Items) != 2 || !reflect.DeepEqual(page.Items[0].Diagnostics, want) || page.Items[1].Diagnostics != nil || strings.Contains(result, "secret") {
		t.Fatal(result)
	}
	exec("UPDATE playback_errors SET created_at=now()-interval '31 days'")
	request("POST", "/", body, true)
	var count int
	check(db.QueryRow(ctx, "SELECT count(*) FROM playback_errors").Scan(&count))
	if count != 1 {
		t.Fatal(count)
	}
	if !strings.Contains(request("POST", "/", strings.Replace(body, video.String(), uuid.NewString(), 1), true), `"saved":false`) {
		t.Fatal("不应接收无效影片")
	}
	exec(`INSERT INTO playback_errors (user_id,video_id,entry,device,version,position_ms,retries,code,cause,http_status)
		SELECT user_id,video_id,entry,device,version,position_ms,retries,code,cause,http_status
		FROM playback_errors CROSS JOIN generate_series(1,59)`)
	if !strings.Contains(request("POST", "/", body, true), `"saved":false`) {
		t.Fatal("超过每分钟上报上限")
	}
	api.cloudPlaybackError(c, "CLOUD_DIRECT", 502, context.DeadlineExceeded)
	if !strings.Contains(request("GET", "/?entry=cloud", "", true), "上游请求超时") {
		t.Fatal("服务端取流日志应单独限流")
	}
}
