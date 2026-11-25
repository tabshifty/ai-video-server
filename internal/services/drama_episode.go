package services

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// 与管理端一致的短剧集号解析规则：S01E02、第 3 集、文件名末尾数字。
var dramaEpisodePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)s\d+e(\d+)`),
	regexp.MustCompile(`第\s*(\d+)\s*[集话話]`),
	regexp.MustCompile(`(?:^|[^\d])(\d{1,4})\s*$`),
}

// ParseDramaEpisodeNo extracts the episode number from a file name and
// returns 0 when no reliable number is present.
func ParseDramaEpisodeNo(filename string) int {
	name := strings.TrimSuffix(filepath.Base(strings.TrimSpace(filename)), filepath.Ext(filename))
	for _, pattern := range dramaEpisodePatterns {
		match := pattern.FindStringSubmatch(name)
		if len(match) != 2 {
			continue
		}
		value, err := strconv.Atoi(match[1])
		if err == nil && value > 0 && value <= 9999 {
			return value
		}
	}
	return 0
}
