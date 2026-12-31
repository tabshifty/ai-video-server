package services

import (
	"context"
	"time"

	"video-server/internal/cloudguard"
)

// 按实际保护状态记录暂停范围。关闭异常保护时，明确风险仍可只暂停片头片尾。
func cloudFailureFields(ctx context.Context, guard *cloudguard.Guard, scope, stage, reason string, status int) []any {
	if guard != nil {
		q, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer stop()
		state, err := guard.State(q)
		if err != nil {
			scope = "未知"
		} else if state.Risk != "" || state.WaitSeconds > 0 {
			scope = "115 后台"
		}
	}
	fields := []any{"stage", stage, "reason", reason, "pause_scope", scope}
	if status != 0 {
		fields = append(fields, "http_status", status)
	}
	return fields
}
