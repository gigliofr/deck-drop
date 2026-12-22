package config

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/gigliofr/gokit/envx"
)

// Config racchiude la configurazione runtime di DeckDrop letta tramite gokit/envx.
type Config struct {
	AppEnv      string
	Port        string
	PublicURL   string
	TrustProxy  bool
	CORSOrigins []string
	WebDistDir  string
	AppVersion  string

	MongoURI                  string
	MongoDBName               string
	PriceHistoryRetentionDays int
	PriceHistoryMinEUR        float64

	ScryfallBulkURL string
	ETLCron         string
	ETLRunOnStartup bool
	// ETLBatchSize e ETLBatchPauseMs diluiscono le scritture dell'ETL su Atlas M0,
	// che altrimenti satura il cluster e fa fallire i ping di /healthz (anche di altre app).
	ETLBatchSize    int
	ETLBatchPauseMs int

	TelegramBotToken      string
	TelegramBotUsername   string
	TelegramMode          string // "polling" (default) | "webhook" | "disabled"
	TelegramWebhookSecret string
	// SessionSecret firma i cookie di sessione; se vuoto la chiave deriva da TelegramBotToken.
	SessionSecret string

	// DonationURL è la pagina per le donazioni; vuoto = nessun link nel sito.
	DonationURL string

	PrivacyControllerName string
	PrivacyContactEmail   string
	ContentHubURL         string
	ContentHubSpace       string
	ContentHubKey         string
}

// IsDev indica se l'applicazione gira in modalità sviluppo locale.
func (c Config) IsDev() bool {
	return strings.EqualFold(c.AppEnv, "development") || strings.EqualFold(c.AppEnv, "dev")
}

// Load carica .env (se presente) e popola Config con valori predefiniti sicuri.
func Load() Config {
	_ = envx.LoadDotEnv(".env")

	appEnv := envx.First("APP_ENV", "ENVIRONMENT")
	if appEnv == "" {
		appEnv = "production"
	}
	dev := strings.EqualFold(appEnv, "development") || strings.EqualFold(appEnv, "dev")

	retentionDays := envx.Int("PRICE_HISTORY_RETENTION_DAYS", 90)
	if retentionDays < 7 {
		retentionDays = 90
	}

	minEUR := 0.50
	if raw := envx.String("PRICE_HISTORY_MIN_EUR", ""); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed >= 0 {
			minEUR = parsed
		}
	}

	return Config{
		AppEnv:                    appEnv,
		Port:                      envx.String("PORT", "8080"),
		PublicURL:                 strings.TrimRight(envx.String("APP_PUBLIC_URL", "http://localhost:8080"), "/"),
		TrustProxy:                envx.Bool("TRUST_PROXY", !dev),
		CORSOrigins:               envx.List("CORS_ALLOWED_ORIGINS", []string{"*"}),
		WebDistDir:                envx.String("WEB_DIST_DIR", "./web/dist"),
		AppVersion:                envx.String("APP_VERSION", "0.1.0"),
		MongoURI:                  envx.First("MONGODB_URI", "MONGO_URL"),
		MongoDBName:               envx.String("MONGODB_DB_NAME", "deckdrop"),
		PriceHistoryRetentionDays: retentionDays,
		PriceHistoryMinEUR:        minEUR,
		ScryfallBulkURL:           envx.String("SCRYFALL_BULK_URL", "https://api.scryfall.com/bulk-data/default-cards"),
		ETLCron:                   envx.String("ETL_CRON", "0 4 * * *"),
		ETLRunOnStartup:           envx.Bool("ETL_RUN_ON_STARTUP", false),
		ETLBatchSize:              envx.Int("ETL_BATCH_SIZE", 500),
		ETLBatchPauseMs:           envx.Int("ETL_BATCH_PAUSE_MS", 250),
		TelegramBotToken:          envx.String("TELEGRAM_BOT_TOKEN", ""),
		TelegramBotUsername:       strings.TrimPrefix(envx.String("TELEGRAM_BOT_USERNAME", ""), "@"),
		TelegramMode:              strings.ToLower(envx.String("TELEGRAM_MODE", "polling")),
		TelegramWebhookSecret:     envx.String("TELEGRAM_WEBHOOK_SECRET", ""),
		SessionSecret:             envx.String("SESSION_SECRET", ""),
		DonationURL:               httpsURL(envx.String("DONATION_URL", "")),
		PrivacyControllerName:     envx.String("PRIVACY_CONTROLLER_NAME", "Francesco Giglio"),
		PrivacyContactEmail:       envx.First("PRIVACY_CONTACT_EMAIL", "PRIVACY_CONTACT", "SUPPORT_EMAIL"),
		ContentHubURL:             envx.String("CONTENT_HUB_URL", ""),
		ContentHubSpace:           envx.String("CONTENT_HUB_SPACE", "deck-drop"),
		ContentHubKey:             envx.String("CONTENT_HUB_KEY", ""),
	}
}

// httpsURL scarta gli indirizzi che non sono https, perché finiscono in un link del sito.
func httpsURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if u, err := url.Parse(raw); err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return raw
}
