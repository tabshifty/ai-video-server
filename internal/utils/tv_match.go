package utils

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type TVMatch struct {
	Season, Number int
	Reason         string
	Ignored        bool
}

const tvNum = "[0-9零〇一二两三四五六七八九十百千]+"

var (
	seasonName = regexp.MustCompile("(?i)(?:第?(" + tvNum + ")季|(?:^|[^a-z])s(?:eason)?[ ._-]*([0-9]{1,3})(?:$|[^0-9]))")
	// 不消费数字后的分隔符，避免漏掉 E01.E02 中的第二个标记。
	episodeName = regexp.MustCompile("(?i)(?:第?(" + tvNum + ")[集话話]|(?:^|[^a-z])ep?[ ._]*([0-9]+))")
	tvBare      = regexp.MustCompile("^[0-9]{1,3}$")
	tvExtra     = regexp.MustCompile("(?i)预告|花絮|样片|先导片|特辑|幕后|番外|(?:^|[^a-z])(trailer|extras?|samples?|teasers?|specials?|sp)[0-9]*(?:$|[^a-z])")
	tvRange     = regexp.MustCompile("(?i)(?:[0-9]|[一二三四五六七八九十集])[ ]*(?:[-~至+&、][ ]*(?:第|ep?)?[0-9一二三四五六七八九十]|ep?[0-9]+[ ]*ep?[0-9])")
	tvYear      = regexp.MustCompile("(?:^|[ ._(（-])((?:19|20)[0-9]{2})(?:[ ._)）-]|$)")
	tvQuality   = regexp.MustCompile("(?i)(?:[-._ ](?:480|720|1080|2160|4320)[pi]|[-._ ](?:2|4|8)k)(?:$|[ ._-])")
)

func tvMatchNumber(m []string) int {
	if len(m) < 3 {
		return 0
	}
	n, _ := parseChineseEpisodeNumber(m[1] + m[2])
	return n
}

// TVTitle 从目录或单文件建议搜索词。实际建剧或合并必须由管理员确认。
func TVTitle(name string) (string, int) {
	name = strings.TrimSpace(name)
	year := 0
	if m := tvYear.FindStringSubmatch(name); len(m) > 0 {
		year, _ = strconv.Atoi(m[1])
		name = strings.Replace(name, m[0], " ", 1)
	}
	for _, rx := range []*regexp.Regexp{seasonName, episodeName} {
		if m := rx.FindStringIndex(name); m != nil {
			end := m[0]
			// 英文标记前一个字可能是中文剧名的一部分。
			_, size := utf8.DecodeRuneInString(name[end:])
			if end+size < len(name) && strings.ContainsRune("SsEe", rune(name[end+size])) {
				end += size
			}
			name = name[:end]
		}
	}
	return strings.Trim(name, " ._-/()（）"), year
}

// MatchTVFile 不给孤立数字猜季。文件的显式季号优先于界面预选，目录矛盾时留待人工处理。
func MatchTVFile(name, folder string, preferred int) TVMatch {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if tvExtra.MatchString(folder + "/" + base) {
		return TVMatch{Ignored: true, Reason: "预告、样片或附片"}
	}
	unknown := func(reason string) TVMatch { return TVMatch{Reason: reason} }
	// 先排除清晰度后缀，避免将 E03-1080p 判为多集范围。
	base = tvQuality.ReplaceAllString(base, " ")
	if tvRange.MatchString(base) {
		return unknown("可能含多集，请手动确认")
	}
	// S01E01.第1集 是同一集的两种写法。所有标记都必须有效且指向同一集。
	n := 0
	for _, label := range episodeName.FindAllStringSubmatch(base, -1) {
		number := tvMatchNumber(label)
		if len(label[2]) > 4 || number < 1 || number > 9999 {
			return unknown("集号无效，请手动确认")
		}
		if n != 0 && n != number {
			return unknown("可能含多集，请手动确认")
		}
		n = number
	}
	explicit := seasonName.FindAllStringSubmatch(base, -1)
	s := 0
	if len(explicit) > 0 {
		s = tvMatchNumber(explicit[0])
		if len(explicit) > 1 || s == 0 {
			return unknown("季号有歧义或为特别篇")
		}
	}
	for _, m := range seasonName.FindAllStringSubmatch(folder, -1) {
		n := tvMatchNumber(m)
		if n == 0 || n > 999 || s != 0 && s != n {
			return unknown("文件与目录的季号不一致")
		}
		s = n
	}
	reason := "文件或目录中的季集号"
	if s == 0 {
		s = preferred
		reason = "沿用指定季和文件集号"
	}
	if n == 0 && tvBare.MatchString(base) {
		n, _ = strconv.Atoi(base)
		reason = "目录或指定季与数字文件名"
	}
	if n < 1 || n > 9999 || s < 1 || s > 999 {
		return unknown("缺少明确的季号或集号")
	}
	return TVMatch{Season: s, Number: n, Reason: reason}
}
