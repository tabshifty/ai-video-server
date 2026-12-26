package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

func TestLTXCatalogueMigration(t *testing.T) {
	p := cloudVideoTestPool(t)
	ctx := context.Background()
	var enabled bool
	var clock string
	if err := p.QueryRow(ctx, "SELECT enabled,sync_time FROM ltx_sync_settings").Scan(&enabled, &clock); err != nil || !enabled || clock != "09:00" {
		t.Fatal(enabled, clock, err)
	}
}

func TestLTXCatalogueSchedule(t *testing.T) {
	db := cloudVideoTestPool(t)
	r := NewVideoRepository(db)
	ctx := context.Background()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	now := time.Date(2026, 12, 25, 1, 0, 0, 0, time.UTC)
	idle := func(at time.Time) {
		t.Helper()
		if _, err := r.ClaimLTXSync(ctx, at); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal("不应认领", err)
		}
	}
	if err := r.SaveLTXSyncSettings(ctx, models.LTXSyncSettings{Time: "09:00"}); err != nil {
		t.Fatal(err)
	}
	idle(now)
	if err := r.SaveLTXSyncSettings(ctx, models.LTXSyncSettings{Enabled: true, Time: "09:00"}); err != nil {
		t.Fatal(err)
	}
	idle(now.Add(-time.Second))
	ids := make(chan int64, 8)
	for i := 0; i < 8; i++ {
		go func() {
			v, err := r.QueueLTXSync(ctx)
			if err != nil {
				t.Error(err)
			}
			ids <- v.ID
		}()
	}
	runID := <-ids
	for i := 0; i < 7; i++ {
		if id := <-ids; id != runID || id == 0 {
			t.Fatal("并发同步未复用原记录", runID, id)
		}
	}
	first, err := r.ClaimLTXSync(ctx, now)
	if err != nil || first.ID != runID || first.Trigger != "manual" {
		t.Fatal(first, err)
	}
	idle(now)
	if _, err = db.Exec(ctx, `UPDATE ltx_sync_runs SET lease_until=now()-interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	replacement, err := r.ClaimLTXSync(ctx, now)
	if err != nil || replacement.ID != runID || replacement.Lease == first.Lease {
		t.Fatal(replacement, err)
	}
	first.Version = "v1"
	items := []models.LTXResourceRow{{Code: "ABC-001"}, {Code: "ABC-002"}, {Code: "ABC-003"}}
	if err := r.FinishLTXSync(ctx, first, items); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("过期执行者成功覆盖结果", err)
	}
	replacement.Version = "v2"
	if err := r.FinishLTXSync(ctx, replacement, items); err != nil {
		t.Fatal(err)
	}
	idle(now.Add(time.Hour))
	later, err := r.ClaimLTXSync(ctx, now.Add(24*time.Hour))
	if err != nil || later.ID == runID || later.Trigger != "daily" {
		t.Fatal(later, err)
	}
	later.Version = "v3"
	if err := r.FinishLTXSync(ctx, later, items[:1]); !errors.Is(err, ErrLTXSnapshotShrink) {
		t.Fatal("异常骤降未阻止", err)
	}
	settings, err := r.LTXSyncSettings(ctx)
	if err != nil || settings.Version != "v2" || settings.RowCount != 3 {
		t.Fatal(settings, err)
	}
	if err := r.FailLTXSync(ctx, later, "清单异常"); err != nil {
		t.Fatal(err)
	}
	idle(now.Add(25 * time.Hour))
}

func TestLTXCatalogueFilters(t *testing.T) {
	db := cloudVideoTestPool(t)
	r := NewVideoRepository(db)
	ctx := context.Background()
	_, err := db.Exec(ctx, `INSERT INTO ltx_resources(code,title,title_zh,maker,actors,historical,active,score,added_at)
 VALUES ('ABC-1','abc','标题','工作室','甲 | 乙',true,true,NULL,NULL),
 ('ABC-2','b','标题','工作室','甲',false,true,4,'2024-02-04'),('OLD-001','','','','',true,false,1,NULL);
 INSERT INTO ltx_links(resource_id,protocol,info_hash,file_name,raw_url,size_bytes) VALUES (1,'ed2k','abc','ABC-1.mp4','hidden',100),(1,'magnet','xyz','','secret',200);
 INSERT INTO ltx_entries(resource_id,state,effective_code,normalized,checked_links,charged_date)
 VALUES (1,'available','ABC-009','ABC-9',now(),(now() AT TIME ZONE 'Asia/Shanghai')::date),(2,'available','ABC-2','ABC-2',now(),NULL),
 (3,'failed','OLD-001','OLD-1',now(),(now() AT TIME ZONE 'Asia/Shanghai')::date)`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		scope, q, protocol, state string
		want                      int
		first                     string
	}{
		{"", "", "", "", 2, "ABC-2"}, {"history", "abc-009", "ed2k", "available", 1, "ABC-1"},
		{"new_pending", "甲", "", "", 1, "ABC-2"}, {"history_pending", "乙", "magnet", "", 1, "ABC-1"},
		{"today", "工作室", "", "", 1, "ABC-2"}, {"history_today", "abc", "", "", 1, "ABC-1"},
		{"removed", "", "", "failed", 1, "OLD-001"}, {"history_today", "", "", "", 2, "OLD-001"},
		{"", "标题", "", "", 2, "ABC-2"}, {"", "%", "", "", 0, ""},
	} {
		t.Run(tc.scope+tc.q, func(t *testing.T) {
			rows, n, stats, err := r.LTXCatalogue(ctx, models.LTXCatalogueFilter{Page: 1, PageSize: 1, Scope: tc.scope, Query: tc.q, Protocol: tc.protocol, State: tc.state, Order: "asc", Sort: "score"})
			if err != nil || n != tc.want || stats.KnownBytes != 200 || stats.UnknownCount != 1 || tc.want > 0 && (len(rows) != 1 || rows[0].Code != tc.first) {
				t.Fatal(rows, n, stats, err)
			}
		})
	}
}
