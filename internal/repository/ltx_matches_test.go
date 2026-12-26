package repository

import (
	"context"
	"path"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

func TestLTXMatchingTasks(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	normalize := func(s string) string {
		return strings.Replace(strings.TrimSuffix(path.Base(s), ".mp4"), "ABC-0", "ABC-", 1)
	}
	_, err := pool.Exec(ctx, `INSERT INTO ltx_resources(code) VALUES ('ABC-01'), ('ABC-02'), ('ABC-03'), ('ABC-3'), ('ABC-04'), ('ABC-05');
 INSERT INTO cloud_download_tasks(id,source,protocol,info_hash,source_url,status,cloud_only,declared_name,progress_percent,magnet_state,cloud_user_id) VALUES
 (11,'manual','magnet','a','secret','completed',true,'合集',100,'ready','10'),
 (12,'manual','ed2k','b','secret','downloading',false,'ABC-02.mp4',70,'',NULL),
 (13,'ltx','ed2k','c','secret','queued',true,'ABC-03.mp4',45,'','10'),
 (14,'manual','magnet','d','secret','completed',true,'ABC-04',100,'','10');
 INSERT INTO cloud_magnet_files(task_id,file_id,relative_path,pick_code,sha1,size_bytes,duration,suspect,seen_at)
 VALUES(11,'1','目录/ABC-01.mp4','secret','',800,900,false,now()),(11,'5','目录/ABC-05.mp4','secret','',800,900,false,now());
 INSERT INTO videos(id,title,type,status,original_path,transcoded_path,thumbnail_path) VALUES (gen_random_uuid(),'ABC-05','av','ready','','','');
 INSERT INTO video_cloud_sources(video_id,account_id,file_id,pick_code,file_name) SELECT id,'10','5','secret','ABC-05.mp4' FROM videos;
 INSERT INTO av_profiles(id,code) VALUES(gen_random_uuid(),'ABC-5');
 INSERT INTO av_bindings(video_id,profile_id) SELECT v.id,p.id FROM videos v CROSS JOIN av_profiles p;
 INSERT INTO ltx_entries(resource_id,effective_code,normalized,state,task_id,checked_links) VALUES(3,'ABC-03','ABC-3','downloading',13,now())`)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.CheckLTXLibrary(ctx, normalize); err != nil {
		t.Fatal(err)
	}
	items, err := r.LTXWorkflows(ctx, []int64{1, 2, 3, 4, 5, 6})
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]string{1: "#11", 2: "70%", 4: "#13", 5: "#14"} {
		w := items[id]
		if w.State != "review" || len(w.Matches) != 1 || !strings.Contains(w.Matches[0].Reason, want) || w.Matches[0].ID != "" {
			t.Errorf("资源 %d 缺少对应的任务证据 %s，得到 %+v", id, want, w)
		}
	}
	if items[3].State != "downloading" || items[6].State != "matched" {
		t.Fatal("不应覆盖正在执行或已发布的任务", items[3], items[6])
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, id := range []int64{1, 2, 3, 4, 5} {
			x := ltxAssessment{ID: id, Key: items[id].Normalized}
			if err := ltxCheck(ctx, tx, &x, normalize); err != nil {
				return err
			}
			if id == 3 && x.State != "available" || id != 3 && x.State != "review" {
				t.Errorf("提交前复核与全库结果不一致，或自身被误拦截 %+v", x)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLTXMatchingDeletedVideo(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	_, err := pool.Exec(ctx, `INSERT INTO ltx_resources(code) VALUES ('ABC-01'), ('ABC-02'), ('ABC-03');
 INSERT INTO cloud_download_tasks(id,source,protocol,info_hash,source_url,status,cloud_only) VALUES (11,'ltx','magnet','a','secret','completed',true);
 INSERT INTO videos(id,title,type,status,original_path,transcoded_path,thumbnail_path) VALUES (gen_random_uuid(),'ABC-01','av','ready','','','');
 INSERT INTO ltx_entries(resource_id,effective_code,normalized,state,task_id,checked_links,video_id,manually_matched)
 SELECT 1,'ABC-01','ABC-1','linked',11,now(),id,false FROM videos
 UNION ALL SELECT 2,'ABC-09','ABC-9','matched',NULL,now(),id,true FROM videos
 UNION ALL SELECT 3,'ABC-03','ABC-3','ignored',NULL,now(),NULL,false;
 DELETE FROM videos`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := r.LTXRecheck(ctx); err != nil {
			t.Fatal(err)
		}
		if err := r.CheckLTXLibrary(ctx, func(s string) string { return strings.Replace(s, "-0", "-", 1) }); err != nil {
			t.Fatal(err)
		}
	}
	items, err := r.LTXWorkflows(ctx, []int64{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	if items[1].State != "review" || items[1].TaskID == nil || *items[1].TaskID != 11 || items[1].Revision != 2 ||
		items[2].State != "review" || items[2].EffectiveCode != "ABC-09" || items[2].Revision != 2 || items[3].State != "ignored" {
		t.Fatal("已删除的关联须保留待核实，不能自动重新发布或改写人工决定", items[1], items[2], items[3])
	}
}

func TestLTXManualEvidence(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	norm := func(raw string) string { return strings.TrimSuffix(raw, ".mp4") }
	owner := uuid.New()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := pool.Exec(ctx, `INSERT INTO ltx_resources(code) VALUES ('ABC-11'),('ABC-12'),('ABC-13');
 INSERT INTO videos(id,title,type,status,original_path,transcoded_path,thumbnail_path)
 SELECT gen_random_uuid(),title,'av','ready',file,'','' FROM (VALUES ('第一版','a'),('第二版','b'),('无发行','ABC-12.mp4')) records(title,file);
 INSERT INTO av_profiles(id,code,content)
 SELECT id,'ABC-11',jsonb_build_object('fields',jsonb_build_object('studio',title)) FROM videos WHERE title<>'无发行';
 INSERT INTO av_profiles(id,code) VALUES(gen_random_uuid(),'ABC-13');
 INSERT INTO av_bindings(video_id,profile_id) SELECT id,id FROM videos WHERE title<>'无发行'`)
	check(err)
	check(r.CheckLTXLibrary(ctx, norm))
	rows, err := r.LTXWorkflows(ctx, []int64{1, 2, 3})
	check(err)
	for _, row := range rows {
		if row.State != "review" || row.VideoID != nil {
			t.Fatal(row)
		}
	}
	if len(rows[1].Matches) != 2 || len(rows[2].Matches) != 1 || rows[3].Matches[0].ID != "" {
		t.Fatal(rows)
	}
	match := models.LTXAction{Action: "match", Revision: 1, VideoID: uuid.MustParse(rows[1].Matches[1].ID)}
	if err := r.LTXAction(ctx, 2, owner, match, norm); err == nil {
		t.Fatal("不应采用另一条目的候选")
	}
	check(r.LTXAction(ctx, 1, owner, match, norm))
	if err := r.LTXAction(ctx, 1, owner, models.LTXAction{Action: "ignore", Revision: 1}, norm); err == nil {
		t.Fatal("过期决定不应生效")
	}
	gone := uuid.MustParse(rows[2].Matches[0].ID)
	_, err = pool.Exec(ctx, "DELETE FROM videos WHERE id=$1", gone)
	check(err)
	if err := r.LTXAction(ctx, 2, owner, models.LTXAction{Action: "match", Revision: 1, VideoID: gone}, norm); err == nil {
		t.Fatal("候选已删除")
	}
	check(r.LTXRecheck(ctx))
	check(r.CheckLTXLibrary(ctx, norm))
	rows, err = r.LTXWorkflows(ctx, []int64{1})
	check(err)
	if rows[1].State != "matched" || *rows[1].VideoID != match.VideoID || rows[1].TaskID != nil {
		t.Fatal(rows)
	}
}
