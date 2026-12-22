package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/gigliofr/deck-drop/internal/adapters/httpapi"
	"github.com/gigliofr/deck-drop/internal/adapters/memory"
	"github.com/gigliofr/deck-drop/internal/adapters/mongodb"
	"github.com/gigliofr/deck-drop/internal/adapters/scryfall"
	"github.com/gigliofr/deck-drop/internal/adapters/telegram"
	"github.com/gigliofr/deck-drop/internal/application"
	"github.com/gigliofr/deck-drop/internal/config"
	"github.com/gigliofr/deck-drop/internal/domain"
	"github.com/gigliofr/deck-drop/internal/precondata"
	"github.com/gigliofr/gokit/analyticsx"
	"github.com/gigliofr/gokit/httpx"
	"github.com/gigliofr/gokit/logx"
	"github.com/gigliofr/gokit/mongox"
	"github.com/gigliofr/gokit/notifyx"
	"github.com/robfig/cron/v3"
)

const appName = "deck-drop"

func main() {
	cfg := config.Load()
	log := logx.Setup(appName)
	if err := run(cfg, log); err != nil {
		log.Error("avvio applicazione fallito", "err", err)
		os.Exit(1)
	}
}

func run(cfg config.Config, log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ops := notifyx.OpsFromEnv(appName)
	analytics := analyticsx.FromEnv(log)
	defer analytics.Close(context.Background())

	var st domain.Store
	if cfg.MongoURI != "" {
		client, err := mongox.Connect(ctx, cfg.MongoURI, mongox.WithAppName(appName))
		if err != nil {
			return fmt.Errorf("MongoDB: %w", err)
		}
		defer mongox.Disconnect(client, 5*time.Second)

		ms, err := mongodb.New(ctx, client, cfg.MongoDBName, cfg.PriceHistoryRetentionDays)
		if err != nil {
			return fmt.Errorf("indici MongoDB: %w", err)
		}
		st = ms
		ops.Watch(ctx, "MongoDB", time.Minute, ms.Ping)
		log.Info("connesso a MongoDB", "db", cfg.MongoDBName, "retention_days", cfg.PriceHistoryRetentionDays)
	} else {
		if !cfg.IsDev() {
			return errors.New("MONGODB_URI obbligatoria in produzione (APP_ENV != development)")
		}
		mem := memory.New()
		seedDevData(ctx, mem, log)
		st = mem
		log.Warn("archivio in memoria attivo (sviluppo): caricati dati demo MTG")
	}

	cardSvc := application.NewCardService(st)
	deckSvc := application.NewDeckService(st)
	precons, err := precondata.Catalog()
	if err != nil {
		return err
	}
	preconSvc := application.NewPreconService(st, precons)

	// Inizializziamo il Bot Telegram e il servizio Alert collegati reciprocamente.
	bot := telegram.NewBot(telegram.Config{
		Token:         cfg.TelegramBotToken,
		WebhookSecret: cfg.TelegramWebhookSecret,
		PublicURL:     cfg.PublicURL,
		Logger:        log,
	}, cardSvc, nil)

	alertSvc := application.NewAlertService(st, bot, cfg.PublicURL, log)
	// Riallineiamo il riferimento AlertService e PreconService nel bot.
	bot = telegram.NewBot(telegram.Config{
		Token:         cfg.TelegramBotToken,
		WebhookSecret: cfg.TelegramWebhookSecret,
		PublicURL:     cfg.PublicURL,
		Logger:        log,
	}, cardSvc, alertSvc)
	bot.SetPreconService(preconSvc)
	linkSvc := application.NewLinkService(st)
	bot.SetLinkService(linkSvc)
	if cfg.IsDev() && !bot.Enabled() {
		// Senza bot in locale non si potrebbero provare gli alert: il codice va nel log, solo in sviluppo.
		if code, err := linkSvc.Issue(ctx, "1000"); err == nil {
			log.Info("sviluppo senza bot: codice monouso per collegare la chat demo 1000", "code_dev", code)
		}
	}

	webhookOn := cfg.TelegramMode == "webhook" && cfg.TelegramWebhookSecret != ""
	if cfg.TelegramMode == "webhook" && !webhookOn {
		log.Error("webhook Telegram non attivato: TELEGRAM_WEBHOOK_SECRET è obbligatorio con TELEGRAM_MODE=webhook")
	}
	sessionSecret := cfg.SessionSecret
	if sessionSecret == "" {
		sessionSecret = cfg.TelegramBotToken
	}

	etlSvc := application.NewETLService(st, scryfall.NewBulkClient(cfg.ScryfallBulkURL), application.ETLOptions{
		MinHistoryEUR: cfg.PriceHistoryMinEUR,
		BatchSize:     cfg.ETLBatchSize,
		BatchPause:    time.Duration(cfg.ETLBatchPauseMs) * time.Millisecond,
		Logger:        log,
		Ops:           ops,
		OnComplete: func(etlCtx context.Context) error {
			_, _, err := alertSvc.EvaluateAll(etlCtx)
			// Prepara subito i precon con i prezzi nuovi, così la prima visita non aspetta.
			_, preconErr := preconSvc.ListEvaluated(etlCtx)
			return errors.Join(err, preconErr)
		},
	})

	// Scheduler cron in-process (default: 04:00 UTC ogni giorno).
	scheduler := cron.New(cron.WithLocation(time.UTC))
	if _, err := scheduler.AddFunc(cfg.ETLCron, func() {
		jobCtx, cancel := context.WithTimeout(ctx, 25*time.Minute)
		defer cancel()
		_, _ = etlSvc.Run(jobCtx)
	}); err != nil {
		return fmt.Errorf("configurazione ETL_CRON %q non valida: %w", cfg.ETLCron, err)
	}
	// Riepilogo d'uso il lunedì alle 08:00 UTC, sul canale Telegram operativo e nei log.
	usageSvc := application.NewUsageService(st)
	if _, err := scheduler.AddFunc("0 8 * * 1", func() {
		jobCtx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		report, err := usageSvc.Report(jobCtx)
		if err != nil {
			log.Warn("riepilogo d'uso non riuscito", "err", err)
			return
		}
		log.Info("riepilogo d'uso settimanale", "report", report)
		ops.Info("usage-weekly", "Riepilogo settimanale", report)
	}); err != nil {
		return err
	}
	scheduler.Start()
	go func() {
		warmCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		if list, err := preconSvc.ListEvaluated(warmCtx); err != nil {
			log.Warn("precon non valutati all'avvio, si riprova alla prima richiesta", "err", err)
		} else {
			log.Info("precon valutati", "published", len(list), "catalog", len(precons))
		}
	}()
	defer scheduler.Stop()

	if cfg.ETLRunOnStartup {
		go func() {
			jobCtx, cancel := context.WithTimeout(ctx, 25*time.Minute)
			defer cancel()
			_, _ = etlSvc.Run(jobCtx)
		}()
	}

	if cfg.TelegramMode == "polling" {
		bot.StartPolling(ctx)
	}

	httpSrv := httpapi.NewServer(httpapi.ServerOptions{
		Store:                 st,
		CardSvc:               cardSvc,
		DeckSvc:               deckSvc,
		PreconSvc:             preconSvc,
		AlertSvc:              alertSvc,
		Bot:                   bot,
		TelegramBotUsername:   cfg.TelegramBotUsername,
		TelegramWebhook:       webhookOn,
		SessionSecret:         sessionSecret,
		SecureCookies:         !cfg.IsDev(),
		PublicURL:             cfg.PublicURL,
		DonationURL:           cfg.DonationURL,
		RetentionDays:         cfg.PriceHistoryRetentionDays,
		PrivacyControllerName: cfg.PrivacyControllerName,
		PrivacyContactEmail:   cfg.PrivacyContactEmail,
		ContentHubURL:         cfg.ContentHubURL,
		ContentHubSpace:       cfg.ContentHubSpace,
		ContentHubKey:         cfg.ContentHubKey,
		WebDistDir:            cfg.WebDistDir,
		CORSOrigins:           cfg.CORSOrigins,
		TrustProxy:            cfg.TrustProxy,
		Logger:                log,
		Analytics:             analytics,
		PanicHook:             ops.PanicHook(),
	})

	addr := ":" + cfg.Port
	srv := httpx.NewServer(addr, httpSrv.Router())
	log.Info("DeckDrop in ascolto", "addr", addr, "env", cfg.AppEnv, "etl_cron_utc", cfg.ETLCron)
	ops.Started(cfg.AppVersion)

	err = httpx.Run(ctx, srv, 15*time.Second)
	ops.Stopping("SIGTERM")
	return err
}
