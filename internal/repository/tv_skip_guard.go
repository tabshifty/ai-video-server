package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// TVSkipMaxBytes 是每次云端取样的分片正文硬上限。
const TVSkipMaxBytes int64 = 512 << 20

// TVSkipConfig 的流量和带宽均用十进制。
type TVSkipConfig struct {
	DailyGB         int  `json:"daily_gb"`
	DailyEpisodes   int  `json:"daily_episodes"`
	Mbps            int  `json:"mbps"`
	IntervalMinutes int  `json:"interval_minutes"`
	PausePlaying    bool `json:"pause_playing"`
	PreferLocal     bool `json:"prefer_local"`
}

// Valid 与迁移的约束一致，拒绝零值和越界数值。
func (c TVSkipConfig) Valid() bool {
	return c.DailyGB >= 1 && c.DailyGB <= 100 && c.DailyEpisodes >= 1 && c.DailyEpisodes <= 500 &&
		c.Mbps >= 1 && c.Mbps <= 100 && c.IntervalMinutes >= 1 && c.IntervalMinutes <= 1440
}

// TVSkipGuard 是按数据库时间计算的全局状态。当天首个任务在领取时滚动日期。
type TVSkipGuard struct {
	Config      TVSkipConfig `json:"config"`
	Attempts    int          `json:"attempts"`
	Used        int64        `json:"used_bytes"`
	Reserved    int64        `json:"reserved_bytes"`
	Playing     bool         `json:"playing"`
	Running     bool         `json:"running"`
	Risk        string       `json:"risk"`
	RiskID      uuid.UUID    `json:"risk_id"`
	Reason      string       `json:"reason"`
	WaitSeconds int          `json:"wait_seconds"`
	midnight    time.Time
}

const skipDay = "(now() AT TIME ZONE 'Asia/Shanghai')::date"

type skipQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func readTVSkipGuard(ctx context.Context, q skipQuery, lock bool) (TVSkipGuard, error) {
	var g TVSkipGuard
	var today, insufficient bool
	sql := `SELECT daily_gb,daily_episodes,mbps,interval_minutes,pause_playing,prefer_local,
	usage_day=` + skipDay + `,attempts,used_bytes,reserved,insufficient_gb>=daily_gb,
	coalesce(playing_until>now(),false),coalesce(active_until>now(),false),risk,coalesce(risk_id,'00000000-0000-0000-0000-000000000000'::uuid),
	greatest(0,ceil(extract(epoch FROM (coalesce(active_until,last_end)+make_interval(mins=>interval_minutes)-now()))))::int,
	(` + skipDay + `+1)::timestamp AT TIME ZONE 'Asia/Shanghai' FROM tv_skip_guard`
	if lock {
		sql += " FOR UPDATE"
	}
	c := &g.Config
	err := q.QueryRow(ctx, sql).Scan(&c.DailyGB, &c.DailyEpisodes, &c.Mbps, &c.IntervalMinutes, &c.PausePlaying, &c.PreferLocal,
		&today, &g.Attempts, &g.Used, &g.Reserved, &insufficient, &g.Playing, &g.Running, &g.Risk, &g.RiskID, &g.WaitSeconds, &g.midnight)
	if err != nil {
		return g, err
	}
	if !today {
		g.Attempts, g.Used, g.Reserved, insufficient = 0, 0, 0, false
	}
	// 租约失效时无法确认实际消耗，保守按预扣上限计入当天。
	if !g.Running {
		g.Used += g.Reserved
		g.Reserved = 0
	}
	wait := g.WaitSeconds
	g.WaitSeconds = 0
	switch {
	case g.Risk != "":
		g.Reason = "等待人工确认"
	case c.PausePlaying && g.Playing:
		g.Reason = "电视正在播放，暂停取样"
	case g.Running:
		g.Reason = "正在取样"
	case g.Attempts >= c.DailyEpisodes:
		g.Reason = "今日集数已用完"
	case insufficient || g.Used >= int64(c.DailyGB)*1e9:
		g.Reason = "今日剩余流量不足"
	case wait > 0:
		g.WaitSeconds = wait
		g.Reason = "等待分集间隔"
	}
	return g, nil
}

// TVSkipGuard 查询实时状态，不改变计数或解除保护。
func (r *VideoRepository) TVSkipGuard(ctx context.Context) (TVSkipGuard, error) {
	return readTVSkipGuard(ctx, r.pool, false)
}

// SaveTVSkipConfig 只修改策略，不改正在运行的预算和风控状态。
func (r *VideoRepository) SaveTVSkipConfig(ctx context.Context, c TVSkipConfig) error {
	if !c.Valid() {
		return ErrSeriesConflict
	}
	_, err := r.pool.Exec(ctx, `UPDATE tv_skip_guard SET daily_gb=$1,daily_episodes=$2,mbps=$3,interval_minutes=$4,pause_playing=$5,prefer_local=$6`,
		c.DailyGB, c.DailyEpisodes, c.Mbps, c.IntervalMinutes, c.PausePlaying, c.PreferLocal)
	return err
}

// ResumeTVSkip 只允许管理员解除亲眼确认的这一次事件。
func (r *VideoRepository) ResumeTVSkip(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, "UPDATE tv_skip_guard SET risk='',risk_id=NULL WHERE risk_id=$1", id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrSeriesConflict
	}
	return err
}

// TouchTVPlayback 只记录全局播放有效期，不收集播放内容、账号或设备信息。
func (r *VideoRepository) TouchTVPlayback(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `UPDATE tv_skip_guard SET playing_until=clock_timestamp()+interval '60 seconds'
	WHERE playing_until IS NULL OR playing_until<now()+interval '55 seconds'`)
	return err
}
