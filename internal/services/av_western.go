package services

import (
	"context"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/pkg/oshash"
)

const stashDBBase = "https://stashdb.org"
const stashFields = "{id title details release_date:date duration performers{performer{name}} tags{name} studio{name} images{url}}"

var (
	westernSceneCode = regexp.MustCompile(`^(?:STASHDB:[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}|TPDB:[a-zA-Z0-9_-]{1,250})$`)
	westernNoise     = regexp.MustCompile(`(?i)\b(?:[0-9]{3,4}p|4k|8k|[xh]26[45]|hevc|avc|aac|web[ ._-]?dl|webrip|mp4|mkv|mov|avi|wmv|m4v|webm|ts)\b`)
	westernWords     = regexp.MustCompile(`[\pL\pN]+`)
	westernOpaque    = regexp.MustCompile(`(?i)^[a-f0-9]{8,}$`)
)

// 仅提取文件名中的检索词，忽略路径、链接和压制信息。
func westernTerm(name string) string {
	if strings.Contains(name, "://") || strings.ContainsAny(name, "?=#") || stashID(name) != "" {
		return ""
	}
	name = name[strings.LastIndexAny(name, "/\\")+1:]
	if i := strings.LastIndexByte(name, '@'); i >= 0 {
		name = name[i+1:]
	}
	prefix := ""
	if m := avWesternDate.FindStringSubmatch(strings.ToUpper(name)); m != nil && avWesternCode(m) != "" {
		year := m[2]
		if len(year) == 2 {
			year = "20" + year
		}
		prefix = strings.Join(westernWords.FindAllString(name[:len(m[1])], -1), " ") + " " + year + "-" + m[3] + "-" + m[4] + " "
		name = name[len(m[0]):]
	}
	name = westernNoise.ReplaceAllString(strings.ReplaceAll(name, "_", " "), " ")
	var parts []string
	for _, word := range westernWords.FindAllString(name, -1) {
		if !westernOpaque.MatchString(word) && len(word) <= 64 {
			parts = append(parts, word)
		}
		if len(parts) == 12 {
			break
		}
	}
	return strings.TrimSpace(prefix + strings.Join(parts, " "))
}

func stashID(value string) string {
	value = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(value), stashDBBase+"/scenes/"), "STASHDB:")
	if id, e := uuid.Parse(value); e == nil && id != uuid.Nil && id.String() == strings.ToLower(value) {
		return id.String()
	}
	return ""
}

func (s *ScraperService) stashScenes(ctx context.Context, kind, value string) ([]avScrapeCandidate, error) {
	var query string
	switch kind {
	case "oshash":
		query = "query($v:FingerprintHash!){findScenesBySceneFingerprints(fingerprints:[[{algorithm:OSHASH,hash:$v}]])" + stashFields + "}"
	case "stashid":
		query = "query($v:ID!){findScene(id:$v)" + stashFields + "}"
	case "keyword:stashdb":
		query = "query($v:String!){searchScene(term:$v)" + stashFields + "}"
	default:
		return nil, errAVParse
	}
	data, err := s.stashRequest(ctx, "stashdb", query, map[string]string{"v": value})
	if err != nil {
		return nil, err
	}
	rows := data.SearchScene
	switch kind {
	case "oshash":
		if len(data.FindScenesBySceneFingerprints) != 1 {
			return nil, errAVParse
		}
		rows = data.FindScenesBySceneFingerprints[0]
	case "stashid":
		if data.FindScene == nil {
			return nil, nil
		}
		if data.FindScene.ID != value {
			return nil, errAVParse
		}
		rows = []javStashScene{*data.FindScene}
	}
	var hits []avScrapeCandidate
	for _, row := range rows {
		row.Code = "STASHDB:" + row.ID
		h, e := row.stashCandidate("stashdb", stashDBBase)
		if e != nil {
			if kind != "keyword:stashdb" {
				return nil, errAVParse
			}
			continue
		}
		h.Raw["match_source"] = kind
		hits = append(hits, h)
		if len(hits) >= avPreviewLimitDefault {
			break
		}
	}
	return hits, nil
}

// StashDBEnabled 仅报告能否使用该资料源，不向管理端返回密钥。
func (s *ScraperService) StashDBEnabled() bool { return s != nil && s.avStashDBAPIKey != "" }

type remoteAVHash func(context.Context, cloud.DriveFile) (string, error)

// SetAVDrive 与原画播放共用取源校验，不将链接、凭据或文件内容交给资料站。
func (s *ScraperService) SetAVDrive(d *cloud.Drive) {
	s.avRemoteHash = func(ctx context.Context, f cloud.DriveFile) (string, error) {
		if err := d.Check(ctx, f); err != nil {
			return "", err
		}
		src, e := d.Original(ctx, f)
		if e != nil {
			return "", e
		}
		h, e := westernRangeHash(ctx, src.Size, src.Open)
		if e != nil {
			d.InvalidateOriginal(f, src)
		}
		return h, e
	}
}

func westernRangeHash(ctx context.Context, size int64, open func(context.Context, int64, int64) (io.ReadCloser, error)) (string, error) {
	return oshash.ComputeRanges(size, func(off int64, b []byte) error {
		body, err := open(ctx, off, off+int64(len(b))-1)
		if err != nil {
			return err
		}
		defer body.Close()
		_, err = io.ReadFull(body, b)
		return err
	})
}

type westernInput struct {
	file  cloud.DriveFile
	video models.Video
	sites []string
}

// 规划阶段只读取数据库。原片指纹延后到后台执行或管理员预览时计算。
func (s *ScraperService) westernInput(ctx context.Context, r *repository.VideoRepository, v models.Video, site string) (westernInput, error) {
	var w westernInput
	meta := metadataMapFromRaw(v.Metadata)
	if v.Type != "av" || v.Status != "ready" || meta["site_category"] != avSiteCategoryWestern || meta["source"] != "cloud_drive" {
		return w, nil
	}
	if site != "" && site != "stashdb" && site != "theporndb" {
		return w, nil
	}
	if s.avStashDBAPIKey != "" && site != "theporndb" {
		w.sites = append(w.sites, "stashdb")
	}
	if s.avThePornDBAPIToken != "" && site != "stashdb" {
		plan, e := s.resolveAVSearchPlan(ctx, v.Title, AVPreviewOptions{SiteCategory: avSiteCategoryWestern})
		if e == nil && slices.Contains(plan.Sources, "theporndb") {
			w.sites = append(w.sites, "theporndb")
		}
	}
	if len(w.sites) == 0 {
		if site == "stashdb" {
			return w, errors.New("未配置 StashDB")
		}
		return w, nil
	}
	file, e := r.CloudSource(ctx, v.ID)
	if errors.Is(e, pgx.ErrNoRows) {
		return westernInput{}, nil
	}
	if e != nil {
		return westernInput{}, e
	}
	w.file, w.video = file, v
	return w, nil
}

func (s *ScraperService) westernHash(ctx context.Context, r *repository.VideoRepository, w westernInput) string {
	if w.video.OSHash == "0000000000000000" {
		return ""
	}
	if w.video.OSHash != "" {
		return w.video.OSHash
	}
	if s.avRemoteHash == nil || w.file.Size < 2*oshash.ChunkSize || s.avThePornDBNoHash && !slices.Contains(w.sites, "stashdb") {
		return ""
	}
	read, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	h, e := s.avRemoteHash(read, w.file)
	if e != nil {
		return ""
	}
	if h == "" || h == "0000000000000000" {
		return ""
	}
	if e = r.UpdateVideoOSHash(ctx, w.video.ID, h); e != nil {
		return ""
	}
	return h
}

// 查询指纹时一次只向一个数据源发送摘要。文字检索单独执行，不向外站传递取源对象。
func (s *ScraperService) westernSite(ctx context.Context, site, hash, term, id string) avSiteScan {
	ctx, cancel := context.WithTimeout(avSiteContext(ctx, site), 20*time.Second)
	defer cancel()
	scan := avSiteScan{snapshot: models.AVSnapshot{Site: site, Result: "没有匹配", Fields: map[string]string{}}}
	var err error
	switch site {
	case "stashdb":
		if id != "" {
			scan.hits, err = s.stashScenes(ctx, "stashid", id)
		} else if hash != "" {
			scan.hits, err = s.stashScenes(ctx, "oshash", hash)
		} else if term != "" {
			scan.hits, err = s.stashScenes(ctx, "keyword:stashdb", term)
		}
	case "theporndb":
		if hash != "" && !s.avThePornDBNoHash {
			scan.hits, err = s.collectThePornDBHashCandidate(ctx, hash)
		} else if term != "" {
			scan.hits, err = newThePornDBAVCrawler(s).SearchCandidates(ctx, nil, term, 6)
		}
		for i, h := range scan.hits {
			scan.hits[i].Code = "TPDB:" + h.ExternalID
		}
	}
	if err != nil {
		scan.snapshot.Result = avSiteFailure(err)
	}
	scan.hits = slices.DeleteFunc(scan.hits, func(h avScrapeCandidate) bool {
		return !westernSceneCode.MatchString(h.Code) || strings.TrimSpace(h.Title) == ""
	})
	return scan
}

func (s *ScraperService) westernSearch(ctx context.Context, r *repository.VideoRepository, w westernInput, query string) []avSiteScan {
	id := stashID(query)
	if id != "" && slices.Contains(w.sites, "stashdb") {
		return []avSiteScan{s.westernSite(ctx, "stashdb", "", "", id)}
	}
	var scans []avSiteScan
	if query == "" || query == w.video.Title || query == w.file.Name || query == OriginalAVCode(w.file.Name) || westernSceneCode.MatchString(query) {
		query = w.file.Name
		if h := s.westernHash(ctx, r, w); h != "" {
			matched := false
			for _, site := range w.sites {
				scan := s.westernSite(ctx, site, h, "", "")
				scans = append(scans, scan)
				matched = matched || len(scan.hits) > 0
			}
			if matched {
				return scans
			}
		}
	}
	term := westernTerm(query)
	if term == "" && query == w.file.Name {
		term = westernTerm(w.video.Title)
	}
	if term == "" {
		return scans
	}
	scans = nil
	for _, site := range w.sites {
		scans = append(scans, s.westernSite(ctx, site, "", term, ""))
	}
	return scans
}

func westernSceneConflict(code, found string) bool {
	if !westernSceneCode.MatchString(code) {
		return false
	}
	provider, _, _ := strings.Cut(code, ":")
	return strings.HasPrefix(found, provider+":") && code != found
}

// 自动采用要求唯一的指纹命中。多个来源不能把片名、发行日期或片商冲突的记录混合。
func westernEvidence(scans []avSiteScan, p models.AVProfile) (code, state, message string) {
	var first avScrapeCandidate
	var failures []string
	for _, scan := range scans {
		if len(scan.hits) == 0 {
			if scan.snapshot.Result != "没有匹配" {
				failures = append(failures, scan.snapshot.Site+" "+scan.snapshot.Result)
			}
			continue
		}
		h := scan.hits[0]
		if len(scan.hits) > 1 || avCandidateMatchSource(h) != "oshash" {
			return "", "待人工确认", "有多个候选或仅文字匹配，请在手动刮削中核对"
		}
		if first.Code == "" {
			first = h
		} else if !strings.EqualFold(normalizeWhitespace(first.Title), normalizeWhitespace(h.Title)) || avReleaseDifference(avFields(first), avFields(h)) != "" {
			return "", "待人工确认", "不同站点的指纹结果不一致，请手动核对"
		}
		if p.ID != uuid.Nil && avReleaseDifference(p.Fields, avFields(h)) != "" {
			return "", "待人工确认", "指纹结果与现有发行资料不一致，请手动核对"
		}
		if westernSceneConflict(p.Code, h.Code) {
			return "", "待人工确认", "指纹结果与已关联的场景不同，请手动核对"
		}
		if prev := latestAV(p, true)[h.Source].Fields["external_id"]; prev != "" && prev != h.ExternalID {
			return "", "待人工确认", "指纹与上次采用的场景不同，请手动核对"
		}
	}
	if first.Code == "" {
		if len(failures) > 0 {
			return "", "失败", strings.Join(failures, " · ")
		}
		return "", "没有匹配", "未匹配到影片，可使用标题或 StashID 手动查询"
	}
	return first.Code, "", ""
}

// PreviewCloudWestern 仅接管已关联的欧美云端文件；手动指定其他站点时沿用原有预览。
func (s *ScraperService) PreviewCloudWestern(ctx context.Context, r *repository.VideoRepository, v models.Video, query, site string) (AVPreviewResult, bool, error) {
	w, e := s.westernInput(ctx, r, v, site)
	if e != nil {
		return AVPreviewResult{}, true, errors.New("请检查 115 关联和资料站配置")
	}
	if len(w.sites) == 0 {
		return AVPreviewResult{}, false, nil
	}
	p, e := r.AVProfile(ctx, v.ID)
	if e != nil {
		return AVPreviewResult{}, true, errors.New("读取发行资料失败")
	}
	if stashID(query) != "" && !slices.Contains(w.sites, "stashdb") {
		return AVPreviewResult{}, true, errors.New("请启用并选择 StashDB")
	}
	scans := s.westernSearch(ctx, r, w, query)
	var hits []avScrapeCandidate
	var failed string
	for _, scan := range scans {
		if scan.snapshot.Result != "没有匹配" {
			failed = scan.snapshot.Site + " " + scan.snapshot.Result
		}
		for _, h := range scan.hits {
			// 不把同一来源的另一场景改写为当前发行，保留原标识供保存时校验。
			if p.ID != uuid.Nil && !westernSceneConflict(p.Code, h.Code) {
				h.Code = AVLookupCode(p, "")
			}
			hits = append(hits, h)
		}
	}
	if len(hits) == 0 && failed != "" {
		return AVPreviewResult{}, true, errors.New(failed)
	}
	cfg := s.loadAVScraperSiteConfig(ctx)
	if s.avStashDBAPIKey != "" {
		cfg.EnabledSites = appendUniqueString(cfg.EnabledSites, "stashdb")
	}
	plan := avSearchPlan{SiteCategory: avSiteCategoryWestern, RecommendedSource: w.sites[0], Config: cfg}
	return s.avPreviewResult(hits, nil, plan, true, ""), true, nil
}
