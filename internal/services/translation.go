package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
)

type TranslationConfig struct {
	APIURL  string
	APIKey  string
	Model   string
	Timeout time.Duration
}

type TranslationResult struct {
	Title       string
	Description string
}

type contentTranslator interface {
	TranslateScrapeContent(ctx context.Context, title, description string) (TranslationResult, error)
}

type OpenAITextTranslator struct {
	chatURL string
	apiKey  string
	model   string
	client  *http.Client
}

type openAIChatMessage struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content"`
}

type openAIChatCompletionRequest struct {
	Model          string              `json:"model"`
	Messages       []openAIChatMessage `json:"messages"`
	Temperature    float64             `json:"temperature"`
	ResponseFormat map[string]string   `json:"response_format,omitempty"`
}

type openAIChatCompletionResponse struct {
	Choices []openAIChatCompletionChoice `json:"choices"`
}

type openAIChatCompletionChoice struct {
	Message openAIChatMessage `json:"message"`
}

type scrapeTranslationPayload struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type scrapeTranslationResponse struct {
	TitleZH       string `json:"title_zh"`
	DescriptionZH string `json:"description_zh"`
	Title         string `json:"title"`
	Description   string `json:"description"`
}

func NewOpenAITextTranslator(cfg TranslationConfig) *OpenAITextTranslator {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = "HY-MT1.5-1.8B"
	}
	return &OpenAITextTranslator{
		chatURL: normalizeOpenAIChatURL(cfg.APIURL),
		apiKey:  strings.TrimSpace(cfg.APIKey),
		model:   model,
		client:  &http.Client{Timeout: timeout},
	}
}

func (t *OpenAITextTranslator) TranslateScrapeContent(ctx context.Context, title, description string) (TranslationResult, error) {
	title = strings.TrimSpace(title)
	description = strings.TrimSpace(description)
	if title == "" && description == "" {
		return TranslationResult{}, nil
	}
	if t == nil || strings.TrimSpace(t.chatURL) == "" {
		return TranslationResult{}, fmt.Errorf("translation api url is empty")
	}

	payload, err := json.Marshal(scrapeTranslationPayload{
		Title:       title,
		Description: description,
	})
	if err != nil {
		return TranslationResult{}, fmt.Errorf("marshal translation payload: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, t.client.Timeout)
	defer cancel()
	hy := strings.HasPrefix(strings.ToLower(t.model), "hy-mt")
	messages := []openAIChatMessage{
		{Role: "system", Content: "你是中文翻译引擎。将输入中的非中文内容翻译成简体中文；演员名、编号、代码、网址、文件名保持原样。只输出 JSON 对象，字段固定为 title_zh 和 description_zh，不要输出其它文字。"},
		{Role: "user", Content: string(payload)},
	}
	if hy {
		messages = []openAIChatMessage{{Role: "user", Content: "将以下影视标题和简介翻译为简体中文。忠实保留原意、人物关系和否定语气，不补充情节。演员姓名、编号、文件名和网址保持原样。只输出翻译后的 JSON，保留原键名和空字符串。\n\n" + string(payload)}}
	}
	content, err := t.complete(ctx, messages)
	if err != nil {
		return TranslationResult{}, err
	}
	var translated scrapeTranslationResponse
	if err := json.Unmarshal([]byte(extractJSONObject(content)), &translated); err != nil {
		if !hy {
			return TranslationResult{}, fmt.Errorf("decode translation content: %w", err)
		}
		// HY 可能混用中文引号，丢弃不完整的结构，按字段重试。
		translated = scrapeTranslationResponse{}
	}
	if strings.TrimSpace(translated.TitleZH) == "" {
		translated.TitleZH = strings.TrimSpace(translated.Title)
	}
	if strings.TrimSpace(translated.DescriptionZH) == "" {
		translated.DescriptionZH = strings.TrimSpace(translated.Description)
	}
	result := TranslationResult{
		Title:       t.resolveField(ctx, hy, title, translated.TitleZH),
		Description: t.resolveField(ctx, hy, description, translated.DescriptionZH),
	}
	if result.Title == "" && result.Description == "" {
		if err := ctx.Err(); err != nil {
			return TranslationResult{}, err
		}
		return TranslationResult{}, fmt.Errorf("translation returned no usable fields")
	}
	return result, nil
}

func hasKana(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana) })
}

func (t *OpenAITextTranslator) resolveField(ctx context.Context, hy bool, source, value string) string {
	if source == "" {
		return ""
	}
	value = strings.TrimSpace(value)
	// 只对空译或残留假名重试，避免把未改动的编号和人名当作漏译。
	if value != "" && !(hy && hasKana(source) && hasKana(value)) {
		return value
	}
	if !hy {
		return source
	}
	if ctx.Err() != nil {
		return ""
	}
	retry, err := t.complete(ctx, []openAIChatMessage{{Role: "user", Content: "将以下文本翻译为简体中文，保留人名、编号、文件名和网址，只输出译文，不要解释或输出 JSON。\n\n" + source}})
	if err != nil || strings.HasPrefix(retry, "{") || strings.HasPrefix(retry, "```") || (hasKana(source) && hasKana(retry)) {
		return ""
	}
	return retry
}

func (t *OpenAITextTranslator) complete(ctx context.Context, messages []openAIChatMessage) (string, error) {
	request := openAIChatCompletionRequest{Model: t.model, Messages: messages, Temperature: 0}
	body, err := json.Marshal(request)
	if err != nil {
		return "", fmt.Errorf("marshal translation request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.chatURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create translation request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if t.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+t.apiKey)
	}

	resp, err := t.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("translation request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return "", fmt.Errorf("translation status=%d body=%s", resp.StatusCode, string(raw))
	}

	var out openAIChatCompletionResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("decode translation response: %w", err)
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("translation response has no choices")
	}
	content := strings.TrimSpace(out.Choices[0].Message.Content)
	if content == "" {
		return "", fmt.Errorf("translation response content is empty")
	}

	return content, nil
}

func normalizeOpenAIChatURL(raw string) string {
	base := strings.TrimRight(strings.TrimSpace(raw), "/")
	if base == "" {
		return ""
	}
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	if strings.HasSuffix(base, "/v1") {
		return base + "/chat/completions"
	}
	return base + "/v1/chat/completions"
}

func extractJSONObject(content string) string {
	content = strings.TrimSpace(content)
	if strings.HasPrefix(content, "```") {
		content = strings.TrimPrefix(content, "```json")
		content = strings.TrimPrefix(content, "```")
		content = strings.TrimSuffix(strings.TrimSpace(content), "```")
		content = strings.TrimSpace(content)
	}
	start := strings.Index(content, "{")
	end := strings.LastIndex(content, "}")
	if start >= 0 && end >= start {
		return content[start : end+1]
	}
	return content
}
