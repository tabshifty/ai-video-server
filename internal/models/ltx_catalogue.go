package models

import (
	"time"

	"github.com/google/uuid"
)

// LTXSyncSettings 只把无凭据的连接信息返回给管理员。
type LTXSyncSettings struct {
	Enabled      bool   `json:"enabled"`
	Time         string `json:"time"`
	ProxyEnabled bool   `json:"proxy_enabled"`
	ProxyURL     string `json:"proxy_url"`
	HasProxyAuth bool   `json:"has_proxy_auth"`
	ProxyAuth    string `json:"-"`
	Version      string `json:"-"`
	RowCount     int    `json:"-"`
}

// LTXSyncRun 保存一次手动或定时检查；已发布版本只在整份快照落库后推进。
type LTXSyncRun struct {
	ID         int64      `json:"id"`
	Trigger    string     `json:"trigger"`
	Status     string     `json:"status"`
	Version    string     `json:"version"`
	Baseline   bool       `json:"baseline"`
	Total      int        `json:"total"`
	Added      int        `json:"added"`
	Updated    int        `json:"updated"`
	Removed    int        `json:"removed"`
	Restored   int        `json:"restored"`
	Error      string     `json:"error"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Lease      uuid.UUID  `json:"-"`
	// 临时故障允许重试的最早时间。零值表示本次错误不安排自动重试。
	RetryNotBefore time.Time `json:"-"`
}

// LTXCatalogueLink 只将当前条目中的链接编号和候选依据提供给页面。
type LTXCatalogueLink struct {
	ID        int64  `json:"id"`
	Protocol  string `json:"protocol"`
	FileName  string `json:"file_name"`
	SizeBytes *int64 `json:"size_bytes"`
	Position  int    `json:"position"`
	Error     string `json:"error"`
	InfoHash  string `json:"-"`
	RawURL    string `json:"-"`
}

// LTXResourceRow 表示独立于已发布影片的来源条目，保留上游原号与可空字段。
type LTXResourceRow struct {
	Workflow    *LTXWorkflow       `json:"workflow,omitempty"`
	ID          int64              `json:"id"`
	Code        string             `json:"code"`
	Title       string             `json:"title"`
	TitleZH     string             `json:"title_zh"`
	Actors      string             `json:"actors"`
	Date        string             `json:"date"`
	Maker       string             `json:"maker"`
	Cover       string             `json:"cover"`
	URL         string             `json:"url"`
	Score       *float64           `json:"score"`
	Votes       *int32             `json:"votes"`
	Shot        string             `json:"shot"`
	AddedAt     string             `json:"added_at"`
	Director    string             `json:"director"`
	Active      bool               `json:"active"`
	Historical  bool               `json:"historical"`
	FirstSeenAt time.Time          `json:"first_seen_at"`
	Version     string             `json:"version"`
	Links       []LTXCatalogueLink `json:"links"`
	RowHash     string             `json:"-"`
	LinksHash   string             `json:"-"`
}

// LTXCatalogueStats 按原始条目统计，每部多版本只计已知的最大字节数。
type LTXCatalogueStats struct {
	Total        int    `json:"total"`
	Today        int    `json:"today"`
	KnownBytes   int64  `json:"known_bytes"`
	UnknownCount int    `json:"unknown_count"`
	Version      string `json:"version"`
}

// LTXCatalogueFilter 使用同一组条件读取列表和单条详情。
type LTXCatalogueFilter struct {
	ID                                         int64
	Page, PageSize                             int
	Query, Scope, Protocol, State, Sort, Order string
}
