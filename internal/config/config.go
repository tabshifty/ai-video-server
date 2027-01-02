package config

import (
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	HTTPAddr                    string
	Mode                        string
	PostgresDSN                 string
	RedisAddr                   string
	RedisPassword               string
	ServerLogPath               string
	JWTSecret                   string
	PlayURLSignSecret           string
	PasswordVaultKey            string
	HermesAPIToken              string
	TelegramForumDownloadToken  string
	TelegramForumOwnerID        int64
	StorageRoot                 string
	AVSubtitleTokenFile         string
	PosterStoragePath           string
	AdminWebDistPath            string
	UploadTempDir               string
	CloudDownloadEnabled        bool
	DownloadDir                 string
	CloudBrowserCDP             string
	CloudBrowserApp             string
	TMDBAPIKey                  string
	TMDBBaseURL                 string
	AVScraperBaseURL            string
	AVScraperUserAgent          string
	AVSiteURLJavDB              string
	AVSiteURLJavBus             string
	AVSiteURLJavLibrary         string
	AVSiteURLThePornDB          string
	AVSiteURLs                  map[string]string
	AVScraperJavDBCookie        string
	AVScraperJavBusCookie       string
	AVScraperStashDBAPIKey      string
	AVScraperThePornDBAPIToken  string
	AVScraperThePornDBNoHash    bool
	MaxTranscodeWorkers         int
	LegacyTranscode             bool
	HEVCTypes                   string
	AsynqQueue                  string
	ArchiveExtractQueue         string
	CloudDownloadQueue          string
	CloudIngestQueue            string
	CloudDownloadConcurrency    int
	ArchiveExtractWorkers       int
	TranscodeTaskTimeout        time.Duration
	TelegramAPIID               int
	TelegramAPIHash             string
	TelegramPhone               string
	TelegramSessionPath         string
	TelegramImportUserID        string
	TelegramRealtimeQueue       string
	TelegramBackfillQueue       string
	TelegramControlQueue        string
	TelegramControlAddr         string
	TelegramControlURL          string
	TelegramControlToken        string
	TelegramDownloadConcurrency int
	TelegramMaxActiveTasks      int
	MaxVideoSize                int64
	EnableSwagger               bool
	TMDBTimeout                 time.Duration
	AVScraperTimeout            time.Duration
	AccessTokenTTL              time.Duration
	RefreshTokenTTL             time.Duration
	TranslationAPIURL           string
	TranslationAPIKey           string
	TranslationModel            string
	TranslationTimeout          time.Duration
	TranslationLongTimeout      time.Duration
	ImageGenerationAPIURL       string
	ImageGenerationAPIKey       string
	ImageGenerationModel        string
	ImageGenerationTimeout      time.Duration
}

// Load returns validated application config from environment.
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:                    getEnv("HTTP_ADDR", ":8080"),
		Mode:                        getEnv("APP_MODE", "server"),
		PostgresDSN:                 os.Getenv("POSTGRES_DSN"),
		RedisAddr:                   getEnv("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:               os.Getenv("REDIS_PASSWORD"),
		ServerLogPath:               getEnv("SERVER_LOG_PATH", "./.run/server.log"),
		JWTSecret:                   os.Getenv("JWT_SECRET"),
		PlayURLSignSecret:           os.Getenv("PLAY_URL_SIGN_SECRET"),
		PasswordVaultKey:            os.Getenv("PASSWORD_VAULT_KEY"),
		HermesAPIToken:              strings.TrimSpace(os.Getenv("HERMES_API_TOKEN")),
		TelegramForumDownloadToken:  strings.TrimSpace(os.Getenv("TELEGRAM_FORUM_DOWNLOAD_TOKEN")),
		AVSubtitleTokenFile:         strings.TrimSpace(os.Getenv("AV_SUBTITLE_TOKEN_FILE")),
		StorageRoot:                 getEnv("STORAGE_ROOT", "./storage"),
		PosterStoragePath:           getEnv("POSTER_STORAGE_PATH", "./storage/posters"),
		AdminWebDistPath:            getEnv("ADMIN_WEB_DIST_PATH", "admin-web/dist"),
		UploadTempDir:               getEnv("UPLOAD_TEMP_DIR", "./tmp/uploads"),
		CloudDownloadEnabled:        getBoolEnv("CLOUD_DOWNLOAD_ENABLED", false),
		DownloadDir:                 getEnv("DOWNLOAD_DIR", "./downloads"),
		CloudBrowserCDP:             strings.TrimSuffix(strings.TrimSpace(getEnv("CLOUD_BROWSER_CDP", "http://127.0.0.1:9333")), "/"),
		CloudBrowserApp:             getEnv("CLOUD_BROWSER_APP", "/Applications/115Browser.app"),
		TMDBAPIKey:                  os.Getenv("TMDB_API_KEY"),
		TMDBBaseURL:                 getEnv("TMDB_BASE_URL", "https://api.themoviedb.org/3"),
		AVScraperBaseURL:            getEnv("AV_SCRAPER_BASE_URL", "https://javdb.com"),
		AVScraperUserAgent:          getEnv("AV_SCRAPER_USER_AGENT", "Mozilla/5.0 (compatible; VideoServerBot/1.0; +https://example.invalid/bot)"),
		AVSiteURLJavDB:              firstNonEmptyEnv("AV_SITE_URL_JAVDB", "AV_SCRAPER_BASE_URL"),
		AVSiteURLJavBus:             os.Getenv("AV_SITE_URL_JAVBUS"),
		AVSiteURLJavLibrary:         os.Getenv("AV_SITE_URL_JAVLIBRARY"),
		AVSiteURLThePornDB:          os.Getenv("AV_SITE_URL_THEPORNDB"),
		AVSiteURLs:                  loadAVSiteURLs(),
		AVScraperJavDBCookie:        os.Getenv("AV_SCRAPER_JAVDB_COOKIE"),
		AVScraperJavBusCookie:       os.Getenv("AV_SCRAPER_JAVBUS_COOKIE"),
		AVScraperStashDBAPIKey:      os.Getenv("AV_SCRAPER_STASHDB_API_KEY"),
		AVScraperThePornDBAPIToken:  os.Getenv("AV_SCRAPER_THEPORNDB_API_TOKEN"),
		AVScraperThePornDBNoHash:    getBoolEnv("AV_SCRAPER_THEPORNDB_NO_HASH", false),
		AsynqQueue:                  getEnv("ASYNQ_QUEUE", "transcode"),
		ArchiveExtractQueue:         getEnv("ARCHIVE_EXTRACT_QUEUE", "archive"),
		CloudDownloadQueue:          strings.TrimSpace(getEnv("CLOUD_DOWNLOAD_QUEUE", "cloud")),
		CloudIngestQueue:            strings.TrimSpace(getEnv("CLOUD_INGEST_QUEUE", "cloud-ingest")),
		CloudDownloadConcurrency:    getIntEnv("CLOUD_DOWNLOAD_CONCURRENCY", 2),
		ArchiveExtractWorkers:       getIntEnv("ARCHIVE_EXTRACT_WORKERS", 1),
		LegacyTranscode:             getBoolEnv("TRANSCODE_LEGACY", false),
		HEVCTypes:                   getEnv("TRANSCODE_HEVC_TYPES", ""),
		MaxTranscodeWorkers:         getIntEnv("MAX_TRANSCODE_WORKERS", 2),
		TranscodeTaskTimeout:        time.Duration(getIntEnv("TRANSCODE_TASK_TIMEOUT_MINUTES", 360)) * time.Minute,
		TelegramAPIID:               getIntEnv("TELEGRAM_API_ID", 0),
		TelegramAPIHash:             strings.TrimSpace(os.Getenv("TELEGRAM_API_HASH")),
		TelegramPhone:               strings.TrimSpace(os.Getenv("TELEGRAM_PHONE")),
		TelegramSessionPath:         strings.TrimSpace(os.Getenv("TELEGRAM_SESSION_PATH")),
		TelegramImportUserID:        strings.TrimSpace(os.Getenv("TELEGRAM_IMPORT_USER_ID")),
		TelegramRealtimeQueue:       getEnv("TELEGRAM_REALTIME_QUEUE", "telegram-realtime"),
		TelegramBackfillQueue:       getEnv("TELEGRAM_BACKFILL_QUEUE", "telegram-backfill"),
		TelegramControlQueue:        getEnv("TELEGRAM_CONTROL_QUEUE", "telegram-control"),
		TelegramControlAddr:         strings.TrimSpace(getEnv("TELEGRAM_CONTROL_ADDR", ":8091")),
		TelegramControlURL:          strings.TrimSuffix(strings.TrimSpace(getEnv("TELEGRAM_CONTROL_URL", "http://telegram-ingestor:8091")), "/"),
		TelegramControlToken:        strings.TrimSpace(os.Getenv("TELEGRAM_CONTROL_TOKEN")),
		TelegramDownloadConcurrency: getIntEnv("TELEGRAM_DOWNLOAD_CONCURRENCY", 1),
		TelegramMaxActiveTasks:      getIntEnv("TELEGRAM_MAX_ACTIVE_TASKS", 2),
		MaxVideoSize:                getInt64Env("MAX_VIDEO_SIZE", 2*1024*1024*1024),
		EnableSwagger:               getBoolEnv("ENABLE_SWAGGER", false),
		TMDBTimeout:                 time.Duration(getIntEnv("TMDB_TIMEOUT_SECONDS", 10)) * time.Second,
		AVScraperTimeout:            time.Duration(getIntEnv("AV_SCRAPER_TIMEOUT_SECONDS", 10)) * time.Second,
		AccessTokenTTL:              time.Duration(getIntEnv("ACCESS_TOKEN_TTL_HOURS", 87600)) * time.Hour,
		RefreshTokenTTL:             time.Duration(getIntEnv("REFRESH_TOKEN_TTL_HOURS", 168)) * time.Hour,
		TranslationAPIURL:           strings.TrimSuffix(strings.TrimSpace(os.Getenv("TRANSLATION_API_URL")), "/"),
		TranslationAPIKey:           os.Getenv("TRANSLATION_API_KEY"),
		TranslationModel:            getEnv("TRANSLATION_MODEL", "HY-MT1.5-1.8B"),
		TranslationLongTimeout:      time.Duration(getIntEnv("TRANSLATION_LONG_TIMEOUT_SECONDS", 120)) * time.Second,
		TranslationTimeout:          time.Duration(getIntEnv("TRANSLATION_TIMEOUT_SECONDS", 15)) * time.Second,
		ImageGenerationAPIURL:       strings.TrimSuffix(strings.TrimSpace(os.Getenv("IMAGE_GENERATION_API_URL")), "/"),
		ImageGenerationAPIKey:       os.Getenv("IMAGE_GENERATION_API_KEY"),
		ImageGenerationModel:        getEnv("IMAGE_GENERATION_MODEL", "gpt-image-2"),
		ImageGenerationTimeout:      time.Duration(getIntEnv("IMAGE_GENERATION_TIMEOUT_SECONDS", 180)) * time.Second,
	}

	if cfg.TelegramForumDownloadToken != "" {
		owner, err := strconv.ParseInt(strings.TrimSpace(os.Getenv("TELEGRAM_FORUM_OWNER_ID")), 10, 64)
		if err != nil || owner <= 0 {
			return Config{}, fmt.Errorf("TELEGRAM_FORUM_OWNER_ID must be a positive Telegram user ID")
		}
		if cfg.TelegramForumDownloadToken == cfg.HermesAPIToken {
			return Config{}, fmt.Errorf("TELEGRAM_FORUM_DOWNLOAD_TOKEN must differ from HERMES_API_TOKEN")
		}
		cfg.TelegramForumOwnerID = owner
	}
	if cfg.PostgresDSN == "" {
		return Config{}, fmt.Errorf("POSTGRES_DSN is required")
	}
	if cfg.JWTSecret == "" {
		return Config{}, fmt.Errorf("JWT_SECRET is required")
	}
	if strings.TrimSpace(cfg.PasswordVaultKey) == "" {
		return Config{}, fmt.Errorf("PASSWORD_VAULT_KEY is required")
	}
	if strings.TrimSpace(cfg.PlayURLSignSecret) == "" {
		cfg.PlayURLSignSecret = cfg.JWTSecret
	}
	if err := validateCloudDownload(cfg); err != nil {
		return Config{}, err
	}
	if err := validateQueues(cfg); err != nil {
		return Config{}, err
	}
	if cfg.AVSiteURLs == nil {
		cfg.AVSiteURLs = map[string]string{}
	}
	if cfg.AVSiteURLJavDB != "" {
		cfg.AVSiteURLs["javdb"] = strings.TrimSuffix(strings.TrimSpace(cfg.AVSiteURLJavDB), "/")
	}
	cfg.AVSiteURLJavDB = cfg.AVSiteURLs["javdb"]

	return cfg, nil
}

// validateCloudDownload rejects an enabled feature with an unusable endpoint
// or download directory instead of letting every task fail at runtime.
func validateCloudDownload(cfg Config) error {
	if !cfg.CloudDownloadEnabled {
		return nil
	}
	if strings.TrimSpace(cfg.DownloadDir) == "" {
		return fmt.Errorf("DOWNLOAD_DIR is required when CLOUD_DOWNLOAD_ENABLED=true")
	}
	parsed, err := url.Parse(cfg.CloudBrowserCDP)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("CLOUD_BROWSER_CDP must be a valid http(s) URL")
	}
	if strings.TrimSpace(cfg.CloudBrowserApp) != "" && parsed.Port() == "" {
		return fmt.Errorf("CLOUD_BROWSER_CDP must include a port when CLOUD_BROWSER_APP is set")
	}
	return nil
}

// validateQueues keeps the dedicated cloud queue from colliding with the
// transcode/archive queues; asynq would silently merge equal names.
var queueNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func validateQueues(cfg Config) error {
	if cfg.ArchiveExtractQueue != "" && (!queueNamePattern.MatchString(cfg.ArchiveExtractQueue) || cfg.ArchiveExtractQueue == cfg.AsynqQueue) {
		return fmt.Errorf("ARCHIVE_EXTRACT_QUEUE must be valid and differ from ASYNQ_QUEUE")
	}
	cloudQueue := strings.TrimSpace(cfg.CloudDownloadQueue)
	if cloudQueue == "" {
		return fmt.Errorf("CLOUD_DOWNLOAD_QUEUE is required")
	}
	if !queueNamePattern.MatchString(cloudQueue) {
		return fmt.Errorf("CLOUD_DOWNLOAD_QUEUE must contain only letters, digits, underscores or dashes")
	}
	if cloudQueue == strings.TrimSpace(cfg.AsynqQueue) ||
		cloudQueue == strings.TrimSpace(cfg.ArchiveExtractQueue) {
		return fmt.Errorf("CLOUD_DOWNLOAD_QUEUE must differ from ASYNQ_QUEUE and ARCHIVE_EXTRACT_QUEUE")
	}
	// 导入任务必须独立于下载队列：worker 并发是全局的，一条 6 小时的下载会占满
	// 槽位，把同一队列里的导入饿死。
	ingestQueue := strings.TrimSpace(cfg.CloudIngestQueue)
	if ingestQueue == "" {
		return fmt.Errorf("CLOUD_INGEST_QUEUE is required")
	}
	if !queueNamePattern.MatchString(ingestQueue) {
		return fmt.Errorf("CLOUD_INGEST_QUEUE must contain only letters, digits, underscores or dashes")
	}
	if ingestQueue == cloudQueue ||
		ingestQueue == strings.TrimSpace(cfg.AsynqQueue) ||
		ingestQueue == strings.TrimSpace(cfg.ArchiveExtractQueue) {
		return fmt.Errorf("CLOUD_INGEST_QUEUE must differ from ASYNQ_QUEUE, ARCHIVE_EXTRACT_QUEUE and CLOUD_DOWNLOAD_QUEUE")
	}
	return nil
}

// ValidateTelegramIngestor validates configuration required only by the Telegram ingestor.
func (c Config) ValidateTelegramIngestor() error {
	if c.TelegramAPIID <= 0 {
		return fmt.Errorf("TELEGRAM_API_ID is required")
	}
	if strings.TrimSpace(c.TelegramAPIHash) == "" {
		return fmt.Errorf("TELEGRAM_API_HASH is required")
	}
	if strings.TrimSpace(c.TelegramPhone) == "" {
		return fmt.Errorf("TELEGRAM_PHONE is required")
	}
	if strings.TrimSpace(c.TelegramSessionPath) == "" {
		return fmt.Errorf("TELEGRAM_SESSION_PATH is required")
	}
	if _, err := uuid.Parse(strings.TrimSpace(c.TelegramImportUserID)); err != nil {
		return fmt.Errorf("TELEGRAM_IMPORT_USER_ID must be a valid UUID: %w", err)
	}
	if strings.TrimSpace(c.TelegramControlAddr) == "" {
		return fmt.Errorf("TELEGRAM_CONTROL_ADDR is required")
	}
	if strings.TrimSpace(c.TelegramControlToken) == "" {
		return fmt.Errorf("TELEGRAM_CONTROL_TOKEN is required")
	}
	if c.TelegramDownloadConcurrency < 1 {
		return fmt.Errorf("TELEGRAM_DOWNLOAD_CONCURRENCY must be at least 1")
	}
	if c.TelegramMaxActiveTasks < c.TelegramDownloadConcurrency {
		return fmt.Errorf("TELEGRAM_MAX_ACTIVE_TASKS must be at least TELEGRAM_DOWNLOAD_CONCURRENCY")
	}
	return nil
}

func loadAVSiteURLs() map[string]string {
	urls := map[string]string{}
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if !ok || !strings.HasPrefix(key, "AV_SITE_URL_") {
			continue
		}
		site := normalizeAVSiteURLKey(strings.TrimPrefix(key, "AV_SITE_URL_"))
		value = strings.TrimSuffix(strings.TrimSpace(value), "/")
		if site == "" || value == "" {
			continue
		}
		urls[site] = value
	}
	if fallback := strings.TrimSuffix(strings.TrimSpace(firstNonEmptyEnv("AV_SITE_URL_JAVDB", "AV_SCRAPER_BASE_URL")), "/"); fallback != "" {
		urls["javdb"] = fallback
	}
	return urls
}

func normalizeAVSiteURLKey(key string) string {
	raw := strings.ToLower(strings.TrimSpace(key))
	compact := strings.ReplaceAll(raw, "-", "")
	compact = strings.ReplaceAll(compact, "_", "")
	switch compact {
	case "javdb":
		return "javdb"
	case "airavcc":
		return "airav_cc"
	case "mdtv", "mdtvcom":
		return "mdtv.com"
	case "javbus":
		return "javbus"
	case "javlibrary", "javlib":
		return "javlibrary"
	case "theporndb", "porndb", "tpdb":
		return "theporndb"
	default:
		return raw
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func firstNonEmptyEnv(keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

func getIntEnv(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return parsed
}

func getInt64Env(key string, fallback int64) int64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func getBoolEnv(key string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	switch v {
	case "1", "true", "yes", "y", "on":
		return true
	case "0", "false", "no", "n", "off":
		return false
	default:
		return fallback
	}
}
