package services

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"video-server/internal/models"
)

type avSessionStore interface {
	GetAVSession(context.Context, string) (string, error)
	SetAVSession(context.Context, string, string) error
}

type AVSessionStatus struct {
	Source  string `json:"source"`
	HasEnv  bool   `json:"has_env"`
	Message string `json:"message,omitempty"`
}

type avSessionBlock struct {
	version [32]byte
	until   time.Time
	reason  error
}

type avSessionProbeKey struct{}
type avSessionProbe struct {
	hasCookie bool
	loggedIn  bool
}

var errAVSession = errors.New("会话不可用，请检查站点 Cookie 或服务端密钥")

func (s *ScraperService) ConfigureAVSessionCipher(cipher *PasswordVaultCipher) {
	s.avSessionCipher = cipher
}

func avSessionSite(site string) bool { return site == "javdb" || site == "javbus" }

// FC2 专站同样暂停受限请求，会话凭据仍仅限已支持的站点。
func avPauseSite(site string) bool {
	return avSessionSite(site) || strings.HasPrefix(site, "fc2")
}

func validAVCookie(raw string) bool {
	if raw == "" || len(raw) > 16384 || strings.ContainsAny(raw, "\r\n\x00") {
		return false
	}
	for _, pair := range strings.Split(raw, ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if !ok || name == "" || strings.TrimSpace(name) != name {
			return false
		}
		switch strings.ToLower(name) {
		case "path", "domain", "expires", "max-age", "samesite", "secure", "httponly":
			return false
		}
		if (&http.Cookie{Name: name, Value: value}).Valid() != nil {
			return false
		}
	}
	return true
}

func (s *ScraperService) SaveAVSession(ctx context.Context, site, raw string, clear bool) error {
	if !avSessionSite(site) {
		return errors.New("该站点不支持会话配置")
	}
	store, ok := s.avConfigStore.(avSessionStore)
	if !ok {
		return errAVSession
	}
	var sealed string
	if !clear {
		if !validAVCookie(raw) {
			return errors.New("请填写请求头中单行 Cookie 的值，格式为 name=value，多个值用分号分隔")
		}
		var err error
		sealed, err = s.avSessionCipher.Encrypt("av-session/" + site + "/" + strings.TrimSpace(raw))
		if err != nil {
			return errAVSession
		}
	}
	if store.SetAVSession(ctx, site, sealed) != nil {
		return errors.New("保存站点会话失败")
	}
	s.avBlocks.Delete(site)
	s.cacheMu.Lock()
	for key := range s.previewCache {
		if strings.HasPrefix(key, "av|") {
			delete(s.previewCache, key)
		}
	}
	s.cacheMu.Unlock()
	return nil
}

type avSession struct {
	status  AVSessionStatus
	cookie  string
	version [32]byte
}

func (s *ScraperService) loadAVSession(ctx context.Context, site string) (avSession, error) {
	var v avSession
	if !avSessionSite(site) {
		return v, nil
	}
	v.cookie = s.avJavDBCookie
	if site == "javbus" {
		v.cookie = s.avJavBusCookie
	}
	v.status.HasEnv = v.cookie != ""
	v.status.Source = "none"
	if v.status.HasEnv {
		v.status.Source = "env"
	}
	var sealed string
	if st, ok := s.avConfigStore.(avSessionStore); ok {
		var err error
		sealed, err = st.GetAVSession(ctx, site)
		if err != nil {
			return v, errAVSession
		}
	}
	if sealed != "" {
		v.status.Source = "saved"
		plain, err := s.avSessionCipher.Decrypt(sealed)
		var ok bool
		v.cookie, ok = strings.CutPrefix(plain, "av-session/"+site+"/")
		if err != nil || !ok {
			return v, errAVSession
		}
	}
	if v.status.Source != "none" && !validAVCookie(v.cookie) {
		return v, errAVSession
	}
	v.version = sha256.Sum256([]byte(sealed + "\x00" + v.cookie))
	return v, nil
}

func (s *ScraperService) AVSessionStatus(ctx context.Context, site string) (AVSessionStatus, error) {
	if !avSessionSite(site) {
		return AVSessionStatus{}, errors.New("该站点不支持会话配置")
	}
	v, err := s.loadAVSession(ctx, site)
	if err != nil {
		v.status.Message = errAVSession.Error()
	} else if reason := s.avBlockReason(site, v.version); reason != nil {
		v.status.Message = avSiteFailure(reason)
	}
	return v.status, nil
}

func (s *ScraperService) avBlockReason(site string, version [32]byte) error {
	if raw, ok := s.avBlocks.Load(site); ok {
		b := raw.(avSessionBlock)
		if b.version == version && time.Now().Before(b.until) {
			return b.reason
		}
	}
	return nil
}

func avBlockedResult(result string) bool {
	switch result {
	case "需要登录", "需要年龄验证", "需要人机验证", "地区限制", "访问受限":
		return true
	}
	return false
}

// 只在发送当前一跳时设置 Cookie，避免 net/http 将原请求头复制到子域或降级重定向。
type avPageTransport struct {
	base           http.RoundTripper
	origin, cookie string
}

func trustedAVOrigin(r *http.Request, origin string) bool {
	return r.URL.User == nil && r.URL.Scheme == "https" && "https://"+strings.ToLower(r.URL.Host) == origin && (r.Host == "" || strings.EqualFold(r.Host, r.URL.Host))
}

func (t avPageTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if trustedAVOrigin(req, t.origin) {
		req = req.Clone(req.Context())
		req.Header.Set("Cookie", t.cookie)
	}
	return t.base.RoundTrip(req)
}

func (s *ScraperService) readAVPage(req *http.Request, homepage bool) (string, error) {
	ctx := req.Context()
	site, _ := ctx.Value(avSiteKey{}).(string)
	client := *s.avHTTPClient
	origin := avCheckBases[site]
	scoped := avPauseSite(site) && trustedAVOrigin(req, origin)
	var session avSession
	probe, _ := ctx.Value(avSessionProbeKey{}).(*avSessionProbe)
	if scoped {
		var err error
		session, err = s.loadAVSession(ctx, site)
		if err != nil {
			return "", err
		}
		if !homepage && probe == nil {
			if reason := s.avBlockReason(site, session.version); reason != nil {
				return "", reason
			}
		}
		if session.cookie != "" {
			if probe != nil {
				probe.hasCookie = true
			}
			client.Transport = avPageTransport{client.Transport, origin, session.cookie}
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	limit := int64(2 << 20)
	if homepage {
		limit = 65536
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return "", errors.New("读取站点响应失败")
	}
	content := string(body)
	var evidence *avSessionProbe
	if scoped && probe != nil && session.cookie != "" && site == "javdb" && resp.Request != nil && trustedAVOrigin(resp.Request, origin) {
		evidence = probe
	}
	err = inspectAVPage(content, evidence)
	if resp.StatusCode >= 400 && (err == nil || !avBlockedResult(avSiteFailure(err))) {
		err = avHTTPStatusError(resp.StatusCode)
	}
	if err != nil {
		if scoped && !homepage && avBlockedResult(avSiteFailure(err)) {
			s.avBlocks.Store(site, avSessionBlock{session.version, time.Now().Add(5 * time.Minute), err})
		}
		return "", err
	}
	return content, nil
}

// 真实调用本站抓取流程，不命中预览缓存，也不保存影片、封面或站点原文。
func (s *ScraperService) VerifyAVSession(ctx context.Context, site, code string) (AVCheck, error) {
	cfg := s.loadAVScraperSiteConfig(ctx)
	if !avSessionSite(site) || !slices.Contains(cfg.EnabledSites, site) {
		return AVCheck{}, errors.New("请先启用该站点并保存配置")
	}
	if s.avSiteBaseURL(site, avCheckBases[site]) != avCheckBases[site] {
		return AVCheck{}, errors.New("仅可在官方 HTTPS 地址检测会话")
	}
	p := models.AVProfile{Code: RecognizeAVCode(code)}
	p.OriginalCode = OriginalAVCode(code)
	if len(code) > 100 || p.Code == "" || p.OriginalCode == "" || AmbiguousAVCode(code) {
		return AVCheck{}, errors.New("请填写一个明确的番号")
	}
	out := AVCheck{At: time.Now(), Mode: "直连"}
	if effectivePolicy(cfg.Network, site).Proxy != "" {
		out.Mode = "代理"
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	probe := &avSessionProbe{}
	x := s.scanSite(context.WithValue(ctx, avSessionProbeKey{}, probe), p, site)
	out.Message = x.Result
	if x.Result == "成功" {
		s.avBlocks.Delete(site)
		out.Message = "详情可读取"
	}
	switch {
	case probe.hasCookie && (x.Result == "需要登录" || x.Result == "需要年龄验证"):
		out.Session = "已配置的会话未通过验证，可能已失效"
	case site == "javbus" && probe.hasCookie && x.Result == "成功":
		out.Session = "已携带 JavBus 会话读取详情"
	case site == "javdb" && probe.loggedIn && x.Result == "成功":
		out.Session = "检测到已登录"
	case site == "javdb" && x.Result == "成功":
		out.Session = "公开详情也可能可读，暂无法确认登录状态"
	}
	out.Elapsed = time.Since(out.At).Milliseconds()
	return out, nil
}
