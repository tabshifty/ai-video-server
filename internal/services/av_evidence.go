package services

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strings"

	"video-server/internal/models"
)

// 老发行键可能已经丢失前导零。仅从同一关联键的输入恢复原始检索词。
func AVLookupCode(p models.AVProfile, input string) string {
	for _, raw := range []string{p.OriginalCode, input} {
		if original := OriginalAVCode(raw); original != "" && (p.Code == "" || RecognizeAVCode(original) == p.Code) {
			return original
		}
	}
	return p.Code
}

// 仅在冲突校验中合并已核对的片商译名，保留各站原文及独立的发行日期校验。
func avStudioKey(value string) string {
	switch name := strings.ToUpper(normalizeWhitespace(value)); name {
	case "エスワン ナンバーワンスタイル":
		return "S1 NO.1 STYLE"
	case "アイデアポケット":
		return "IDEA POCKET"
	case "ムーディーズ":
		return "MOODYZ"
	default:
		return name
	}
}

func avConflictText(field, left, right string) string {
	return field + "不一致（" + normalizeWhitespace(left) + " / " + normalizeWhitespace(right) + "）"
}

// 片商可能记录为发行商、制作公司或品牌。仅在日系精确同号、同名且日期不矛盾时采信这种差异。
func avReleaseDifference(a, b map[string]string) string {
	left, right := strings.TrimSpace(a["release_date"]), strings.TrimSpace(b["release_date"])
	if left != "" && right != "" && left != right {
		return avConflictText("发行日期", left, right)
	}
	if a["studio"] == "" || b["studio"] == "" || avStudioKey(a["studio"]) == avStudioKey(b["studio"]) {
		return ""
	}
	code := strings.ToUpper(strings.TrimSpace(a["code"]))
	title := normalizeWhitespace(a["title"])
	if avCatalogNumber.MatchString(code) && avNumberMatch(b["code"], code) == avMatchExact &&
		title != "" && strings.EqualFold(title, normalizeWhitespace(b["title"])) && avNumberMatch(title, code) == avMatchNone {
		return ""
	}
	return avConflictText("片商", a["studio"], b["studio"])
}

// 保留歧义候选供管理员逐条核对，禁止参与自动合并。
func avEvidence(hits []avScrapeCandidate, target string) []avScrapeCandidate {
	if target == "" || len(hits) == 0 {
		return hits
	}
	var exact, loose []avScrapeCandidate
	seen := map[string]bool{}
	for _, h := range hits {
		key := avCandidateIdentityKey(h)
		if seen[key] {
			continue
		}
		seen[key] = true
		switch avNumberMatch(h.Code, target) {
		case avMatchExact:
			exact = append(exact, h)
		case avMatchLoose:
			loose = append(loose, h)
		}
	}
	result, reason := exact, "番号精确匹配"
	if len(result) == 0 {
		result, reason = loose, "唯一前缀变体"
		if len(loose) > 1 {
			reason = "待人工确认"
		}
	}
	for i := range result {
		result[i].Raw = maps.Clone(result[i].Raw)
		if result[i].Raw == nil {
			result[i].Raw = map[string]any{}
		}
		if result[i].Raw["match_reason"] != "待人工确认" {
			result[i].Raw["match_reason"] = reason
		}
	}
	return result
}

func avReviewReason(hits []avScrapeCandidate) string {
	reason, _ := avReviewDecision(hits)
	return reason
}

func avReviewDecision(hits []avScrapeCandidate) (string, string) {
	var prior []map[string]string
	for _, hit := range hits {
		if hit.Raw["match_reason"] == "待人工确认" {
			return "待人工确认", ""
		}
		fields := avFields(hit)
		for _, other := range prior {
			if other["code"] != "" && hit.Code != "" && avNumberMatch(other["code"], hit.Code) == avMatchNone {
				return "发行信息冲突", avConflictText("番号", other["code"], hit.Code)
			}
			if detail := avReleaseDifference(other, fields); detail != "" {
				return "发行信息冲突", detail
			}
		}
		prior = append(prior, fields)
	}
	return "", ""
}

func avSiteFailure(e error) string {
	msg := strings.ToLower(e.Error())
	switch {
	case errors.Is(e, errStashRateLimit):
		return "站点限流"
	case errors.Is(e, errAVLoginRequired), strings.Contains(msg, "状态码=401"):
		return "需要登录"
	case errors.Is(e, errAVAgeRequired):
		return "需要年龄验证"
	case errors.Is(e, errAVRegion), strings.Contains(msg, "not available in this region"):
		return "地区限制"
	case errors.Is(e, errAVChallenge), strings.Contains(msg, "cloudflare"):
		return "需要人机验证"
	case errors.Is(e, errAVSession):
		return "会话不可用"
	case errors.Is(e, errAVAccessRestricted), strings.Contains(msg, "状态码=403"):
		return "访问受限"
	case errors.Is(e, errAVEmptyPage), errors.Is(e, errAVParse):
		return "页面解析失败"
	case errors.Is(e, context.DeadlineExceeded), strings.Contains(msg, "timeout"):
		return "请求超时"
	case strings.Contains(msg, "代理"), strings.Contains(msg, "proxyconnect"):
		return "代理请求失败"
	case errors.Is(e, errAVNotFound), strings.Contains(msg, "no matched detail page"):
		return "没有匹配"
	default:
		return "请求失败"
	}
}

var errAVParse = errors.New("站点详情缺少有效字段")

func avJobResult(results []string, fields map[string]string) (string, string) {
	state := "失败"
	ok := 0
	for _, result := range results {
		if result == "成功" {
			ok++
		}
	}
	if ok == 0 {
		if slices.Contains(results, "待人工确认") || slices.Contains(results, "发行信息冲突") {
			state = "待人工确认"
		} else if len(results) > 0 && !slices.ContainsFunc(results, func(x string) bool { return x != "没有匹配" }) {
			state = "没有匹配"
		}
		return state, ""
	}
	missing := avMissingFields(fields)
	if len(missing) > 0 {
		return "部分成功", "缺少" + strings.Join(missing, "、")
	}
	if ok != len(results) {
		return "部分成功", ""
	}
	return "成功", ""
}

// 海报和横版封面可能来自不同站点，分别沿用各自的网络策略。
type avThumbSiteKey struct{}

func avFieldSite(fallback string, metadata map[string]any, key string) string {
	var source string
	switch m := metadata["field_sources"].(type) {
	case map[string]string:
		source = m[key]
	case map[string]any:
		source = asString(m[key])
	}
	if source = normalizeAVSourceName(source); source != "" {
		return source
	}
	return fallback
}
func avPosterContext(ctx context.Context, site string, metadata map[string]any) context.Context {
	return context.WithValue(avSiteContext(ctx, avFieldSite(site, metadata, "poster_url")), avThumbSiteKey{}, avFieldSite(site, metadata, "thumb_url"))
}
func avThumbContext(ctx context.Context) context.Context {
	if name, ok := ctx.Value(avThumbSiteKey{}).(string); ok && name != "" {
		return avSiteContext(ctx, name)
	}
	return ctx
}

func avMissingFields(fields map[string]string) []string {
	var missing []string
	for _, k := range [][2]string{{"title", "标题"}, {"overview", "简介"}, {"actors", "演员"}, {"release_date", "发行日期"}, {"poster_url", "海报"}} {
		if strings.TrimSpace(fields[k[0]]) == "" {
			missing = append(missing, k[1])
		}
	}
	return missing
}

// 手动预览的历史协议含嵌套的多个来源，返回副本以免清理时破坏服务器缓存。
// 签名资源仅通过 poster_key 预览，确认时从站点详情重新取得。
func AVPreviewView(items []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		row := make(map[string]any, len(item))
		for key, v := range item {
			switch strings.ToLower(key) {
			case "steps", "search_urls", "detail_urls", "cookie", "cookies", "authorization", "token", "api_key", "headers":
				continue
			}
			row[key] = avPreviewValue(v)
		}
		out = append(out, row)
	}
	return out
}

func avPreviewValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		return AVPreviewView([]map[string]any{v})[0]
	case []map[string]any:
		return AVPreviewView(v)
	case map[string][]string:
		m := make(map[string][]string, len(v))
		for k, a := range v {
			m[k] = avPreviewValue(a).([]string)
		}
		return m
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = avPreviewValue(x)
		}
		return out
	case []string:
		out := slices.Clone(v)
		for i, x := range v {
			out[i] = avPreviewValue(x).(string)
		}
		return out
	case string:
		if strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "http://") {
			u, e := url.Parse(v)
			if e != nil || u.User != nil {
				return ""
			}
			for key := range u.Query() {
				switch strings.ToLower(key) {
				case "v", "id", "cid", "content", "seasonid", "locale":
					continue
				default:
					return ""
				}
			}
		}
	}
	return value
}
