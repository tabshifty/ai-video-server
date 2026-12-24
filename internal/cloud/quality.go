package cloud

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Quality struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	height, rate int
	addr         string
}

var variantAttr = regexp.MustCompile(`(?:^|,)\s*(NAME|RESOLUTION|BANDWIDTH)=("[^"]*"|[^,]*)`)
var qualityHeights = map[string]int{"3G": 360, "SD": 480, "标清": 480, "HD": 720, "高清": 720, "UD": 1080, "超清": 1080, "BD": 2160, "4K": 2160, "YH": 9999, "原画": 9999}
var qualityID = regexp.MustCompile("^[a-f0-9]{16}$")

func parseVariants(base, text string) []Quality {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	var list []Quality
	seen := map[string]bool{}
	for i, raw := range lines {
		line, ok := strings.CutPrefix(strings.TrimSpace(raw), "#EXT-X-STREAM-INF:")
		if !ok || i+1 >= len(lines) {
			continue
		}
		child := strings.TrimSpace(lines[i+1])
		if child == "" || strings.HasPrefix(child, "#") {
			continue
		}
		addr, err := mediaURL(base, child)
		if err != nil {
			continue
		}
		attrs := map[string]string{}
		for _, m := range variantAttr.FindAllStringSubmatch(line, -1) {
			attrs[m[1]] = strings.Trim(m[2], "\"")
		}
		name := strings.ToUpper(attrs["NAME"])
		_, height, _ := strings.Cut(strings.ToLower(attrs["RESOLUTION"]), "x")
		h, _ := strconv.Atoi(height)
		if h <= 0 || h > 16384 {
			h = qualityHeights[name]
		}
		rate, _ := strconv.Atoi(attrs["BANDWIDTH"])
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%d", name, attrs["RESOLUTION"], rate)))
		id := fmt.Sprintf("%x", sum[:8])
		if seen[id] {
			continue
		}
		seen[id] = true
		label := "在线画质"
		if h == 9999 {
			label = "在线原画"
		} else if h > 0 {
			label = fmt.Sprintf("%dP", h)
		}
		list = append(list, Quality{ID: id, Label: label, height: h, rate: rate, addr: addr})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].height != list[j].height {
			return list[i].height > list[j].height
		}
		return list[i].rate > list[j].rate
	})
	counts := map[string]int{}
	for _, q := range list {
		counts[q.Label]++
	}
	for i, q := range list {
		if counts[q.Label] > 1 {
			if q.rate > 0 {
				list[i].Label += fmt.Sprintf(" · %.1f Mbps", float64(q.rate)/1e6)
			} else {
				list[i].Label += fmt.Sprintf(" · %d", i+1)
			}
		}
	}
	return list
}

func master(ctx context.Context, s *Session, f DriveFile) (string, string, []Quality, error) {
	base := "https://115.com/api/video/m3u8/" + url.PathEscape(f.Pick) + ".m3u8"
	b, err := fetchMedia(ctx, s, base, false)
	if err != nil {
		return "", "", nil, err
	}
	if !strings.HasPrefix(strings.TrimSpace(string(b)), "#EXTM3U") {
		return "", "", nil, mediaFailure("主清单格式无效，请检查转码状态和登录")
	}
	return base, string(b), parseVariants(base, string(b)), nil
}

func (d *Drive) Qualities(ctx context.Context, f DriveFile) ([]Quality, error) {
	var list []Quality
	err := d.session(ctx, f.Account, func(s *Session, _ string) error {
		base, text, items, err := master(ctx, s, f)
		if err != nil {
			return err
		}
		list = items
		if len(items) == 0 {
			if _, err := parseMedia(base, text); err != nil {
				return err
			}
			list = []Quality{{ID: "", Label: "在线画质"}}
		}
		return nil
	})
	return list, err
}

func loadPlaylist(ctx context.Context, s *Session, f DriveFile, quality string, playback bool) (*Playlist, error) {
	base, text, items, err := master(ctx, s, f)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 && quality == "" {
		return parseMedia(base, text)
	}
	lastErr := mediaFailure("未找到指定画质")
	for _, item := range items {
		if quality != "" && item.ID != quality {
			continue
		}
		b, e := fetchMedia(ctx, s, item.addr, false)
		if e != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = e
			continue
		}
		p, e := parseMedia(item.addr, string(b))
		if e != nil {
			lastErr = e
			continue
		}
		if playback {
			// 即便默认档位随后改变，已发出的清单仍应读取对应档位的分片。
			lines := strings.Split(p.Text, "\n")
			for i, line := range lines {
				if strings.HasSuffix(line, ".ts") && !strings.HasPrefix(line, "#") {
					lines[i] += "?quality=" + item.ID
				}
			}
			p.Text = strings.Join(lines, "\n")
			p.quality = item.ID
		}
		return p, nil
	}
	return nil, lastErr
}
