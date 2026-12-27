package services

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"

	"video-server/internal/models"
	"video-server/internal/utils"
)

type AVScraperSiteConfig = models.AVScraperSiteConfig

type avScraperConfigStore interface {
	GetAVScraperConfig(ctx context.Context) (AVScraperSiteConfig, error)
}

type AVPreviewOptions struct {
	ForSelection bool
	BypassCache  bool
	SiteCategory string
	SiteSource   string
	FilePath     string
	DetailURL    string
	OSHash       string
}

type AVPreviewResult struct {
	Candidates        []map[string]any
	SiteCategory      string
	RecommendedSource string
	UsedSource        string
	EnabledSources    []string
}

type MoviePreviewOptions struct {
	BypassCache bool
}

type avSearchPlan struct {
	RawOnly           bool
	AllowMissingTitle bool
	RequireEvidence   bool
	SiteCategory      string
	RecommendedSource string
	Sources           []string
	ExplicitSource    bool
	Config            AVScraperSiteConfig
	FilePath          string
	DetailURL         string
	OSHash            string
}

const (
	avSiteCategoryFC2      = "fc2"
	avSiteCategoryWestern  = "western"
	avSiteCategoryJapanese = "japanese"

	avPosterVariantOriginal = "original"
	avPosterVariantCropped  = "cropped"
	avPosterCropModeCenter  = "portrait_center"
	avPosterCropModeLeft    = "portrait_left"
	avPosterCropModeRight   = "portrait_right"
)

var errAVScraperConfigNotFound = errors.New("av scraper config not found")

func defaultAVScraperSiteConfig() AVScraperSiteConfig {
	cfg := AVScraperSiteConfig{
		EnabledSites: defaultAVEnabledSites(),
		CategorySiteOrder: map[string][]string{
			avSiteCategoryFC2:      {"fc2cmadb", "fc2", "javdb", "fc2ppvdb", "fc2hub"},
			avSiteCategoryWestern:  {"theporndb", "javdb", "mywife"},
			avSiteCategoryJapanese: {"javdb", "jav321", "r18dev", "mgstage", "javbus", "javlibrary", "airav_cc", "avsex", "getchu", "theporndb"},
		},
		PosterCropEnabled: true,
		PosterCropMode:    avPosterCropModeCenter,
	}
	if javStashKey() != "" {
		cfg.CategorySiteOrder[avSiteCategoryFC2] = append(cfg.CategorySiteOrder[avSiteCategoryFC2], "javstash")
		cfg.EnabledSites = append([]string{"javstash"}, cfg.EnabledSites...)
		cfg.CategorySiteOrder[avSiteCategoryJapanese] = append([]string{"javstash"}, cfg.CategorySiteOrder[avSiteCategoryJapanese]...)
	}
	return cfg
}

func defaultAVEnabledSites() []string {
	return []string{
		"theporndb",
		"javdb",
		"jav321",
		"r18dev",
		"mgstage",
		"javbus",
		"javlibrary",
		"airav_cc",
		"avsex",
		"getchu",
		"mywife",
		"fc2ppvdb",
		"fc2cmadb",
		"fc2",
		"fc2hub",
	}
}

func normalizeAVSiteCategory(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case avSiteCategoryFC2:
		return avSiteCategoryFC2
	case avSiteCategoryWestern:
		return avSiteCategoryWestern
	case avSiteCategoryJapanese, "default", "jp":
		return avSiteCategoryJapanese
	case "":
		return ""
	default:
		return ""
	}
}

func detectAVSiteCategory(title string) string {
	keyword := strings.TrimSpace(title)
	// FC2 允许直接输入商品 ID，但普通番号里的连续数字不能作为独立商品 ID。
	code := OriginalAVCode(keyword)
	bareID := len(keyword) >= 5 && len(keyword) <= 9 && strings.Trim(keyword, "0123456789") == ""
	if strings.HasPrefix(code, "FC2-") || bareID || strings.HasPrefix(strings.ToLower(keyword), "fc2") {
		return avSiteCategoryFC2
	}
	if isWesternAVNumber(code) || looksLikeWesternAVTitle(keyword) {
		return avSiteCategoryWestern
	}
	return avSiteCategoryJapanese
}

func looksLikeWesternAVTitle(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "fc2") {
		return false
	}
	alphaCount := 0
	wordCount := 0
	hasDigit := false
	cjkCount := 0
	inWord := false
	for _, r := range raw {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z':
			alphaCount++
			if !inWord {
				wordCount++
				inWord = true
			}
		case r >= '0' && r <= '9':
			hasDigit = true
			inWord = false
		case r == ' ' || r == '-' || r == '_':
			inWord = false
		case r >= 0x4E00 && r <= 0x9FFF:
			cjkCount++
			inWord = false
		default:
			inWord = false
		}
	}
	if cjkCount > 0 {
		return false
	}
	if hasDigit && extractAVCode(raw) != "" {
		return false
	}
	return alphaCount >= 8 && wordCount >= 2
}

func (s *ScraperService) loadAVScraperSiteConfig(ctx context.Context) AVScraperSiteConfig {
	cfg := defaultAVScraperSiteConfig()
	if s == nil || s.avConfigStore == nil {
		return cfg
	}
	stored, err := s.avConfigStore.GetAVScraperConfig(ctx)
	if err != nil {
		return cfg
	}
	upgradeDefaultFC2Sites(&stored)
	if len(stored.EnabledSites) > 0 {
		cfg.EnabledSites = normalizeSourceList(stored.EnabledSites)
	}
	if len(stored.CategorySiteOrder) > 0 {
		cfg.CategorySiteOrder = map[string][]string{}
		for rawCategory, rawSources := range stored.CategorySiteOrder {
			category := normalizeAVSiteCategory(rawCategory)
			if category == "" {
				continue
			}
			cfg.CategorySiteOrder[category] = normalizeSourceList(rawSources)
		}
	}
	cfg.Network = stored.Network
	cfg.PosterCropMode = normalizeAVPosterCropMode(stored.PosterCropMode)
	cfg.PosterCropEnabled = stored.PosterCropEnabled || !stored.PosterCropConfigured
	cfg.PosterCropConfigured = true
	return cfg
}

func normalizeAVPosterCropMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case avPosterCropModeLeft:
		return avPosterCropModeLeft
	case avPosterCropModeRight:
		return avPosterCropModeRight
	case avPosterCropModeCenter:
		return avPosterCropModeCenter
	default:
		return avPosterCropModeCenter
	}
}

func retiredAVSite(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "dmm", "fanza":
		return true
	}
	return false
}

func retiredAVURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return retiredAVHost(u.Hostname())
}

func retiredAVHost(name string) bool {
	host := "." + strings.ToLower(strings.TrimSuffix(name, "."))
	for _, suffix := range []string{".dmm.co.jp", ".dmm.com", ".fanza.co.jp", ".fanza.com"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

// 仅完全保留旧默认列表和顺序的配置随版本升级。管理员更改过的站点选择保持不变。
func upgradeDefaultFC2Sites(cfg *AVScraperSiteConfig) {
	legacy := []string{"theporndb", "javdb", "jav321", "mgstage", "javbus", "javlibrary", "airav_cc", "avsex", "getchu", "mywife", "fc2ppvdb", "fc2club", "fc2", "fc2hub"}
	order := []string{"fc2ppvdb", "fc2club", "fc2", "fc2hub", "javdb"}
	current := cfg.CategorySiteOrder[avSiteCategoryFC2]
	if !slices.Equal(cfg.EnabledSites, legacy) || (len(current) > 0 && !slices.Equal(current, order)) {
		return
	}
	defaults := defaultAVScraperSiteConfig()
	cfg.EnabledSites = defaults.EnabledSites
	if len(cfg.CategorySiteOrder) == 0 {
		return
	}
	cfg.CategorySiteOrder = maps.Clone(cfg.CategorySiteOrder)
	cfg.CategorySiteOrder[avSiteCategoryFC2] = defaults.CategorySiteOrder[avSiteCategoryFC2]
}

// 管理端初次配置需展示运行中的默认站点，避免添加单站后丢失默认列表。
func ApplyAVSiteDefaults(cfg *AVScraperSiteConfig) {
	defaults := defaultAVScraperSiteConfig()
	if len(cfg.EnabledSites) == 0 {
		cfg.EnabledSites = defaults.EnabledSites
	}
	if len(cfg.CategorySiteOrder) == 0 {
		cfg.CategorySiteOrder = defaults.CategorySiteOrder
	}
}

func FilterAVSites(cfg *AVScraperSiteConfig) {
	upgradeDefaultFC2Sites(cfg)
	cfg.EnabledSites = normalizeSourceList(cfg.EnabledSites)
	for k, list := range cfg.CategorySiteOrder {
		cfg.CategorySiteOrder[k] = normalizeSourceList(list)
	}
	for k := range cfg.Network.Sites {
		if retiredAVSite(k) {
			delete(cfg.Network.Sites, k)
		}
	}
}

func normalizeSourceList(raw []string) []string {
	out := make([]string, 0, len(raw))
	seen := map[string]struct{}{}
	for _, item := range raw {
		source := normalizeAVSourceName(item)
		if source == "" {
			source = strings.ToLower(strings.TrimSpace(item))
		}
		if source == "" || retiredAVSite(source) {
			continue
		}
		if _, ok := seen[source]; ok {
			continue
		}
		seen[source] = struct{}{}
		out = append(out, source)
	}
	return out
}

func (s *ScraperService) resolveAVSearchPlan(ctx context.Context, title string, opts AVPreviewOptions) (avSearchPlan, error) {
	cfg := s.loadAVScraperSiteConfig(ctx)
	category := normalizeAVSiteCategory(opts.SiteCategory)
	if category == "" {
		if strings.TrimSpace(opts.OSHash) != "" {
			category = avSiteCategoryWestern
		} else {
			category = detectAVSiteCategory(title)
		}
	}

	explicitSource := normalizeAVSourceName(opts.SiteSource)
	if explicitSource == "" {
		explicitSource = strings.ToLower(strings.TrimSpace(opts.SiteSource))
	}
	if retiredAVSite(explicitSource) || retiredAVURL(opts.DetailURL) {
		return avSearchPlan{}, errors.New("该站点已移除")
	}
	if explicitSource != "" {
		return avSearchPlan{
			SiteCategory:      category,
			RecommendedSource: explicitSource,
			Sources:           []string{explicitSource},
			ExplicitSource:    true,
			Config:            cfg,
			FilePath:          strings.TrimSpace(opts.FilePath),
			DetailURL:         strings.TrimSpace(opts.DetailURL),
			OSHash:            strings.TrimSpace(opts.OSHash),
		}, nil
	}

	enabled := normalizeSourceList(cfg.EnabledSites)
	if len(enabled) == 0 {
		return avSearchPlan{}, errors.New("请先启用 AV 刮削站点")
	}
	enabledSet := map[string]struct{}{}
	for _, site := range enabled {
		enabledSet[site] = struct{}{}
	}

	sources := normalizeSourceList(cfg.CategorySiteOrder[category])
	if len(sources) == 0 && category == avSiteCategoryFC2 {
		sources = defaultAVScraperSiteConfig().CategorySiteOrder[avSiteCategoryFC2]
	}
	if len(sources) == 0 {
		sources = append([]string(nil), enabled...)
	}
	filtered := make([]string, 0, len(sources))
	for _, source := range sources {
		if len(enabledSet) > 0 {
			if _, ok := enabledSet[source]; !ok {
				continue
			}
		}
		filtered = append(filtered, source)
	}
	if len(filtered) == 0 {
		if category == avSiteCategoryFC2 {
			return avSearchPlan{}, errors.New("请先启用 FC2 分类下的站点并保存配置")
		}
		filtered = append([]string(nil), enabled...)
	}

	return avSearchPlan{
		SiteCategory:      category,
		RecommendedSource: filtered[0],
		Sources:           filtered,
		Config:            cfg,
		FilePath:          strings.TrimSpace(opts.FilePath),
		DetailURL:         strings.TrimSpace(opts.DetailURL),
		OSHash:            strings.TrimSpace(opts.OSHash),
	}, nil
}

func posterVariantURL(videoID uuid.UUID, filePath, variant string) string {
	if strings.TrimSpace(filePath) == "" {
		return ""
	}
	return utils.VideoThumbnailURLWithVariant(videoID, variant)
}
