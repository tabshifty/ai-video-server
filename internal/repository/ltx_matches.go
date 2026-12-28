package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
)

type ltxExisting struct {
	ResourceID int64
	Match      models.LTXMatch
}

type ltxMatchIndex struct {
	library map[string][]models.LTXMatch
	entries map[string][]ltxExisting
}

const ltxBusy = `(other.state IN ('queued','downloading','blocked','linked','matched')
 OR (other.state IN ('review','failed') AND other.task_id IS NOT NULL))`

// 仅完整快照没有任何来源时等待补链。非空坏链接保留错误行，已建任务沿用原处理流程。
const ltxMissingLinks = `(r.row_hash<>'' AND e.task_id IS NULL
 AND NOT EXISTS(SELECT FROM ltx_links l WHERE l.resource_id=r.id AND l.active)
 AND NOT EXISTS(SELECT FROM ltx_attempts a WHERE a.resource_id=r.id))`

func ltxTaskReason(label string, id int64, progress *float64) string {
	reason := fmt.Sprintf("%s #%d", label, id)
	if progress != nil {
		reason += fmt.Sprintf("（%.0f%%）", *progress)
	}
	return reason
}

// ltxLibrary 使用项目原有番号识别器，避免每个目录条目都扫描一次片库。
func ltxLibrary(ctx context.Context, tx pgx.Tx, normalize func(string) string, only string) (*ltxMatchIndex, error) {
	rows, err := tx.Query(ctx, `
 SELECT coalesce(v.id::text,''),coalesce(v.title,''),coalesce(p.code,''),coalesce(p.content->>'original_code',''),
 coalesce(p.content->'fields'->>'release_date',''),coalesce(p.content->'fields'->>'studio',''),
 coalesce(s.file_name,NULLIF(v.metadata->>'original_filename',''),v.original_path,''),coalesce(v.status,''),0,NULL
 FROM videos v LEFT JOIN av_bindings b ON b.video_id=v.id FULL JOIN av_profiles p ON p.id=b.profile_id
 LEFT JOIN video_cloud_sources s ON s.video_id=v.id
 WHERE (v.type='av' OR v.id IS NULL) AND ($1='' OR p.code IS NULL OR p.code=$1)
 UNION ALL
 SELECT '',coalesce(nullif(t.declared_name,''),t.ingest_title,''),'','','','',coalesce(f.relative_path,''),t.status,t.id,t.progress_percent
 FROM cloud_download_tasks t LEFT JOIN cloud_magnet_files f ON f.task_id=t.id AND t.status='completed'
 WHERE t.source<>'ltx' AND (t.status IN ('pending','submitting','queued','ready','downloading','blocked')
 OR (t.status='completed' AND t.cloud_only AND t.protocol='magnet'
   AND NOT EXISTS(SELECT FROM video_cloud_sources s WHERE s.account_id=t.cloud_user_id
      AND (s.file_id=coalesce(f.file_id,t.cloud_file_id) OR (f.sha1<>'' AND s.sha1=f.sha1)))))`, only)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	idx := &ltxMatchIndex{library: map[string][]models.LTXMatch{}, entries: map[string][]ltxExisting{}}
	for rows.Next() {
		var m models.LTXMatch
		var name, status string
		var taskID int64
		var progress *float64
		if err := rows.Scan(&m.ID, &m.Title, &m.Code, &m.OriginalCode, &m.ReleaseDate, &m.Studio, &name, &status, &taskID, &progress); err != nil {
			return nil, err
		}
		if m.Code != "" {
			m.Confirmed = status == "ready"
			m.Reason = "已有同号发行"
			if !m.Confirmed {
				m.Reason = "发行尚无已发布影片"
				m.ID = ""
			}
			idx.library[m.Code] = append(idx.library[m.Code], m)
			continue
		}
		m.Reason = "仅标题或文件名匹配"
		if taskID > 0 {
			label := "同号云下载任务"
			if status == "completed" {
				label = "同号磁力任务待选片"
			}
			m.Reason = ltxTaskReason(label, taskID, progress)
		} else if status != "ready" {
			m.Reason = "同号影片尚未就绪"
			m.ID = ""
		}
		for i, v := range []string{name, m.Title} {
			if v == "" {
				continue
			}
			n := normalize(v)
			if n == "" || only != "" && n != only || i == 1 && n == m.Code {
				continue
			}
			m.Code = n
			match := m
			if i == 0 && taskID > 0 {
				match.Title = name
			}
			idx.library[n] = append(idx.library[n], match)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	// 单独保存条目编号，提交和发布复核时排除本条正在执行的任务。
	rows, err = tx.Query(ctx, `SELECT other.resource_id,other.normalized,other.effective_code,coalesce(other.task_id,0),t.progress_percent
 FROM ltx_entries other LEFT JOIN cloud_download_tasks t ON t.id=other.task_id
 WHERE other.normalized<>'' AND ($1='' OR other.normalized=$1) AND `+ltxBusy, only)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e ltxExisting
		var taskID int64
		var progress *float64
		m := &e.Match
		if err := rows.Scan(&e.ResourceID, &m.Code, &m.OriginalCode, &taskID, &progress); err != nil {
			return nil, err
		}
		m.Reason = fmt.Sprintf("同号 LTX 资源 #%d 已有关联或任务", e.ResourceID)
		if taskID != 0 {
			m.Reason = ltxTaskReason("同号 LTX 云下载任务", taskID, progress)
		}
		idx.entries[m.Code] = append(idx.entries[m.Code], e)
	}
	return idx, rows.Err()
}

type ltxAssessment struct {
	ID                       int64
	Code, Key, State, Reason string
	Video                    *uuid.UUID
	Matches                  []models.LTXMatch
	Checked                  time.Time
	Revision                 int64
	Orphaned                 bool
	MissingLinks             bool
}

func (a *ltxAssessment) assess(idx *ltxMatchIndex) {
	a.Matches = idx.library[a.Key]
	if len(a.Matches) == 0 {
		for _, e := range idx.entries[a.Key] {
			if e.ResourceID != a.ID {
				a.Matches = append(a.Matches, e.Match)
			}
		}
	}
	a.State, a.Reason, a.Video = "available", "", nil
	switch {
	case a.Orphaned:
		a.State, a.Reason = "review", "原关联影片已删除，请核实已有任务与候选"
	case a.Key == "":
		a.State, a.Reason = "review", "无法确认唯一番号，请修正"
	case len(a.Matches) == 1 && a.Matches[0].Confirmed:
		id, err := uuid.Parse(a.Matches[0].ID)
		if err == nil {
			a.State, a.Reason, a.Video = "matched", "已有同号影片", &id
		}
	case len(a.Matches) > 0:
		a.State, a.Reason = "review", "请核对同号资料或在途任务"
	case a.MissingLinks:
		a.State, a.Reason = "waiting_links", "上游暂未提供下载链接"
	}
}

// CheckLTXLibrary 在同一事务中应用只读匹配结果，保留人工选择、忽略及活动任务。
func (r *VideoRepository) CheckLTXLibrary(ctx context.Context, normalize func(string) string) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var all bool
		err := tx.QueryRow(ctx, "SELECT recheck FROM ltx_settings WHERE singleton FOR UPDATE SKIP LOCKED").Scan(&all)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT r.id,coalesce(e.effective_code,r.code),r.links_updated_at,coalesce(e.revision,0),
 coalesce(e.state IN ('linked','matched') AND e.video_id IS NULL AND (e.state='linked' OR e.task_id IS NOT NULL OR e.manually_matched),false),`+ltxMissingLinks+`
 FROM ltx_resources r LEFT JOIN ltx_entries e ON e.resource_id=r.id
 WHERE r.active AND (e.resource_id IS NULL OR e.state='unchecked' OR
 (e.state IN ('linked','matched') AND e.video_id IS NULL) OR
 (e.state IN ('available','waiting_links') AND EXISTS(SELECT FROM ltx_entries other WHERE other.normalized=e.normalized AND `+ltxBusy+`)) OR
 ($1 AND e.state IN ('available','waiting_links','review','matched') AND e.task_id IS NULL AND NOT e.manually_matched))
 ORDER BY r.id`, all)
		if err != nil {
			return err
		}
		var entries []ltxAssessment
		for rows.Next() {
			var e ltxAssessment
			if err := rows.Scan(&e.ID, &e.Code, &e.Checked, &e.Revision, &e.Orphaned, &e.MissingLinks); err != nil {
				rows.Close()
				return err
			}
			entries = append(entries, e)
		}
		if err = rows.Err(); err != nil {
			return err
		}
		if len(entries) > 0 {
			idx, err := ltxLibrary(ctx, tx, normalize, "")
			if err != nil {
				return err
			}
			for i := range entries {
				x := &entries[i]
				x.Key = normalize(x.Code)
				x.assess(idx)
			}
			_, err = tx.Exec(ctx, `INSERT INTO ltx_entries(resource_id,effective_code,normalized,state,reason,video_id,matches,checked_links,revision)
 SELECT a."ID",a."Code",a."Key",a."State",a."Reason",a."Video",coalesce(nullif(a."Matches",'null'::jsonb),'[]'),a."Checked",a."Revision"+1
 FROM jsonb_to_recordset($1) AS a("ID" bigint,"Code" text,"Key" text,"State" text,"Reason" text,"Video" uuid,"Matches" jsonb,"Checked" timestamptz,"Revision" bigint)
 ON CONFLICT(resource_id) DO UPDATE SET normalized=excluded.normalized,state=excluded.state,reason=excluded.reason,video_id=excluded.video_id,
 matches=excluded.matches,revision=excluded.revision,checked_links=excluded.checked_links,updated_at=now()
 WHERE ltx_entries.revision=excluded.revision-1`, entries)
			if err != nil {
				return err
			}
		}
		if all {
			_, err = tx.Exec(ctx, "UPDATE ltx_settings SET recheck=false")
		}
		return err
	})
}

// ltxCheck 锁定与现有发行关联相同的键，提交和发布不能只相信旧的覆盖率快照。
func ltxCheck(ctx context.Context, tx pgx.Tx, x *ltxAssessment, normalize func(string) string) error {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,1))", x.Key); err != nil {
		return err
	}
	idx, err := ltxLibrary(ctx, tx, normalize, x.Key)
	if err != nil {
		return err
	}
	x.assess(idx)
	return nil
}
