package services

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"video-server/internal/utils"
)

func movieRows(raw any) []map[string]any {
	rows, _ := raw.([]any)
	out := make([]map[string]any, 0, len(rows))
	for _, v := range rows {
		if row, ok := v.(map[string]any); ok {
			out = append(out, row)
		}
	}
	return out
}

func movieGroup(d map[string]any, group, key string) []map[string]any {
	obj, _ := d[group].(map[string]any)
	return movieRows(obj[key])
}

func (s *ScraperService) movieDetail(ctx context.Context, id int) (map[string]any, error) {
	if s.apiKey == "" || id <= 0 {
		return nil, errors.New("缺少 TMDB 密钥或电影编号")
	}
	path := fmt.Sprintf("/movie/%d", id)
	q := url.Values{"append_to_response": {"translations,alternative_titles,release_dates,images"}, "include_image_language": {"zh,null,en,ja,ko,fr,es"}}
	d, err := s.getTMDBJSON(ctx, path, q, tmdbLangChinese)
	if err != nil {
		return nil, err
	}
	if asInt(d["id"]) != id {
		return nil, errors.New("TMDB 返回的电影编号不一致")
	}
	aliases := []string{}
	add := func(name string) {
		if name != "" && !slices.Contains(aliases, name) {
			aliases = append(aliases, name)
		}
	}
	add(asString(d["title"]))
	add(asString(d["original_title"]))
	translations := movieGroup(d, "translations", "translations")
	otherNames := movieGroup(d, "alternative_titles", "titles")
	for _, region := range []string{"CN", "HK", "TW", "SG"} {
		for _, row := range translations {
			if row["iso_639_1"] != "zh" || row["iso_3166_1"] != region {
				continue
			}
			data, _ := row["data"].(map[string]any)
			add(asString(data["title"]))
			for _, key := range []string{"title", "overview"} {
				value := asString(data[key])
				if !utils.HasChinese(asString(d[key])) && utils.HasChinese(value) {
					d[key] = value
				}
			}
		}
		for _, row := range otherNames {
			title := asString(row["title"])
			if row["iso_3166_1"] == region && utils.HasChinese(title) && !utils.HasChinese(asString(d["title"])) {
				d["title"] = title
			}
		}
	}
	for _, row := range otherNames {
		add(asString(row["title"]))
	}
	if original := asString(d["original_title"]); !utils.HasChinese(asString(d["title"])) && utils.HasChinese(original) && (d["original_language"] == "zh" || d["original_language"] == "cn") {
		d["title"] = original
	}
	if needsLocalizedFallback(d, "movie") {
		if fallback, e := s.getTMDBJSON(ctx, path, nil, ""); e == nil {
			d = mergeLocalizedDetail(d, fallback, "movie")
		}
	}
	for _, key := range []string{"title", "overview"} {
		if v := asString(d[key]); utils.HasChinese(v) {
			d[key] = utils.Simplified(v)
		}
	}
	for _, row := range movieGroup(d, "release_dates", "results") {
		if row["iso_3166_1"] != "CN" {
			continue
		}
		date := ""
		for _, r := range movieRows(row["release_dates"]) {
			v := asString(r["release_date"])
			if asInt(r["type"]) == 3 && len(v) >= 10 && (date == "" || v[:10] < date) {
				date = v[:10]
			}
		}
		if date != "" {
			d["cn_release_date"] = date
		}
	}
	for _, key := range []string{"poster", "backdrop"} {
		if path := movieImage(movieGroup(d, "images", key+"s"), key, asString(d["original_language"])); path != "" {
			d[key+"_path"] = path
		}
	}
	for _, k := range []string{"translations", "alternative_titles", "release_dates", "images"} {
		delete(d, k)
	}
	d["aliases"] = aliases
	return d, nil
}

func movieImage(images []map[string]any, key, original string) string {
	best, path := -1, ""
	for _, img := range images {
		file, lang := asString(img["file_path"]), asString(img["iso_639_1"])
		if file == "" {
			continue
		}
		width, height := asInt(img["width"]), asInt(img["height"])
		points := min(width, 4000)
		if key == "poster" {
			if height > 0 && width >= height {
				continue
			}
			switch lang {
			case "zh":
				points += 20000
			case original:
				points += 10000
			}
		} else {
			if height > 0 && width <= height {
				continue
			}
			if lang == "" {
				points += 20000
			}
			if height > 0 && width*9 >= height*15 && width*9 <= height*17 {
				points += 10000
			}
		}
		if points > best {
			best, path = points, file
		}
	}
	return path
}

func (s *ScraperService) movieFields(ctx context.Context, d map[string]any, in ConfirmScrapeInput) localizedScrapeFields {
	title, overview := asString(d["title"]), asString(d["overview"])
	title = chooseStr(title, asString(d["original_title"]))
	f := localizedScrapeFields{titleOriginal: chooseStr(asString(d["original_title"]), title), descriptionOriginal: overview, titleZH: title, descriptionZH: overview}
	if manual := strings.TrimSpace(in.Title); manual != "" {
		f.titleZH = manual
		title = ""
	} else if utils.HasChinese(title) {
		title = ""
	}
	if manual := strings.TrimSpace(in.Overview); manual != "" {
		f.descriptionZH = manual
		overview = ""
	} else if utils.HasChinese(overview) {
		overview = ""
	}
	if title != "" || overview != "" {
		tr := s.localizeScrapeFields(ctx, title, overview)
		if title != "" && utils.HasChinese(tr.titleZH) {
			f.titleZH = utils.Simplified(tr.titleZH)
		}
		if overview != "" && utils.HasChinese(tr.descriptionZH) {
			f.descriptionZH = utils.Simplified(tr.descriptionZH)
		}
	}
	return f
}
