package application

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/gigliofr/deck-drop/internal/adapters/scryfall"
	"github.com/gigliofr/deck-drop/internal/domain"
	"github.com/gigliofr/gokit/notifyx"
)

// ErrETLAlreadyRunning segnala che un job ETL è già in esecuzione.
var ErrETLAlreadyRunning = errors.New("job ETL già in esecuzione")

// ETLOptions configura la pipeline giornaliera Scryfall Bulk Data.
type ETLOptions struct {
	MinHistoryEUR float64
	BatchSize     int
	// BatchPause è l'attesa tra un batch di scritture e il successivo: tiene basso il carico su Atlas
	// (M0 è condiviso con le altre app) a costo di allungare un po' il job. 0 = nessuna pausa.
	BatchPause time.Duration
	// Sleep permette di sostituire l'attesa nei test; di default rispetta la cancellazione del context.
	Sleep      func(ctx context.Context, d time.Duration) error
	Logger     *slog.Logger
	Ops        *notifyx.Ops
	OnComplete func(ctx context.Context) error
	Now        func() time.Time
}

// ETLService orchestra lo scaricamento in streaming di Scryfall Bulk Data,
// il salvataggio in cards + price_history, il ricalcolo delle statistiche e il trigger degli alert.
type ETLService struct {
	store   domain.Store
	client  *scryfall.BulkClient
	opts    ETLOptions
	running atomic.Bool
}

// NewETLService crea un nuovo ETLService.
func NewETLService(store domain.Store, client *scryfall.BulkClient, opts ETLOptions) *ETLService {
	if opts.MinHistoryEUR <= 0 {
		opts.MinHistoryEUR = 0.50
	}
	if opts.BatchSize <= 0 {
		opts.BatchSize = 1000
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.BatchPause < 0 {
		opts.BatchPause = 0
	}
	if opts.Sleep == nil {
		opts.Sleep = sleepCtx
	}
	return &ETLService{
		store:  store,
		client: client,
		opts:   opts,
	}
}

// SetOnComplete registra l'hook invocato al termine di ogni ETL riuscito (es. Alert Evaluation Engine).
func (s *ETLService) SetOnComplete(fn func(ctx context.Context) error) {
	s.opts.OnComplete = fn
}

// Run scarica l'ultimo default-cards da Scryfall e avvia l'ingestione completa.
func (s *ETLService) Run(ctx context.Context) (domain.ETLStatus, error) {
	if s.client == nil {
		return domain.ETLStatus{}, errors.New("etl: client Scryfall non configurato")
	}
	meta, err := s.client.FetchMetadata(ctx)
	if err != nil {
		s.reportFailure("metadati Scryfall", err)
		return domain.ETLStatus{}, err
	}
	dlURI := meta.EffectiveURI()
	s.opts.Logger.Info("etl: metadati Scryfall scaricati",
		"download_uri", dlURI,
		"updated_at", meta.UpdatedAt,
		"size_mb", meta.EffectiveSize()/(1<<20),
	)

	rc, err := s.client.OpenBulkStream(ctx, dlURI)
	if err != nil {
		s.reportFailure("apertura stream Scryfall", err)
		return domain.ETLStatus{}, err
	}
	defer rc.Close()

	return s.RunFromReader(ctx, rc, meta.UpdatedAt)
}

// RunFromReader esegue l'intero workflow ETL leggendo l'array JSON da qualsiasi io.Reader
// (usato sia dallo stream HTTP Scryfall sia da file locali per CLI/test).
func (s *ETLService) RunFromReader(ctx context.Context, r io.Reader, sourceUpdatedAt string) (domain.ETLStatus, error) {
	if !s.running.CompareAndSwap(false, true) {
		return domain.ETLStatus{}, ErrETLAlreadyRunning
	}
	defer s.running.Store(false)

	start := s.opts.Now().UTC()
	prevStatus, _ := s.store.SystemState().GetETLStatus(ctx)

	runningStatus := domain.ETLStatus{
		Running:         true,
		LastRunAt:       &start,
		LastSuccessAt:   prevStatus.LastSuccessAt,
		SourceUpdatedAt: sourceUpdatedAt,
	}
	_ = s.store.SystemState().SaveETLStatus(ctx, runningStatus)

	todayStr := start.Format("2006-01-02")
	since7d := start.AddDate(0, 0, -7).Format("2006-01-02")
	since30d := start.AddDate(0, 0, -30).Format("2006-01-02")
	since90d := start.AddDate(0, 0, -90).Format("2006-01-02")

	cardBatch := make([]domain.Card, 0, s.opts.BatchSize)
	histBatch := make([]domain.PricePoint, 0, s.opts.BatchSize)
	currentPrices := make(map[string]domain.ReferencePrice, 65000)
	cheapest := domain.NewCheapestTracker()
	snapshotsWritten := 0

	flushBatches := func() error {
		if len(cardBatch) > 0 {
			if err := s.store.Cards().UpsertBatch(ctx, cardBatch); err != nil {
				return fmt.Errorf("upsert cards batch: %w", err)
			}
			cardBatch = cardBatch[:0]
		}
		if len(histBatch) > 0 {
			if err := s.store.PriceHistory().UpsertDailyBatch(ctx, histBatch); err != nil {
				return fmt.Errorf("upsert price_history batch: %w", err)
			}
			snapshotsWritten += len(histBatch)
			histBatch = histBatch[:0]
		}
		return s.pause(ctx)
	}

	processed, stored, err := scryfall.StreamCards(ctx, r, start, func(card domain.Card) error {
		currentPrices[card.ID] = card.ReferencePrice()
		cheapest.Add(card)
		cardBatch = append(cardBatch, card)

		// Salva snapshot storico solo per carte con prezzo >= soglia (default €0.50) per tutelare i 512 MB di Atlas M0.
		if card.CurrentPrices.EUR >= s.opts.MinHistoryEUR || (card.CurrentPrices.EUR == 0 && card.CurrentPrices.EURFoil >= s.opts.MinHistoryEUR) {
			histBatch = append(histBatch, domain.PricePoint{
				ScryfallID: card.ID,
				OracleID:   card.OracleID,
				Date:       todayStr,
				EUR:        card.CurrentPrices.EUR,
				EURFoil:    card.CurrentPrices.EURFoil,
				RecordedAt: start,
			})
		}

		if len(cardBatch) >= s.opts.BatchSize || len(histBatch) >= s.opts.BatchSize {
			return flushBatches()
		}
		return nil
	})
	if err == nil {
		err = flushBatches()
	}

	if err == nil {
		s.opts.Logger.Info("etl: ricalcolo statistiche 7d/30d/90d", "cards", len(currentPrices))
		var statsMap map[string]domain.CardStats
		statsMap, err = s.store.PriceHistory().ComputeStats(ctx, currentPrices, since90d, since30d, since7d)
		if err == nil {
			cheapest.Mark(statsMap)
			err = s.updateStatsThrottled(ctx, statsMap)
		}
	}

	finishedAt := s.opts.Now().UTC()
	durationMs := finishedAt.Sub(start).Milliseconds()

	if err != nil {
		failStatus := domain.ETLStatus{
			Running:          false,
			LastRunAt:        &start,
			LastSuccessAt:    prevStatus.LastSuccessAt,
			CardsProcessed:   processed,
			CardsStored:      stored,
			SnapshotsWritten: snapshotsWritten,
			DurationMs:       durationMs,
			LastError:        err.Error(),
			SourceUpdatedAt:  sourceUpdatedAt,
		}
		_ = s.store.SystemState().SaveETLStatus(context.Background(), failStatus)
		s.reportFailure("pipeline ETL", err)
		return failStatus, err
	}

	finalStatus := domain.ETLStatus{
		Running:          false,
		LastRunAt:        &start,
		LastSuccessAt:    &finishedAt,
		CardsProcessed:   processed,
		CardsStored:      stored,
		SnapshotsWritten: snapshotsWritten,
		DurationMs:       durationMs,
		SourceUpdatedAt:  sourceUpdatedAt,
	}
	_ = s.store.SystemState().SaveETLStatus(ctx, finalStatus)

	s.opts.Logger.Info("etl: completato con successo",
		"processed", processed,
		"stored", stored,
		"snapshots", snapshotsWritten,
		"duration_ms", durationMs,
	)

	if s.opts.OnComplete != nil {
		if hookErr := s.opts.OnComplete(ctx); hookErr != nil {
			s.opts.Logger.Error("etl: errore valutazione alert post-ETL", "err", hookErr)
			if s.opts.Ops != nil {
				s.opts.Ops.Error("etl_alerts", "errore valutazione alert post-ETL", hookErr)
			}
		}
	}

	return finalStatus, nil
}

// updateStatsThrottled scrive le statistiche a blocchi di BatchSize con una pausa tra un blocco e l'altro.
func (s *ETLService) updateStatsThrottled(ctx context.Context, stats map[string]domain.CardStats) error {
	chunk := make(map[string]domain.CardStats, s.opts.BatchSize)
	for id, st := range stats {
		chunk[id] = st
		if len(chunk) >= s.opts.BatchSize {
			if err := s.store.Cards().UpdateStatsBatch(ctx, chunk); err != nil {
				return err
			}
			clear(chunk)
			if err := s.pause(ctx); err != nil {
				return err
			}
		}
	}
	return s.store.Cards().UpdateStatsBatch(ctx, chunk)
}

func (s *ETLService) pause(ctx context.Context) error {
	if s.opts.BatchPause <= 0 {
		return nil
	}
	return s.opts.Sleep(ctx, s.opts.BatchPause)
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (s *ETLService) reportFailure(stage string, err error) {
	s.opts.Logger.Error("etl: esecuzione fallita", "stage", stage, "err", err)
	if s.opts.Ops != nil {
		s.opts.Ops.Error("scryfall_etl", "ETL Scryfall fallito ("+stage+")", err)
	}
}
