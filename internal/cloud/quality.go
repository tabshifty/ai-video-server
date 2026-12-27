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
	"time"
)

type Quality struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	height, rate int
	addr         string
	audio        []audioRendition
}

type audioRendition struct {
	addr, label, language string
	preferred             bool
}

var variantAttr = regexp.MustCompile(`(?:^|,)\s*([A-Z0-9-]+)=("[^"]*"|[^,]*)`)
var qualityHeights = map[string]int{"3G": 360, "SD": 480, "标清": 480, "HD": 720, "高清": 720, "UD": 1080, "超清": 1080, "BD": 2160, "4K": 2160, "YH": 9999, "原画": 9999}
var qualityID = regexp.MustCompile("^[a-f0-9]{16}$")
var audioTrackID = regexp.MustCompile(`^a[1-9][0-9]?$`)
var audioLanguage = regexp.MustCompile(`^[a-zA-Z]{2,3}(-[a-zA-Z0-9]{2,8})?$`)

func attributes(line string) map[string]string {
	attrs := map[string]string{}
	for _, m := range variantAttr.FindAllStringSubmatch(line, -1) {
		attrs[m[1]] = strings.Trim(m[2], `"`)
	}
	return attrs
}

func audioGroups(base string, lines []string) map[string][]audioRendition {
	groups := map[string][]audioRendition{}
	for _, raw := range lines {
		line, ok := strings.CutPrefix(strings.TrimSpace(raw), "#EXT-X-MEDIA:")
		if !ok {
			continue
		}
		a := attributes(line)
		id := a["GROUP-ID"]
		if a["TYPE"] != "AUDIO" || id == "" || a["URI"] == "" {
			continue
		}
		if _, found := groups[id]; !found {
			groups[id] = nil
		}
		addr, err := mediaURL(base, a["URI"])
		if err != nil || len(groups[id]) >= 32 {
			continue
		}
		lang := a["LANGUAGE"]
		if !audioLanguage.MatchString(lang) {
			lang = "und"
		}
		if lang == "chi" || lang == "zho" {
			lang = "zh"
		}
		// 115 的多条同声道音轨可以重名。播放器按 NAME 分组，必须为每一条分配独立名称。
		label := fmt.Sprintf("音轨 %d", len(groups[id])+1)
		switch a["NAME"] {
		case "stereo":
			label += " · 立体声"
		case "5.1", "7.1", "2.0":
			label += " · " + a["NAME"]
		}
		groups[id] = append(groups[id], audioRendition{addr: addr, label: label, language: lang, preferred: a["DEFAULT"] == "YES"})
	}
	return groups
}

func validPlaybackStream(quality, track string) bool {
	if quality == "" {
		return track == ""
	}
	return qualityID.MatchString(quality) && (track == "" || track == "video" || audioTrackID.MatchString(track))
}

func (q Quality) trackURL(track string) string {
	if track == "" {
		return q.addr
	}
	if len(q.audio) == 0 {
		return ""
	}
	if track == "video" {
		return q.addr
	}
	if audioTrackID.MatchString(track) {
		n, _ := strconv.Atoi(track[1:])
		if n <= len(q.audio) {
			return q.audio[n-1].addr
		}
	}
	return ""
}

// 只生成同目录、固定画质的项目内地址。音轨的上游地址和参数不进入响应。
func (q Quality) masterPlaylist() *Playlist {
	var b strings.Builder
	b.WriteString("#EXTM3U\n#EXT-X-VERSION:3\n")
	preferred := 0
	for i, a := range q.audio {
		if a.preferred {
			preferred = i
			break
		}
	}
	for i, a := range q.audio {
		flag := "NO"
		if i == preferred {
			flag = "YES"
		}
		fmt.Fprintf(&b, "#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"audio\",NAME=\"%s\",LANGUAGE=\"%s\",DEFAULT=%s,AUTOSELECT=%s,URI=\"index.m3u8?quality=%s&track=a%d\"\n", a.label, a.language, flag, flag, q.ID, i+1)
	}
	fmt.Fprintf(&b, "#EXT-X-STREAM-INF:BANDWIDTH=%d,AUDIO=\"audio\"\nindex.m3u8?quality=%s&track=video\n", max(q.rate, 1), q.ID)
	return &Playlist{quality: q.ID, Text: b.String(), expires: time.Now().Add(4 * time.Minute)}
}

func (p *Playlist) bindPlayback(quality, track string) {
	p.quality = quality
	suffix := "?quality=" + quality
	if track != "" {
		suffix += "&track=" + track
	}
	lines := strings.Split(p.Text, "\n")
	for i, line := range lines {
		if strings.HasSuffix(line, ".ts") && !strings.HasPrefix(line, "#") {
			lines[i] += suffix
		}
	}
	p.Text = strings.Join(lines, "\n")
}

func parseVariants(base, text string) []Quality {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	groups := audioGroups(base, lines)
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
		attrs := attributes(line)
		audio, separate := groups[attrs["AUDIO"]]
		if separate && len(audio) == 0 {
			continue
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
		list = append(list, Quality{ID: id, Label: label, height: h, rate: rate, addr: addr, audio: audio})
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

func loadPlaylist(ctx context.Context, s *Session, f DriveFile, quality, track string, playback bool) (*Playlist, error) {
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
		if playback && track == "" && len(item.audio) > 0 {
			return item.masterPlaylist(), nil
		}
		addr := item.trackURL(track)
		if addr == "" {
			return nil, mediaFailure("未找到指定播放轨道")
		}
		b, e := fetchMedia(ctx, s, addr, false)
		if e != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = e
			continue
		}
		p, e := parseMedia(addr, string(b))
		if e != nil {
			lastErr = e
			continue
		}
		if playback {
			// 即便默认档位随后改变，已发出的清单仍应读取对应档位的分片。
			p.bindPlayback(item.ID, track)
			p.qualityLabel = item.Label
		}
		return p, nil
	}
	return nil, lastErr
}
