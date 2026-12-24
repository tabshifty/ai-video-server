package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"video-server/internal/repository"
	"video-server/internal/utils"
)

type TVCandidate struct {
	TMDBID        int        `json:"tmdb_id"`
	Title         string     `json:"title"`
	OriginalTitle string     `json:"original_title"`
	Year          int        `json:"year"`
	Poster        string     `json:"poster"`
	SeriesID      *uuid.UUID `json:"series_id,omitempty"`
}

func tvText(value any) string {
	text := strings.TrimSpace(asString(value))
	if utils.HasChinese(text) {
		return utils.Simplified(text)
	}
	return text
}

func tvDate(raw any) string {
	if parseDate(raw) == nil {
		return ""
	}
	return asString(raw)
}

func (s *ScraperService) SearchTVMetadata(ctx context.Context, title string, year, id int) ([]TVCandidate, error) {
	if s.apiKey == "" {
		return nil, errors.New("尚未配置 TMDB 密钥，可先手工建剧")
	}
	var rows []map[string]any
	if id > 0 {
		d, err := s.tvDetail(ctx, id)
		if err != nil {
			return nil, err
		}
		rows = []map[string]any{d}
	} else {
		q := url.Values{"query": {strings.TrimSpace(title)}}
		if year > 0 {
			q.Set("first_air_date_year", strconv.Itoa(year))
		}
		m, err := s.getTMDBJSON(ctx, "/search/tv", q, tmdbLangChinese)
		if err != nil {
			return nil, err
		}
		rows = movieRows(m["results"])
	}
	out := make([]TVCandidate, 0, len(rows))
	for _, m := range rows {
		item := TVCandidate{TMDBID: asInt(m["id"]), Title: chooseStr(tvText(m["name"]), tvText(m["original_name"])), OriginalTitle: asString(m["original_name"]), Poster: tvArtURL(m["poster_path"])}
		if item.TMDBID < 1 || item.Title == "" {
			continue
		}
		if date := parseDate(m["first_air_date"]); date != nil {
			item.Year = date.Year()
		}
		if item.Poster != "" {
			s.setPreviewCache("tv-art:"+filepath.Base(item.Poster), nil)
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *ScraperService) tvDetail(ctx context.Context, id int) (map[string]any, error) {
	if id <= 0 || s.apiKey == "" {
		return nil, errors.New("请检查 TMDB 电视剧编号和密钥")
	}
	path := fmt.Sprintf("/tv/%d", id)
	q := url.Values{"append_to_response": {"credits,translations,images"}, "include_image_language": {"zh,null,en,ja,ko,fr,es"}}
	d, err := s.getTMDBJSON(ctx, path, q, tmdbLangChinese)
	if err != nil {
		return nil, err
	}
	if asInt(d["id"]) != id {
		return nil, errors.New("TMDB 返回的电视剧编号不符")
	}
	for _, region := range []string{"CN", "HK", "TW", "SG"} {
		for _, row := range movieGroup(d, "translations", "translations") {
			if row["iso_639_1"] != "zh" || row["iso_3166_1"] != region {
				continue
			}
			data, _ := row["data"].(map[string]any)
			for _, key := range []string{"name", "overview"} {
				if !utils.HasChinese(asString(d[key])) && utils.HasChinese(asString(data[key])) {
					d[key] = data[key]
				}
			}
		}
	}
	if needsLocalizedFallback(d, "tv") {
		if other, e := s.getTMDBJSON(ctx, path, nil, ""); e == nil && asInt(other["id"]) == id {
			d = mergeLocalizedDetail(d, other, "tv")
		}
	}
	for _, key := range []string{"poster", "backdrop"} {
		if img := movieImage(movieGroup(d, "images", key+"s"), key, asString(d["original_language"])); img != "" {
			d[key+"_path"] = img
		}
	}
	return d, nil
}

// FetchTVMetadata 整剧一次请求，每个常规季各一次。单季失败保留已成功的季，待管理员补抓。
func (s *ScraperService) FetchTVMetadata(ctx context.Context, prior repository.SeriesDetail, id int, missingOnly bool) (repository.SeriesDetail, error) {
	var out repository.SeriesDetail
	d, err := s.tvDetail(ctx, id)
	if err != nil {
		return out, err
	}
	// 整剧复用电影的中文和翻译回退，不为每个文件调用翻译。
	d["title"], d["original_title"] = tvText(d["name"]), tvText(d["original_name"])
	fields := s.movieFields(ctx, d, ConfirmScrapeInput{})
	if fields.titleZH == "" {
		return out, errors.New("TMDB 未返回剧名")
	}
	rating, _ := d["vote_average"].(float64)
	out.SeriesInfo = repository.SeriesInfo{ID: prior.ID, Revision: prior.Revision, TMDBID: id, Title: fields.titleZH, Description: fields.descriptionZH, Rating: rating,
		Completed: d["status"] == "Ended", Expected: asInt(d["number_of_episodes"]), FirstAirDate: tvDate(d["first_air_date"]), Genres: extractGenres(d["genres"]),
		Poster: tvArtURL(d["poster_path"]), Backdrop: tvArtURL(d["backdrop_path"])}
	if date := parseDate(d["first_air_date"]); date != nil {
		out.Year = date.Year()
	}
	credits, _ := d["credits"].(map[string]any)
	for _, member := range extractTMDBCastMembers(credits) {
		if len(out.Actors) >= tmdbCastLimit {
			break
		}
		input := tmdbActorInputFromDetail(member, nil)
		if input.Name == "" {
			continue
		}
		// 演员按已有 TMDB 编号及标准化姓名复用，不为每个分集重复抓人物资料。
		if s.repo != nil {
			input.AvatarURL = ""
			if actor, e := s.repo.UpsertScrapedActorProfile(ctx, input); e == nil && actor.Name != "" {
				input.Name = actor.Name
			}
		}
		out.Actors = append(out.Actors, input.Name)
	}
	previous := map[int]repository.SeriesSeason{}
	if missingOnly && prior.TMDBID == id {
		for _, season := range prior.Seasons {
			if season.Synced {
				previous[season.Season] = season
			}
		}
	}
	seasons := movieRows(d["seasons"])
	last := 0
	for _, row := range seasons {
		n := asInt(row["season_number"])
		if n > 0 && n <= 999 {
			last = max(last, n)
		}
	}
	if last == 0 {
		out.Warnings = append(out.Warnings, "尚未取得季信息，稍后可补齐")
	}
	for _, row := range seasons {
		n := asInt(row["season_number"])
		if n < 1 || n > 999 {
			continue
		}
		season := repository.SeriesSeason{Season: n, Title: tvText(row["name"]), Description: tvText(row["overview"]), Poster: tvArtURL(row["poster_path"]), EpisodeCount: asInt(row["episode_count"])}
		if prev, ok := previous[n]; ok && prev.EpisodeCount == season.EpisodeCount {
			out.Seasons = append(out.Seasons, prev)
			continue
		}
		episodes, e := s.fetchTVSeason(ctx, id, &season)
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if e != nil {
			out.Warnings = append(out.Warnings, fmt.Sprintf("第 %d 季资料未齐，稍后可重试", n))
		} else {
			season.Synced = true
			season.Completed = season.EpisodeCount > 0 && (n < last || out.Completed)
			out.Episodes = append(out.Episodes, episodes...)
		}
		out.Seasons = append(out.Seasons, season)
	}
	return out, nil
}

func (s *ScraperService) fetchTVSeason(ctx context.Context, id int, season *repository.SeriesSeason) ([]repository.SeriesEpisode, error) {
	path := fmt.Sprintf("/tv/%d/season/%d", id, season.Season)
	d, err := s.getTMDBJSON(ctx, path, nil, tmdbLangChinese)
	if err != nil {
		return nil, err
	}
	rows := movieRows(d["episodes"])
	if asInt(d["season_number"]) != season.Season || len(rows) == 0 || (season.EpisodeCount > 0 && len(rows) != season.EpisodeCount) {
		return nil, errors.New("季集范围不完整")
	}
	season.Title = chooseStr(tvText(d["name"]), season.Title)
	season.Description = chooseStr(tvText(d["overview"]), season.Description)
	season.Poster = chooseStr(tvArtURL(d["poster_path"]), season.Poster)
	season.EpisodeCount = len(rows)
	seen := map[int]bool{}
	fallback := map[int]map[string]any{}
	loaded := false
	out := make([]repository.SeriesEpisode, 0, len(rows))
	for _, r := range rows {
		no := asInt(r["episode_number"])
		if no < 1 || no > 9999 || seen[no] || (asInt(r["season_number"]) > 0 && asInt(r["season_number"]) != season.Season) {
			return nil, errors.New("集号冲突")
		}
		seen[no] = true
		if !loaded && (tvText(r["name"]) == "" || tvText(r["overview"]) == "") {
			loaded = true
			if other, e := s.getTMDBJSON(ctx, path, nil, ""); e == nil && asInt(other["season_number"]) == season.Season {
				for _, item := range movieRows(other["episodes"]) {
					fallback[asInt(item["episode_number"])] = item
				}
			}
		}
		title := chooseStr(tvText(r["name"]), tvText(fallback[no]["name"]))
		desc := chooseStr(tvText(r["overview"]), tvText(fallback[no]["overview"]))
		out = append(out, repository.SeriesEpisode{EpisodeInput: repository.EpisodeInput{Season: season.Season, Number: no, Title: title}, Description: desc, Still: tvArtURL(r["still_path"]), AirDate: tvDate(r["air_date"])})
	}
	return out, nil
}

var tvArtFile = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}\.(jpg|jpeg|png)$`)

func tvArtURL(raw any) string {
	name := strings.TrimPrefix(asString(raw), "/")
	if !tvArtFile.MatchString(name) {
		return ""
	}
	return "/api/v1/tv/art/" + name
}

// TVArtwork 仅取候选或已入库资料引用的 TMDB 图片。同名图片仅在首次查看时下载，失败可重试。
func (s *ScraperService) TVArtwork(ctx context.Context, name string, r *repository.VideoRepository) (string, error) {
	if !tvArtFile.MatchString(name) {
		return "", errors.New("图片编号无效")
	}
	dir := filepath.Join(s.storageRoot, "tv-art")
	path := filepath.Join(dir, name)
	if stat, err := os.Stat(path); err == nil && stat.Mode().IsRegular() && stat.Size() > 0 {
		return path, nil
	}
	if _, ok := s.getPreviewCache("tv-art:" + name); !ok && (r == nil || !r.HasTVArtwork(ctx, tvArtURL(name))) {
		return "", errors.New("图片未被引用")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://image.tmdb.org/t/p/original/"+name, nil)
	if err != nil {
		return "", err
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("图片暂不可用")
	}
	_, data, err := readAVImage(resp.Body)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	temp, err := os.CreateTemp(dir, ".image-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	return path, os.Rename(temp.Name(), path)
}
