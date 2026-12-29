package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ArchiveAssistant holds bounded, short-lived previews. It never starts inference by itself.
type ArchiveAssistant struct {
	svc      *ArchiveImportService
	cipher   *PasswordVaultCipher
	client   *http.Client
	mu       sync.Mutex
	running  map[uuid.UUID]context.CancelFunc
	previews map[assistantPreviewKey]*ArchiveAIPreview
}

// NewArchiveAssistant wires the admin-only client without loading credentials at startup.
func NewArchiveAssistant(s *ArchiveImportService, c *PasswordVaultCipher) *ArchiveAssistant {
	dialer := net.Dialer{Timeout: 12 * time.Second, ControlContext: func(_ context.Context, _, address string, _ syscall.RawConn) error {
		ip, err := netip.ParseAddrPort(address)
		if err != nil || !publicAssistantIP(ip.Addr()) {
			return errors.New("仅允许公网地址")
		}
		return nil
	}}
	// 在拨号时检查实际目标，不跟随重定向，也不经环境代理转发密钥。
	client := &http.Client{Transport: &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 12 * time.Second, IdleConnTimeout: 30 * time.Second, MaxResponseHeaderBytes: 64 << 10}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &ArchiveAssistant{svc: s, cipher: c, client: client, running: make(map[uuid.UUID]context.CancelFunc), previews: make(map[assistantPreviewKey]*ArchiveAIPreview)}
}

func publicAssistantIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	for _, p := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4", "64:ff9b::/96", "64:ff9b:1::/48", "2002::/16", "2001::/32"} {
		if netip.MustParsePrefix(p).Contains(ip) {
			return false
		}
	}
	return true
}

func assistantBase(raw string) (string, error) {
	invalid := errors.New("请填写公网 HTTPS 接口地址，不含凭据、查询参数或片段")
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || len(raw) > 1024 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(raw, "#%\\") {
		return "", invalid
	}
	u.Host = strings.ToLower(u.Host)
	h := strings.TrimSuffix(u.Hostname(), ".")
	if ip, e := netip.ParseAddr(h); e == nil {
		if !publicAssistantIP(ip) {
			return "", invalid
		}
	} else if !strings.Contains(h, ".") || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") {
		return "", invalid
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if u.Path != "" && path.Clean(u.Path) != u.Path {
		return "", invalid
	}
	for _, suffix := range []string{"/chat/completions", "/responses", "/models"} {
		if strings.HasSuffix(u.Path, suffix) {
			u.Path = strings.TrimSuffix(u.Path, suffix)
			break
		}
	}
	if u.Path == "" {
		u.Path = "/v1"
	}
	return u.String(), nil
}

// ArchiveAIPrices are optional CNY rates per million tokens for the selected model.
type ArchiveAIPrices struct {
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cache_read"`
	CacheWrite float64 `json:"cache_write"`
}

// ArchiveAISettings is safe to return to the admin form.
type ArchiveAISettings struct {
	Revision int64            `json:"revision"`
	Enabled  bool             `json:"enabled"`
	BaseURL  string           `json:"base_url"`
	Protocol string           `json:"protocol"`
	Model    string           `json:"model"`
	HasKey   bool             `json:"has_key"`
	Prices   *ArchiveAIPrices `json:"prices"`
}

// ArchiveAIInput is write-only. Blank keys retain credentials for the same base URL only.
type ArchiveAIInput struct {
	ArchiveAISettings
	Key   string `json:"api_key"`
	Clear bool   `json:"clear_key"`
}
type assistantConfig struct {
	ArchiveAISettings
	Sealed string `json:"sealed"`
}

const assistantSettingKey = "archive_assistant"

var errAssistantConfig = errors.New("整理设置已更新，请重新加载后再试")

func assistantSettings(ctx context.Context, db archiveImportDB, lock bool) (assistantConfig, error) {
	var c assistantConfig
	q := "SELECT value FROM admin_settings WHERE key=$1"
	if lock {
		q += " FOR SHARE"
	}
	err := db.QueryRow(ctx, q, assistantSettingKey).Scan(&c)
	if errors.Is(err, pgx.ErrNoRows) {
		c.Protocol = "chat"
		return c, nil
	}
	if err != nil {
		return c, errors.New("无法读取整理设置")
	}
	c.HasKey = c.Sealed != ""
	return c, nil
}

// Settings reads local configuration without contacting the model provider.
func (a *ArchiveAssistant) Settings(ctx context.Context) (ArchiveAISettings, error) {
	c, err := assistantSettings(ctx, a.svc.db, false)
	return c.ArchiveAISettings, err
}

func (a *ArchiveAssistant) credentials(old assistantConfig, base, key string) (string, error) {
	if key == "" {
		if old.Sealed == "" || base != old.BaseURL {
			return "", errors.New("请为当前地址输入 API 密钥")
		}
		plain, err := a.cipher.Decrypt(old.Sealed)
		prefix := "archive-assistant\n" + base + "\n"
		if err != nil || !strings.HasPrefix(plain, prefix) {
			return "", errors.New("已存密钥不可用，请重新输入")
		}
		key = strings.TrimPrefix(plain, prefix)
	}
	if len(key) == 0 || len(key) > 4096 || strings.IndexFunc(key, func(r rune) bool { return r <= 32 || r > 126 }) >= 0 {
		return "", errors.New("API 密钥格式无效")
	}
	return key, nil
}

func (a *ArchiveAssistant) resolve(ctx context.Context, in ArchiveAIInput) (assistantConfig, string, error) {
	var c assistantConfig
	old, err := assistantSettings(ctx, a.svc.db, false)
	if err != nil {
		return c, "", err
	}
	if old.Revision != in.Revision {
		return c, "", errAssistantConfig
	}
	if in.Clear {
		if in.Enabled || in.Key != "" {
			return c, "", errors.New("清除密钥时请关闭智能整理并留空密钥框")
		}
		old.Enabled, old.HasKey, old.Sealed = false, false, ""
		return old, "", nil
	}
	if in.Protocol != "chat" && in.Protocol != "responses" {
		return c, "", errors.New("请选择 Chat 或 Responses 协议")
	}
	c.ArchiveAISettings = in.ArchiveAISettings
	c.BaseURL, err = assistantBase(in.BaseURL)
	if err != nil {
		return c, "", err
	}
	key, err := a.credentials(old, c.BaseURL, strings.TrimSpace(in.Key))
	if err != nil {
		return c, "", err
	}
	c.HasKey = true
	return c, key, nil
}

// Models discovers model IDs for unsaved form values, without persisting credentials.
func (a *ArchiveAssistant) Models(ctx context.Context, in ArchiveAIInput) ([]string, error) {
	if in.Clear {
		return nil, errors.New("清除密钥时无法获取模型")
	}
	c, key, err := a.resolve(ctx, in)
	if err != nil {
		return nil, err
	}
	return a.models(ctx, c.BaseURL, key)
}

// SaveSettings verifies the selection and updates settings atomically. Disabling stays local.
func (a *ArchiveAssistant) SaveSettings(ctx context.Context, in ArchiveAIInput) (ArchiveAISettings, error) {
	var empty ArchiveAISettings
	c, key, err := a.resolve(ctx, in)
	if err != nil {
		return empty, err
	}
	if p := c.Prices; p != nil {
		for _, x := range []float64{p.Input, p.Output, p.CacheRead, p.CacheWrite} {
			if x < 0 || x > 1e8 {
				return empty, errors.New("计费单价超出范围")
			}
		}
	}
	if !in.Clear {
		if c.Enabled {
			list, e := a.models(ctx, c.BaseURL, key)
			if e != nil {
				return empty, e
			}
			if !slices.Contains(list, c.Model) {
				return empty, errors.New("当前渠道没有所选模型，请刷新模型列表")
			}
		}
		if len(c.Model) > 256 || strings.Contains(c.Model, key) {
			return empty, errors.New("无效的模型名称")
		}
		c.Sealed, err = a.cipher.Encrypt("archive-assistant\n" + c.BaseURL + "\n" + key)
		if err != nil {
			return empty, errors.New("无法加密保存密钥")
		}
	}
	c.Revision++
	raw, err := json.Marshal(c)
	if err != nil {
		return empty, err
	}
	tag, err := a.svc.db.Exec(ctx, `INSERT INTO admin_settings(key,value) VALUES($1,$2)
 ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value,updated_at=now()
 WHERE (admin_settings.value->>'revision')::bigint=$3`, assistantSettingKey, raw, in.Revision)
	if err != nil {
		return empty, fmt.Errorf("无法写入整理设置")
	}
	if tag.RowsAffected() != 1 {
		return empty, errAssistantConfig
	}
	a.mu.Lock()
	for _, cancel := range a.running {
		cancel()
	}
	for k := range a.previews {
		if !k.collectionsOnly {
			delete(a.previews, k)
		}
	}
	a.mu.Unlock()
	return c.ArchiveAISettings, nil
}
