package repository

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/cloud"
	"video-server/internal/models"
)

// LTXWork 是一次短期认领，网络调用不持有数据库事务。
type LTXWork struct {
	ID             int64
	Code           string
	Lease          uuid.UUID
	Task           models.CloudDownloadTask
	MinFree        int64
	BackgroundWait bool
}

// 只从提交权落库时起算。后台任务保留 downloading 状态与同号互斥，不因进度更新重新计时。
const ltxBackgroundWait = `(t.source='ltx' AND t.status IN ('submitting','queued') AND t.started_at IS NOT NULL
 AND t.started_at<=now()-(SELECT wait_minutes FROM ltx_settings WHERE singleton)*interval '1 minute')`

// 磁力链接的显示名可能是目录名，分段标记后不一定有扩展名。
var ltxParts = regexp.MustCompile(`(?i)(^|[^a-z0-9])(cd|disc|disk|part|pt|vol)[ _.-]*[0-9a-z]([0-9]*)([^a-z0-9]|$)|[0-9]([_ .-](0?[1-9]|[ab])|[ab])(?:\.[a-z0-9]+)?$|[上下前后][集篇]|分段|合集|合辑|不同版本|加长版|导演剪辑|[无無]修正`)
var ltxEdition = regexp.MustCompile(`(?i)4k|8k|2160p|1080p|720p|remux|uncensored|中字|字幕版|无字幕|無字幕|马赛克|馬賽克|[无無]码|[無无]碼`)
var errLTXChanged = errors.New("资源或处理状态已变化，请刷新后核对")

type ltxItem struct {
	ltxAssessment
	Active, Historical bool
	Origin             string
	Owner              *uuid.UUID
	Target             models.CloudTarget
	TaskID, LinkID     int64
	Charge             *time.Time
	Lease              *uuid.UUID
	BackgroundWait     bool
}

const ltxItemSelect = `SELECT e.resource_id,e.revision,e.state,e.effective_code,e.normalized,e.origin,e.owner_id,e.target,
 coalesce(e.task_id,0),coalesce(e.link_id,0),e.charged_date,e.lease,r.active,r.historical,r.links_updated_at,e.video_id,
 e.state='downloading' AND ` + ltxBackgroundWait + `, ` + ltxMissingLinks + `
 FROM ltx_entries e JOIN ltx_resources r ON r.id=e.resource_id LEFT JOIN cloud_download_tasks t ON t.id=e.task_id `

func loadLTX(row pgx.Row) (ltxItem, error) {
	var e ltxItem
	err := row.Scan(&e.ID, &e.Revision, &e.State, &e.Code, &e.Key, &e.Origin, &e.Owner, &e.Target, &e.TaskID, &e.LinkID, &e.Charge, &e.Lease, &e.Active, &e.Historical, &e.Checked, &e.Video, &e.BackgroundWait, &e.MissingLinks)
	return e, err
}

func (e ltxItem) setDecision(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `UPDATE ltx_entries SET state=$2,reason=$3,matches=coalesce(nullif($4::jsonb,'null'::jsonb),'[]'),
 video_id=$5,effective_code=$6,normalized=$7,revision=revision+1,lease=NULL,lease_end=NULL,updated_at=now()
 WHERE resource_id=$1`, e.ID, e.State, e.Reason, e.Matches, e.Video, e.Code, e.Key)
	return err
}

type ltxSource struct {
	id int64
	cloud.Link
}

func chooseLTXLink(ctx context.Context, tx pgx.Tx, e ltxItem, norm func(string) string) (ltxSource, string, error) {
	rows, err := tx.Query(ctx, `SELECT l.id,l.raw_url,l.info_hash FROM ltx_links l WHERE l.resource_id=$1 AND l.active AND l.error=''
 AND ($2::bigint=0 OR l.id=$2) AND NOT EXISTS(SELECT FROM ltx_attempts a WHERE a.resource_id=l.resource_id AND a.link_id=l.id)
 ORDER BY l.position,l.id`, e.ID, e.LinkID)
	if err != nil {
		return ltxSource{}, "", err
	}
	defer rows.Close()
	var choices []ltxSource
	editions := map[string]bool{}
	ambiguous := false
	for rows.Next() {
		var id int64
		var raw, hash string
		if err = rows.Scan(&id, &raw, &hash); err != nil {
			return ltxSource{}, "", err
		}
		link, parseErr := cloud.ParseLink(raw)
		if parseErr != nil || len(raw) > 8192 || strings.ContainsAny(raw, "\x00\r\n") || link.InfoHash != hash {
			continue
		}
		if link.Kind == cloud.KindED2K && !(cloud.DriveFile{Name: link.Name}).VideoName() {
			continue
		}
		nameCode := norm(link.Name)
		name, variant := cloud.SplitLTXFilename(link.Name)
		requireCode := link.Kind == cloud.KindED2K || name != link.Name
		if e.LinkID == 0 && (ltxParts.MatchString(name) || nameCode != "" && nameCode != e.Key || requireCode && nameCode == "") {
			ambiguous = true
			continue
		}
		if link.Name != "" {
			edition := strings.ToLower(strings.Join(ltxEdition.FindAllString(link.Name, -1), ","))
			editions[edition+"|"+variant] = true
		}
		choices = append(choices, ltxSource{id, link})
	}
	if err = rows.Err(); err != nil {
		return ltxSource{}, "", err
	}
	if ambiguous || len(editions) > 1 {
		return ltxSource{}, "链接包含疑似分段、不同版本或番号不明确，请选择来源", nil
	}
	if len(choices) == 0 {
		return ltxSource{}, "没有未尝试的有效来源", nil
	}
	sort.SliceStable(choices, func(i, j int) bool {
		a, b := choices[i], choices[j]
		if a.Kind != b.Kind {
			return a.Kind == cloud.KindED2K
		}
		return a.Kind == cloud.KindED2K && a.SizeBytes != nil && (b.SizeBytes == nil || *a.SizeBytes > *b.SizeBytes)
	})
	return choices[0], "", nil
}

// ClaimLTX 优先推进已提交的任务。新任务按手动、新增、历史排序，名额和首次建任务原子提交。
func (r *VideoRepository) ClaimLTX(ctx context.Context, norm func(string) string) (*LTXWork, error) {
	var work *LTXWork
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var target models.CloudTarget
		var owner *uuid.UUID
		var allowNew, allowHistory, canSubmit bool
		var reserve int64
		err := tx.QueryRow(ctx, `SELECT target,owner_id,auto_new,auto_history AND (SELECT history FROM cloud_guard_ltx),reserve_gb,
 next_submit<=now()
 FROM ltx_settings FOR UPDATE SKIP LOCKED`).Scan(&target, &owner, &allowNew, &allowHistory, &reserve, &canSubmit)
		if err != nil {
			return err
		}
		// 在发送前退出的任务必须重新排队，不能以“已提交”的身份绕开限额、暂停和目录检查。
		if _, err = tx.Exec(ctx, `UPDATE ltx_entries e SET state='blocked',lease=NULL,lease_end=NULL,
 reason='等待重新核实提交条件',revision=revision+1 FROM cloud_download_tasks t
 WHERE e.state='downloading' AND (e.lease IS NULL OR e.lease_end<now()) AND e.task_id=t.id AND t.status='pending'`); err != nil {
			return err
		}
		// 已提交的任务即使暂停也要核对。明确未提交的受阻项等待恢复。
		e, err := loadLTX(tx.QueryRow(ctx, ltxItemSelect+`WHERE e.state='downloading' AND e.due<=now()
 AND (e.lease IS NULL OR e.lease_end<now()) ORDER BY e.due LIMIT 1 FOR UPDATE OF e SKIP LOCKED`))
		// 到期的慢任务给可提交的新任务让位。没有空位、暂停或限速时仍按原顺序查询回执。
		if canSubmit && target.ID != "" && (errors.Is(err, pgx.ErrNoRows) || err == nil && e.BackgroundWait) {
			q, quotaErr := readLTXQuota(tx.QueryRow(ctx, ltxQuotaQuery))
			if quotaErr != nil {
				return quotaErr
			}
			candidate, claimErr := loadLTX(tx.QueryRow(ctx, ltxItemSelect+`
 WHERE (SELECT count(*) FROM ltx_entries busy LEFT JOIN cloud_download_tasks t ON t.id=busy.task_id
        WHERE busy.state='downloading' AND NOT `+ltxBackgroundWait+`)<(SELECT least(concurrency,slots) FROM ltx_settings CROSS JOIN cloud_guard_ltx)
 AND r.active AND e.due<=now() AND e.lease IS NULL AND (
   (e.state IN ('queued','blocked') AND (e.origin='manual' OR (e.origin='new' AND $1) OR (e.origin='history' AND $2)))
   OR (e.state='available' AND (($1 AND NOT r.historical) OR ($2 AND r.historical)))
   OR (e.state='failed' AND e.retry_new_links AND r.links_updated_at>e.checked_links AND
       ((e.origin='new' AND $1) OR (e.origin='history' AND $2)))
 ) AND ((e.origin='manual' AND e.state IN ('queued','blocked')) OR ($3 AND (e.charged_date IS NOT NULL OR $4)))
 ORDER BY (e.origin='manual' AND e.state IN ('queued','blocked')) DESC,r.historical,
 CASE WHEN NOT r.historical THEN (r.first_seen_at AT TIME ZONE 'Asia/Shanghai')::date END,
 coalesce(r.added_at,r.date) DESC NULLS LAST,r.code
 LIMIT 1 FOR UPDATE OF e SKIP LOCKED`, allowNew, allowHistory && !q.waitForSync, q.monthLeft > 0, q.dailyLeft > 0))
			if !errors.Is(claimErr, pgx.ErrNoRows) {
				e, err = candidate, claimErr
			}
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if e.State == "available" {
			e.Origin = "new"
			if e.Historical {
				e.Origin = "history"
			}
			e.Target, e.Owner = target, owner
		}
		if e.State == "failed" {
			e.TaskID, e.LinkID = 0, 0
		}
		repo := NewCloudDownloadRepositoryWithTx(tx)
		var task models.CloudDownloadTask
		if e.TaskID != 0 {
			task, err = repo.GetByID(ctx, e.TaskID)
			if err != nil {
				return err
			}
			if task.Source != models.CloudDownloadSourceLTX {
				return errLTXChanged
			}
		}
		if e.TaskID == 0 || task.Status == models.CloudDownloadPending {
			if e.Target != target {
				e.State, e.Reason = "review", "保存目录已变化，请核对原账号和目录"
				return e.setDecision(ctx, tx)
			}
			if err = ltxCheck(ctx, tx, &e.ltxAssessment, norm); err != nil {
				return err
			}
			if e.State == "waiting_links" && e.LinkID != 0 {
				e.State, e.Reason = "review", "所选来源已移除，请核对链接"
			}
			if e.State != "available" {
				return e.setDecision(ctx, tx)
			}
			if e.TaskID != 0 {
				var valid bool
				if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM ltx_links WHERE id=$1 AND resource_id=$2 AND info_hash=$3
 AND active AND error='' AND protocol=$4)`, e.LinkID, e.ID, task.InfoHash, task.Protocol).Scan(&valid); err != nil {
					return err
				}
				if !valid {
					e.State, e.Reason = "review", "待提交的来源已移除，请核对链接"
					return e.setDecision(ctx, tx)
				}
			}
			if e.Origin != "manual" && e.Charge == nil {
				var charged bool
				if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM ltx_entries WHERE charged_code=$1 AND charged_date=`+ltxToday+")", e.Key).Scan(&charged); err != nil {
					return err
				}
				if charged {
					e.State, e.Reason = "review", "该番号已占用今日名额，请核对原任务"
					return e.setDecision(ctx, tx)
				}
			}
			if e.TaskID == 0 {
				src, reason, err := chooseLTXLink(ctx, tx, e, norm)
				if err != nil {
					return err
				}
				if reason != "" {
					e.State, e.Reason = "review", reason
					if reason == "没有未尝试的有效来源" {
						_, err = tx.Exec(ctx, `UPDATE ltx_entries SET state='failed',reason=$2,retry_new_links=true,checked_links=$3,revision=revision+1,
       origin=$4,target=$5,owner_id=$6,updated_at=now() WHERE resource_id=$1`, e.ID, reason, e.Checked, e.Origin, e.Target, e.Owner)
						return err
					}
					return e.setDecision(ctx, tx)
				}
				var fresh bool
				task, fresh, err = repo.CreateOrGet(ctx, models.CloudDownloadTask{Source: models.CloudDownloadSourceLTX, Protocol: string(src.Kind),
					InfoHash: src.InfoHash, SourceURL: src.Raw, DeclaredName: src.Name, DeclaredSize: src.SizeBytes, Status: "pending", CloudOnly: true, Target: e.Target, CreatedBy: e.Owner})
				if err != nil {
					return err
				}
				if !fresh {
					e.State, e.Reason = "review", "相同链接已有云下载任务，保留原任务，请核实关联"
					return e.setDecision(ctx, tx)
				}
				e.TaskID, e.LinkID = task.ID, src.id
				if _, err = tx.Exec(ctx, `INSERT INTO ltx_attempts(resource_id,link_id,task_id,state) VALUES ($1,$2,$3,'等待提交')`, e.ID, e.LinkID, e.TaskID); err != nil {
					return err
				}
			}
			if _, err = tx.Exec(ctx, `UPDATE ltx_settings SET problem='',next_submit=now()+interval_seconds*interval '1 second'`); err != nil {
				return err
			}
		}
		lease := uuid.New()
		_, err = tx.Exec(ctx, `UPDATE ltx_entries SET state='downloading',task_id=$2,link_id=$3,owner_id=$4,target=$5,origin=$6,
   charged_code=CASE WHEN $6 IN ('history','new') THEN coalesce(charged_code,normalized) ELSE charged_code END,
   charged_date=CASE WHEN $6 IN ('history','new') THEN coalesce(charged_date,`+ltxToday+`) ELSE charged_date END,
   lease=$7,lease_end=now()+interval '6 minutes',checked_links=$8, retry_new_links=false, updated_at=now(),reason='',revision=revision+1
   WHERE resource_id=$1`, e.ID, e.TaskID, e.LinkID, e.Owner, e.Target, e.Origin, lease, e.Checked)
		if err != nil {
			return err
		}
		work = &LTXWork{ID: e.ID, Code: e.Code, Task: task, Lease: lease, MinFree: reserve * 1000000000, BackgroundWait: e.BackgroundWait}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return work, err
}

// FinishLTX 在有效租约内记录轮询、受阻或明确的失败。只有明确失败才可更换来源。
func (r *VideoRepository) FinishLTX(ctx context.Context, w *LTXWork, state, message string) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if state == "waiting" || state == "downloading" {
			if _, err := tx.Exec(ctx, "SELECT FROM ltx_settings FOR UPDATE"); err != nil {
				return err
			}
		}
		next, label, delay := state, "待确认", 0
		switch state {
		case "failed":
			label = "下载失败"
			var more bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM ltx_links l WHERE resource_id=$1 AND active AND error=''
    AND NOT EXISTS(SELECT FROM ltx_attempts a WHERE a.link_id=l.id))`, w.ID).Scan(&more); err != nil {
				return err
			}
			if more {
				next = "queued"
			}
		case "waiting":
			next, label, delay = "blocked", "等待恢复", 60
		case "downloading":
			label, delay = "下载中", 15
			if w.BackgroundWait {
				label, delay = "后台等待", 60
			}
		case "scan_failed":
			next, label = "review", "扫描失败"
		case "review":
		default:
			return errLTXChanged
		}
		tag, err := tx.Exec(ctx, `UPDATE ltx_entries SET state=$3,reason=$4,lease=NULL,lease_end=NULL,
    task_id=CASE WHEN $3='queued' THEN NULL ELSE task_id END, link_id=CASE WHEN $3='queued' THEN NULL ELSE link_id END,
    retry_new_links=($3='failed'),due=now()+$5::int*interval '1 second',revision=revision+1,updated_at=now()
    WHERE resource_id=$1 AND lease=$2 AND lease_end>clock_timestamp() AND state='downloading'`, w.ID, w.Lease, next, message, delay)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errLTXChanged
		}
		if _, err = tx.Exec(ctx, "UPDATE ltx_attempts SET state=$2,reason=$3 WHERE task_id=$1", w.Task.ID, label, message); err != nil {
			return err
		}
		if state == "waiting" {
			_, err = tx.Exec(ctx, `UPDATE ltx_settings SET problem=$1,next_submit=greatest(next_submit,now()+interval '60 seconds')`, message)
		} else if state == "downloading" {
			_, err = tx.Exec(ctx, `UPDATE ltx_settings SET problem='' WHERE next_submit<=now()`)
		}
		return err
	})
}
