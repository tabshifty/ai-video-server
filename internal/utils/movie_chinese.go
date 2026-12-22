package utils

import (
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/liuzl/gocc"
)

var converter = sync.OnceValues(func() (*gocc.OpenCC, error) { return gocc.New("t2s") })

func hasKana(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana) })
}

// Simplified 对中文资料做繁简转换，词典异常时保留原文。
func Simplified(s string) string {
	if !strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		return s
	}
	if cc, err := converter(); err == nil {
		if out, e := cc.Convert(s); e == nil {
			return out
		}
	}
	return s
}

// HasChinese 排除有假名的日文。
func HasChinese(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) }) && !hasKana(s)
}

// MovieActorName 保留原名供检索，中文别名仅作为展示首选。
func MovieActorName(name string, aliases []string) (string, []string) {
	if hasKana(name) {
		return name, aliases
	}
	display := name
	if !HasChinese(name) {
		for _, a := range aliases {
			if HasChinese(a) {
				display = a
				break
			}
		}
	}
	display = Simplified(display)
	if display != name && name != "" && !slices.Contains(aliases, name) {
		aliases = append(aliases, name)
	}
	return display, aliases
}
