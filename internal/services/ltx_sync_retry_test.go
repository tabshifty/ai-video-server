package services

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
)

func TestLTXSyncRetryHeaders(t *testing.T) {
	deadline := time.Now().UTC().Add(2 * time.Hour).Truncate(time.Second)
	for _, tc := range []struct {
		name   string
		status int
		header http.Header
		wait   time.Duration
	}{
		{"限流重置取更晚时间", 403, http.Header{"X-Ratelimit-Remaining": {"0"}, "X-Ratelimit-Reset": {strconv.FormatInt(deadline.Unix(), 10)}, "Retry-After": {"30"}}, 2 * time.Hour},
		{"剩余额度非零不等到整点", 429, http.Header{"X-Ratelimit-Remaining": {"2"}, "X-Ratelimit-Reset": {strconv.FormatInt(deadline.Unix(), 10)}, "Retry-After": {"900"}}, 15 * time.Minute},
		{"服务不可用且指定恢复时间", 503, http.Header{"Retry-After": {deadline.Format(http.TimeFormat)}}, 2 * time.Hour},
		{"无效时间仍按本地退避", 403, http.Header{"Retry-After": {"-1"}}, 0},
		{"永久错误", 404, nil, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			c := &http.Client{Transport: ltxRoute(func(*http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: tc.status, Header: tc.header, Body: io.NopCloser(strings.NewReader("private"))}, nil
			})}
			var run models.LTXSyncRun
			reason := syncLTXVersion(context.Background(), nil, &run, c, "")
			if calls != 1 || reason == "" || strings.Contains(reason, "private") {
				t.Fatal(calls, reason)
			}
			if tc.wait < 0 {
				if !run.RetryNotBefore.IsZero() {
					t.Fatal("永久错误不应自动重试")
				}
			} else if delta := time.Until(run.RetryNotBefore) - tc.wait; delta < -2*time.Second || delta > 2*time.Second {
				t.Fatal("重试时间不符", run.RetryNotBefore)
			}
		})
	}
}

func TestLTXSyncFailureProtectsHistory(t *testing.T) {
	ctx := context.Background()
	db := avTestDB(t)
	r := repository.NewVideoRepository(db)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := db.Exec(ctx, `UPDATE ltx_sync_settings SET sync_time='00:00',version='old',row_count=1;
 UPDATE cloud_guard SET config=config||'{"allow_history":true}';
 UPDATE ltx_settings SET auto_new=true,auto_history=true,daily_limit=1,owner_id=gen_random_uuid(),
 target='{"id":"13","account":"9","path":"云盘链接/daily-ltx"}';
 INSERT INTO ltx_resources(code,historical) VALUES('ABC-001',true);
 INSERT INTO ltx_links(resource_id,protocol,info_hash,raw_url,file_name)
 VALUES(1,'ed2k','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa','`+testED2K+`','ABC-001.mp4')`)
	check(err)
	check(r.CheckLTXLibrary(ctx, RecognizeAVCode))
	target, err := r.LTXQuotaTarget(ctx)
	check(err)
	check(r.RecordLTXQuota(ctx, target, cloud.Quota{Total: 5000, SurplusKnown: true, Surplus: 4300}))
	run, err := r.ClaimLTXSync(ctx, time.Now())
	check(err)
	denied := &http.Client{Transport: ltxRoute(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader("private"))}, nil
	})}
	reason := syncLTXVersion(ctx, r, &run, denied, "old")
	if !strings.Contains(reason, "403") || strings.Contains(reason, "private") || run.RetryNotBefore.IsZero() {
		t.Fatal(reason)
	}
	check(r.FailLTXSync(ctx, run, reason))
	logs, _, err := r.LTXSyncRuns(ctx, 1, 5)
	check(err)
	if len(logs) != 1 || !strings.Contains(logs[0].Error, "自动重试") {
		t.Fatal("缺少定时失败后的重试提示", logs)
	}
	assertHeld := func() {
		t.Helper()
		o, err := r.LTXOverview(ctx)
		check(err)
		w, err := r.ClaimLTX(ctx, RecognizeAVCode)
		check(err)
		if !o.WaitingForSync || o.Stats["daily_left"] != 1 || w != nil {
			t.Fatalf("同步或查重未成功就放行历史，等待=%v，剩余=%d，认领=%v", o.WaitingForSync, o.Stats["daily_left"], w)
		}
	}
	assertHeld()
	settings, err := r.LTXSyncSettings(ctx)
	check(err)
	if settings.Version != "old" || settings.RowCount != 1 {
		t.Fatal("同步失败覆盖原快照", settings.Version)
	}
	// 手动检查可以提前修复，落库后仍须先完成新增查重。
	manual, err := r.QueueLTXSync(ctx)
	check(err)
	current, err := r.ClaimLTXSync(ctx, time.Now())
	check(err)
	if current.ID != manual.ID || current.Trigger != "manual" {
		t.Fatal(current)
	}
	body := sampleHeader + sampleLTX + strings.NewReplacer("ABC-001", "DEF-002", "aaaaaaaa", "bbbbbbbb").Replace(sampleLTX)
	if reason := syncLTXVersion(ctx, r, &current, ltxTestClient(t, body), settings.Version); reason != "" {
		t.Fatal(reason)
	}
	logs, _, err = r.LTXSyncRuns(ctx, 1, 5)
	check(err)
	if len(logs) != 2 || logs[1].Error != reason {
		t.Fatal("恢复后历史失败信息仍带有重试计划", logs)
	}
	assertHeld()
	check(r.CheckLTXLibrary(ctx, RecognizeAVCode))
	w, err := r.ClaimLTX(ctx, RecognizeAVCode)
	check(err)
	if w == nil || w.Code != "DEF-002" {
		t.Fatal("补同步后未优先使用新增资源", w)
	}
	local := run.StartedAt.In(time.FixedZone("北京时间", 8*3600))
	end := time.Date(local.Year(), local.Month(), local.Day(), 23, 59, 59, 0, local.Location())
	if _, err = r.ClaimLTXSync(ctx, end); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("手动成功后不应再次触发重试", err)
	}
}
