package utils

import "testing"

func TestTVMatch(t *testing.T) {
	for _, tt := range []struct {
		dir, file    string
		season, s, n int
		ignore       bool
	}{
		{"示例剧", "示例剧.S02E03.1080p.mkv", 0, 2, 3, false},
		{"示例剧", "第二季第三集.mp4", 0, 2, 3, false},
		{"Season 2", "03.mkv", 0, 2, 3, false},
		{"第二季", "EP03.mp4", 0, 2, 3, false},
		{"", "第四集.mkv", 2, 2, 4, false},
		{"", "03.mkv", 0, 0, 0, false},
		{"第二季", "S01E03.mkv", 0, 0, 0, false},
		{"第二季", "S02E03E04.mkv", 0, 0, 0, false},
		{"第二季", "S02E03-04.mkv", 0, 0, 0, false},
		{"第二季", "第3-4集.mp4", 0, 0, 0, false},
		{"第二季", "2022.mkv", 0, 0, 0, false},
		{"第二季", "1080p.mp4", 0, 0, 0, false},
		{"第二季", "x265.mkv", 0, 0, 0, false},
		{"第二季", "预告.mp4", 0, 0, 0, true},
	} {
		m := MatchTVFile(tt.file, tt.dir, tt.season)
		if m.Season != tt.s || m.Number != tt.n || m.Ignored != tt.ignore || m.Reason == "" {
			t.Errorf("%s %+v", tt.file, m)
		}
	}
}

func TestTVNameAndAmbiguity(t *testing.T) {
	for _, s := range []string{"示例剧S02E03", "示例剧.第二季", "示例剧 (2026) Season 2"} {
		title, _ := TVTitle(s)
		if title != "示例剧" {
			t.Errorf("%s 识别为 %s", s, title)
		}
	}
	for _, file := range []string{"S00E01.mp4", "S01E02 E03.mkv", "S01E02-E04.mkv", "S01E02-S01E04.mkv", "S01E01E02.mkv", "S02E01 至 第三集.mkv"} {
		if m := MatchTVFile(file, "", 1); m.Number != 0 {
			t.Errorf("%s 自动配为 %+v", file, m)
		}
	}
	if m := MatchTVFile("示例剧.S02E03-1080p.mkv", "", 0); m.Number != 3 {
		t.Error(m)
	}
}
