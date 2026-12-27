package repository

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/tvskip"
)

type TVSkipJob struct {
	Ticket uuid.UUID
	File   cloud.DriveFile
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
		var episode, video uuid.UUID
		f := &job.File
		err := tx.QueryRow(ctx, `SELECT e.id,e.video_id,c.account_id,c.file_id,c.pick_code,c.file_name,c.file_size,c.sha1,coalesce(v.duration_seconds,0)
 FROM tv_skip_seasons k JOIN tv_episodes e USING(series_id,season)
 JOIN videos v ON v.id=e.video_id AND v.type='episode' AND v.status='ready'
 JOIN video_cloud_sources c ON c.video_id=v.id AND NOT c.localized
 LEFT JOIN tv_skip_samples s ON s.episode_id=e.id
 WHERE k.enabled AND NOT e.invalid AND (s.state IS NULL OR s.state='idle' OR s.lease_until<=now())
 AND NOT EXISTS (SELECT FROM tv_skip_samples WHERE state='running' AND lease_until>now())
 ORDER BY e.series_id,e.season,e.number LIMIT 1 FOR UPDATE OF e,k,c,v SKIP LOCKED`).
			Scan(&episode, &video, &f.Account, &f.ID, &f.Pick, &f.Name, &f.Size, &f.SHA, &f.Duration)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO tv_skip_samples (episode_id,video_id,state,lease_until)
 VALUES($1,$2,'running',now()+interval '12 minutes')
 ON CONFLICT(episode_id) DO UPDATE SET ticket=excluded.ticket,state=excluded.state,lease_until=excluded.lease_until
 RETURNING ticket`, episode, video).Scan(&job.Ticket)
	})
	return job, err
}

// TVSkipActive 换源或撤下后中止取片，暂停本季则允许已领取的一集正常完成。
func (r *VideoRepository) TVSkipActive(ctx context.Context, ticket uuid.UUID) (bool, error) {
	var active bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tv_skip_samples s JOIN (`+viewerReady+`) r ON s.episode_id=r.id AND s.video_id=r.video_id
 WHERE s.ticket=$1 AND s.state='running' AND s.lease_until>now())`, ticket).Scan(&active)
	return active, err
}

// FinishTVSkip 只接收固定的中文错误摘要。累计已读取字节与耗时，失败重试也计入。
func (r *VideoRepository) FinishTVSkip(ctx context.Context, ticket uuid.UUID, fp tvskip.Fingerprint, bytes, elapsedMS int64, failure string) error {
	var data []byte
	if failure == "" {
		var err error
		data, err = json.Marshal(fp)
		if err != nil {
			return err
		}
	}
	_, err := r.pool.Exec(ctx, `UPDATE tv_skip_samples SET state=CASE WHEN $2='' THEN 'ready' ELSE 'failed' END,
 lease_until=NULL,error=$2,bytes=bytes+$3,elapsed_ms=elapsed_ms+$4,fingerprint=$5,duration_ms=$6
 WHERE ticket=$1 AND state='running' AND lease_until>now()`, ticket, failure, bytes, elapsedMS, data, fp.DurationMS)
	return err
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
 FROM tv_skip_context q JOIN tv_skip_samples s ON q.ticket=s.ticket WHERE NOT q.matched LIMIT 1`).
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
