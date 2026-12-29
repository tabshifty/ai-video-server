package services

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode"
)

const assistantPrompt = `你是媒体入库助手。一次完成分组、合集与标题建议。输入为匿名目录摘要，id 是单元，root 是来源，kind 是媒体类型，label 是目录类别，count 是文件数，stems 是不同名称词干数，numbered 是纯编号数，episodes 是分集编号数，serial 是文字加尾号数，matches 是含来源名数，dated 是含日期线索数，topic 是匿名主题编号，known 表示已有同名来源合集。
只返回 JSON 对象 {"groups":[{"ids":["G1","G2"],"scope":"source","review":false,"title":{"base":"source","number":"prefix","episode":"prefix","generic":"uniform","series":"review","text":"prefix"}}]}。每个 id 必须恰好出现一次。不同 root 或 kind 绝不合并。scope 为 source 表示归入来源合集，同来源同类型会自动合并。长短、Vlog、日期、时间码和编号通常不足以另建合集。仅有明确独立子主题时，才给相同 topic 的单元选 topic 专属合集。证据不足时标 review 为 true。已有总合集由本地保留，图片独立成组，不推断人物和配对关系。
title.base 选 source（来源）或 topic（仅当组内全部具有相同主题，使用来源加主题）。按组内命名特征给出文件标题规则。number 短编号用 uniform 统一标题或 prefix 统一标题加原编号，多段视频宜保留编号。episode 分集编号用 prefix 或 filename 保留文件名。generic 设备名、时间戳等用 uniform。series 同词干不同尾号、text 有独立主题优先 prefix（入库父标题结合文件名，保留子集归属并去重），也可选 filename。各项不确定可选 review 待核对。优先合并相同目标，只给出必要规则。不返回真实名称、自拟标题、解释、代码块或其他字段。`

var errAssistantOutput = errors.New("模型未返回完整、有效的分组建议，原草稿已保留")

func (a *ArchiveAssistant) request(ctx context.Context, endpoint, key string, body []byte) (*http.Response, error) {
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	r, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("请求地址无效")
	}
	r.Header.Set("Authorization", "Bearer "+key)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "text/event-stream, application/json")
	}
	resp, err := a.client.Do(r)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("无法连接模型渠道，请检查公网地址、证书和网络")
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("模型渠道返回 HTTP %d，请核对地址、协议、密钥和权限", resp.StatusCode)
	}
	return resp, nil
}

func (a *ArchiveAssistant) models(ctx context.Context, base, key string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	resp, err := a.request(ctx, base+"/models", key, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&list); err != nil {
		return nil, errors.New("模型列表响应格式不正确")
	}
	seen := map[string]bool{}
	var ids []string
	for _, model := range list.Data {
		id := strings.TrimSpace(model.ID)
		if id == "" || len(id) > 256 || strings.Contains(id, key) || strings.IndexFunc(id, unicode.IsControl) >= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, errors.New("该渠道未返回可用模型")
	}
	sort.Strings(ids)
	return ids, nil
}

// ArchiveAIUsage describes the provider's counters, including reasoning already in the output.
type ArchiveAIUsage struct {
	Input      int64    `json:"input"`
	Output     int64    `json:"output"`
	Reasoning  int64    `json:"reasoning"`
	CacheRead  int64    `json:"cache_read"`
	CacheWrite int64    `json:"cache_write"`
	Cost       *float64 `json:"cost,omitempty"`
}

type assistantDetails struct {
	Cached  int64 `json:"cached_tokens"`
	Written int64 `json:"cache_creation_tokens"`
	Write   int64 `json:"cache_write_tokens"`
	Reason  int64 `json:"reasoning_tokens"`
}
type assistantCounters struct {
	Prompt            int64            `json:"prompt_tokens"`
	Completion        int64            `json:"completion_tokens"`
	Input             int64            `json:"input_tokens"`
	Output            int64            `json:"output_tokens"`
	PromptDetails     assistantDetails `json:"prompt_tokens_details"`
	CompletionDetails assistantDetails `json:"completion_tokens_details"`
	InputDetails      assistantDetails `json:"input_tokens_details"`
	OutputDetails     assistantDetails `json:"output_tokens_details"`
	CacheRead         int64            `json:"cache_read_input_tokens"`
	CacheWrite        int64            `json:"cache_creation_input_tokens"`
}

func (u *assistantCounters) usage(p *ArchiveAIPrices) *ArchiveAIUsage {
	if u == nil {
		return nil
	}
	in, out := u.Prompt, u.Completion
	inDetail, outDetail := u.PromptDetails, u.CompletionDetails
	if in == 0 && out == 0 {
		in, out = u.Input, u.Output
		inDetail, outDetail = u.InputDetails, u.OutputDetails
	}
	if in <= 0 || out <= 0 || in > 1e10 || out > 1e10 {
		return nil
	}
	x := &ArchiveAIUsage{Input: in, Output: out, Reasoning: outDetail.Reason,
		CacheRead: max(inDetail.Cached, u.CacheRead), CacheWrite: max(inDetail.Written, inDetail.Write, u.CacheWrite)}
	if p != nil && x.CacheRead >= 0 && x.CacheWrite >= 0 && x.CacheRead <= in && x.CacheWrite <= in-x.CacheRead {
		cost := (float64(in-x.CacheRead-x.CacheWrite)*p.Input + float64(out)*p.Output + float64(x.CacheRead)*p.CacheRead + float64(x.CacheWrite)*p.CacheWrite) / 1e6
		x.Cost = &cost
	}
	return x
}

type assistantResponse struct {
	Status string             `json:"status"`
	Usage  *assistantCounters `json:"usage"`
	Output []struct {
		Type    string `json:"type"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"output"`
}

func (r assistantResponse) text() string {
	var out strings.Builder
	for _, msg := range r.Output {
		if msg.Type != "message" {
			continue
		}
		for _, item := range msg.Content {
			if item.Type == "output_text" {
				out.WriteString(item.Text)
			}
		}
	}
	return out.String()
}

type assistantEvent struct {
	assistantResponse
	Type     string             `json:"type"`
	Delta    string             `json:"delta"`
	Response *assistantResponse `json:"response"`
	Error    *json.RawMessage   `json:"error"`
	Choices  []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Finish string `json:"finish_reason"`
	} `json:"choices"`
}

type assistantStream struct {
	content strings.Builder
	usage   *assistantCounters
	done    bool
}

func (s *assistantStream) consume(data []byte, protocol string) error {
	var event assistantEvent
	if json.Unmarshal(data, &event) != nil || event.Error != nil {
		return errAssistantOutput
	}
	if protocol == "responses" {
		switch event.Type {
		case "response.output_text.delta":
			s.content.WriteString(event.Delta)
		case "response.failed", "error", "response.incomplete":
			return errAssistantOutput
		case "response.completed", "":
			final := &event.assistantResponse
			if event.Response != nil {
				final = event.Response
			}
			if final.Status != "completed" {
				return errAssistantOutput
			}
			if text := final.text(); text != "" {
				s.content.Reset()
				s.content.WriteString(text)
			}
			s.usage, s.done = final.Usage, true
		}
	} else {
		if event.Usage != nil {
			s.usage = event.Usage
		}
		for _, choice := range event.Choices {
			s.content.WriteString(choice.Delta.Content)
			s.content.WriteString(choice.Message.Content)
			if choice.Finish != "" {
				if choice.Finish != "stop" {
					return errAssistantOutput
				}
				s.done = true
			}
		}
	}
	return nil
}

func readAssistantReply(resp *http.Response, cfg ArchiveAISettings) (string, *ArchiveAIUsage, error) {
	var stream assistantStream
	reader := &io.LimitedReader{R: resp.Body, N: 8 << 20}
	if strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		scan := bufio.NewScanner(reader)
		scan.Buffer(make([]byte, 8192), 2<<20)
		for scan.Scan() {
			line, ok := strings.CutPrefix(scan.Text(), "data:")
			if !ok {
				continue
			}
			line = strings.TrimSpace(line)
			if line == "[DONE]" {
				break
			}
			if line != "" {
				if err := stream.consume([]byte(line), cfg.Protocol); err != nil {
					return "", nil, err
				}
				if cfg.Protocol == "responses" && stream.done {
					break
				}
			}
		}
		if scan.Err() != nil {
			return "", nil, errAssistantOutput
		}
	} else {
		data, err := io.ReadAll(reader)
		if err != nil || stream.consume(data, cfg.Protocol) != nil {
			return "", nil, errAssistantOutput
		}
	}
	if reader.N == 0 || !stream.done || stream.content.Len() == 0 || stream.content.Len() > 256<<10 {
		return "", nil, errAssistantOutput
	}
	return strings.TrimSpace(stream.content.String()), stream.usage.usage(cfg.Prices), nil
}

func (a *ArchiveAssistant) complete(ctx context.Context, c ArchiveAISettings, key string, summary []byte) (string, *ArchiveAIUsage, error) {
	payload := map[string]any{"model": c.Model, "stream": true}
	endpoint := c.BaseURL
	low := strings.Contains(strings.ToLower(c.Model), "glm-5.3")
	switch c.Protocol {
	case "chat":
		endpoint += "/chat/completions"
		payload["messages"] = []map[string]string{{"role": "system", "content": assistantPrompt}, {"role": "user", "content": string(summary)}}
		payload["stream_options"] = map[string]bool{"include_usage": true}
		payload["response_format"] = map[string]string{"type": "json_object"}
		payload["max_tokens"] = 4096
		if low {
			payload["reasoning_effort"] = "low"
		}
	case "responses":
		endpoint += "/responses"
		payload["instructions"] = assistantPrompt
		payload["input"] = string(summary)
		payload["store"] = false
		payload["text"] = map[string]any{"format": map[string]string{"type": "json_object"}}
		payload["max_output_tokens"] = 4096
		if low {
			payload["reasoning"] = map[string]string{"effort": "low"}
		}
	default:
		return "", nil, errors.New("未知请求协议")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", nil, err
	}
	resp, err := a.request(ctx, endpoint, key, body)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	return readAssistantReply(resp, c)
}
