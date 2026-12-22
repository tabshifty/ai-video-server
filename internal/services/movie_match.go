package services

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"video-server/internal/utils"
)

var (
	movieRegion     = regexp.MustCompile(`[【\[](中国大陆|大陆|国产|香港|中國香港|中国香港|港片|台湾|中国台湾)[】\]]`)
	movieResolution = regexp.MustCompile(`(?i)\b(2160p|1080[pi]|720p|[248]k)\b`)
	movieSource     = regexp.MustCompile(`(?i)\b(web[ .-]?(dl|rip)|blu[ .-]?ray|remux|bdrip|dvdrip)\b`)
	movieCodec      = regexp.MustCompile(`(?i)\b([hx]\.?26[45]|hevc|av1)\b`)
	movieExt        = regexp.MustCompile("(?i)\\.(mkv|mp4|avi|mov|m4v|flv|ts|m2ts|wmv|iso|rmvb|webm|strm)$")
	movieYear       = regexp.MustCompile("(^|[\\s.（(【\\[_-])((?:19|20)\\d{2})(?:年|$|[\\s.）)】\\]_-])")
	moviePrefix     = regexp.MustCompile("(?i)^(?:\\s*(?:\\[[^]]+\\]|【[^】]+】|www\\.[a-z0-9.-]+\\.(?:com|cn|net|org)))+")
	movieTags       = regexp.MustCompile("(?i)(?:^|[ ._【（(\\[-])(?:[1248]k|\\d{3,4}[pi]|hdr10\\+?|hdr|sdr|web[ .-]?(?:dl|rip)|blu[ .-]?ray|b[dr]rip|bdrip|remux|dvdrip|hevc|[hx]\\.?26[45]|dts|atmos|ddp?\\d?|国粤双语|国语|粤语|中英|中字|简繁|简体|繁体|中文字幕|导演剪辑版|加长版|修复版|完整版|高清|杜比视界)(?:$|[ ._）)】\\]-]|双语|中字|字幕|配音|特效)")
	tmdbTag         = regexp.MustCompile("(?i)\\btmdb(?:id)?[ :=_-]+([1-9]\\d{0,8})\\b")
	imdbTag         = regexp.MustCompile("(?i)\\btt\\d{7,10}\\b")
	weakName        = regexp.MustCompile("(?i)^(?:\\d{1,3}|video|movie|正片|index|[a-f0-9]{24,})$")
)

type movieName struct {
	Title, Other                      string
	Year, TMDB                        int
	IMDb                              string
	Region, Resolution, Source, Codec string
}

func parseMovie(input string) movieName {
	input = strings.ReplaceAll(input, "\\", "/")
	base := movieExt.ReplaceAllString(filepath.Base(strings.TrimSpace(input)), "")
	m := movieName{
		Resolution: movieResolution.FindString(base), Source: movieSource.FindString(base), Codec: movieCodec.FindString(base),
	}
	switch region := movieRegion.FindStringSubmatch(utils.Simplified(base)); {
	case len(region) == 0:
	case strings.Contains(region[1], "港"):
		m.Region = "HK"
	case strings.Contains(region[1], "台"):
		m.Region = "TW"
	default:
		m.Region = "CN"
	}
	if v := tmdbTag.FindStringSubmatch(base); len(v) > 0 {
		m.TMDB, _ = strconv.Atoi(v[1])
	}
	m.IMDb = strings.ToLower(imdbTag.FindString(base))
	if weakName.MatchString(base) || base == "" {
		if parent := filepath.Base(filepath.Dir(input)); parent != "." && parent != "/" && parent != ".." && parent != "电影" && m.TMDB == 0 && m.IMDb == "" {
			return parseMovie(parent)
		}
	}
	name := strings.TrimSpace(imdbTag.ReplaceAllString(tmdbTag.ReplaceAllString(base, ""), ""))
	if clean := strings.TrimSpace(moviePrefix.ReplaceAllString(name, "")); clean != "" {
		name = clean
	}
	name = utils.Simplified(name)
	for _, p := range movieYear.FindAllStringSubmatchIndex(name, -1) {
		if strings.TrimSpace(name[:p[0]]) != "" {
			m.Year, _ = strconv.Atoi(name[p[4]:p[5]])
			name = name[:p[0]]
			break
		}
	}
	if p := movieTags.FindStringIndex(name); p != nil && p[0] > 0 {
		name = name[:p[0]]
	}
	name = strings.Trim(name, " \t-._[](){}【】（）《》")
	name = strings.Join(strings.Fields(strings.NewReplacer(".", " ", "_", " ").Replace(name)), " ")
	m.Title = name
	for i, r := range name {
		if r != ' ' && r != '-' {
			continue
		}
		a, b := strings.TrimSpace(name[:i]), strings.TrimSpace(name[i+1:])
		if a == "" || b == "" {
			continue
		}
		if utils.HasChinese(a) && !utils.HasChinese(b) && strings.ContainsFunc(b, func(r rune) bool { return unicode.Is(unicode.Latin, r) }) {
			m.Title, m.Other = a, b
			break
		}
		if !utils.HasChinese(a) && utils.HasChinese(b) && strings.ContainsFunc(a, unicode.IsLetter) && strings.ContainsFunc(b, unicode.IsLetter) && !strings.ContainsFunc(b, func(r rune) bool { return unicode.Is(unicode.Latin, r) }) {
			m.Title, m.Other = b, a
			break
		}
	}
	return m
}

func movieKey(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, utils.Simplified(s))
}

func movieScore(m movieName, d map[string]any, seconds int) int {
	names := []string{asString(d["title"]), asString(d["original_title"])}
	aliases, _ := d["aliases"].([]string)
	names = append(names, aliases...)
	match := func(s string) bool {
		k := movieKey(s)
		for _, v := range names {
			if k != "" && k == movieKey(v) {
				return true
			}
		}
		return false
	}
	primary, other := match(m.Title), match(m.Other)
	if !primary && !other {
		return 0
	}
	// 片名和年份同时命中才达到自动确认线。时长明显不符时降为人工复核。
	score := 60
	if primary && other {
		score += 10
	}
	year := asString(d["release_date"])
	if m.Year > 0 && len(year) >= 4 {
		if strconv.Itoa(m.Year) == year[:4] {
			score += 25
		} else {
			return score - 15
		}
	}
	if m.Region != "" {
		for _, c := range movieRows(d["production_countries"]) {
			if c["iso_3166_1"] == m.Region {
				score += 5
				break
			}
		}
	}
	if mins := asInt(d["runtime"]); seconds > 0 && mins > 0 {
		diff := seconds - mins*60
		if diff > 900 || diff < -900 {
			score -= 20
		} else if diff <= 300 && diff >= -300 {
			score += 5
		}
	}
	return min(score, 100)
}

func rankMovies(m movieName, rows []map[string]any, seconds int) {
	for _, d := range rows {
		d["match_score"] = movieScore(m, d, seconds)
	}
	sort.SliceStable(rows, func(i, j int) bool { return asInt(rows[i]["match_score"]) > asInt(rows[j]["match_score"]) })
}

var errMovieReview = errors.New("电影匹配不确定，请手动确认")

func (s *ScraperService) movieCandidates(ctx context.Context, m movieName, seconds int) ([]map[string]any, error) {
	if s.apiKey == "" {
		return nil, errors.New("未配置 TMDB_API_KEY")
	}
	if m.TMDB != 0 || m.IMDb != "" {
		if m.TMDB == 0 {
			raw, err := s.getTMDBJSON(ctx, "/find/"+m.IMDb, url.Values{"external_source": {"imdb_id"}}, tmdbLangChinese)
			if err != nil {
				return nil, err
			}
			results := movieRows(raw["movie_results"])
			if len(results) != 1 {
				return nil, errMovieReview
			}
			m.TMDB = asInt(results[0]["id"])
		}
		d, err := s.movieDetail(ctx, m.TMDB)
		if err != nil {
			return nil, err
		}
		if m.IMDb != "" && !strings.EqualFold(m.IMDb, asString(d["imdb_id"])) {
			return nil, errMovieReview
		}
		d["match_score"] = 100
		return []map[string]any{d}, nil
	}
	rows := []map[string]any{}
	seen := map[int]bool{}
	for _, year := range []int{m.Year, 0} {
		for _, title := range []string{m.Title, m.Other} {
			if title == "" {
				continue
			}
			q := url.Values{"query": {title}}
			if year > 0 {
				q.Set("year", strconv.Itoa(year))
			}
			raw, err := s.getTMDBJSON(ctx, "/search/movie", q, tmdbLangChinese)
			if err != nil {
				return nil, err
			}
			for _, row := range movieRows(raw["results"]) {
				id := asInt(row["id"])
				if id > 0 && !seen[id] {
					seen[id] = true
					rows = append(rows, row)
				}
			}
		}
		if year == 0 || len(rows) > 0 {
			break
		}
	}
	rankMovies(m, rows, seconds)
	for i := 0; i < min(len(rows), tmdbPreviewDetailLimit); i++ {
		item := rows[i]
		d, err := s.movieDetail(ctx, asInt(item["id"]))
		if err != nil {
			continue
		}
		for _, key := range []string{"title", "original_title", "release_date", "overview", "poster_path", "backdrop_path"} {
			fillBlankStringField(d, item, key)
		}
		rows[i] = d
	}
	rankMovies(m, rows, seconds)
	return rows, nil
}

func chooseMovie(rows []map[string]any) (map[string]any, error) {
	if len(rows) == 0 {
		return nil, fmt.Errorf("%w，未找到候选", errMovieReview)
	}
	score := asInt(rows[0]["match_score"])
	if score < 85 || len(rows) > 1 && score-asInt(rows[1]["match_score"]) < 10 {
		return nil, fmt.Errorf("%w，最高匹配 %d 分", errMovieReview, score)
	}
	return rows[0], nil
}
