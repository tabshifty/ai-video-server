// Package cloudguard coordinates the background work of the shared 115 browser.
package cloudguard

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrWait    = errors.New("115 后台任务等待保护解除或空闲名额")
	ErrBudget  = errors.New("115 后台今日剩余流量不足")
	ErrChanged = errors.New("保护事件已变化，请刷新后重新确认")
)

// Config applies to automated work. Interactive playback never acquires a lease.
type Config struct {
	Enabled        bool `json:"enabled"`
	PausePlaying   bool `json:"pause_playing"`
	DailyGB        int  `json:"daily_gb"`
	Mbps           int  `json:"mbps"`
	Concurrency    int  `json:"concurrency"`
	ConfirmGB      int  `json:"confirm_gb"`
	SessionSeconds int  `json:"session_seconds"`
	PollSeconds    int  `json:"poll_seconds"`
	LTXDaily       int  `json:"ltx_daily"`
	LTXConcurrency int  `json:"ltx_concurrency"`
	AllowHistory   bool `json:"allow_history"`
	Breaker        bool `json:"breaker"`
	Failures       int  `json:"failures"`
	Cooldown       int  `json:"cooldown_minutes"`
	Notify         bool `json:"notify"`
	Telegram       bool `json:"telegram"`
}

func (c Config) Valid() bool {
	return c.DailyGB >= 1 && c.DailyGB <= 10000 && c.Mbps >= 1 && c.Mbps <= 1000 &&
		c.Concurrency >= 1 && c.Concurrency <= 8 && c.ConfirmGB >= 1 && c.ConfirmGB <= 10000 &&
		c.SessionSeconds >= 0 && c.SessionSeconds <= 900 && c.PollSeconds >= 30 && c.PollSeconds <= 3600 && c.LTXDaily >= 1 && c.LTXDaily <= 10000 &&
		c.LTXConcurrency >= 1 && c.LTXConcurrency <= 8 && c.Failures >= 1 && c.Failures <= 100 &&
		c.Cooldown >= 1 && c.Cooldown <= 1440
}

type State struct {
	Config      Config     `json:"config"`
	Paused      bool       `json:"paused"`
	Playing     bool       `json:"playing"`
	Used        int64      `json:"used_bytes"`
	Reserved    int64      `json:"reserved_bytes"`
	HasBot      bool       `json:"has_bot"`
	ChatID      string     `json:"chat_id"`
	Delivery    string     `json:"delivery"`
	Active      []string   `json:"active"`
	Risk        string     `json:"risk"`
	RiskID      uuid.UUID  `json:"risk_id"`
	RiskAt      *time.Time `json:"risk_at"`
	Failures    int        `json:"failures"`
	WaitSeconds int        `json:"wait_seconds"`
	Reason      string     `json:"reason"`
}

func (g State) blocked() string {
	switch {
	case g.Risk != "":
		return "需人工确认"
	case g.Paused:
		return "管理员已暂停"
	case g.WaitSeconds > 0:
		return "异常冷却中"
	case g.Config.Enabled && g.Config.PausePlaying && g.Playing:
		return "正在播放，后台让行"
	}
	return ""
}

type Guard struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Guard { return &Guard{db} }

const today = "(clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date"

type reader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func read(ctx context.Context, db reader) (State, error) {
	var s State
	err := db.QueryRow(ctx, `SELECT config,bot_secret<>'',chat_id,delivery,paused,coalesce(playback_until>now(),false) OR EXISTS(SELECT FROM tv_skip_guard WHERE playing_until>now()),
 CASE WHEN usage_day=`+today+` THEN used_bytes ELSE 0 END, risk,coalesce(risk_id,'00000000-0000-0000-0000-000000000000'),risk_at,
 CASE WHEN last_failure>now()-interval '5 minutes' THEN failures ELSE 0 END,
 greatest(0,ceil(extract(epoch FROM retry_at-now())))::int,
 ARRAY(SELECT kind FROM cloud_guard_leases WHERE expires>now() ORDER BY kind),
 coalesce((SELECT sum(reserved) FROM cloud_guard_leases WHERE expires>now() AND usage_day=`+today+`),0)::bigint FROM cloud_guard`).
		Scan(&s.Config, &s.HasBot, &s.ChatID, &s.Delivery, &s.Paused, &s.Playing, &s.Used, &s.Risk, &s.RiskID, &s.RiskAt, &s.Failures, &s.WaitSeconds, &s.Active, &s.Reserved)
	s.Used -= s.Reserved
	s.Reason = s.blocked()
	return s, err
}

func (g *Guard) State(ctx context.Context) (State, error) { return read(ctx, g.db) }
func (g *Guard) Pause(ctx context.Context, paused bool) error {
	_, err := g.db.Exec(ctx, "UPDATE cloud_guard SET paused=$1", paused)
	return err
}
func (g *Guard) Resume(ctx context.Context, id uuid.UUID) error {
	t, err := g.db.Exec(ctx, "UPDATE cloud_guard SET risk='',risk_id=NULL,risk_at=NULL,failures=0 WHERE risk_id=$1", id)
	if err == nil && t.RowsAffected() == 0 {
		return ErrChanged
	}
	return err
}

type browserDownloadKey struct{}

// ForBrowserDownload 仅供原生下载的提交和轮询使用。保留手动暂停、冷却和账号风险检查。
// 媒体读取仍由 AcquireTx 独立核验播放状态、流量和并发。
func ForBrowserDownload(ctx context.Context) context.Context {
	return context.WithValue(ctx, browserDownloadKey{}, true)
}

func (g *Guard) Allowed(ctx context.Context) bool {
	if g == nil {
		return true
	}
	var ok bool
	err := g.db.QueryRow(ctx, `SELECT NOT paused AND risk_id IS NULL AND (retry_at IS NULL OR retry_at<=now()) AND
 ($1 OR NOT (config->>'enabled')::boolean OR NOT (config->>'pause_playing')::boolean OR
 ((playback_until IS NULL OR playback_until<=now()) AND NOT EXISTS (SELECT FROM tv_skip_guard WHERE playing_until>now()))) FROM cloud_guard`,
		ctx.Value(browserDownloadKey{}) != nil).Scan(&ok)
	return err == nil && ok
}

// Wait checks before claiming work, without occupying a database connection.
func (g *Guard) Wait(ctx context.Context) bool {
	for ctx.Err() == nil {
		if g.Allowed(ctx) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(5 * time.Second):
		}
	}
	return false
}

// Fault contains only local labels. Raw upstream messages never reach the database.
type Fault int

const (
	Transient Fault = iota
	RateLimited
	Login
	Verification
	Forbidden
)

func (g *Guard) Report(ctx context.Context, f Fault) error {
	if g == nil {
		return nil
	}
	if f == Transient {
		_, err := g.db.Exec(ctx, `UPDATE cloud_guard SET failures=n,last_failure=now(),
 retry_at=CASE WHEN n>=(config->>'failures')::int THEN now()+make_interval(mins=>(config->>'cooldown_minutes')::int) ELSE retry_at END
 FROM (SELECT CASE WHEN last_failure>now()-interval '5 minutes' AND (retry_at IS NULL OR retry_at<last_failure) THEN failures+1 ELSE 1 END AS n FROM cloud_guard FOR UPDATE) v
 WHERE (config->>'breaker')::boolean AND (retry_at IS NULL OR retry_at<=now())`)
		return err
	}
	msg := map[Fault]string{RateLimited: "115 返回 HTTP 429，请核对频率限制", Login: "115 登录已失效，请重新登录", Verification: "115 要求安全验证或提示账号异常", Forbidden: "后台请求被拒绝，请核对文件权限与账号"}[f]
	if msg == "" {
		return fmt.Errorf("未知异常类型 %d", f)
	}
	_, err := g.db.Exec(ctx, `UPDATE cloud_guard SET risk_id=$1,risk=$2,risk_at=now(),delivery='' WHERE risk_id IS NULL AND (config->>'breaker')::boolean`, uuid.New(), msg)
	return err
}

// Playback is best-effort, reported outside the request path.
func (g *Guard) Playback(ctx context.Context) error {
	_, err := g.db.Exec(ctx, "UPDATE cloud_guard SET playback_until=now()+interval '60 seconds' WHERE playback_until IS NULL OR playback_until<now()+interval '50 seconds'")
	return err
}
