// Package tvskip 提取电视剧头尾特征并匹配可跳过的区间。
package tvskip

// 跳过类型在服务端、管理端和电视之间共享。
const (
	Intro   = "intro"
	Recap   = "recap"
	Credits = "credits"
)

// Segment 使用当前分集播放时间轴，区间左闭右开。
type Segment struct {
	Kind      string `json:"kind"`
	StartMS   int64  `json:"start_ms"`
	EndMS     int64  `json:"end_ms"`
	Automatic bool   `json:"automatic"`
}

// Sample 是从单个连续窗口解码出的临时数据。独立音轨可以不带画面。
type Sample struct {
	OffsetMS int64
	PCM      []byte // 单声道 11025 Hz s16le
	Gray     []byte // 灰度 80×48，按时间戳每秒采样 5 帧
}
