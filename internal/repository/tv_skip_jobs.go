package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/cloudguard"
	"video-server/internal/tvskip"
)

// TVSkipJob 携带不可跨日的单次取样预算及领取时的限速和本地文件快照。
type TVSkipJob struct {
	SeriesTitle     string
	Season, Episode int
	Ticket          uuid.UUID
	File            cloud.DriveFile
	LocalPath       string
	Budget          int64
	Mbps            int
	Lease           *cloudguard.Lease
	Deadline        time.Time
	Midnight        bool
}

// ClaimTVSkip 全局串行领取，事务内只读来源和登记租约，不持锁等待 115。
// 换绑级联删除旧任务，进程退出留下的租约过期后可被新票据取代。
func (r *VideoRepository) ClaimTVSkip(ctx context.Context) (TVSkipJob, error) {
	var job TVSkipJob
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var acquired bool
		if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtext('tv_skip_samples'))`).Scan(&acquired); err != nil {
			return err
		}
		if !acquired {
			return pgx.ErrNoRows
		}
		guard, err := readTVSkipGuard(ctx, tx, true)
		if err != nil {
			return err
		}
		if guard.Reason != "" {
			return pgx.ErrNoRows
		}
		c := guard.Config
		job.Budget = min(TVSkipMaxBytes, int64(c.DailyGB)*1e9-guard.Used)
		job.Mbps = c.Mbps
		var episode, video uuid.UUID
		f := &job.File
		err = tx.QueryRow(ctx, `SELECT e.id,e.video_id,c.account_id,c.file_id,c.pick_code,c.file_name,c.file_size,c.sha1,coalesce(v.duration_seconds,0),t.title,e.season,e.number
 FROM tv_skip_seasons k JOIN tv_episodes e USING(series_id,season)
 JOIN tv_series t ON t.id=e.series_id
 JOIN videos v ON v.id=e.video_id AND v.type='episode' AND v.status='ready'
 JOIN video_cloud_sources c ON c.video_id=v.id AND NOT c.localized
 LEFT JOIN tv_skip_samples s ON s.episode_id=e.id
 WHERE k.enabled AND NOT e.invalid AND (s.state IS NULL OR s.state='idle' OR s.lease_until<=now())
 AND NOT EXISTS (SELECT FROM tv_skip_samples WHERE state='running' AND lease_until>now())
 ORDER BY e.series_id,e.season,e.number LIMIT 1 FOR UPDATE OF e,k,c,v SKIP LOCKED`).
			Scan(&episode, &video, &f.Account, &f.ID, &f.Pick, &f.Name, &f.Size, &f.SHA, &f.Duration, &job.SeriesTitle, &job.Season, &job.Episode)
		if err != nil {
			return err
		}
		if c.PreferLocal && f.Size > 0 {
			err = tx.QueryRow(ctx, `SELECT coalesce((SELECT local_path FROM cloud_download_tasks
			WHERE cloud_user_id=$1 AND cloud_file_id=$2 AND status='completed' AND local_path<>'' AND declared_size=$3
			AND (drive_sha1='' OR upper(drive_sha1)=upper($4)) ORDER BY id DESC LIMIT 1),'')`, f.Account, f.ID, f.Size, f.SHA).Scan(&job.LocalPath)
			if err != nil {
				return err
			}
		}
		job.Ticket = uuid.New()
		job.Lease, err = r.CloudGuard().AcquireTx(ctx, tx, job.Ticket, "片头片尾", job.Budget)
		if errors.Is(err, cloudguard.ErrBudget) || errors.Is(err, cloudguard.ErrWait) {
			return pgx.ErrNoRows
		}
		if err != nil {
			return err
		}
		speed := c.Mbps * 125000
		if n := job.Lease.BytesPerSecond; n > 0 {
			speed = min(speed, n)
		}
		// 最低带宽下也允许读完整个预算。跨日停止旧任务，不把前一天的额度带到第二天。
		timeout := 10*time.Minute + time.Duration(job.Budget*1e6/int64(speed))*time.Microsecond
		job.Deadline = time.Now().Add(timeout)
		if !job.Deadline.Before(guard.midnight) {
			job.Deadline = guard.midnight
			job.Midnight = true
		}
		until := job.Deadline.Add(2 * time.Minute)
		err = tx.QueryRow(ctx, `INSERT INTO tv_skip_samples (episode_id,video_id,state,lease_until,ticket)
 VALUES($1,$2,'running',$3,$4)
 ON CONFLICT(episode_id) DO UPDATE SET ticket=excluded.ticket,state=excluded.state,lease_until=excluded.lease_until
 RETURNING ticket`, episode, video, until, job.Ticket).Scan(&job.Ticket)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE tv_skip_guard SET usage_day=`+skipDay+`,attempts=$1,used_bytes=$2,reserved=$3,
		 active_ticket=$4,active_until=$5,insufficient_gb=0`, guard.Attempts+1, guard.Used, job.Budget, job.Ticket, until)
		return err
	})
	return job, err
}

// TVSkipActive 换源或撤下后中止取片，暂停本季则允许已领取的一集正常完成。
func (r *VideoRepository) TVSkipActive(ctx context.Context, ticket uuid.UUID) (bool, error) {
	var active bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tv_skip_samples s JOIN (`+viewerReady+`) r ON s.episode_id=r.id AND s.video_id=r.video_id
 JOIN tv_skip_guard g ON g.active_ticket=s.ticket WHERE s.ticket=$1 AND s.state='running' AND s.lease_until>now() AND g.risk='' AND (NOT g.pause_playing OR g.playing_until IS NULL OR g.playing_until<=now()))`, ticket).Scan(&active)
	return active, err
}

// TVSkipResult 的错误和风控字段只能使用内部生成的中文摘要。
type TVSkipResult struct {
	Stage                  string
	HTTPStatus             int
	Fault                  cloudguard.Fault
	Fingerprint            tvskip.Fingerprint
	Bytes, ElapsedMS       int64
	Failure, Risk          string
	Deferred, Insufficient bool
}

// EndTVSkip 在同一事务中结算日预算和分集。换源删除了旧分集也不能抹去已读流量和风控。
func (r *VideoRepository) EndTVSkip(ctx context.Context, ticket uuid.UUID, result TVSkipResult) error {
	state := "ready"
	var data []byte
	switch {
	case result.Deferred || result.Risk != "":
		state = "idle"
	case result.Failure != "":
		state = "failed"
	default:
		var err error
		data, err = json.Marshal(result.Fingerprint)
		if err != nil {
			return err
		}
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE tv_skip_guard SET used_bytes=used_bytes+$2,
		insufficient_gb=CASE WHEN $3 THEN ((used_bytes+reserved)/1000000000)::int ELSE 0 END,
		active_ticket=NULL,active_until=NULL,reserved=0,last_end=clock_timestamp(),risk=$4,
		risk_id=CASE WHEN $4<>'' THEN gen_random_uuid() END WHERE active_ticket=$1`,
			ticket, result.Bytes, result.Insufficient, result.Risk)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		if e := cloudguard.EndTx(ctx, tx, ticket, result.Bytes); e != nil && !errors.Is(e, cloudguard.ErrChanged) {
			return e
		}
		_, err = tx.Exec(ctx, `UPDATE tv_skip_samples SET state=$2,lease_until=NULL,error=$3,
		bytes=bytes+$4,elapsed_ms=elapsed_ms+$5,fingerprint=$6,duration_ms=$7
		WHERE ticket=$1 AND state='running' AND lease_until>now()`,
			ticket, state, result.Failure, result.Bytes, result.ElapsedMS, data, result.Fingerprint.DurationMS)
		return err
	})
}

type TVSkipMatch struct {
	SeriesID    uuid.UUID
	Season      int
	Ticket      uuid.UUID
	PeerTickets []string
	HasPrevious bool
	Current     tvskip.Fingerprint
	Peers       []tvskip.Fingerprint
}

// NextTVSkipMatch 在同一快照里读取参与者。指纹变化只触发附近分集重算，不再读取网盘。
func (r *VideoRepository) NextTVSkipMatch(ctx context.Context) (TVSkipMatch, error) {
	var m TVSkipMatch
	var current []byte
	var peers [][]byte
	err := r.pool.QueryRow(ctx, `SELECT q.series_id,q.season,q.ticket,q.peers,q.has_previous,s.fingerprint,
 ARRAY(SELECT p.fingerprint FROM unnest(q.peers) WITH ORDINALITY t(ticket,n)
 JOIN tv_skip_samples p ON p.ticket=t.ticket::uuid ORDER BY t.n)
 FROM tv_skip_context q JOIN tv_skip_samples s ON q.ticket=s.ticket WHERE NOT q.matched
 AND NOT EXISTS(SELECT FROM tv_skip_guard WHERE pause_playing AND playing_until>now()) LIMIT 1`).
		Scan(&m.SeriesID, &m.Season, &m.Ticket, &m.PeerTickets, &m.HasPrevious, &current, &peers)
	if err != nil {
		return m, err
	}
	if err = json.Unmarshal(current, &m.Current); err != nil {
		return m, err
	}
	m.Peers = make([]tvskip.Fingerprint, len(peers))
	for i, data := range peers {
		if err = json.Unmarshal(data, &m.Peers[i]); err != nil {
			return m, err
		}
	}
	return m, nil
}

func (r *VideoRepository) SaveTVSkipMatch(ctx context.Context, m TVSkipMatch, segments []tvskip.Segment) error {
	if segments == nil {
		segments = []tvskip.Segment{}
	}
	if !validTVSkips(segments, m.Current.DurationMS) {
		return ErrSeriesConflict
	}
	_, err := r.pool.Exec(ctx, `UPDATE tv_skip_samples s SET matched_peers=q.peers,matched_previous=q.has_previous,segments=$4
 FROM tv_skip_context q WHERE q.ticket=s.ticket AND q.ticket=$1 AND q.peers=$2 AND q.has_previous=$3 AND NOT q.matched
 AND q.series_id=$5 AND q.season=$6`,
		m.Ticket, m.PeerTickets, m.HasPrevious, segments, m.SeriesID, m.Season)
	return err
}
