package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("POSTGRES_DSN", "postgres://user:pass@127.0.0.1:5432/app?sslmode=disable")
	t.Setenv("JWT_SECRET", "secret")
	t.Setenv("PASSWORD_VAULT_KEY", "password-vault-test-key")
	// Keep the optional cloud-download feature off unless a test enables it,
	// so a developer's shell environment cannot inject validation failures.
	t.Setenv("CLOUD_DOWNLOAD_ENABLED", "false")
	t.Setenv("CLOUD_DOWNLOAD_QUEUE", "cloud")
}

func TestLoadIncludesAVSiteOverridesAndTokens(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("AV_SCRAPER_BASE_URL", "https://javdb.example")
	t.Setenv("AV_SITE_URL_JAVBUS", "https://javbus.example")
	t.Setenv("AV_SITE_URL_JAVLIBRARY", "https://javlibrary.example")
	t.Setenv("AV_SITE_URL_THEPORNDB", "https://tpdb.example")
	t.Setenv("AV_SCRAPER_JAVDB_COOKIE", "cookie-javdb")
	t.Setenv("AV_SCRAPER_JAVBUS_COOKIE", "cookie-javbus")
	t.Setenv("AV_SCRAPER_THEPORNDB_API_TOKEN", "token-123")
	t.Setenv("AV_SCRAPER_THEPORNDB_NO_HASH", "true")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.AVScraperBaseURL != "https://javdb.example" {
		t.Fatalf("unexpected AVScraperBaseURL: %s", cfg.AVScraperBaseURL)
	}
	if got := cfg.AVSiteURLs["javdb"]; got != "https://javdb.example" {
		t.Fatalf("unexpected AVSiteURLs[javdb]: %s", got)
	}
	if got := cfg.AVSiteURLs["javbus"]; got != "https://javbus.example" {
		t.Fatalf("unexpected AVSiteURLs[javbus]: %s", got)
	}
	if got := cfg.AVSiteURLs["javlibrary"]; got != "https://javlibrary.example" {
		t.Fatalf("unexpected AVSiteURLs[javlibrary]: %s", got)
	}
	if got := cfg.AVSiteURLs["theporndb"]; got != "https://tpdb.example" {
		t.Fatalf("unexpected AVSiteURLs[theporndb]: %s", got)
	}
	if cfg.AVSiteURLJavBus != "https://javbus.example" {
		t.Fatalf("unexpected AVSiteURLJavBus: %s", cfg.AVSiteURLJavBus)
	}
	if cfg.AVSiteURLJavLibrary != "https://javlibrary.example" {
		t.Fatalf("unexpected AVSiteURLJavLibrary: %s", cfg.AVSiteURLJavLibrary)
	}
	if cfg.AVSiteURLThePornDB != "https://tpdb.example" {
		t.Fatalf("unexpected AVSiteURLThePornDB: %s", cfg.AVSiteURLThePornDB)
	}
	if cfg.AVScraperJavDBCookie != "cookie-javdb" {
		t.Fatalf("unexpected AVScraperJavDBCookie: %s", cfg.AVScraperJavDBCookie)
	}
	if cfg.AVScraperJavBusCookie != "cookie-javbus" {
		t.Fatalf("unexpected AVScraperJavBusCookie: %s", cfg.AVScraperJavBusCookie)
	}
	if cfg.AVScraperThePornDBAPIToken != "token-123" {
		t.Fatalf("unexpected AVScraperThePornDBAPIToken: %s", cfg.AVScraperThePornDBAPIToken)
	}
	if !cfg.AVScraperThePornDBNoHash {
		t.Fatalf("expected AVScraperThePornDBNoHash true")
	}
}

func TestLoadBuildsAVSiteURLsFromPrefixedEnvVars(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("AV_SITE_URL_JAVDB", "https://javdb.example")
	t.Setenv("AV_SITE_URL_JAVBUS", "https://javbus.example")
	t.Setenv("AV_SITE_URL_Foo_Bar", "https://custom.example")
	t.Setenv("AV_SITE_URL_AIRAV_CC", "https://airav.example")
	t.Setenv("AV_SITE_URL_MDTV", "https://mdtv.example")
	t.Setenv("AV_SCRAPER_BASE_URL", "https://base.example")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if got := cfg.AVSiteURLs["javdb"]; got != "https://javdb.example" {
		t.Fatalf("unexpected AVSiteURLs[javdb]: %s", got)
	}
	if got := cfg.AVSiteURLs["javbus"]; got != "https://javbus.example" {
		t.Fatalf("unexpected AVSiteURLs[javbus]: %s", got)
	}
	if got := cfg.AVSiteURLs["foo_bar"]; got != "https://custom.example" {
		t.Fatalf("unexpected AVSiteURLs[foo_bar]: %s", got)
	}
	if got := cfg.AVSiteURLs["airav_cc"]; got != "https://airav.example" {
		t.Fatalf("unexpected AVSiteURLs[airav_cc]: %s", got)
	}
	if got := cfg.AVSiteURLs["mdtv.com"]; got != "https://mdtv.example" {
		t.Fatalf("unexpected AVSiteURLs[mdtv.com]: %s", got)
	}
	if len(cfg.AVSiteURLs) != 5 {
		t.Fatalf("unexpected AVSiteURLs length: %d", len(cfg.AVSiteURLs))
	}
	if cfg.AVSiteURLJavDB != "https://javdb.example" {
		t.Fatalf("expected explicit JAVDB site url to win, got=%s", cfg.AVSiteURLJavDB)
	}
}

func TestLoadFallsBackToBaseURLForJavDBSiteURL(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("AV_SCRAPER_BASE_URL", "https://javdb-fallback.example")
	_ = os.Unsetenv("AV_SITE_URL_JAVDB")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.AVSiteURLJavDB != "https://javdb-fallback.example" {
		t.Fatalf("expected AVSiteURLJavDB fallback to base url, got=%s", cfg.AVSiteURLJavDB)
	}
	if got := cfg.AVSiteURLs["javdb"]; got != "https://javdb-fallback.example" {
		t.Fatalf("expected AVSiteURLs[javdb] fallback to base url, got=%s", got)
	}
}

func TestTranslationDefaultTimeouts(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("TRANSLATION_TIMEOUT_SECONDS", "")
	t.Setenv("TRANSLATION_LONG_TIMEOUT_SECONDS", "")
	cfg, err := Load()
	if err != nil || cfg.TranslationTimeout != 15*time.Second || cfg.TranslationLongTimeout != 120*time.Second {
		t.Fatalf("翻译超时配置不正确，常规 %v，长文本 %v，错误 %v", cfg.TranslationTimeout, cfg.TranslationLongTimeout, err)
	}
}

func TestLoadIncludesTranslationConfig(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("TRANSLATION_API_URL", "http://127.0.0.1:9000/v1")
	t.Setenv("TRANSLATION_API_KEY", "token-456")
	t.Setenv("TRANSLATION_MODEL", "HY-MT1.5-1.8B")
	t.Setenv("TRANSLATION_TIMEOUT_SECONDS", "23")
	t.Setenv("TRANSLATION_LONG_TIMEOUT_SECONDS", "41")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.TranslationAPIURL != "http://127.0.0.1:9000/v1" {
		t.Fatalf("unexpected TranslationAPIURL: %s", cfg.TranslationAPIURL)
	}
	if cfg.TranslationAPIKey != "token-456" {
		t.Fatalf("unexpected TranslationAPIKey: %s", cfg.TranslationAPIKey)
	}
	if cfg.TranslationModel != "HY-MT1.5-1.8B" {
		t.Fatalf("unexpected TranslationModel: %s", cfg.TranslationModel)
	}
	if cfg.TranslationLongTimeout != 41*time.Second {
		t.Fatalf("unexpected long timeout: %v", cfg.TranslationLongTimeout)
	}
	if cfg.TranslationTimeout != 23*time.Second {
		t.Fatalf("unexpected TranslationTimeout: %s", cfg.TranslationTimeout)
	}
}

func TestLoadIncludesImageGenerationConfig(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("IMAGE_GENERATION_API_URL", "https://image-api.example/v1/")
	t.Setenv("IMAGE_GENERATION_API_KEY", "image-token")
	t.Setenv("IMAGE_GENERATION_MODEL", "gpt-image-test")
	t.Setenv("IMAGE_GENERATION_TIMEOUT_SECONDS", "181")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.ImageGenerationAPIURL != "https://image-api.example/v1" {
		t.Fatalf("unexpected ImageGenerationAPIURL: %s", cfg.ImageGenerationAPIURL)
	}
	if cfg.ImageGenerationAPIKey != "image-token" {
		t.Fatalf("unexpected ImageGenerationAPIKey: %s", cfg.ImageGenerationAPIKey)
	}
	if cfg.ImageGenerationModel != "gpt-image-test" {
		t.Fatalf("unexpected ImageGenerationModel: %s", cfg.ImageGenerationModel)
	}
	if cfg.ImageGenerationTimeout != 181*time.Second {
		t.Fatalf("unexpected ImageGenerationTimeout: %s", cfg.ImageGenerationTimeout)
	}
}

func TestLoadDefaultsImageGenerationModel(t *testing.T) {
	setRequiredEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.ImageGenerationModel != "gpt-image-2" {
		t.Fatalf("unexpected default ImageGenerationModel: %s", cfg.ImageGenerationModel)
	}
}

func TestLoadIncludesHermesAPIToken(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("HERMES_API_TOKEN", "hermes-machine-token")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.HermesAPIToken != "hermes-machine-token" {
		t.Fatalf("unexpected HermesAPIToken: %q", cfg.HermesAPIToken)
	}
}

func TestLoadIncludesTelegramConfig(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("TELEGRAM_API_ID", "12345")
	t.Setenv("TELEGRAM_API_HASH", "api-hash")
	t.Setenv("TELEGRAM_PHONE", "+8613800000000")
	t.Setenv("TELEGRAM_SESSION_PATH", "/data/telegram-session/account.session")
	t.Setenv("TELEGRAM_IMPORT_USER_ID", "11111111-1111-1111-1111-111111111111")
	t.Setenv("TELEGRAM_REALTIME_QUEUE", "tg-realtime-test")
	t.Setenv("TELEGRAM_BACKFILL_QUEUE", "tg-backfill-test")
	t.Setenv("TELEGRAM_CONTROL_QUEUE", "tg-control-test")
	t.Setenv("TELEGRAM_CONTROL_ADDR", ":19091")
	t.Setenv("TELEGRAM_CONTROL_URL", "http://telegram-ingestor:19091")
	t.Setenv("TELEGRAM_CONTROL_TOKEN", "telegram-control-test-token")
	t.Setenv("TELEGRAM_DOWNLOAD_CONCURRENCY", "2")
	t.Setenv("TELEGRAM_MAX_ACTIVE_TASKS", "3")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.TelegramAPIID != 12345 || cfg.TelegramAPIHash != "api-hash" || cfg.TelegramPhone != "+8613800000000" {
		t.Fatalf("unexpected Telegram credentials: %+v", cfg)
	}
	if cfg.TelegramSessionPath != "/data/telegram-session/account.session" || cfg.TelegramImportUserID != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("unexpected Telegram session/import user config: %+v", cfg)
	}
	if cfg.TelegramRealtimeQueue != "tg-realtime-test" || cfg.TelegramBackfillQueue != "tg-backfill-test" || cfg.TelegramControlQueue != "tg-control-test" {
		t.Fatalf("unexpected Telegram queues: %+v", cfg)
	}
	if cfg.TelegramControlAddr != ":19091" || cfg.TelegramControlURL != "http://telegram-ingestor:19091" || cfg.TelegramControlToken != "telegram-control-test-token" {
		t.Fatalf("unexpected Telegram control config: %+v", cfg)
	}
	if cfg.TelegramDownloadConcurrency != 2 || cfg.TelegramMaxActiveTasks != 3 {
		t.Fatalf("unexpected Telegram limits: concurrency=%d active=%d", cfg.TelegramDownloadConcurrency, cfg.TelegramMaxActiveTasks)
	}
}

func TestLoadDefaultsTelegramQueuesAndLimits(t *testing.T) {
	setRequiredEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.TelegramRealtimeQueue != "telegram-realtime" || cfg.TelegramBackfillQueue != "telegram-backfill" || cfg.TelegramControlQueue != "telegram-control" {
		t.Fatalf("unexpected default Telegram queues: %+v", cfg)
	}
	if cfg.TelegramDownloadConcurrency != 1 || cfg.TelegramMaxActiveTasks <= 0 {
		t.Fatalf("unexpected default Telegram limits: concurrency=%d active=%d", cfg.TelegramDownloadConcurrency, cfg.TelegramMaxActiveTasks)
	}
	if cfg.TelegramControlAddr != ":8091" || cfg.TelegramControlURL != "http://telegram-ingestor:8091" {
		t.Fatalf("unexpected default Telegram control endpoints: addr=%q url=%q", cfg.TelegramControlAddr, cfg.TelegramControlURL)
	}
}

func TestValidateTelegramIngestorRequiresCredentials(t *testing.T) {
	t.Parallel()

	valid := Config{
		TelegramAPIID:               12345,
		TelegramAPIHash:             "api-hash",
		TelegramPhone:               "+8613800000000",
		TelegramSessionPath:         "/data/telegram-session/account.session",
		TelegramImportUserID:        "11111111-1111-1111-1111-111111111111",
		TelegramControlAddr:         ":8091",
		TelegramControlToken:        "telegram-control-test-token",
		TelegramDownloadConcurrency: 1,
		TelegramMaxActiveTasks:      1,
	}
	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{name: "api id", mutate: func(cfg *Config) { cfg.TelegramAPIID = 0 }, want: "TELEGRAM_API_ID"},
		{name: "api hash", mutate: func(cfg *Config) { cfg.TelegramAPIHash = " " }, want: "TELEGRAM_API_HASH"},
		{name: "phone", mutate: func(cfg *Config) { cfg.TelegramPhone = "" }, want: "TELEGRAM_PHONE"},
		{name: "session path", mutate: func(cfg *Config) { cfg.TelegramSessionPath = "" }, want: "TELEGRAM_SESSION_PATH"},
		{name: "import user", mutate: func(cfg *Config) { cfg.TelegramImportUserID = "not-a-uuid" }, want: "TELEGRAM_IMPORT_USER_ID"},
		{name: "control address", mutate: func(cfg *Config) { cfg.TelegramControlAddr = " " }, want: "TELEGRAM_CONTROL_ADDR"},
		{name: "control token", mutate: func(cfg *Config) { cfg.TelegramControlToken = " " }, want: "TELEGRAM_CONTROL_TOKEN"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid
			tt.mutate(&cfg)
			err := cfg.ValidateTelegramIngestor()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ValidateTelegramIngestor() error=%v, want field %s", err, tt.want)
			}
		})
	}
}

func TestLoadRequiresPasswordVaultKey(t *testing.T) {
	t.Setenv("POSTGRES_DSN", "postgres://user:pass@127.0.0.1:5432/app?sslmode=disable")
	t.Setenv("JWT_SECRET", "secret")
	t.Setenv("PASSWORD_VAULT_KEY", "")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected Load to require PASSWORD_VAULT_KEY")
	}
	if err.Error() != "PASSWORD_VAULT_KEY is required" {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestArchiveQueueIsolation(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("ASYNQ_QUEUE", "transcode")
	for _, name := range []string{"transcode", "bad queue"} {
		t.Setenv("ARCHIVE_EXTRACT_QUEUE", name)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "ARCHIVE_EXTRACT_QUEUE") {
			t.Fatalf("归档队列 %q 未正确校验 %v", name, err)
		}
	}
	t.Setenv("ARCHIVE_EXTRACT_QUEUE", "archive-large")
	cfg, err := Load()
	if err != nil || cfg.ArchiveExtractQueue != "archive-large" {
		t.Fatalf("自定义归档队列不可用 %v", err)
	}
}
