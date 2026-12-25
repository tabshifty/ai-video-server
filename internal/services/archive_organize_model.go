package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type archiveOrganizer struct {
	url    string
	client *http.Client
	slot   chan struct{}
}

// SetArchiveOllamaPort enables the local text advisor at startup. Zero disables it.
func (s *ArchiveImportService) SetArchiveOllamaPort(port int) {
	s.organizer = nil
	if port <= 0 || port > 65535 {
		return
	}
	s.organizer = &archiveOrganizer{
		url: fmt.Sprintf("http://127.0.0.1:%d/api/chat", port),
		client: &http.Client{
			Timeout:       40 * time.Second,
			Transport:     &http.Transport{Proxy: nil, IdleConnTimeout: 30 * time.Second},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		slot: make(chan struct{}, 1),
	}
}

type archiveAdvice struct {
	Action string `json:"action"`
	Why    string `json:"why"`
}

const organizePrompt = `你是媒体入库工作台的分组助手。输入中的每个编号代表一个独立来源，每个来源内允许图片、视频、长片、短片混合入组。请按编号逐一判断，在同一来源内减少不必要的分组。
标签“直属”是来源下未放进子目录的媒体，其余标签为子目录的用途。只有“主题目录”表示不同主题。直属、图片、视频、短片、长片之间的区别只是存放方式，不能当作独立主题。
对每个来源按以下顺序选第一个满足的动作：
1. 同大小候选文件大于 0 或子目录层数大于 1，选复核。同大小不代表内容重复。
2. 目录数等于 1，选保留。
3. 目录数大于 1 且主题目录数为 0，选合并。混合媒体同组后仍能分别设置图片和视频合集。
4. 其余选复核。
仅输出紧凑的 JSON 对象，必须逐一使用输入的所有编号为键。格式示例 {"1":{"action":"复核","why":"存在独立主题"}}。action 仅限合并、保留、复核。why 用不超过二十字的中文概括依据。不要推断人物、身份、年龄、具体画面，不要给出删除或入库指令。`

// advise adds a second opinion without changing the set of allowed merges.
func (o *archiveOrganizer) advise(ctx context.Context, items []ArchiveOrganizationItem) string {
	if o == nil {
		return "disabled"
	}
	if len(items) == 0 {
		return "empty"
	}
	// 限制单次推理的上下文，超大批次仍然完整显示确定性的规则结果。
	if len(items) > 12 {
		return "limit"
	}
	select {
	case o.slot <- struct{}{}:
		defer func() { <-o.slot }()
	default:
		return "busy"
	}
	input := make(map[string]any, len(items))
	props := make(map[string]any, len(items))
	keys := make([]string, len(items))
	for i, it := range items {
		key := strconv.Itoa(i + 1)
		keys[i] = key
		roles := map[string]int{}
		for _, label := range it.labels {
			roles[label]++
		}
		input[key] = map[string]any{"目录数": len(it.labels), "子目录层数": it.depth, "主题目录数": roles["主题目录"], "目录标签及数量": roles, "视频": it.Videos, "图片": it.Images, "同大小候选文件": it.Similar}
		props[key] = map[string]any{"type": "object", "required": []string{"action", "why"}, "additionalProperties": false,
			"properties": map[string]any{"action": map[string]any{"type": "string", "enum": []string{"合并", "保留", "复核"}}, "why": map[string]any{"type": "string", "maxLength": 40}}}
	}
	summary, err := json.Marshal(input)
	if err != nil {
		return "unavailable"
	}
	payload, err := json.Marshal(map[string]any{
		"model": "qwen3.5:4b", "stream": false, "think": false, "keep_alive": 0,
		"messages": []map[string]string{{"role": "system", "content": organizePrompt}, {"role": "user", "content": string(summary)}},
		"options":  map[string]int{"num_ctx": 4096, "temperature": 0, "num_predict": 64 + 48*len(items)},
		"format":   map[string]any{"type": "object", "properties": props, "required": keys, "additionalProperties": false},
	})
	if err != nil {
		return "unavailable"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url, bytes.NewReader(payload))
	if err != nil {
		return "unavailable"
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := o.client.Do(req)
	if err != nil {
		return "unavailable"
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "unavailable"
	}
	var reply struct {
		Done    bool   `json:"done"`
		Reason  string `json:"done_reason"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil || json.Unmarshal(raw, &reply) != nil || !reply.Done || reply.Reason != "stop" {
		return "unavailable"
	}
	var answers map[string]archiveAdvice
	if json.Unmarshal([]byte(reply.Message.Content), &answers) != nil || len(answers) != len(keys) {
		return "unavailable"
	}
	for _, key := range keys {
		a := answers[key]
		if (a.Action != "合并" && a.Action != "保留" && a.Action != "复核") || strings.TrimSpace(a.Why) == "" || utf8.RuneCountInString(a.Why) > 40 {
			return "unavailable"
		}
	}
	for i, key := range keys {
		a := answers[key]
		items[i].Advice = &a
	}
	return "used"
}
