package services

import (
	"context"
	"crypto/sha1" // Git blob 编号校验使用 GitHub 当前公开的对象格式。
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"video-server/internal/models"
)

const (
	ltxGitAPI   = "https://api.github.com/repos/liqman/ltx-catalogue"
	ltxCSVPath  = "data/ltx_catalogue.csv"
	ltxMaxBytes = 64 << 20
)

// LTXSettingsInput 将只写代理凭据与可回显设置分开。
type LTXSettingsInput struct {
	models.LTXSyncSettings
	ProxyUser      string `json:"proxy_user"`
	ProxyPassword  string `json:"proxy_password"`
	ClearProxyAuth bool   `json:"clear_proxy_auth"`
}

// BuildLTXSettings 校验配置。测试未保存的代理时，不能把旧凭据传给另一个代理。
func BuildLTXSettings(current models.LTXSyncSettings, in LTXSettingsInput, vault *PasswordVaultCipher) (models.LTXSyncSettings, error) {
	cfg := in.LTXSyncSettings
	cfg.ProxyURL = strings.TrimSuffix(strings.TrimSpace(cfg.ProxyURL), "/")
	clock, err := time.Parse("15:04", cfg.Time)
	if err != nil || clock.Format("15:04") != cfg.Time {
		return cfg, errors.New("请输入有效的北京时间，例如 09:00")
	}
	if err = ValidateAVNetwork(models.AVNetwork{Enabled: cfg.ProxyEnabled, Proxy: cfg.ProxyURL}); err != nil {
		return cfg, err
	}
	cfg.ProxyAuth = current.ProxyAuth
	switch {
	case in.ClearProxyAuth:
		cfg.ProxyAuth = ""
	case in.ProxyUser != "" || in.ProxyPassword != "":
		if cfg.ProxyURL == "" || in.ProxyUser == "" || in.ProxyPassword == "" || strings.Contains(in.ProxyUser, ":") || strings.ContainsAny(in.ProxyUser+in.ProxyPassword, "\r\n\x00") || len(in.ProxyUser)+len(in.ProxyPassword) > 2048 {
			return cfg, errors.New("请填写代理地址及完整的代理账号和密码")
		}
		cfg.ProxyAuth, err = vault.Encrypt(in.ProxyUser + ":" + in.ProxyPassword)
		if err != nil {
			return cfg, errors.New("无法保存代理凭据")
		}
	case cfg.ProxyAuth != "" && current.ProxyURL != cfg.ProxyURL:
		return cfg, errors.New("更换代理地址时请重新填写或清除代理凭据")
	}
	cfg.HasProxyAuth = cfg.ProxyAuth != ""
	return cfg, nil
}

func ltxClient(cfg models.LTXSyncSettings, vault *PasswordVaultCipher) (*http.Client, error) {
	// 与 115、AV 及系统代理隔离；绝不从 HTTPS_PROXY 继承或在故障时改道。
	tr := &http.Transport{DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 20 * time.Second, IdleConnTimeout: 30 * time.Second, ForceAttemptHTTP2: true}
	if cfg.ProxyEnabled {
		if err := ValidateAVNetwork(models.AVNetwork{Enabled: true, Proxy: cfg.ProxyURL}); err != nil {
			return nil, err
		}
		proxy, err := url.Parse(cfg.ProxyURL)
		if err != nil {
			return nil, errors.New("代理地址无效")
		}
		if cfg.ProxyAuth != "" {
			plain, e := vault.Decrypt(cfg.ProxyAuth)
			user, password, ok := strings.Cut(plain, ":")
			if e != nil || !ok {
				return nil, errors.New("代理凭据已失效，请重新保存")
			}
			proxy.User = url.UserPassword(user, password)
		}
		tr.Proxy = http.ProxyURL(proxy)
	}
	return &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}

type ltxTransientError struct {
	error
	notBefore time.Time
}

// 限流时不在请求内等待，交给定时同步按上游要求与本地退避时间的较晚者重试。
func ltxRetryTime(h http.Header, now time.Time) time.Time {
	after := now
	raw := h.Get("Retry-After")
	if seconds, err := strconv.ParseUint(raw, 10, 32); err == nil {
		after = now.Add(time.Duration(seconds) * time.Second)
	} else if when, err := http.ParseTime(raw); err == nil && when.After(after) {
		after = when
	}
	if h.Get("X-RateLimit-Remaining") == "0" {
		if reset, err := strconv.ParseUint(h.Get("X-RateLimit-Reset"), 10, 32); err == nil && int64(reset) >= after.Unix() {
			after = time.Unix(int64(reset)+1, 0)
		}
	}
	return after
}

func readLTX(ctx context.Context, c *http.Client, path string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ltxGitAPI+path, nil)
	if err != nil {
		return nil, errors.New("请求清单失败")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if strings.HasPrefix(path, "/git/blobs/") {
		req.Header.Set("Accept", "application/vnd.github.raw+json")
	}
	req.Header.Set("User-Agent", "VideoServer-LTX")
	var problem error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, &ltxTransientError{errors.New("清单请求已取消或超时"), time.Now()}
			case <-time.After(time.Duration(attempt) * 500 * time.Millisecond):
			}
		}
		resp, e := c.Do(req.Clone(ctx))
		if e != nil {
			problem = errors.New("无法连接 GitHub，请检查网络与代理设置")
			if ctx.Err() != nil {
				return nil, &ltxTransientError{errors.New("清单请求已取消或超时"), time.Now()}
			}
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			problem = fmt.Errorf("GitHub 返回 HTTP %d，请检查代理或访问额度", resp.StatusCode)
			now := time.Now()
			after := ltxRetryTime(resp.Header, now)
			if resp.StatusCode >= 500 && !after.After(now) {
				continue
			}
			if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests ||
				resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode >= 500 {
				return nil, &ltxTransientError{problem, after}
			}
			return nil, problem
		}
		b, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		resp.Body.Close()
		if e != nil {
			problem = errors.New("读取快照中断")
			continue
		}
		if int64(len(b)) > limit {
			return nil, errors.New("上游返回内容超过大小限制")
		}
		return b, nil
	}
	return nil, &ltxTransientError{problem, time.Now()}
}

type ltxObject struct {
	SHA  string `json:"sha"`
	Size int64  `json:"size"`
	Path string `json:"path"`
	Type string `json:"type"`
}

func ltxVersion(ctx context.Context, c *http.Client) (ltxObject, error) {
	body, err := readLTX(ctx, c, "/contents/"+ltxCSVPath, 1<<20)
	if err != nil {
		return ltxObject{}, err
	}
	var obj ltxObject
	if json.Unmarshal(body, &obj) != nil || obj.Type != "file" || obj.Path != ltxCSVPath || obj.Size <= 0 || obj.Size > ltxMaxBytes || len(obj.SHA) != 40 {
		return obj, errors.New("GitHub 清单版本或文件大小异常")
	}
	if _, err = hex.DecodeString(obj.SHA); err != nil {
		return obj, errors.New("GitHub 文件版本格式无效")
	}
	return obj, nil
}

// CheckLTXConnection 只读检查固定清单，不接收客户端指定的上游地址。
func CheckLTXConnection(ctx context.Context, cfg models.LTXSyncSettings, vault *PasswordVaultCipher) (string, error) {
	c, err := ltxClient(cfg, vault)
	if err != nil {
		return "", err
	}
	defer c.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	obj, err := ltxVersion(ctx, c)
	if err != nil {
		return "", err
	}
	return obj.SHA, nil
}

// 用版本锁定内容，避免检查和下载之间上游换版造成错误基线。
func ltxSnapshot(ctx context.Context, c *http.Client, obj ltxObject) ([]models.LTXResourceRow, error) {
	body, err := readLTX(ctx, c, "/git/blobs/"+obj.SHA, obj.Size)
	if err != nil {
		return nil, err
	}
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", obj.Size)
	h.Write(body)
	if int64(len(body)) != obj.Size || hex.EncodeToString(h.Sum(nil)) != obj.SHA {
		return nil, errors.New("快照长度或 Git 文件版本不一致")
	}
	return parseLTXCSV(body)
}
