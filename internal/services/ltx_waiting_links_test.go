package services

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"video-server/internal/models"
	"video-server/internal/repository"
)

func TestLTXEmptyLinks(t *testing.T) {
	for _, field := range []string{"", "   ", "  |  "} {
		if links, _ := ltxParseLinks(field); len(links) != 0 {
			t.Fatalf("空字段生成了 %d 条来源", len(links))
		}
	}
	links, _ := ltxParseLinks("bad |  | " + testED2K + " | " + testED2K)
	if len(links) != 2 || links[0].Error == "" || links[1].Position != 3 || links[1].Protocol != "ed2k" {
		t.Fatal("须保留非空错误、原始序号并去重")
	}
}

func TestLTXWaitingLinksMigration(t *testing.T) {
	ctx := context.Background()
	db := avTestDB(t)
	r := repository.NewVideoRepository(db)
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	migrate := func(direction string) {
		t.Helper()
		sql, err := os.ReadFile("../../migrations/0089_ltx_waiting_links." + direction + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		exec(string(sql))
	}
	body := sampleHeader
	for i, value := range []string{"", "bad", "", ""} {
		body += fmt.Sprintf("ABC-00%d,原题,,,,,,,4.30,50,%s,,2026-12-27,\n", i+1, value)
	}
	syncLTXFixture(t, r, body)
	migrate("down")
	exec(`UPDATE ltx_resources SET historical=false;
 UPDATE ltx_entries SET state='failed',reason='没有未尝试的有效来源',origin='new',retry_new_links=true;
 UPDATE ltx_entries SET state='ignored',reason='管理员已忽略' WHERE resource_id=3;
 UPDATE ltx_entries SET state='review',reason='请人工核实' WHERE resource_id=4`)
	for i := 0; i < 2; i++ {
		migrate("up")
		rows, err := r.LTXWorkflows(ctx, []int64{1, 2, 3, 4})
		if err != nil || len(rows) != 4 || rows[1].State != "waiting_links" || rows[1].Origin != "new" ||
			rows[2].State != "failed" || rows[3].State != "ignored" || rows[4].State != "review" {
			t.Fatal("升级误判旧占位或修改了人工状态", err, rows)
		}
		var valid bool
		err = db.QueryRow(ctx, `SELECT count(*)=1 AND min(resource_id)=2 FROM ltx_links WHERE active`).Scan(&valid)
		if err != nil || !valid {
			t.Fatal("真坏链应保留，空字段不生成来源", err)
		}
		if i == 0 {
			migrate("down")
		}
	}
	exec(`UPDATE ltx_settings SET auto_new=true,quota_total=2000,quota_remaining=2000,quota_checked_at=now(),
 target='{"id":"43","account":"99","path":"云盘链接/daily-ltx"}',owner_id=gen_random_uuid()`)
	syncLTXFixture(t, r, strings.Replace(body, "50,,,", "50,"+testED2K+",,", 1))
	w, err := r.ClaimLTX(ctx, RecognizeAVCode)
	if err != nil || w == nil || w.ID != 1 {
		t.Fatal("升级前的新增条目补链后未恢复", w, err)
	}
	o, err := r.LTXOverview(ctx)
	if err != nil || o.Stats["new_used"] != 1 || o.Stats["history_used"] != 0 || o.Stats["task_count"] != 1 {
		t.Fatal(o.Stats, err)
	}
}

func TestLTXWaitingLinks(t *testing.T) {
	ctx := context.Background()
	db := avTestDB(t)
	r := repository.NewVideoRepository(db)
	owner := uuid.New()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	sync := func(links string) {
		t.Helper()
		body := sampleHeader + fmt.Sprintf("ABC-001,原题,,,,,,,,,%s,,,\n", links)
		syncLTXFixture(t, r, body)
	}
	assert := func(state string, sources int) *models.LTXWorkflow {
		t.Helper()
		o, err := r.LTXOverview(ctx)
		check(err)
		items, n, _, err := r.LTXCatalogue(ctx, models.LTXCatalogueFilter{Page: 1, PageSize: 10, State: state})
		check(err)
		if n != 1 || len(items) != 1 || len(items[0].Links) != sources || o.Stats[state] != 1 {
			t.Fatal(state, n, o.Stats)
		}
		workflows, err := r.LTXWorkflows(ctx, []int64{items[0].ID})
		check(err)
		w := workflows[items[0].ID]
		if w.State != state {
			t.Fatal(w)
		}
		if state == "waiting_links" && (w.TaskID != nil || len(w.Attempts) != 0 || !strings.Contains(w.Reason, "上游") ||
			o.Stats["failed"]+o.Stats["daily_used"]+o.Stats["history_pending"]+o.Stats["unknown_sizes"] != 0) {
			t.Fatal(w, o.Stats)
		}
		return w
	}
	sync("")
	_, err := db.Exec(ctx, `UPDATE cloud_guard SET config=config||'{"allow_history":true}';
 UPDATE ltx_settings SET auto_history=true,quota_total=2000,quota_remaining=2000,quota_checked_at=now(),
 target='{"id":"43","account":"99","path":"云盘链接/daily-ltx"}',owner_id=gen_random_uuid()`)
	check(err)
	w := assert("waiting_links", 0)
	for _, action := range []string{"ingest", "retry"} {
		if err := r.LTXAction(ctx, 1, owner, models.LTXAction{Action: action, Revision: w.Revision}, RecognizeAVCode); err == nil {
			t.Fatal("缺少下载来源时不应接受", action)
		}
	}
	if work, err := r.ClaimLTX(ctx, RecognizeAVCode); err != nil || work != nil {
		t.Fatal(work, err)
	}
	sync("")
	if assert("waiting_links", 0).Revision != w.Revision {
		t.Fatal("未换版不应反复更改等待条目")
	}
	check(r.LTXAction(ctx, 1, owner, models.LTXAction{Action: "ignore", Revision: w.Revision}, RecognizeAVCode))
	sync(testED2K)
	w = assert("ignored", 1)
	sync("")
	check(r.LTXAction(ctx, 1, owner, models.LTXAction{Action: "restore", Revision: w.Revision}, RecognizeAVCode))
	assert("waiting_links", 0)
	sync("broken")
	if work, err := r.ClaimLTX(ctx, RecognizeAVCode); err != nil || work != nil {
		t.Fatal(work, err)
	}
	assert("failed", 1)
	sync("")
	assert("waiting_links", 0)
	sync(testED2K)
	assert("available", 1)
	sync("")
	assert("waiting_links", 0)
	sync(testED2K)
	work, err := r.ClaimLTX(ctx, RecognizeAVCode)
	check(err)
	if work == nil || work.ID != 1 {
		t.Fatal("补链后应能继续原队列")
	}
	sync("")
	w = assert("downloading", 0)
	if w.TaskID == nil || *w.TaskID != work.Task.ID || len(w.Attempts) != 1 {
		t.Fatal("链接撤回不得覆盖已有任务", w)
	}
}

func TestLTXWaitingLinksManualSelection(t *testing.T) {
	ctx := context.Background()
	db := avTestDB(t)
	r := repository.NewVideoRepository(db)
	syncLTXFixture(t, r, sampleHeader+ltxFixtureRow("ABC-001", 1, ""))
	if err := r.SaveLTXTarget(ctx, models.CloudTarget{}, models.CloudTarget{Account: "99", ID: "43", Path: "云盘链接/daily-ltx"}); err != nil {
		t.Fatal(err)
	}
	if err := r.LTXAction(ctx, 1, uuid.New(), models.LTXAction{Action: "ingest", Revision: 1, LinkID: 1}, RecognizeAVCode); err != nil {
		t.Fatal(err)
	}
	syncLTXFixture(t, r, sampleHeader+"ABC-001,原题,,,,,,,,,,,,\n")
	if work, err := r.ClaimLTX(ctx, RecognizeAVCode); err != nil || work != nil {
		t.Fatal("已撤回的手选来源不应提交", work, err)
	}
	syncLTXFixture(t, r, sampleHeader+ltxFixtureRow("ABC-001", 2, ""))
	rows, err := r.LTXWorkflows(ctx, []int64{1})
	if err != nil || rows[1].State != "review" || rows[1].TaskID != nil {
		t.Fatal("不能自动替换管理员选定的来源", err, rows)
	}
}
