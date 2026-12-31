package cloud

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"video-server/internal/cloudguard"
)

type playbackKey struct{}
type localCopyKey struct{}

func playing(ctx context.Context) bool { return ctx.Value(playbackKey{}) != nil }

type sessionCache struct {
	sync.Mutex
	state    State
	id       string
	cookies  [32]byte
	checked  time.Time
	ttl      time.Duration
	nextBeat atomic.Int64
}

// Playback reserves no background capacity. A slow database cannot stall the player.
func (d *Drive) Playback(ctx context.Context) context.Context {
	if d != nil && d.client != nil && d.client.Guard != nil {
		c := d.client
		last, now := c.cache.nextBeat.Load(), time.Now().Unix()
		if now >= last && c.cache.nextBeat.CompareAndSwap(last, now+10) {
			go func() {
				beat, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				if err := c.Guard.Playback(beat); err != nil {
					slog.Warn("未写入云播放状态")
				}
			}()
		}
	}
	return context.WithValue(ctx, playbackKey{}, true)
}

func (d *Drive) Guard() *cloudguard.Guard {
	if d == nil || d.client == nil {
		return nil
	}
	return d.client.Guard
}

// Verify the current tab, page identity and browser cookies locally on every hit.
// A stale page global alone must never authorize another account.
func sessionIdentity(ctx context.Context, s *Session) (string, [32]byte) {
	var id string
	if s.Evaluate(ctx, `typeof USER_ID!=="undefined" && USER_ID ? String(USER_ID) : ""`, &id) != nil || id == "" {
		return "", [32]byte{}
	}
	raw, err := s.call(ctx, "Network.getCookies", map[string]any{"urls": []string{PanPageURL, "https://my.115.com/"}})
	var present struct{ Cookies []json.RawMessage }
	if err != nil || json.Unmarshal(raw, &present) != nil || len(present.Cookies) == 0 {
		return "", [32]byte{}
	}
	return id, sha256.Sum256(raw)
}

func (c *Client) checkSession(ctx context.Context, s *Session, target string, inspect bool) (State, error) {
	s.client = c
	if c.Guard == nil || (!inspect && !playing(ctx) && ctx.Value(localCopyKey{}) == nil) {
		return Probe(ctx, s)
	}
	cache := &c.cache
	user, sig := sessionIdentity(ctx, s)
	cache.Lock()
	state := cache.state
	hit := user != "" && state.LoggedIn && user == state.UserID && target == cache.id && cache.cookies == sig && time.Since(cache.checked) < cache.ttl
	cache.Unlock()
	if hit {
		return state, nil
	}
	state, err := Probe(ctx, s)
	if err != nil || !state.LoggedIn || user == "" || user != state.UserID {
		c.invalidate()
		return state, err
	}
	// A cache-policy lookup is optional and bounded, even during pool contention.
	q, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	cfg, e := c.Guard.State(q)
	stop()
	if e == nil && cfg.Config.SessionSeconds > 0 {
		cache.Lock()
		cache.state, cache.id, cache.checked, cache.ttl, cache.cookies = state, target, time.Now(), time.Duration(cfg.Config.SessionSeconds)*time.Second, sig
		cache.Unlock()
	}
	return state, nil
}

func (c *Client) rememberQuota(target string, state State) {
	c.cache.Lock()
	defer c.cache.Unlock()
	if target == c.cache.id && state.UserID == c.cache.state.UserID {
		c.cache.state.Quota = state.Quota
	}
}

// InvalidateSession drops read-only verification after an admin policy change.
func (d *Drive) InvalidateSession() {
	if d != nil && d.client != nil {
		d.client.invalidate()
	}
}
func (c *Client) invalidate() {
	c.cache.Lock()
	c.cache.state = State{}
	c.cache.Unlock()
}

// Only observe fetches in our own expression. No global browser state is changed.
// Inspect small JSON error fields, never media, credentials, filenames or URLs.
func watchFetch(expr string) string {
	return `(async()=>{
 let status=0,warning=false
 const checked=async(...args)=>{
 const r=await globalThis.fetch(...args)
 if(!r.ok)status=r.status
 if((r.headers.get('content-type')||'').includes('application/json')){
 const json=r.json.bind(r)
 r.json=async()=>{const j=await json()
 if(j&&(j.state===false||j.state===0||j.errno>0||j.errcode>0))
 warning=/安全验证|验证码|访问过于频繁|操作频繁|账号异常|帐号异常|风控|captcha|too many requests/i.test([j.msg,j.message,j.error,j.error_msg].join(' '))
 return j}
 }
 return r}
 const value=await (async(fetch)=>(` + expr + `))(checked)
 if(value && typeof value==='object' && (value.state===false||value.error_msg))
 warning=warning||/安全验证|验证码|访问过于频繁|操作频繁|账号异常|帐号异常|风控|captcha|too many requests/i.test([value.error_msg,value.msg,value.error].join(' '))
 return {value,status,warning}
 })()`
}

// 普通后台操作仍在 401/403 时停止，单集分析的判定不能改变其重试语义。
func RiskStop(err error) bool {
	status := HTTPStatus(err)
	return status == 401 || status == 403 || SkipRisk(err) != ""
}

func (c *Client) observeResponse(ctx context.Context, status int, warning bool) error {
	var err error
	switch {
	case warning:
		err = errSkipWarning
		if status >= 400 {
			err = errors.Join(err, mediaStatus(status))
		}
	case status == 401 || status == 403 || status == 429 || status >= 500:
		err = mediaStatus(status)
	default:
		return nil
	}
	c.observe(ctx, err)
	if RiskStop(err) && !playing(ctx) {
		return err
	}
	return nil
}

func (c *Client) observe(ctx context.Context, err error) {
	if c == nil || c.Guard == nil || err == nil || ctx.Err() != nil {
		return
	}
	var status mediaStatusCode
	var f cloudguard.Fault
	switch {
	case errors.Is(err, ErrLoginRequired):
		f = cloudguard.Login
	case errors.Is(err, errSkipWarning):
		f = cloudguard.Verification
	case errors.As(err, &status):
		switch status {
		case 429:
			f = cloudguard.RateLimited
		case 401, 403:
			c.invalidate()
			if playing(ctx) {
				return
			}
			f = cloudguard.Forbidden
		default:
			if status < 500 {
				return
			}
		}
	default:
		return
	}
	if f == cloudguard.Transient && playing(ctx) {
		return
	}
	if f != cloudguard.Transient {
		c.invalidate()
	}
	record := func() {
		q, done := context.WithTimeout(context.Background(), 2*time.Second)
		defer done()
		if e := c.Guard.Report(q, f); e != nil {
			slog.Warn("写入 115 异常状态失败")
		}
	}
	if playing(ctx) {
		go record()
	} else {
		record()
	}
}

func (d *Drive) Observe(ctx context.Context, err error) {
	if d != nil {
		d.client.observe(ctx, err)
	}
}
