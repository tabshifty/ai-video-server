package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/cloudguard"
	"video-server/internal/response"
)

func (a *API) cloudGuard(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	g, err := a.repo.CloudGuard().State(c.Request.Context())
	if err != nil {
		response.Error(c, 503, "暂时无法读取账号保护状态")
		return
	}
	ok(c, g)
}

func (a *API) setCloudGuard(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	var in struct {
		Action string          `json:"action"`
		Config json.RawMessage `json:"config"`
		Paused *bool           `json:"paused"`
		RiskID uuid.UUID       `json:"risk_id"`
		Token  string          `json:"bot_token"`
		ChatID string          `json:"chat_id"`
		Clear  bool            `json:"clear_bot"`
	}
	if c.ShouldBindJSON(&in) != nil {
		bad(c, "请检查保护中心参数")
		return
	}
	ctx := c.Request.Context()
	g := a.repo.CloudGuard()
	var err error
	switch in.Action {
	case "save":
		var config cloudguard.Config
		if !decodeConfig(in.Config, &config) {
			bad(c, "请完整填写有效的保护设置")
			return
		}
		if err = g.Configure(ctx, config, in.Token, in.ChatID, in.Clear, a.passwordVaultCipher); err != nil {
			bad(c, err.Error())
			return
		}
		a.drive.InvalidateSession()
	case "pause":
		if in.Paused == nil {
			bad(c, "请选择暂停或继续")
			return
		}
		err = g.Pause(ctx, *in.Paused)
	case "resume":
		if in.RiskID == uuid.Nil {
			bad(c, "请先确认当前风险事件")
			return
		}
		err = g.Resume(ctx, in.RiskID)
	default:
		bad(c, "未知的保护操作")
		return
	}
	if errors.Is(err, cloudguard.ErrChanged) {
		response.Error(c, 409, err.Error())
		return
	}
	if err != nil {
		response.Error(c, 503, "保护操作失败，请刷新后重试")
		return
	}
	a.cloudGuard(c)
}

func decodeConfig(raw []byte, c *cloudguard.Config) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || json.Unmarshal(raw, c) != nil || !c.Valid() {
		return false
	}
	for _, k := range []string{"pause_playing", "enabled", "allow_history", "session_seconds", "breaker", "telegram", "notify"} {
		if len(fields[k]) == 0 || string(fields[k]) == "null" {
			return false
		}
	}
	return true
}

// Admin batch endpoints confirm before creating the first task. This prompt
// never grants an exemption from the worker's hard traffic budget.
func (a *API) confirmLocalBatch(c *gin.Context, links []string, files []cloud.DriveFile) bool {
	if a.repo == nil || a.drive == nil || a.drive.Guard() == nil {
		return true
	}
	st, err := a.repo.CloudGuard().State(c.Request.Context())
	if err != nil {
		response.Error(c, 503, "无法检查下载预算")
		return false
	}
	if !st.Config.Enabled {
		return true
	}
	var size int64
	unknown := 0
	add := func(n int64) {
		if n <= 0 {
			unknown++
			return
		}
		size += min(n, 1000000000000000)
	}
	for _, s := range links {
		l, e := cloud.ParseLink(s)
		if e == nil {
			if l.SizeBytes != nil {
				add(*l.SizeBytes)
			} else {
				unknown++
			}
		}
	}
	for _, f := range files {
		add(f.Size)
	}
	count := len(links) + len(files)
	if size < int64(st.Config.ConfirmGB)*1e9 && unknown == 0 {
		return true
	}
	ticket := fmt.Sprintf("%d-%d-%d-%d", count, size, unknown, st.Config.ConfirmGB)
	if c.GetHeader("X-Cloud-Batch-Confirm") == ticket {
		return true
	}
	msg := fmt.Sprintf("本批共 %d 项，已知大小 %.2f GB。", count, float64(size)/1e9)
	if unknown > 0 {
		msg += fmt.Sprintf("另有 %d 项大小未知。", unknown)
	}
	msg += "确认加入本地下载队列？仍受后台流量预算限制。"
	response.JSON(c, 409, msg, gin.H{"cloud_batch_confirmation": ticket})
	return false
}
