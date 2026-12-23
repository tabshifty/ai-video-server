package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
)

func (r *VideoRepository) AVFilename(ctx context.Context, id uuid.UUID) (string, error) {
	var name string
	err := r.pool.QueryRow(ctx, `SELECT COALESCE(s.file_name,NULLIF(v.original_path,''),v.title) FROM videos v LEFT JOIN video_cloud_sources s ON s.video_id=v.id WHERE v.id=$1 AND type='av' AND status='ready'`, id).Scan(&name)
	return name, err
}

func (r *VideoRepository) AVMatches(ctx context.Context, code string) ([]models.AVProfile, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,code,revision,content FROM av_profiles WHERE code=$1 ORDER BY id`, code)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.AVProfile
	for rows.Next() {
		var p models.AVProfile
		if err = rows.Scan(&p.ID, &p.Code, &p.Revision, &p.AVContent); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// 显式指定发行或新建同号发行。自动任务只允许首次创建，不凭同号覆盖关联。
func (r *VideoRepository) LinkAV(ctx context.Context, video uuid.UUID, code string, id uuid.UUID, separate bool) (uuid.UUID, error) {
	return r.LinkAVOriginal(ctx, video, code, id, separate, "")
}

func (r *VideoRepository) LinkAVOriginal(ctx context.Context, video uuid.UUID, code string, id uuid.UUID, separate bool, original string) (uuid.UUID, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return id, err
	}
	defer tx.Rollback(ctx)
	id, err = linkAVTx(ctx, tx, video, code, id, separate, original, false)
	if err != nil {
		return id, err
	}
	return id, tx.Commit(ctx)
}

func linkAVTx(ctx context.Context, tx pgx.Tx, video uuid.UUID, code string, id uuid.UUID, separate bool, original string, requireUnbound bool) (uuid.UUID, error) {
	// 等待并发关联操作提交后，用下一条语句读取最新绑定。
	var locked uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM videos WHERE id=$1 AND type='av' AND status='ready' FOR UPDATE`, video).Scan(&locked)
	if err != nil {
		return id, err
	}
	var bound, active bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM av_bindings WHERE video_id=$1),
 EXISTS(SELECT FROM av_jobs WHERE video_id=$1 AND state IN ('等待','执行中'))`, video).Scan(&bound, &active); err != nil {
		return id, err
	}
	if requireUnbound && bound {
		return id, errors.New("视频关联已变化，请重新核对")
	}
	if active && (requireUnbound || separate || id != uuid.Nil || code == "") {
		return id, errors.New("任务执行中，请稍后调整关联")
	}
	if code == "" {
		_, err = tx.Exec(ctx, `DELETE FROM av_bindings WHERE video_id=$1`, video)
	} else {
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,1))`, code); err != nil {
			return id, err
		}
		if id == uuid.Nil {
			if !separate {
				var exists bool
				if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM av_profiles WHERE code=$1)`, code).Scan(&exists); err != nil {
					return id, err
				}
				if bound || exists {
					return id, errors.New("已有同号资料，请核对发行后选择关联")
				}
			}
			id = uuid.New()
			if _, err = tx.Exec(ctx, `INSERT INTO av_profiles(id,code,content) VALUES($1,$2,$3)`, id, code, models.AVContent{OriginalCode: original}); err != nil {
				return id, err
			}
		}
		var linked uuid.UUID
		err = tx.QueryRow(ctx, `INSERT INTO av_bindings(video_id,profile_id) SELECT $1,id FROM av_profiles WHERE id=$2 AND code=$3 ON CONFLICT(video_id) DO UPDATE SET profile_id=excluded.profile_id RETURNING profile_id`, video, id, code).Scan(&linked)
	}
	if err != nil {
		return id, err
	}
	if active && id != uuid.Nil {
		if _, err = tx.Exec(ctx, `UPDATE av_jobs SET profile_id=$2 WHERE video_id=$1 AND state IN ('等待','执行中')`, video, id); err != nil {
			return id, err
		}
	}
	return id, nil
}

// 首次确认候选时，将发行关联与内容更新一起提交，修订冲突不能留下空关联。
func (r *VideoRepository) SaveAVSelection(ctx context.Context, video uuid.UUID, unbound, separate bool, p models.AVProfile) error {
	return r.saveAVSelection(ctx, video, unbound, separate, p, 0)
}

// ConfirmAVDate 将人工核对结果和对应任务的日期选择一并保存。
func (r *VideoRepository) ConfirmAVDate(ctx context.Context, video uuid.UUID, p models.AVProfile, job int64) error {
	if job <= 0 {
		return errors.New("请指定刮削任务")
	}
	return r.saveAVSelection(ctx, video, false, false, p, job)
}

func (r *VideoRepository) saveAVSelection(ctx context.Context, video uuid.UUID, unbound, separate bool, p models.AVProfile, job int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if unbound {
		if p.ID == uuid.Nil {
			p.Revision = 1
		}
		p.ID, err = linkAVTx(ctx, tx, video, p.Code, p.ID, separate, p.OriginalCode, true)
		if err != nil {
			return err
		}
	} else {
		var current uuid.UUID
		if err = tx.QueryRow(ctx, `SELECT b.profile_id FROM videos v JOIN av_bindings b ON b.video_id=v.id
 WHERE v.id=$1 AND v.type='av' AND v.status='ready' FOR UPDATE OF v,b`, video).Scan(&current); err != nil || current != p.ID {
			return errors.New("视频关联已变化，请重新核对")
		}
	}
	if job > 0 {
		tag, err := tx.Exec(ctx, `UPDATE av_snapshots s SET fields=s.fields || jsonb_build_object('confirmed_date',$3::text)
 FROM av_jobs j WHERE s.profile_id=$1 AND s.job_id=$2 AND j.id=s.job_id AND j.profile_id=s.profile_id
 AND j.state NOT IN ('等待','执行中') AND s.fields->>'conflict' LIKE '发行日期不一致%'`, p.ID, job, p.Fields["release_date"])
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errors.New("任务尚未结束或来源已变化，请刷新")
		}
	}
	if err = saveAVContent(ctx, tx, p); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *VideoRepository) AVProfile(ctx context.Context, video uuid.UUID) (models.AVProfile, error) {
	var p models.AVProfile
	err := r.pool.QueryRow(ctx, `SELECT p.id,p.code,p.revision,p.content,ARRAY(SELECT v.title FROM av_bindings b2 JOIN videos v ON b2.video_id=v.id WHERE b2.profile_id=p.id ORDER BY v.title)
 FROM av_profiles p JOIN av_bindings b ON b.profile_id=p.id JOIN videos v ON v.id=b.video_id WHERE b.video_id=$1 AND v.type='av' AND v.status='ready'`, video).Scan(&p.ID, &p.Code, &p.Revision, &p.AVContent, &p.Versions)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	rows, err := r.pool.Query(ctx, `SELECT job_id,site,result,captured_at,fields FROM av_snapshots WHERE profile_id=$1 ORDER BY job_id DESC,site`, p.ID)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var item models.AVSnapshot
		if err = rows.Scan(&item.JobID, &item.Site, &item.Result, &item.At, &item.Fields); err != nil {
			return p, err
		}
		p.History = append(p.History, item)
	}
	return p, rows.Err()
}

func (r *VideoRepository) SaveAV(ctx context.Context, p models.AVProfile) error {
	return saveAVContent(ctx, r.pool, p)
}

func saveAVContent(ctx context.Context, db execer, p models.AVProfile) error {
	tag, err := db.Exec(ctx, `UPDATE av_profiles SET content=$3,revision=revision+1 WHERE id=$1 AND revision=$2`, p.ID, p.Revision, p.AVContent)
	if err == nil && tag.RowsAffected() != 1 {
		return errors.New("共享资料已变化，请刷新后再试")
	}
	return err
}

func (r *VideoRepository) RecordAV(ctx context.Context, job models.AVJob, profile uuid.UUID, item models.AVSnapshot) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO av_snapshots(profile_id,job_id,site,result,fields)
 SELECT $1,id,$3,$4,$5 FROM av_jobs WHERE id=$2 AND attempt=$6 AND state='执行中' AND profile_id=$1 ON CONFLICT DO NOTHING`, profile, job.ID, item.Site, item.Result, item.Fields, job.Attempt)
	return err
}

func (r *VideoRepository) SkipAV(ctx context.Context, id, batch uuid.UUID, mode, reason string) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO av_jobs(video_id,batch,mode,state,message)
 SELECT id,$2,$3,'跳过',$4 FROM videos WHERE id=$1 AND type='av'`, id, batch, mode, reason)
	return err
}

func (r *VideoRepository) EnqueueAV(ctx context.Context, id, batch uuid.UUID, mode, site string) error {
	tag, err := r.pool.Exec(ctx, `INSERT INTO av_jobs(video_id,batch,mode,site,profile_id) SELECT v.id,$2,$3,$4,b.profile_id FROM videos v LEFT JOIN av_bindings b ON v.id=b.video_id WHERE v.id=$1 AND v.type='av' AND v.status='ready'  ON CONFLICT DO NOTHING`, id, batch, mode, site)
	if err == nil && tag.RowsAffected() == 0 {
		return r.SkipAV(ctx, id, batch, mode, "已有任务或状态已变化")
	}
	if err == nil && tag.RowsAffected() > 0 {
		_, err = r.pool.Exec(ctx, `UPDATE videos SET metadata=metadata-'av_queue_error' WHERE id=$1 AND metadata ? 'av_queue_error'`, id)
	}
	return err
}

func (r *VideoRepository) ClaimAV(ctx context.Context) (models.AVJob, error) {
	var j models.AVJob
	err := r.pool.QueryRow(ctx, `UPDATE av_jobs SET state='执行中',attempt=$1,updated_at=now() WHERE id=(
 SELECT id FROM av_jobs WHERE state='等待' OR (state='执行中' AND updated_at<now()-interval '15 minutes')
 ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING id,video_id,mode,site,attempt,profile_id`, uuid.New()).Scan(&j.ID, &j.Video, &j.Mode, &j.Site, &j.Attempt, &j.Profile)
	return j, err
}

func (r *VideoRepository) FinishAV(ctx context.Context, j models.AVJob, state, message string) error {
	_, err := r.pool.Exec(ctx, `UPDATE av_jobs SET state=$3,message=$4,updated_at=now() WHERE id=$1 AND attempt=$2`, j.ID, j.Attempt, state, message)
	return err
}

func (r *VideoRepository) AVImageAllowed(ctx context.Context, id, image uuid.UUID) bool {
	return r.AVMediaKind(ctx, id, image) != ""
}

// 必须从当前视频绑定的资料取出资源类型，不能用客户端指定的扩展名决定读哪个文件。
func (r *VideoRepository) AVMediaKind(ctx context.Context, id, image uuid.UUID) string {
	var kind string
	err := r.pool.QueryRow(ctx, `SELECT art->>'kind'
		FROM av_bindings b JOIN videos v ON v.id=b.video_id JOIN av_profiles p ON p.id=b.profile_id
		CROSS JOIN LATERAL jsonb_array_elements(NULLIF(p.content->'artwork','null'::jsonb)) art
		WHERE v.id=$1 AND v.status='ready' AND v.type='av' AND art->>'id'=$2 AND art->>'kind' IN ('poster','cover','still','trailer') LIMIT 1`, id, image.String()).Scan(&kind)
	if err != nil {
		return ""
	}
	return kind
}

func (r *VideoRepository) AVJobs(ctx context.Context) ([]models.AVJob, error) {
	// 纯日期冲突确认后不再提示待处理。混有其他问题时保留原任务结果。
	rows, err := r.pool.Query(ctx, `SELECT j.id,j.video_id,j.batch,j.mode,j.site,v.title,
 CASE WHEN j.state='待人工确认' AND d.only_dates AND d.confirmed IS NOT NULL THEN '已确认' ELSE j.state END,
 j.message, CASE WHEN d.has_dates THEN COALESCE(d.confirmed,'待选择') ELSE '' END
 FROM av_jobs j JOIN videos v ON v.id=j.video_id
 LEFT JOIN LATERAL (
 SELECT bool_or(s.fields->>'conflict' LIKE '发行日期不一致%') AS has_dates,
 bool_and(COALESCE(s.fields->>'conflict','') LIKE '发行日期不一致%') AS only_dates,
 max(s.fields->>'confirmed_date') AS confirmed
 FROM av_snapshots s WHERE s.profile_id=j.profile_id AND s.job_id=j.id
 ) d ON j.state NOT IN ('等待','执行中') AND EXISTS (
 SELECT FROM av_bindings b WHERE b.video_id=j.video_id AND b.profile_id=j.profile_id)
 WHERE j.batch IN (SELECT batch FROM av_jobs GROUP BY batch ORDER BY max(id) DESC LIMIT 30) ORDER BY j.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.AVJob
	for rows.Next() {
		var j models.AVJob
		if err = rows.Scan(&j.ID, &j.Video, &j.Batch, &j.Mode, &j.Site, &j.Title, &j.State, &j.Message, &j.DateReview); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (r *VideoRepository) applyAVDetail(ctx context.Context, d *models.VideoDetail) {
	var content models.AVContent
	var code string
	if r.pool.QueryRow(ctx, `SELECT code,content FROM av_profiles p JOIN av_bindings b ON p.id=b.profile_id JOIN videos v ON v.id=b.video_id WHERE v.type='av' AND b.video_id=$1`, d.ID).Scan(&code, &content) != nil {
		return
	}
	if content.OriginalCode != "" {
		code = content.OriginalCode
	}
	d.AV = map[string]string{"code": code}
	for _, k := range []string{"title", "overview", "release_date", "actors", "tags", "studio", "series", "publisher", "directors", "runtime", "rating", "distribution_date"} {
		d.AV[k] = content.Fields[k]
	}
	if d.Description == "" {
		d.Description = content.Fields["overview"]
	}
	for _, tag := range strings.Split(content.Fields["tags"], "、") {
		if tag != "" && !slices.Contains(d.Tags, tag) {
			d.Tags = append(d.Tags, tag)
		}
	}
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT a.name,v.id,v.title FROM video_actors mine JOIN actors a ON a.id=mine.actor_id JOIN video_actors other ON other.actor_id=a.id JOIN videos v ON v.id=other.video_id WHERE mine.video_id=$1 AND v.id<>$1 AND v.type='av' AND v.status='ready' AND a.active ORDER BY a.name,v.title LIMIT 40`, d.ID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var actor, title string
			var id uuid.UUID
			if rows.Scan(&actor, &id, &title) == nil {
				d.AVRelated = append(d.AVRelated, map[string]string{"actor": actor, "id": id.String(), "title": title})
			}
		}
	}
	for _, a := range content.Artwork {
		url := fmt.Sprintf("/api/v1/videos/%s/av-images/%s", d.ID, a.ID)
		if a.Kind == "trailer" {
			if a.ID.String() == content.Fields["trailer"] {
				d.AV["trailer"] = url
			}
		} else if a.Kind == "still" {
			d.AVImages = append(d.AVImages, url)
		} else if a.ID.String() == content.Fields["cover"] {
			if d.ThumbnailPath == "" || isCloudFrame(d.ThumbnailPath) {
				d.AV["cover"] = url
			} else {
				d.AVImages = append(d.AVImages, url)
			}
		}
	}
}

func (r *VideoRepository) AVCachedTranslation(ctx context.Context, key string, translate func() (string, error)) (string, error) {
	var value string
	e := r.pool.QueryRow(ctx, `SELECT translated FROM av_translations WHERE cache_key=$1`, key).Scan(&value)
	if !errors.Is(e, pgx.ErrNoRows) {
		return value, e
	}
	value, e = translate()
	if e != nil {
		return "", e
	}
	_, e = r.pool.Exec(ctx, `INSERT INTO av_translations VALUES($1,$2) ON CONFLICT DO NOTHING`, key, value)
	return value, e
}

func (r *VideoRepository) LinkAVActors(ctx context.Context, video uuid.UUID, ids []uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO video_actors(video_id,actor_id,source) SELECT v.id,a.id,'scrape_av' FROM videos v CROSS JOIN actors a WHERE v.id=$1 AND v.type='av' AND v.status='ready' AND a.id=ANY($2) AND a.active ON CONFLICT DO NOTHING`, video, ids)
	return err
}

// 合并只处理 AV 关系，保留被合并记录及其人工字段供核对。
func (r *VideoRepository) MergeAVActor(ctx context.Context, from, to uuid.UUID, confirm bool) ([]string, error) {
	if from == to {
		return nil, errors.New("请选择不同的演员")
	}
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	var names []string
	var count int
	e = tx.QueryRow(ctx, `SELECT count(*) FROM actors WHERE id IN ($1,$2) AND active AND source NOT IN ('tmdb','scrape_movie','scrape_tmdb')`, from, to).Scan(&count)
	if e != nil || count != 2 {
		return nil, errors.New("请选择两位有效的 AV 演员")
	}
	e = tx.QueryRow(ctx, `SELECT ARRAY(SELECT title FROM videos JOIN video_actors ON video_id=id WHERE actor_id=$1 AND type='av' ORDER BY title)`, from).Scan(&names)
	if e != nil || !confirm {
		return names, e
	}
	if len(names) == 0 {
		return nil, errors.New("没有可合并的 AV 关联")
	}
	var other bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM video_actors a JOIN videos v ON v.id=a.video_id WHERE actor_id IN ($1,$2) AND v.type<>'av') OR EXISTS(SELECT FROM image_actors WHERE actor_id=$1)`, from, to).Scan(&other)
	if e != nil || other {
		return nil, errors.New("演员已关联其他类型的视频，不能合并")
	}
	_, e = tx.Exec(ctx, `UPDATE actors t SET aliases=ARRAY(SELECT DISTINCT unnest(t.aliases||f.aliases||ARRAY[f.name])),avatar_url=coalesce(nullif(t.avatar_url,''),f.avatar_url),updated_at=now() FROM actors f WHERE t.id=$2 AND f.id=$1`, from, to)
	if e != nil {
		return nil, e
	}
	_, e = tx.Exec(ctx, `WITH moved AS (DELETE FROM video_actors WHERE actor_id=$1 RETURNING video_id,source) INSERT INTO video_actors(video_id,actor_id,source) SELECT video_id,$2,source FROM moved ON CONFLICT DO NOTHING`, from, to)
	if e != nil {
		return nil, e
	}
	_, e = tx.Exec(ctx, `UPDATE actors SET active=false WHERE id=$1`, from)
	if e != nil {
		return nil, e
	}
	return names, tx.Commit(ctx)
}
