package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type TranslationConfig struct {
	APIURL      string
	APIKey      string
	Model       string
	Timeout     time.Duration
	LongTimeout time.Duration
}

// 仅允许预定义的错误说明进入管理端，避免泄露服务地址、原文或上游响应。
type translationProblem string

func (p translationProblem) Error() string { return string(p) }

func translationFailureMessage(err error) string {
	var problem translationProblem
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "翻译超时，请稍后重试"
	case errors.Is(err, context.Canceled):
		return "翻译请求已取消"
	case errors.As(err, &problem):
		return problem.Error()
	case err == nil:
		return "翻译服务未返回译文"
	default:
		return "无法完成翻译请求，请检查翻译服务连接"
	}
}

type TranslationResult struct {
	Title       string
	Description string
	// 只记录通过代称校验后由翻译器还原的假名原名，不采信模型自行输出的姓名。
	retainedNames []string
}

type contentTranslator interface {
	TranslateScrapeContent(ctx context.Context, title, description string, actors ...string) (TranslationResult, error)
}

type OpenAITextTranslator struct {
	chatURL     string
	apiKey      string
	model       string
	client      *http.Client
	timeout     time.Duration
	longTimeout time.Duration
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
		chatURL:     normalizeOpenAIChatURL(cfg.APIURL),
		apiKey:      strings.TrimSpace(cfg.APIKey),
		model:       model,
		client:      &http.Client{},
		timeout:     timeout,
		longTimeout: cfg.LongTimeout,
	}
}

func (t *OpenAITextTranslator) translationTimeout(hy bool, title, description string) time.Duration {
	if hy && utf8.RuneCountInString(title)+utf8.RuneCountInString(description) >= 150 {
		return max(t.timeout, t.longTimeout)
	}
	return t.timeout
}

// TranslateScrapeContent 翻译展示文本，不改动原始演员资料。
func (t *OpenAITextTranslator) TranslateScrapeContent(ctx context.Context, title, description string, actors ...string) (TranslationResult, error) {
	title = strings.TrimSpace(title)
	description = strings.TrimSpace(description)
	if title == "" && description == "" {
		return TranslationResult{}, nil
	}
	if t == nil || strings.TrimSpace(t.chatURL) == "" {
		return TranslationResult{}, fmt.Errorf("translation api url is empty")
	}

	hy := strings.HasPrefix(strings.ToLower(t.model), "hy-mt")
	var tokens []actorToken
	timeout := t.translationTimeout(hy, title, description)
	if hy {
		title, description, tokens = maskActors(title, description, actors)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	payload, err := json.Marshal(scrapeTranslationPayload{
		Title:       title,
		Description: description,
	})
	if err != nil {
		return TranslationResult{}, fmt.Errorf("marshal translation payload: %w", err)
	}

	messages := []openAIChatMessage{
		{Role: "system", Content: "你是中文翻译引擎。将输入中的非中文内容翻译成简体中文；演员名、编号、代码、网址、文件名保持原样。只输出 JSON 对象，字段固定为 title_zh 和 description_zh，不要输出其它文字。"},
		{Role: "user", Content: string(payload)},
	}
	if hy {
		messages = []openAIChatMessage{{Role: "user", Content: "将以下影视标题和简介翻译为简体中文。忠实保留原意、人物关系和否定语气，不补充情节。人名可译为中文，演员甲等代称、编号、文件名和网址保持原样。只输出翻译后的 JSON，保留原键名和空字符串。\n\n" + string(payload)}}
	}
	content, err := t.complete(ctx, messages)
	if err != nil {
		return TranslationResult{}, err
	}
	var translated scrapeTranslationResponse
	if err := json.Unmarshal([]byte(extractJSONObject(content)), &translated); err != nil {
		if !hy {
			return TranslationResult{}, translationProblem("译文格式不正确，无法解析")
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
	translatedTitle, titleErr := t.resolveField(ctx, hy, title, translated.TitleZH, tokens)
	translatedDesc, descErr := t.resolveField(ctx, hy, description, translated.DescriptionZH, tokens)
	result := TranslationResult{Title: translatedTitle, Description: translatedDesc}
	if result.Title == "" && result.Description == "" {
		if err := ctx.Err(); err != nil {
			return TranslationResult{}, err
		}
		return TranslationResult{}, errors.Join(titleErr, descErr)
	}
	for _, a := range tokens {
		if !strings.Contains(result.Title, a.token) && !strings.Contains(result.Description, a.token) {
			continue
		}
		name := t.actorName(ctx, a.name)
		if name == a.name && hasKana(name) {
			result.retainedNames = append(result.retainedNames, name)
		}
		result.Title = strings.ReplaceAll(result.Title, a.token, name)
		result.Description = strings.ReplaceAll(result.Description, a.token, name)
	}
	return result, nil
}

func hasKana(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana) })
}

func (t *OpenAITextTranslator) resolveField(ctx context.Context, hy bool, source, value string, tokens []actorToken) (string, error) {
	if source == "" {
		return "", nil
	}
	value = strings.TrimSpace(value)
	if !hy {
		if value == "" {
			return source, nil
		}
		return value, nil
	}
	if checked := checkedTranslation(source, value, tokens); checked != "" {
		return checked, nil
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	retry, err := t.complete(ctx, []openAIChatMessage{{Role: "user", Content: "将以下文本翻译为简体中文，人名可翻译，保留演员甲等代称、编号、文件名和网址，只输出译文，不要解释或输出 JSON。\n\n" + source}})
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(retry, "{") || strings.HasPrefix(retry, "```") {
		return "", translationProblem("重试后仍未获得纯文本译文")
	}
	if checked := checkedTranslation(source, retry, tokens); checked != "" {
		return checked, nil
	}
	return "", translationProblem("译文未通过校验，请检查残留日文、演员代称或影片编号")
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
		return "", translationProblem(fmt.Sprintf("翻译服务返回 HTTP %d，请检查服务状态", resp.StatusCode))
	}

	var out openAIChatCompletionResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", translationProblem("翻译服务响应格式不正确，无法解析")
	}
	if len(out.Choices) == 0 {
		return "", translationProblem("翻译服务未返回候选译文")
	}
	content := strings.TrimSpace(out.Choices[0].Message.Content)
	if content == "" {
		return "", translationProblem("翻译服务返回了空译文")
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
