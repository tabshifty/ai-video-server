package services

import (
	"context"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
	"video-server/internal/models"
)

// 仅这些明文字段可发送给配置的渠道。内部编号、媒体地址和人工填写的文件属性不出站。
type assistantManifest struct {
	Title     string          `json:"title"`
	Videos    []string        `json:"videos"`
	Images    []string        `json:"images"`
	Available []string        `json:"available,omitempty"`
	Units     []assistantUnit `json:"units"`
}

type assistantUnit struct {
	ID                              string   `json:"id"`
	Kind                            string   `json:"kind"`
	Dirs                            []string `json:"dirs"`
	Names                           []string `json:"names"`
	Date                            string   `json:"date,omitempty"`
	Pattern                         string   `json:"pattern,omitempty"`
	groupID, groupName, parentTitle string
	files                           []string
}

var (
	assistantEmail   = regexp.MustCompile(`(?i)[a-z0-9._%+-]+@[a-z0-9.-]+[.][a-z]{2,}`)
	assistantSite    = regexp.MustCompile(`(?i)(?:https?://)?(?:[a-z0-9-]+[.])+(?:com|org|net|cn|cc|xyz|tv|vip|me|top|club|site|info|app|la|io|in|co|hk|tw|live|pro|online|space|win|shop|biz|pw|fun|link|ru|jp|de|uk|us|gg|ai|mp|to|ly|lol|one|pics|cloud|icu|cam|dev|ws|xn--[a-z0-9-]+)(?:\b|_)(?:/[^\s@]*)?@?|(?:https?://|www[0-9]*[.])[^\s@\[\]【】,，]+@?|(?:[\p{Han}a-z0-9-]+[.])+[a-z]{2,12}@`)
	assistantContact = regexp.MustCompile(`(?i)(?:(?:微信号?|微[信芯]|vx|wechat|qq(?:群)?|加群|群号|电报群?|telegram|tg群?|联系(?:方式)?|私信|公众号)[:：号群\s=@-]*[a-z0-9_.+\-]{3,}|@[a-z_][a-z0-9_]{5,}|(?:\+?86[- ]?)?1[3-9][0-9]{9}|sk-[a-z0-9_-]{16,})`)
	assistantAd      = regexp.MustCompile(`(?i)(?:(?:更新)?(?:[a-z]{1,4})?电报群福利|(?:[0-9]{2}后[^\s,，]{0,5})?原创记录分享[^\s_,，!！]*|(?:更多(?:资源|福利)|加群获取|关注公众号|永久发布页|扫码关注|下载地址|资源来自|有爱群)[^\s,，!！]*|[a-z]{1,4}频道推广|(?:网址|网站|域名|最新地址|广告|微信|加群|QQ群|推广|电报群)[:：]*)`)
	assistantEmpty   = regexp.MustCompile(`\[\s*\]|【\s*】|\(\s*\)|《\s*》|<\s*>|[-_][0-9]{8,}(_[0-9]{1,4})$`)
	assistantDevice  = regexp.MustCompile(`(?i)^(?:vid|video|img|dscf?|pxl|mvimg|screenshot|wx_camera|mmexport|mov|mvi|照片|图片|视频)[ _-]*[0-9][0-9_.() -]{3,}$|^[0-9]{8,}$|^[0-9a-f]{24,}$`)
	assistantEpisode = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])((?:s\d+e|ep?|part|pt|vol|第)\s*\d+(?:集|期|话|章|季|部|段|课)?)$`)
	assistantTail    = regexp.MustCompile(`(?:^|[^0-9])([0-9]{1,5})[)\]】]?$`)
	assistantDate    = regexp.MustCompile(`(?:^|[^0-9])(?:((?:19|20)[0-9]{2})[年._ -]?)?(1[0-2]|0?[1-9])[月._ -](3[01]|[12][0-9]|0?[1-9])(?:日|号|[^0-9]|$)`)
)

func cleanAssistantName(s string) string {
	s = norm.NFKC.String(s)
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || strings.ContainsRune("★☆■□◆◇●○※▶▲▼✦✧", r) {
			return ' '
		}
		return r
	}, s)
	s = assistantEmail.ReplaceAllStringFunc(s, func(token string) string {
		// “站点@名称.分集”不是邮箱，后半段仍有识别意义。
		left, right, _ := strings.Cut(token, "@")
		if assistantSite.MatchString(left) {
			return " " + right
		}
		return " "
	})
	s = assistantSite.ReplaceAllString(s, " ")
	s = assistantContact.ReplaceAllString(s, " ")
	s = assistantAd.ReplaceAllString(s, " ")
	s = assistantEmpty.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("#", " ", "@", " ").Replace(s)
	s = strings.TrimSpace(strings.ReplaceAll(s, "\\", "/"))
	if strings.HasPrefix(s, "/") || len(s) > 2 && s[1:3] == ":/" {
		s = path.Base(s)
	}
	s = strings.ReplaceAll(s, "/", " ")
	return strings.Trim(strings.Join(strings.Fields(s), " "), " .:·_-|,，。!！~")
}

func assistantDay(s string) string {
	parts := assistantDate.FindStringSubmatch(s)
	if parts == nil || parts[1] == "" && !strings.ContainsAny(parts[0], "月号日") {
		return ""
	}
	month, _ := strconv.Atoi(parts[2])
	day, _ := strconv.Atoi(parts[3])
	return strconv.Itoa(month) + "月" + strconv.Itoa(day) + "日"
}

func assistantNumber(s string) string {
	if assistantDevice.MatchString(s) {
		return ""
	}
	if date := assistantDate.FindStringSubmatch(s); date != nil && date[1] != "" && strings.HasSuffix(s, date[0]) {
		return ""
	}
	if m := assistantTail.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

// 同目录、同介质、同词干的编号系列合成一个单元，仍逐项传入清洗后的名字。
func assistantSeries(s string) (string, string) {
	if assistantDevice.MatchString(s) {
		return "设备码", ""
	}
	if episode := assistantEpisode.FindStringSubmatch(s); episode != nil {
		return "分集", strings.ToLower(strings.TrimSpace(strings.TrimSuffix(s, episode[1])))
	}
	if n := assistantNumber(s); n != "" {
		stem := strings.TrimRight(strings.TrimSuffix(strings.TrimRight(s, ")]】"), n), " (【[_-.")
		if strings.HasSuffix(s, ")") || strings.HasSuffix(s, "]") || strings.HasSuffix(s, "】") {
			return "括号编号", strings.ToLower(stem)
		}
		return "尾号", strings.ToLower(stem)
	}
	return "", strings.ToLower(s)
}

func assistantUnits(d ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem, active map[string]bool) ([]assistantUnit, int) {
	members := configurableMembers(d, files, active)
	dirs := map[string]ArchiveWorkspaceDirectory{}
	for _, dir := range d.Directories {
		dirs[dir.ID] = dir
	}
	byID := workspaceGroupsByID(d)
	total := 0
	for _, f := range files {
		n := d.Files[f.ID.String()]
		if workspaceMedia(f) {
			total++
		}
		if g, ok := byID[n.GroupID]; ok && (!workspaceMedia(f) || g.DirectoryID != n.DirectoryID) {
			delete(members, n.GroupID)
		}
	}
	parent := ""
	if d.Template.Title != nil {
		parent = cleanAssistantName(*d.Template.Title)
	}
	var units []assistantUnit
	for _, g := range d.Groups {
		items := members[g.ID]
		if len(items) == 0 || g.SeparateCollections || !reflect.DeepEqual(g.Config, d.Template) {
			continue
		}
		var parts []string
		for id := g.DirectoryID; id != "" && len(parts) <= len(dirs); id = dirs[id].ParentID {
			parts = append(parts, dirs[id].Name)
		}
		slices.Reverse(parts)
		if len(parts) == 0 {
			if g.Name != "根目录" && (d.Template.Title == nil || g.Name != *d.Template.Title) {
				continue
			}
		} else if g.Name != parts[len(parts)-1] && g.Name != strings.Join(parts, " / ") {
			continue
		}
		var names []string
		for _, part := range parts {
			if v := cleanAssistantName(part); v != "" {
				names = append(names, v)
			}
		}
		display := strings.Join(names, " / ")
		if display == "" {
			display = "根目录"
		}
		day := ""
		for i := len(names) - 1; i >= 0 && day == ""; i-- {
			day = assistantDay(names[i])
		}
		type unitKey struct{ kind, pattern, stem string }
		ix := map[unitKey]int{}
		for _, f := range items {
			id := f.ID.String()
			raw := d.Files[id].Name
			name := cleanAssistantName(strings.TrimSuffix(raw, path.Ext(raw)))
			pattern, stem := assistantSeries(name)
			key := unitKey{f.MediaKind, pattern, stem}
			i, ok := ix[key]
			if !ok {
				i = len(units)
				ix[key] = i
				date := day
				if stamp := assistantDay(name); pattern != "设备码" && stamp != "" {
					date = stamp
				}
				units = append(units, assistantUnit{ID: "G" + strconv.Itoa(i+1), Kind: f.MediaKind, Dirs: names, Pattern: pattern, Date: date, groupID: g.ID, groupName: display, parentTitle: parent})
			}
			u := &units[i]
			u.files = append(u.files, id)
			u.Names = append(u.Names, name)
			total--
		}
	}
	return units, total
}

func assistantCollectionNames(opts []ArchiveCollectionOption) []string {
	var names []string
	for _, o := range opts {
		names = append(names, cleanAssistantName(o.Name))
	}
	return names
}

func (a *ArchiveAssistant) manifest(ctx context.Context, d ArchiveWorkspaceDraft, units []assistantUnit) (assistantManifest, []string, error) {
	m := assistantManifest{Title: units[0].parentTitle, Units: units}
	// 只取本批已选的合集作为提示，绝不发送手工组的目标或整个资料库。
	catalog, err := a.svc.workspaceCatalog(ctx, ArchiveWorkspaceDraft{Template: d.Template}, nil)
	if err != nil {
		return m, nil, err
	}
	defaults, err := selectedAssistantCollections(d, catalog)
	if err != nil {
		return m, nil, err
	}
	m.Videos = assistantCollectionNames(defaults["video"])
	m.Images = assistantCollectionNames(defaults["image"])
	relevant := map[string]bool{}
	addName := func(name string) {
		relevant[strings.ToLower(name)] = true
		relevant[strings.ToLower(cleanAssistantName(name))] = true
	}
	if d.Template.Title != nil {
		addName(*d.Template.Title)
		addName(shortHint(m.Title, 120))
	}
	for _, opts := range defaults {
		for _, o := range opts {
			addName(o.Name)
		}
	}
	for _, unit := range units {
		for _, dir := range unit.Dirs {
			relevant[strings.ToLower(dir)] = true
		}
	}
	var names []string
	for name := range relevant {
		if name != "" {
			names = append(names, name)
		}
	}
	matches, err := a.svc.workspaceCatalog(ctx, ArchiveWorkspaceDraft{}, names)
	if err != nil {
		return m, nil, err
	}
	for _, o := range matches {
		if o.Active {
			m.Available = append(m.Available, o.Kind+" · "+cleanAssistantName(o.Name))
		}
	}
	slices.Sort(m.Available)
	return m, names, nil
}
