package models

import "github.com/google/uuid"

// LTXSettings 仅控制入库调度，不影响来源同步和其他业务。
type LTXSettings struct {
	AutoNew        bool `json:"auto_new"`
	AutoHistory    bool `json:"auto_history"`
	AutoTranslate  bool `json:"auto_translate"`
	Concurrency    int  `json:"concurrency"`
	Interval       int  `json:"interval_seconds"`
	WaitMinutes    int  `json:"wait_minutes" binding:"min=1,max=1440"`
	ReserveGB      int  `json:"reserve_gb"`
	DailyLimit     int  `json:"daily_limit" binding:"min=0,max=1000000"`
	MonthlyTotal   int  `json:"monthly_total" binding:"min=0,max=1000000"`
	QuotaPercent   int  `json:"quota_percent" binding:"min=1,max=100"`
	ReservePercent int  `json:"reserve_percent" binding:"min=0,max=99"`
}

// ValidQuota 校验共享额度配置，日上限和备用月总额均允许留为零。
func (s LTXSettings) ValidQuota() bool {
	return s.DailyLimit >= 0 && s.DailyLimit <= 1000000 && s.MonthlyTotal >= 0 && s.MonthlyTotal <= 1000000 &&
		s.QuotaPercent >= 1 && s.QuotaPercent <= 100 && s.ReservePercent >= 0 && s.ReservePercent <= 100-s.QuotaPercent
}

// LTXOverview 是管理员可见的队列及覆盖情况。
type LTXOverview struct {
	Settings       LTXSettings      `json:"settings"`
	Stats          map[string]int64 `json:"stats"`
	Checking       bool             `json:"checking"`
	Problem        string           `json:"problem"`
	QuotaNote      string           `json:"quota_note,omitempty"`
	WaitingForSync bool             `json:"waiting_for_sync"`
}

// LTXMatch 保留同号候选的依据，未绑定的资料和文件名只能作为提示。
type LTXMatch struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Code         string `json:"code"`
	OriginalCode string `json:"original_code"`
	ReleaseDate  string `json:"release_date"`
	Studio       string `json:"studio"`
	Reason       string `json:"reason"`
	Confirmed    bool   `json:"confirmed"`
}

// LTXText 保留可对照的原文和实际采用的译文。
type LTXText struct {
	Source     string `json:"source"`
	Translated string `json:"translated"`
	State      string `json:"state"`
}

// LTXAttempt 脱敏后只展示尝试的来源标识和结果。
type LTXAttempt struct {
	LinkID int64  `json:"link_id"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

// LTXWorkflow 供管理端比较目录、云下载、发布与资料状态。
type LTXWorkflow struct {
	TaskStatus       string             `json:"task_status,omitempty"`
	BackgroundWait   bool               `json:"background_wait,omitempty"`
	CanChangeSource  bool               `json:"can_change_source,omitempty"`
	State            string             `json:"state"`
	Revision         int64              `json:"revision"`
	EffectiveCode    string             `json:"effective_code"`
	Normalized       string             `json:"normalized"`
	Reason           string             `json:"reason"`
	VideoID          *uuid.UUID         `json:"video_id,omitempty"`
	TaskID           *int64             `json:"task_id,omitempty"`
	Matches          []LTXMatch         `json:"matches,omitempty"`
	Candidates       []LTXDriveFile     `json:"candidates,omitempty"`
	ScrapeState      string             `json:"scrape_state,omitempty"`
	TranslationState string             `json:"translation_state,omitempty"`
	ScrapeNote       string             `json:"scrape_note,omitempty"`
	TranslationNote  string             `json:"translation_note,omitempty"`
	Fields           map[string]LTXText `json:"fields,omitempty"`
	Attempts         []LTXAttempt       `json:"attempts,omitempty"`
	Origin           string             `json:"origin,omitempty"`
	Progress         *float64           `json:"progress,omitempty"`
}

// LTXAction 引用服务端可核实的编号，不接受任意下载链接或播放凭据。
type LTXAction struct {
	Action      string    `json:"action"`
	Revision    int64     `json:"revision"`
	Code        string    `json:"code"`
	VideoID     uuid.UUID `json:"video_id"`
	CandidateID uuid.UUID `json:"candidate_id"`
	LinkID      int64     `json:"link_id"`
	Field       string    `json:"field"`
}
