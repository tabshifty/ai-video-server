package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"video-server/internal/models"
)

type avSiteKey struct{}

func avSiteContext(ctx context.Context, site string) context.Context {
	return context.WithValue(ctx, avSiteKey{}, site)
}

func ValidateAVNetwork(n models.AVNetwork) error {
	valid := func(raw string) bool {
		u, e := url.Parse(raw)
		if e != nil || strings.HasSuffix(u.Host, ":") {
			return false
		}
		if u.Port() != "" {
			port, err := strconv.Atoi(u.Port())
			if err != nil || port < 1 || port > 65535 {
				return false
			}
		}
		return u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && u.RawQuery == "" && u.Fragment == "" && (u.Path == "" || u.Path == "/")
	}
	if (n.Enabled || n.Proxy != "") && !valid(n.Proxy) {
		return errors.New("请填写不带凭据的 HTTP 或 HTTPS 代理地址")
	}
	for name, p := range n.Sites {
		if name == "" || (p.Mode != "" && p.Mode != "inherit" && p.Mode != "direct" && p.Mode != "proxy") || ((p.Mode == "proxy" || p.Proxy != "") && !valid(p.Proxy)) {
			return errors.New("站点网络方式或代理地址无效")
		}
		if p.Connect < 0 || p.Connect > 60 || p.Timeout < 0 || p.Timeout > 180 || p.Retries < 0 || p.Retries > 5 || (p.Rate != 0 && p.Rate < 0.1) || p.Rate > 50 || p.Concurrent < 0 || p.Concurrent > 20 {
			return errors.New("站点网络参数超出范围")
		}
	}
	return nil
}

func effectivePolicy(n models.AVNetwork, name string) models.AVSitePolicy {
	p := n.Sites[name]
	if p.Mode != "proxy" {
		p.Proxy = ""
		if p.Mode != "direct" && n.Enabled {
			p.Proxy = n.Proxy
		}
	}
	return p
}

type avTransport struct {
	tmdb  bool
	svc   *ScraperService
	mu    sync.Mutex
	pools map[string]*avPool
}

type avPool struct {
	policy    models.AVSitePolicy
	transport *http.Transport
	slots     chan struct{}
	limiter   *rate.Limiter
}

func (t *avTransport) pool(site string, p models.AVSitePolicy) *avPool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if old := t.pools[site]; old != nil {
		if old.policy == p {
			return old
		}
		old.transport.CloseIdleConnections()
	}
	tr := &http.Transport{ForceAttemptHTTP2: true, IdleConnTimeout: 90 * time.Second, TLSHandshakeTimeout: 10 * time.Second}
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		tr = base.Clone()
	}
	tr.Proxy = nil
	if p.Proxy != "" {
		proxy, _ := url.Parse(p.Proxy)
		tr.Proxy = http.ProxyURL(proxy)
	}
	if p.Connect > 0 {
		d := time.Duration(p.Connect) * time.Second
		tr.DialContext = (&net.Dialer{Timeout: d, KeepAlive: 30 * time.Second}).DialContext
		tr.TLSHandshakeTimeout = d
	}
	pool := &avPool{policy: p, transport: tr, slots: make(chan struct{}, p.Concurrent)}
	if p.Rate > 0 {
		pool.limiter = rate.NewLimiter(rate.Limit(p.Rate), 1)
	}
	t.pools[site] = pool
	return pool
}

type avBody struct {
	io.ReadCloser
	once    sync.Once
	release func()
}

func (b *avBody) Close() error { defer b.once.Do(b.release); return b.ReadCloser.Close() }

func (t *avTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	name, _ := ctx.Value(avSiteKey{}).(string)
	if t.tmdb {
		base, e := url.Parse(t.svc.baseURL)
		// 重定向沿用起始资源的代理，其他业务仍走原客户端。
		origin := req
		for origin.Response != nil && origin.Response.Request != nil {
			origin = origin.Response.Request
		}
		if !strings.EqualFold(origin.URL.Hostname(), "image.tmdb.org") && (e != nil || !strings.EqualFold(origin.URL.Host, base.Host)) {
			return http.DefaultTransport.RoundTrip(req)
		}
		p, env, err := t.svc.tmdbPolicy(ctx)
		if err != nil {
			return nil, errors.New("无法读取 TMDB 网络配置")
		}
		if env {
			return http.DefaultTransport.RoundTrip(req)
		}
		return t.send(req, "tmdb", p, t.svc.httpClient.Timeout)
	}

	// 其他站点可能引用独立的封面 CDN，移除资料源后仍可加载这些图片。
	if retiredAVSite(name) || retiredAVHost(req.URL.Hostname()) && !strings.EqualFold(req.URL.Hostname(), "pics.dmm.co.jp") {
		return nil, errors.New("该站点已移除")
	}
	var n models.AVNetwork
	if store := t.svc.avConfigStore; store != nil {
		cfg, err := store.GetAVScraperConfig(ctx)
		if err != nil {
			return nil, errors.New("无法读取 AV 网络配置")
		}
		n = cfg.Network
		if err = ValidateAVNetwork(n); err != nil {
			return nil, err
		}
	}
	return t.send(req, name, effectivePolicy(n, name), t.svc.avTimeout)
}

func (t *avTransport) send(req *http.Request, name string, p models.AVSitePolicy, timeout time.Duration) (*http.Response, error) {
	ctx := req.Context()
	pool := t.pool(name, p)
	for attempt := 0; ; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 200 * time.Millisecond):
			}
		}
		r := req.Clone(ctx)
		if attempt > 0 && req.Body != nil {
			body, e := req.GetBody()
			if e != nil {
				return nil, e
			}
			r.Body = body
		}
		resp, err := pool.send(r, timeout)
		if ctx.Err() != nil {
			if resp != nil {
				resp.Body.Close()
			}
			return nil, ctx.Err()
		}
		if attempt < p.Retries && (req.Method == http.MethodGet || req.Method == http.MethodHead) && (req.Body == nil || req.GetBody != nil) && (err != nil || (resp.StatusCode == 429 && !avPauseSite(name)) || resp.StatusCode >= 500) {
			if resp != nil {
				resp.Body.Close()
			}
			continue
		}
		if err != nil && p.Proxy != "" {
			if t.tmdb {
				return nil, fmt.Errorf("TMDB 代理请求失败: %w", err)
			}
			return nil, fmt.Errorf("AV 代理请求失败: %w", err)
		}
		return resp, err
	}
}

func (p *avPool) send(req *http.Request, timeout time.Duration) (*http.Response, error) {
	ctx := req.Context()
	if cap(p.slots) > 0 {
		select {
		case p.slots <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	free := func() {
		if cap(p.slots) > 0 {
			<-p.slots
		}
	}
	if p.limiter != nil {
		if e := p.limiter.Wait(ctx); e != nil {
			free()
			return nil, e
		}
	}
	if p.policy.Timeout > 0 {
		timeout = time.Duration(p.policy.Timeout) * time.Second
	}
	var cancel context.CancelFunc
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, timeout)
	} else {
		ctx, cancel = context.WithCancel(ctx)
	}
	release := func() { cancel(); free() }
	resp, err := p.transport.RoundTrip(req.WithContext(ctx))
	if err != nil {
		release()
		return nil, err
	}
	resp.Body = &avBody{ReadCloser: resp.Body, release: release}
	return resp, nil
}

type AVCheck struct {
	Message string    `json:"message"`
	Session string    `json:"session,omitempty"`
	Mode    string    `json:"mode"`
	Elapsed int64     `json:"elapsed"`
	At      time.Time `json:"at"`
}

func (s *ScraperService) CheckAVSite(ctx context.Context, site string) (out AVCheck) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	out.At = time.Now()
	defer func() { out.Elapsed = time.Since(out.At).Milliseconds() }()
	cfg := s.loadAVScraperSiteConfig(ctx)
	out.Message = "站点未启用"
	allowed := false
	for _, v := range cfg.EnabledSites {
		if v == site {
			allowed = true
			break
		}
	}
	base, ok := avCheckBases[site]
	if !ok || !allowed {
		return
	}
	out.Mode = "直连"
	if effectivePolicy(cfg.Network, site).Proxy != "" {
		out.Mode = "代理"
	}
	if site == "javstash" {
		_, err := (&javStashCrawler{s}).SearchCandidates(ctx, nil, "ABP-001", 1)
		out.Message = "可访问"
		if err != nil {
			out.Message = avSiteFailure(err)
		}
		return
	}
	req, err := http.NewRequestWithContext(avSiteContext(ctx, site), "GET", s.avSiteBaseURL(site, base), nil)
	if err != nil {
		out.Message = "站点地址无效"
		return
	}
	req.Header.Set("User-Agent", s.avUserAgent)
	out.Message = "可访问"
	if _, err := s.readAVPage(req, true); err != nil {
		out.Message = avSiteFailure(err)
	}
	return
}

var avCheckBases = map[string]string{
	"avwiki":     "https://av-wiki.net",
	"7mmtv":      "https://www.7mmtv.sx",
	"airav":      "https://www.airav.wiki",
	"airav_cc":   "https://www.airav.wiki",
	"javstash":   javStashBase,
	"r18dev":     "https://r18.dev",
	"avsex":      "https://gg5.co",
	"avsox":      "https://avsox.host",
	"cableav":    "https://cableav.tv",
	"cnmdb":      "https://cnmdb.com",
	"faleno":     "https://faleno.jp",
	"fantastica": "https://fantastica-vr.com",
	"fc2":        "https://adult.contents.fc2.com",
	"fc2club":    "https://fc2club.top",
	"fc2cmadb":   "https://fc2cmadb.com",
	"fc2hub":     "https://javten.com",
	"fc2ppvdb":   "https://fc2ppvdb.com",
	"freejavbt":  "https://freejavbt.com",
	"getchu":     "https://www.getchu.com",
	"giga":       "https://www.giga-web.jp",
	"hdouban":    "https://ormtgu.com",
	"iqqtv":      "https://iqq5.xyz",
	"jav321":     "https://www.jav321.com",
	"javbus":     "https://www.javbus.com",
	"javday":     "https://javday.tv",
	"javdb":      "https://javdb.com",
	"javlibrary": "https://www.javlibrary.com",
	"kin8":       "https://www.kin8tengoku.com",
	"love6":      "https://love6.tv",
	"lulubar":    "https://lulubar.co",
	"madouqu":    "https://madouqu.com",
	"mdtv.com":   "https://mdtv.com.cn",
	"mgstage":    "https://www.mgstage.com",
	"mywife":     "https://www.mywife.cc",
	"prestige":   "https://www.prestige-av.com",
	"theporndb":  "https://api.theporndb.net",
	"xcity":      "https://xcity.jp",
}

func (s *ScraperService) clientForContext(ctx context.Context) *http.Client {
	if _, ok := ctx.Value(avSiteKey{}).(string); ok {
		return s.avHTTPClient
	}
	return s.httpClient
}
