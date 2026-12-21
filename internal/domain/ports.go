package domain

import (
	"context"
	"time"

	"github.com/gigliofr/gokit/authx/onetime"
)

// CardRepository definisce le operazioni di persistenza e ricerca sulle carte MTG.
type CardRepository interface {
	UpsertBatch(ctx context.Context, cards []Card) error
	UpdateStatsBatch(ctx context.Context, stats map[string]CardStats) error
	GetByScryfallID(ctx context.Context, scryfallID string) (*Card, error)
	GetByScryfallIDs(ctx context.Context, scryfallIDs []string) ([]Card, error)
	GetByOracleID(ctx context.Context, oracleID string) ([]Card, error)
	GetByOracleIDs(ctx context.Context, oracleIDs []string) ([]Card, error)
	FindByNames(ctx context.Context, lowerNames []string) ([]Card, error)
	// FindPricesByNames è come FindByNames ma legge solo identità, prezzi e immagine: serve per leggere migliaia di carte.
	FindPricesByNames(ctx context.Context, lowerNames []string) ([]Card, error)
	FindBySetCollectors(ctx context.Context, keys []SetCollectorKey) ([]Card, error)
	SearchAutocomplete(ctx context.Context, query string, limit int) ([]CardSearchResult, error)
	ListTopDips(ctx context.Context, filter DipFilter) ([]Card, error)
	Count(ctx context.Context) (int64, error)
}

// PriceHistoryRepository gestisce le serie storiche giornaliere dei prezzi EUR.
type PriceHistoryRepository interface {
	UpsertDailyBatch(ctx context.Context, points []PricePoint) error
	GetByOracleID(ctx context.Context, oracleID string, sinceDate string) ([]PricePoint, error)
	GetByScryfallIDs(ctx context.Context, scryfallIDs []string, sinceDate string) (map[string][]PricePoint, error)
	ComputeStats(ctx context.Context, currentPrices map[string]ReferencePrice, since90d, since30d, since7d string) (map[string]CardStats, error)
}

// WatchlistRepository gestisce gli alert di prezzo collegati a chat Telegram.
type WatchlistRepository interface {
	Create(ctx context.Context, wl *Watchlist) error
	GetByID(ctx context.Context, id string) (*Watchlist, error)
	ListByChatID(ctx context.Context, chatID string) ([]Watchlist, error)
	ListActive(ctx context.Context) ([]Watchlist, error)
	UpdateEvaluation(ctx context.Context, id string, ev WatchlistEvaluation) error
	// Delete rimuove un alert solo se appartiene a chatID; altrimenti restituisce ErrNotFound.
	Delete(ctx context.Context, chatID, id string) error
}

// ActivityRepository ricorda prima e ultima visita degli utenti collegati.
type ActivityRepository interface {
	// Touch aggiorna l'ultima visita, al massimo una scrittura al giorno per utente.
	Touch(ctx context.Context, chatID string, now time.Time) error
	List(ctx context.Context) ([]UserActivity, error)
	Get(ctx context.Context, chatID string) (*UserActivity, error)
	Delete(ctx context.Context, chatID string) error
}

// SystemStateRepository memorizza metadati operativi come l'ultimo run ETL.
type SystemStateRepository interface {
	GetETLStatus(ctx context.Context) (ETLStatus, error)
	SaveETLStatus(ctx context.Context, status ETLStatus) error
}

// Store aggrega tutti i repository di dominio.
type Store interface {
	Cards() CardRepository
	PriceHistory() PriceHistoryRepository
	Watchlists() WatchlistRepository
	SystemState() SystemStateRepository
	Activity() ActivityRepository
	// LinkTokens conserva (solo come hash) i codici monouso che collegano il browser alla chat Telegram.
	LinkTokens() onetime.Store
	Ping(ctx context.Context) error
}

// TelegramSender invia notifiche push verso una specifica chat Telegram.
type TelegramSender interface {
	SendMessage(ctx context.Context, chatID string, htmlText string) error
}
