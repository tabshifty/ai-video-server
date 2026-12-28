package cloudguard

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Vault is the same encrypted secret store used by the admin password manager.
type Vault interface {
	Encrypt(string) (string, error)
	Decrypt(string) (string, error)
}

var botToken = regexp.MustCompile(`^[0-9]{4,20}:[a-zA-Z0-9_-]{20,120}$`)
var chatNumber = regexp.MustCompile(`^-?[0-9]{1,20}$`)

func (g *Guard) Configure(ctx context.Context, c Config, token, chat string, clear bool, v Vault) error {
	if !c.Valid() || chat != "" && !chatNumber.MatchString(chat) || c.Telegram && (chat == "" || clear) || clear && token != "" {
		return errors.New("请核对保护参数和通知会话编号")
	}
	var secret string
	if token != "" {
		if !botToken.MatchString(token) {
			return errors.New("请检查 Telegram 机器人令牌格式")
		}
		var err error
		secret, err = v.Encrypt(token)
		if err != nil {
			return errors.New("通知凭据暂时无法加密")
		}
	}
	tag, err := g.db.Exec(ctx, `UPDATE cloud_guard SET config=$1,chat_id=$2,
 bot_secret=CASE WHEN $4 THEN '' ELSE coalesce(nullif($3,''),bot_secret) END
 WHERE NOT $5 OR $3<>'' OR bot_secret<>''`, c, chat, secret, clear, c.Telegram)
	if err != nil {
		return errors.New("保护设置保存失败")
	}
	if tag.RowsAffected() == 0 {
		return errors.New("请先配置 Telegram 机器人令牌")
	}
	return nil
}

// Notify claims each event once. Never put upstream text or client errors (bot URL) in logs.
func (g *Guard) Notify(ctx context.Context, v Vault, h *http.Client) error {
	var id uuid.UUID
	var secret, chat string
	err := g.db.QueryRow(ctx, `UPDATE cloud_guard SET notified=risk_id,delivery='发送中'
 WHERE risk_id IS NOT NULL AND notified IS DISTINCT FROM risk_id AND (config->>'telegram')::boolean
 RETURNING risk_id,bot_secret,chat_id`).Scan(&id, &secret, &chat)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	outcome := "发送失败，请检查通知配置"
	token, err := v.Decrypt(secret)
	if err == nil && botToken.MatchString(token) {
		form := url.Values{"chat_id": {chat}, "text": {"115 后台任务已暂停。请在管理后台的 115 账号保护中心核对风险提示。"}}
		req, e := http.NewRequestWithContext(ctx, "POST", "https://api.telegram.org/bot"+token+"/sendMessage", strings.NewReader(form.Encode()))
		if e == nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if rsp, e := h.Do(req); e == nil {
				rsp.Body.Close()
				if rsp.StatusCode == 200 {
					outcome = "已发送"
				}
			}
		}
	}
	_, err = g.db.Exec(ctx, "UPDATE cloud_guard SET delivery=$2 WHERE risk_id=$1", id, outcome)
	return err
}

func (g *Guard) RunNotifications(ctx context.Context, v Vault) {
	h := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := g.Notify(ctx, v, h); err != nil && ctx.Err() == nil {
				slog.Warn("检查 115 风险通知失败")
			}
		}
	}
}
