package services

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

const ltxHeader = "code,title,title_zh,actors,date,maker,cover,url,score,votes,links,shot,added_at,director"

func parseLTXCSV(body []byte) ([]models.LTXResourceRow, error) {
	if len(body) == 0 || !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0 {
		return nil, errors.New("快照为空或不是有效 UTF-8 文本")
	}
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))))
	header, err := r.Read()
	if err != nil || !slices.Equal(header, strings.Split(ltxHeader, ",")) {
		return nil, errors.New("快照列结构异常")
	}
	seen := map[string]bool{}
	var rows []models.LTXResourceRow
	for {
		fields, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("快照第 %d 条记录不完整", len(rows)+1)
		}
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		code := fields[0]
		if code == "" || len(code) > 128 || strings.ContainsAny(code, "\r\n") || seen[code] {
			return nil, fmt.Errorf("快照第 %d 条记录的原号缺失、无效或重复", len(rows)+1)
		}
		seen[code] = true
		row := models.LTXResourceRow{Code: code, Title: fields[1], TitleZH: fields[2], Actors: fields[3], Date: fields[4], Maker: fields[5], Cover: ltxPublicURL(fields[6]), URL: ltxPublicURL(fields[7]), Shot: ltxPublicURL(fields[11]), AddedAt: fields[12], Director: fields[13]}
		for _, date := range []string{row.Date, row.AddedAt} {
			if date != "" {
				if _, err := time.Parse(time.DateOnly, date); err != nil {
					return nil, fmt.Errorf("快照第 %d 条记录的日期无效", len(rows)+1)
				}
			}
		}
		if fields[8] != "" {
			score, err := strconv.ParseFloat(fields[8], 64)
			if err != nil || math.IsNaN(score) || score < 0 || score > 5 {
				return nil, fmt.Errorf("快照第 %d 条记录的评分无效", len(rows)+1)
			}
			row.Score = &score
		}
		if fields[9] != "" {
			count, err := strconv.ParseInt(fields[9], 10, 32)
			if err != nil || count < 0 {
				return nil, fmt.Errorf("快照第 %d 条记录的评分人数无效", len(rows)+1)
			}
			votes := int32(count)
			row.Votes = &votes
		}
		row.Links, row.LinksHash = ltxParseLinks(fields[10])
		row.RowHash = fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(fields, "\x00"))))
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, errors.New("快照没有资源记录")
	}
	return rows, nil
}

func ltxPublicURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return raw
}

// 仅按带空格的多值分隔符拆分。重复的有效来源取首次出现位置。
func ltxParseLinks(field string) ([]models.LTXCatalogueLink, string) {
	seen := map[string]bool{}
	var keys []string
	var links []models.LTXCatalogueLink
	for i, v := range strings.Split(field, " | ") {
		raw := strings.TrimSpace(v)
		// 上游可能先发布条目，之后再补发链接。空值不是一次失败的解析。
		if raw == "" {
			continue
		}
		link := models.LTXCatalogueLink{Position: i + 1, Error: "链接格式或协议无效"}
		parsed, err := cloud.ParseLink(raw)
		if err == nil && len(raw) <= 8192 && !strings.ContainsAny(raw, "\r\n") && utf8.ValidString(parsed.Name) && !strings.ContainsAny(parsed.Name, "\r\n\x00") {
			key := string(parsed.Kind) + ":" + parsed.InfoHash
			if seen[key] {
				continue
			}
			seen[key] = true
			keys = append(keys, key)
			link.Protocol, link.InfoHash, link.RawURL = string(parsed.Kind), parsed.InfoHash, raw
			link.FileName, link.SizeBytes, link.Error = parsed.Name, parsed.SizeBytes, ""
		}
		links = append(links, link)
	}
	slices.Sort(keys)
	return links, fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(keys, "\n"))))
}
