package services

import (
	"regexp"
	"strings"
	"time"

	"video-server/internal/cloud"
)

var (
	// 先匹配完整厂牌和素人系列，再处理普通字母号，避免把 FC2 的 PPV 部分单独当成番号。
	// 七位流水号只在已知的 GETCHU 系列中提取，普通文件名仍限制在六位。
	avFileNumber    = regexp.MustCompile(`(?i)\b(?:T[0-9]{5,8}|FC2-?(?:PPV-?)?[0-9]{5,9}|GETCHU-?[0-9]{7}|[A-Z]{1,4}[0-9]{1,4}-[0-9]{2,4}[A-Z]?|[0-9]{6}-[0-9]{2,4}|[0-9]*[A-Z]{2,12}-?[0-9]{2,6}[A-Z]?)\b`)
	avCatalogNumber = regexp.MustCompile(`^([0-9]*[A-Z]{2,12})-?([0-9]{1,7}[A-Z]?)$`)
	avFC2Number     = regexp.MustCompile(`^FC2[-_ ]?(PPV[-_ ]?)?([0-9]{5,9})$`)
	avShortNumber   = regexp.MustCompile(`^[0-9]*[A-Z]{2,12}-[0-9]$`)
	// 年份必须是完整的四位数字段。已知系列的 19xx、20xx 是流水号，日期仍由上游日期规则校验。
	avNoise           = regexp.MustCompile(`^(?:CD|PART|DISC|DISK|DVD|HEVC|AVC|H264|H265|UHD|HD|FPS|MP|BLURAY|WEB|AAC|XVID)-?[0-9]|(?:^|[^0-9])(?:19|20)[0-9]{2}$|(?:480|576|720|1080|1440|2160|4320)P$`)
	avYearSerial      = regexp.MustCompile(`^(?:(?:259)?LUXU|3DSVR|MLW)-?(?:19|20)[0-9]{2}$`)
	avWesternDate     = regexp.MustCompile(`^([A-Z0-9][A-Z0-9.()_-]*?)[._-]([0-9]{4}|[0-9]{2})[._-]([0-9]{2})[._-]([0-9]{2})(?:\b|_)`)
	avStudioSeparator = regexp.MustCompile(`[^A-Z0-9]`)
	avNumberFold      = strings.NewReplacer("-", "", " ", "")
	avLeadingDigits   = regexp.MustCompile(`^[0-9]+[A-Z]`)
	avDomainPrefix    = regexp.MustCompile(`^(?:(?:[A-Z0-9-]+\.)+[A-Z]{2,24}@)+`)
	avTitleTV         = regexp.MustCompile(`[\p{Han}\p{Hiragana}\p{Katakana}ー]TV [0-9]{3,4}$`)
	avFileSeparator   = strings.NewReplacer("_", "-", ".", "-", " ", "-")
)

// 不让无效日期继续落入普通番号规则而被截取成片商加年份。
func avWesternCode(parts []string) string {
	studio, year := parts[1], parts[2]
	if !strings.ContainsAny(studio, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") || avFileNumber.MatchString(studio) {
		return ""
	}
	if len(year) == 2 {
		year = "20" + year
	}
	if _, err := time.Parse("2006-01-02", year+"-"+parts[3]+"-"+parts[4]); err != nil {
		return ""
	}
	return strings.TrimSuffix(parts[0], "_")
}

func isWesternAVNumber(raw string) bool {
	raw = strings.ToUpper(strings.TrimSpace(raw))
	m := avWesternDate.FindStringSubmatch(raw)
	return m != nil && m[0] == raw && avWesternCode(m) != ""
}

// OriginalAVCode 保留检索所需的位数和前缀，不能拿历史关联键反推站点番号。
func OriginalAVCode(input string) string {
	code, _ := parseOriginalAVCode(input)
	return code
}

// AmbiguousAVCode 区分无法提取与出现多个候选，后者不能自动回退到标题首条。
func AmbiguousAVCode(input string) bool {
	_, ambiguous := parseOriginalAVCode(input)
	return ambiguous
}

func parseOriginalAVCode(input string) (string, bool) {
	if westernSceneCode.MatchString(input) {
		return input, false
	}
	raw := cloud.MaskLTXVersion(strings.ToUpper(strings.TrimSpace(input)))
	raw = raw[strings.LastIndexAny(raw, "/\\")+1:]
	// 仅移除文件名开头连续的“域名@”，保留正文中的多番号冲突检查。
	raw = avDomainPrefix.ReplaceAllString(raw, "")
	// 分隔符归一化前去掉完整来源后缀，否则 VFI_98T 等会被当成第二个番号。
	raw, _ = cloud.SplitLTXFilename(raw)
	var code string
	if western := avWesternDate.FindStringSubmatch(raw); western != nil && !avFileNumber.MatchString(western[1]) {
		code = avWesternCode(western)
		if code == "" {
			return "", false
		}
		raw = raw[len(western[0]):]
	}
	normalized := avFileSeparator.Replace(raw)
	if code == "" && avShortNumber.MatchString(normalized) && !avNoise.MatchString(normalized) {
		return normalized, false
	}
	for _, pos := range avFileNumber.FindAllStringIndex(normalized, -1) {
		number := normalized[pos[0]:pos[1]]
		switch {
		case strings.HasPrefix(number, "TV-") && avTitleTV.MatchString(raw[:pos[1]]):
			// 空格归一化后“栏目名TV 1888”会像第二个番号。独立的 TV 号和显式连字符仍参与冲突检查。
			continue
		case strings.HasPrefix(number, "FC2"):
			m := avFC2Number.FindStringSubmatch(number)
			if m == nil {
				continue
			}
			number = "FC2-" + m[2]
			if m[1] != "" {
				number = "FC2-PPV-" + m[2]
			}
		case number[0] == 'T' && !strings.Contains(number, "-") && len(number) >= 6 && strings.Trim(number[1:], "0123456789") == "":
			number = number[:3] + "-" + number[3:]
		case avNoise.MatchString(number) && !avYearSerial.MatchString(number):
			// ABC001-1080P 会先匹配到含数字厂牌的规则，仅保留清晰度或年份前的完整番号。
			head, _, separated := strings.Cut(number, "-")
			m := avCatalogNumber.FindStringSubmatch(head)
			if !separated || m == nil || avNoise.MatchString(head) {
				continue
			}
			number = m[1] + "-" + m[2]
		case len(number) > 6 && number[6] == '-' && strings.Trim(number[:6], "0123456789") == "":
			// 纯数字番号的下划线有发行含义，保留原分隔符。
			if raw[pos[0]+6] == '_' {
				number = raw[pos[0]:pos[1]]
			}
		default:
			if m := avCatalogNumber.FindStringSubmatch(number); m != nil {
				number = m[1] + "-" + m[2]
			}
		}
		if code != "" {
			if avNumberMatch(number, code) != avMatchExact {
				return "", true
			}
			continue
		}
		code = number
	}
	return code, false
}

// RecognizeAVCode 保持现有发行关联的历史键。只在关联时去掉补零，站点检索与比对均使用原号。
func RecognizeAVCode(input string) string {
	code := extractAVCode(input)
	if m := avWesternDate.FindStringSubmatch(code); m != nil {
		year := m[2]
		if len(year) == 2 {
			year = "20" + year
		}
		return m[1] + "." + year + "." + m[3] + "." + m[4]
	}
	prefix, serial, ok := strings.Cut(code, "-")
	if !ok || prefix == "HEYZO" || (prefix != "FC2" && !avCatalogNumber.MatchString(code)) {
		return code
	}
	serial = strings.TrimLeft(serial, "0")
	if serial == "" {
		serial = "0"
	}
	key := prefix + "-" + serial
	// 只为原先被年份过滤的系列短号补足厂牌，既有发行键及站点检索原号保持不变。
	if full := avSeriesNumbers[prefix]; full != "" && avYearSerial.MatchString(key) {
		return full + key
	}
	return key
}

var avSeriesNumbers = map[string]string{"LUXU": "259", "ARA": "261", "MIUM": "300", "NTK": "300", "MAAN": "300"}

func avSeriesSuffix(code string) string {
	if ix := avLeadingDigits.FindStringIndex(code); ix != nil {
		return code[ix[1]-1:]
	}
	return code
}

// AVSearchQueriesForSite 保持检索顺序，不用变体修改资料关联。
func AVSearchQueriesForSite(site, keyword, code string) []string {
	number := OriginalAVCode(keyword)
	if number == "" {
		number = strings.TrimSpace(code)
	}
	if number == "" {
		if k := strings.TrimSpace(keyword); k != "" {
			return []string{k}
		}
		return nil
	}
	out := []string{number}
	if m := avFC2Number.FindStringSubmatch(number); m != nil {
		if site == "javstash" {
			return []string{"FC2-PPV-" + m[2]}
		}
		out = appendUniqueString(out, "FC2-PPV-"+m[2])
		return appendUniqueString(out, "FC2-"+m[2])
	}
	if m := avWesternDate.FindStringSubmatch(number); m != nil {
		if site == "javdb" || site == "" {
			year := m[2]
			if len(year) == 2 {
				year = "20" + year
			} else if strings.HasPrefix(year, "20") {
				year = year[2:]
			}
			offset := len(m[1]) + 1
			out = appendUniqueString(out, number[:offset]+year+number[offset+len(m[2]):])
		}
		return out
	}
	if suffix := avSeriesSuffix(number); suffix != number {
		out = append(out, suffix)
	} else if label, _, ok := strings.Cut(number, "-"); ok {
		if prefix := avSeriesNumbers[label]; prefix != "" {
			out = append(out, prefix+number)
		}
	}
	if (site == "mgstage" || site == "avwiki") && len(out) > 1 && len(out[1]) > len(out[0]) {
		out[0], out[1] = out[1], out[0]
	}
	switch site {
	case "javstash", "jav321", "r18dev", "airav_cc", "mgstage", "xcity", "avwiki":
		return out
	}
	if avCatalogNumber.MatchString(number) {
		out = appendUniqueString(out, normalizeAVCodeForCompare(number))
		out = appendUniqueString(out, strings.ReplaceAll(number, "-", " "))
	}
	return out
}

type avMatchKind int

const (
	avMatchNone avMatchKind = iota
	avMatchLoose
	avMatchExact
)

func avNumberMatch(found, query string) avMatchKind {
	if westernSceneCode.MatchString(found) || westernSceneCode.MatchString(query) {
		if found == query {
			return avMatchExact
		}
		return avMatchNone
	}
	found = strings.ToUpper(strings.TrimSpace(found))
	query = strings.ToUpper(strings.TrimSpace(query))
	if found == "" || query == "" || avNumberFold.Replace(found) == "" || avNumberFold.Replace(query) == "" {
		return avMatchNone
	}
	if m := avFC2Number.FindStringSubmatch(found); m != nil {
		if q := avFC2Number.FindStringSubmatch(query); q != nil && m[2] == q[2] {
			return avMatchExact
		}
		return avMatchNone
	}
	if isWesternAVNumber(found) && isWesternAVNumber(query) {
		if avStudioSeparator.ReplaceAllString(RecognizeAVCode(found), "") == avStudioSeparator.ReplaceAllString(RecognizeAVCode(query), "") {
			return avMatchExact
		}
		return avMatchNone
	}
	// 只有一侧省略开头的系列数字才可放宽。两侧都写有分隔符时必须保留位置。
	left, right := avSeriesSuffix(found), avSeriesSuffix(query)
	if strings.Contains(left, "-") && strings.Contains(right, "-") {
		if left != right {
			return avMatchNone
		}
	} else if avNumberFold.Replace(left) != avNumberFold.Replace(right) {
		return avMatchNone
	}
	a, b := strings.TrimSuffix(found, left), strings.TrimSuffix(query, right)
	if a == b {
		return avMatchExact
	}
	if a == "" || b == "" {
		return avMatchLoose
	}
	return avMatchNone
}
