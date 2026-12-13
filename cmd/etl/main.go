// Comando CLI manuale per eseguire e testare la pipeline Scryfall Bulk Data ETL.
// Uso:
//
//	go run ./cmd/etl                         # Scarica default-cards da Scryfall e popola MongoDB
//	go run ./cmd/etl -file sample_cards.json # Esegue l'ETL da file JSON locale
package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/gigliofr/deck-drop/internal/adapters/memory"
	"github.com/gigliofr/deck-drop/internal/adapters/mongodb"
	"github.com/gigliofr/deck-drop/internal/adapters/scryfall"
	"github.com/gigliofr/deck-drop/internal/application"
	"github.com/gigliofr/deck-drop/internal/config"
	"github.com/gigliofr/deck-drop/internal/domain"
	"github.com/gigliofr/gokit/logx"
	"github.com/gigliofr/gokit/mongox"
	"github.com/gigliofr/gokit/notifyx"
)

func main() {
	filePath := flag.String("file", "", "Percorso opzionale a un file JSON Bulk Scryfall locale")
	flag.Parse()

	cfg := config.Load()
	log := logx.Setup("deck-drop-etl")
	ops := notifyx.OpsFromEnv("deck-drop")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var st domain.Store
	if cfg.MongoURI != "" {
		client, err := mongox.Connect(ctx, cfg.MongoURI, mongox.WithAppName("deck-drop-etl"), mongox.WithTimeout(15*time.Second))
		if err != nil {
			log.Error("connessione MongoDB fallita", "err", err)
			os.Exit(1)
		}
		defer mongox.Disconnect(client, 5*time.Second)

		ms, err := mongodb.New(ctx, client, cfg.MongoDBName, cfg.PriceHistoryRetentionDays)
		if err != nil {
			log.Error("inizializzazione store MongoDB fallita", "err", err)
			os.Exit(1)
		}
		st = ms
	} else {
		log.Warn("MONGODB_URI assente: esecuzione di prova su store in-memory")
		st = memory.New()
	}

	etl := application.NewETLService(st, scryfall.NewBulkClient(cfg.ScryfallBulkURL), application.ETLOptions{
		MinHistoryEUR: cfg.PriceHistoryMinEUR,
		BatchSize:     cfg.ETLBatchSize,
		BatchPause:    time.Duration(cfg.ETLBatchPauseMs) * time.Millisecond,
		Logger:        log,
		Ops:           ops,
	})

	var (
		status domain.ETLStatus
		err    error
	)
	if *filePath != "" {
		f, openErr := os.Open(*filePath)
		if openErr != nil {
			log.Error("apertura file locale fallita", "path", *filePath, "err", openErr)
			os.Exit(1)
		}
		defer f.Close()
		status, err = etl.RunFromReader(ctx, f, "local-file")
	} else {
		status, err = etl.Run(ctx)
	}

	if err != nil {
		log.Error("ETL terminato con errore", "err", err)
		os.Exit(1)
	}

	log.Info("ETL completato",
		"cards_processed", status.CardsProcessed,
		"cards_stored", status.CardsStored,
		"snapshots_written", status.SnapshotsWritten,
		"duration_ms", status.DurationMs,
	)
}
