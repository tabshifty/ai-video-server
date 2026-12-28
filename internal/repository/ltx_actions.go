package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

// ErrLTXAction 表示资源状态或所选来源不允许当前操作。
var ErrLTXAction = errors.New("请核对当前状态、番号或所选来源")

func ltxAudit(ctx context.Context, tx pgx.Tx, e ltxItem, a models.LTXAction, owner uuid.UUID) error {
	_, err := tx.Exec(ctx, `INSERT INTO ltx_decisions(resource_id,owner_id,action,revision,code,video_id,candidate_id)
 VALUES($1,$2,$3,$4,$5,$6,$7)`, e.ID, owner, a.Action, e.Revision, e.Code, e.Video, nullableLTXID(a.CandidateID))
	return err
}
func nullableLTXID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

// LTXAction 按操作时的版本重新匹配和核对来源，不能从浏览器指定实际下载链接。
func (r *VideoRepository) LTXAction(ctx context.Context, id int64, owner uuid.UUID, a models.LTXAction, norm func(string) string) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var target models.CloudTarget
		if err := tx.QueryRow(ctx, "SELECT target FROM ltx_settings FOR SHARE").Scan(&target); err != nil {
			return err
		}
		e, err := loadLTX(tx.QueryRow(ctx, ltxItemSelect+"WHERE e.resource_id=$1 FOR UPDATE OF e", id))
		if errors.Is(err, pgx.ErrNoRows) {
			return errLTXChanged
		}
		if err != nil {
			return err
		}
		if a.Action == "ingest" && (e.State == "queued" || e.State == "downloading" || e.State == "linked" || e.State == "matched") {
			return nil
		}
		if e.Revision != a.Revision || e.Lease != nil {
			return errLTXChanged
		}
		if a.Action == "scrape" || a.Action == "translate" {
			if e.State != "linked" || e.Video == nil {
				return ErrLTXAction
			}
			if err = ltxRetryMetadata(ctx, tx, e, a); err != nil {
				return err
			}
			return ltxAudit(ctx, tx, e, a, owner)
		}
		if e.State == "linked" || e.State == "downloading" || e.State == "queued" || (e.State == "ignored" && a.Action != "restore") {
			return ErrLTXAction
		}
		var status string
		if e.TaskID > 0 {
			if err := tx.QueryRow(ctx, "SELECT status FROM cloud_download_tasks WHERE id=$1 AND source='ltx'", e.TaskID).Scan(&status); err != nil {
				return err
			}
		}
		switch a.Action {
		case "ignore":
			e.State, e.Reason = "ignored", "管理员已忽略"
		case "match", "restore", "correct":
			if a.Action == "restore" && e.State != "ignored" {
				return ErrLTXAction
			}
			if a.Action == "correct" {
				e.Code = strings.ToUpper(strings.TrimSpace(a.Code))
				e.Key = norm(e.Code)
				if e.Key == "" || len(e.Code) > 64 {
					return ErrLTXAction
				}
			}
			if err = ltxCheck(ctx, tx, &e.ltxAssessment, norm); err != nil {
				return err
			}
			if a.Action == "match" {
				found := false
				for _, m := range e.Matches {
					if m.ID == a.VideoID.String() {
						found = true
						break
					}
				}
				if !found || a.VideoID == uuid.Nil {
					return ErrLTXAction
				}
				var ok bool
				if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM videos WHERE id=$1 AND status='ready' AND type='av')", a.VideoID).Scan(&ok); err != nil {
					return err
				}
				if !ok {
					return errLTXChanged
				}
				e.Video, e.State, e.Reason = &a.VideoID, "matched", "管理员已确认已有影片"
			} else if e.State == "available" && e.TaskID > 0 {
				e.State, e.Reason = "review", "请核对现有下载结果"
				if status == "pending" {
					e.State = "blocked"
				}
			}
			if _, err = tx.Exec(ctx, "UPDATE ltx_entries SET manually_matched=$2 WHERE resource_id=$1", id, a.Action == "match"); err != nil {
				return err
			}
		case "rescan":
			if status != "completed" || e.State != "review" || e.Target != target {
				return ErrLTXAction
			}
			e.State, e.Reason = "downloading", "等待重新扫描"
			if _, err = tx.Exec(ctx, "UPDATE ltx_entries SET due=now() WHERE resource_id=$1", id); err != nil {
				return err
			}
		case "ingest", "retry":
			if !e.Active || e.MissingLinks || e.State == "waiting_links" || target.ID == "" || e.State == "matched" || (status != "" && status != "pending" && status != "failed") || a.LinkID < 0 {
				return ErrLTXAction
			}
			if status == "pending" {
				if e.Target != target {
					return ErrLTXAction
				}
				if a.LinkID > 0 && a.LinkID != e.LinkID {
					// 只有旧来源已撤回且从未进入提交阶段，才允许放弃该次尝试。
					tag, err := tx.Exec(ctx, `UPDATE cloud_download_tasks SET status='failed',error_message='提交前来源已撤回',finished_at=now(),updated_at=now()
 WHERE id=$1 AND status='pending' AND source='ltx' AND NOT EXISTS(SELECT FROM ltx_links WHERE id=$2 AND active AND error='')`, e.TaskID, e.LinkID)
					if err != nil {
						return err
					}
					if tag.RowsAffected() != 1 {
						return ErrLTXAction
					}
					if _, err = tx.Exec(ctx, "UPDATE ltx_attempts SET state='未提交',reason='提交前来源已撤回' WHERE task_id=$1", e.TaskID); err != nil {
						return err
					}
					status = "failed"
				}
			}
			if err = ltxCheck(ctx, tx, &e.ltxAssessment, norm); err != nil {
				return err
			}
			if e.State == "available" {
				if a.LinkID > 0 {
					var valid bool
					if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM ltx_links l WHERE resource_id=$1 AND id=$2 AND active AND error=''
      AND NOT EXISTS(SELECT FROM ltx_attempts a WHERE a.link_id=l.id))`, id, a.LinkID).Scan(&valid); err != nil {
						return err
					}
					if !valid {
						return ErrLTXAction
					}
				}
				if status != "pending" {
					e.TaskID = 0
					e.LinkID = a.LinkID
				}
				e.Origin = "manual"
				e.State, e.Reason = "queued", "等待核对并提交"
				_, err = tx.Exec(ctx, `UPDATE ltx_entries SET due=now(),target=$2,owner_id=$3,origin=$4,task_id=nullif($5::bigint,0),
      link_id=nullif($6::bigint,0),retry_new_links=false WHERE resource_id=$1`, id, target, owner, e.Origin, e.TaskID, e.LinkID)
				if err != nil {
					return err
				}
			}
		default:
			return ErrLTXAction
		}
		if err = e.setDecision(ctx, tx); err != nil {
			return err
		}
		return ltxAudit(ctx, tx, e, a, owner)
	})
}

func enqueueLTXAV(ctx context.Context, tx pgx.Tx, id, profile uuid.UUID) (int64, error) {
	var job int64
	err := tx.QueryRow(ctx, `INSERT INTO av_jobs(video_id,batch,mode,site,profile_id)
 VALUES($1,$2,'ltx','javstash',$3) ON CONFLICT DO NOTHING RETURNING id`, id, uuid.New(), profile).Scan(&job)
	return job, err
}

func ltxRetryMetadata(ctx context.Context, tx pgx.Tx, e ltxItem, a models.LTXAction) error {
	var profile uuid.UUID
	var translating bool
	err := tx.QueryRow(ctx, `SELECT b.profile_id,e.translate_lease IS NOT NULL AND e.translate_until>now() FROM av_bindings b
 JOIN ltx_entries e ON e.profile_id=b.profile_id AND e.video_id=b.video_id JOIN av_profiles p ON p.id=b.profile_id
 JOIN videos v ON v.id=b.video_id AND v.type='av' AND v.status='ready'
 WHERE e.resource_id=$1 AND p.code=e.normalized AND p.content->>'original_code'=e.effective_code
 AND ($2='scrape' OR EXISTS(SELECT FROM av_jobs j WHERE j.id=e.av_job_id AND j.profile_id=p.id AND j.video_id=e.video_id
 AND j.site='javstash' AND j.mode='ltx' AND j.state IN ('成功','部分成功')))
 AND NOT EXISTS(SELECT FROM av_jobs WHERE profile_id=p.id AND state IN ('等待','执行中'))`, e.ID, a.Action).Scan(&profile, &translating)
	if errors.Is(err, pgx.ErrNoRows) || translating {
		return errLTXChanged
	}
	if err != nil {
		return err
	}
	if a.Action == "scrape" {
		job, err := enqueueLTXAV(ctx, tx, *e.Video, profile)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE ltx_entries SET av_job_id=$2,revision=revision+1,translation_state='',translation_note='',translate_lease=NULL,translation_field='' WHERE resource_id=$1`, e.ID, job)
		return err
	}
	if a.Field != "" && a.Field != "title" && a.Field != "overview" {
		return ErrLTXAction
	}
	_, err = tx.Exec(ctx, `UPDATE ltx_entries SET revision=revision+1,translation_state='待补译',translation_note='',translate_lease=NULL,translation_field=$2 WHERE resource_id=$1`, e.ID, a.Field)
	return err
}

// PublishLTX 只接受后端重新核验过的本任务候选，写入播放源、原号及发行绑定。
func (r *VideoRepository) PublishLTX(ctx context.Context, id int64, lease uuid.UUID, owner uuid.UUID, a models.LTXAction, f cloud.DriveFile, norm func(string) string) error {
	if !f.Valid() || a.CandidateID == uuid.Nil {
		return ErrLTXAction
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT FROM ltx_settings FOR SHARE"); err != nil {
			return err
		}
		e, err := loadLTX(tx.QueryRow(ctx, ltxItemSelect+"WHERE e.resource_id=$1 AND (lease IS NULL OR lease_end>clock_timestamp()) FOR UPDATE OF e", id))
		if err != nil {
			return err
		}
		manual := lease == uuid.Nil
		if !e.Active || e.Target.Account != f.Account || (manual && (a.Revision != e.Revision || e.State != "review" || e.Lease != nil)) ||
			(!manual && (e.State != "downloading" || e.Lease == nil || *e.Lease != lease)) {
			return errLTXChanged
		}
		var valid bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM cloud_magnet_files c JOIN cloud_download_tasks t ON t.id=c.task_id
   JOIN ltx_settings s ON s.target=t.target_folder WHERE c.id=$1 AND t.id=$2 AND c.file_id=$3 AND t.source='ltx'
   AND t.status='completed' AND t.cloud_user_id=$4 AND t.target_folder=$5 AND c.pick_code=$6 AND c.size_bytes=$7
   AND (c.sha1='' OR lower(c.sha1)=lower($8)) AND c.ltx_parent=$9)`,
			a.CandidateID, e.TaskID, f.ID, f.Account, e.Target, f.Pick, f.Size, f.SHA, f.Parent).Scan(&valid); err != nil {
			return err
		}
		if !valid {
			return errLTXChanged
		}
		if err = lockCloudFile(ctx, tx, f); err != nil {
			return err
		}
		if err = ltxCheck(ctx, tx, &e.ltxAssessment, norm); err != nil {
			return err
		}
		sha := cloudVideoSHA(f.SHA)
		var other uuid.UUID
		err = tx.QueryRow(ctx, `SELECT video_id FROM video_cloud_sources WHERE account_id=$1 AND (file_id=$2 OR ($3<>'' AND sha1=$3)) LIMIT 1`, f.Account, f.ID, sha).Scan(&other)
		if err == nil && (e.Video == nil || *e.Video != other) {
			e.State, e.Reason, e.Video = "review", "该文件已关联其他影片，请核实号码和文件", nil
		} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if e.State == "available" {
			site := "japanese"
			if strings.HasPrefix(e.Key, "FC2-") {
				site = "fc2"
			}
			vid, err := insertCloudVideo(ctx, tx, e.Owner, CloudVideoInput{Type: "av", Site: site, Title: e.Code}, f.Name, "ready", f.Duration)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `INSERT INTO video_cloud_sources(video_id,account_id,file_id,pick_code,file_name,file_size,sha1,subtitle_parent)
    VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, vid, f.Account, f.ID, f.Pick, f.Name, f.Size, sha, f.Parent); err != nil {
				return err
			}
			profile, err := linkAVTx(ctx, tx, vid, e.Key, uuid.Nil, false, e.Code, false)
			if err != nil {
				return err
			}
			// 排队失败只影响资料，已核实的播放源仍然发布。
			var job *int64
			if err = pgx.BeginFunc(ctx, tx, func(sub pgx.Tx) error {
				j, err := enqueueLTXAV(ctx, sub, vid, profile)
				if err == nil {
					job = &j
				}
				return err
			}); err != nil {
				job = nil
			}
			if _, err = tx.Exec(ctx, "UPDATE ltx_entries SET profile_id=$2,av_job_id=$3 WHERE resource_id=$1", id, profile, job); err != nil {
				return err
			}
			e.State, e.Reason, e.Video = "linked", "已关联云端播放源", &vid
		}
		if err = e.setDecision(ctx, tx); err != nil {
			return err
		}
		label := map[string]string{"matched": "复用已有影片", "linked": "已关联", "review": "待确认"}[e.State]
		if _, err = tx.Exec(ctx, "UPDATE ltx_attempts SET state=$2,reason=$3 WHERE task_id=$1", e.TaskID, label, e.Reason); err != nil {
			return err
		}
		if manual {
			return ltxAudit(ctx, tx, e, a, owner)
		}
		return nil
	})
}
