package services

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 仅匹配带连接符的影片编号，避免把普通年份当作编号。
var translationCode = regexp.MustCompile(`(?i)\b(?:FC2-PPV|[a-z]{2,12})-\d{2,10}\b`)

// 中文简介有时只有括号内的演员署名，例如“（日文名 英文名 饰）”。
var inlineCastCredit = regexp.MustCompile(`[（(]\s*([\p{Han}\p{Hiragana}\p{Katakana}ー々]{2,16})(?:\s+[A-Za-z .'-]+)?\s*[饰飾]\s*[）)]`)

type actorToken struct{ token, name string }

func maskActors(title, description string, actors []string) (string, string, []actorToken) {
	names := append([]string(nil), actors...)
	for _, match := range inlineCastCredit.FindAllStringSubmatch(description, -1) {
		if hasKana(match[1]) {
			names = append(names, match[1])
		}
	}
	sort.SliceStable(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	var tokens []actorToken
	const labels = "甲乙丙丁戊己庚辛壬癸"
	labelsLeft := []rune(labels)
	for _, name := range names {
		name = strings.TrimSpace(name)
		if utf8.RuneCountInString(name) < 2 || !strings.ContainsFunc(name, func(r rune) bool { return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) }) || (!strings.Contains(title, name) && !strings.Contains(description, name)) {
			continue
		}
		for len(labelsLeft) > 0 {
			token := "演员" + string(labelsLeft[0])
			labelsLeft = labelsLeft[1:]
			if strings.Contains(title, token) || strings.Contains(description, token) {
				continue
			}
			tokens = append(tokens, actorToken{token, name})
			title = strings.ReplaceAll(title, name, token)
			description = strings.ReplaceAll(description, name, token)
			break
		}
	}
	return title, description, tokens
}

func checkedTranslation(source, value string, tokens []actorToken) string {
	if value == "" || (hasKana(source) && hasKana(value)) {
		return ""
	}
	for _, a := range tokens {
		if strings.Count(source, a.token) != strings.Count(value, a.token) {
			return ""
		}
	}
	return checkedTranslationCodes(source, value)
}

func checkedTranslationCodes(source, value string) string {
	codes := translationCode.FindAllString(source, -1)
	got := translationCode.FindAllString(value, -1)
	// 只有独立的前缀编号可以无歧义地补回，错号、重复编号及正文缺号均交由重试处理。
	if len(codes) == 1 && len(got) == 0 && strings.HasPrefix(source, codes[0]+" ") {
		return codes[0] + " " + value
	}
	if len(codes) != len(got) {
		return ""
	}
	for i, c := range codes {
		if !strings.EqualFold(c, got[i]) {
			return ""
		}
	}
	if len(codes) == 0 {
		return value
	}
	i := 0
	return translationCode.ReplaceAllStringFunc(value, func(string) string { i++; return codes[i-1] })
}

func (t *OpenAITextTranslator) actorName(ctx context.Context, name string) string {
	translated, err := t.complete(ctx, []openAIChatMessage{{Role: "user", Content: "将以下日本演员姓名翻译为简体中文。使用常见中文译名，无通用译名时音译。只输出姓名，不加解释。\n\n" + name}})
	if err != nil || utf8.RuneCountInString(translated) < 2 || utf8.RuneCountInString(translated) > utf8.RuneCountInString(name)+2 || strings.ContainsFunc(translated, func(r rune) bool { return !unicode.Is(unicode.Han, r) && r != '·' }) {
		return name
	}
	return translated
}
