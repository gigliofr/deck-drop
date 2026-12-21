package domain

import (
	"errors"
	"strings"
	"time"
)

var (
	ErrNotFound     = errors.New("risorsa non trovata")
	ErrInvalidInput = errors.New("parametri non validi")
	ErrConflict     = errors.New("risorsa già esistente")
)

// CurrentPrices contiene gli ultimi prezzi di mercato estratti da Scryfall (Cardmarket EUR / TCGplayer USD).
type CurrentPrices struct {
	EUR     float64 `bson:"eur" json:"eur"`
	EURFoil float64 `bson:"eur_foil,omitempty" json:"eur_foil,omitempty"`
	USD     float64 `bson:"usd,omitempty" json:"usd,omitempty"`
}

// CardStats raccoglie gli indicatori statistici calcolati durante l'ETL giornaliero.
type CardStats struct {
	Avg30dEUR  float64 `bson:"avg_30d_eur" json:"avg_30d_eur"`
	Min90dEUR  float64 `bson:"min_90d_eur" json:"min_90d_eur"`
	Max90dEUR  float64 `bson:"max_90d_eur" json:"max_90d_eur"`
	DropPct7d  float64 `bson:"drop_pct_7d" json:"drop_pct_7d"`
	DropPct30d float64 `bson:"drop_pct_30d,omitempty" json:"drop_pct_30d,omitempty"`
	// IsCheapest: è la stampa non foil più economica della carta, quindi il prezzo che conta per chi compra.
	IsCheapest bool `bson:"is_cheapest" json:"is_cheapest"`
}

// Card rappresenta una specifica stampa (printing) di una carta MTG.
type Card struct {
	ID              string        `bson:"_id" json:"scryfall_id"`
	OracleID        string        `bson:"oracle_id" json:"oracle_id"`
	Name            string        `bson:"name" json:"name"`
	NameLower       string        `bson:"name_lower" json:"-"`
	FrontNameLower  string        `bson:"front_name_lower,omitempty" json:"-"`
	SetCode         string        `bson:"set_code" json:"set_code"`
	SetName         string        `bson:"set_name" json:"set_name"`
	CollectorNumber string        `bson:"collector_number" json:"collector_number"`
	Rarity          string        `bson:"rarity" json:"rarity"`
	TypeLine        string        `bson:"type_line,omitempty" json:"type_line,omitempty"`
	ManaCost        string        `bson:"mana_cost,omitempty" json:"mana_cost,omitempty"`
	ImageURI        string        `bson:"image_uri" json:"image_uri"`
	BackImageURI    string        `bson:"back_image_uri,omitempty" json:"back_image_uri,omitempty"`
	ScryfallURI     string        `bson:"scryfall_uri" json:"scryfall_uri"`
	CardmarketURI   string        `bson:"cardmarket_uri,omitempty" json:"cardmarket_uri,omitempty"`
	ReleasedAt      string        `bson:"released_at,omitempty" json:"released_at,omitempty"`
	CurrentPrices   CurrentPrices `bson:"current_prices" json:"current_prices"`
	Stats           CardStats     `bson:"stats" json:"stats"`
	UpdatedAt       time.Time     `bson:"updated_at" json:"updated_at"`
}

// EffectiveEUR restituisce il prezzo EUR non-foil se disponibile (> 0), altrimenti EUR foil.
func (c Card) EffectiveEUR() float64 {
	if c.CurrentPrices.EUR > 0 {
		return c.CurrentPrices.EUR
	}
	return c.CurrentPrices.EURFoil
}

// ReferencePrice restituisce il prezzo di EffectiveEUR insieme alla finitura.
func (c Card) ReferencePrice() ReferencePrice {
	return ReferencePrice{EUR: c.EffectiveEUR(), Foil: c.CurrentPrices.EUR <= 0}
}

// NormalizeNames popola NameLower e FrontNameLower (per carte split/MDFC "Face A // Face B").
func (c *Card) NormalizeNames() {
	c.NameLower = strings.ToLower(strings.TrimSpace(c.Name))
	if idx := strings.Index(c.NameLower, " // "); idx > 0 {
		c.FrontNameLower = strings.TrimSpace(c.NameLower[:idx])
	} else {
		c.FrontNameLower = ""
	}
	c.SetCode = strings.ToLower(strings.TrimSpace(c.SetCode))
	c.CollectorNumber = strings.ToLower(strings.TrimSpace(c.CollectorNumber))
}

// PricePoint è uno snapshot giornaliero nella collezione price_history.
// Usa chiavi BSON corte per minimizzare l'occupazione sul piano gratuito MongoDB Atlas M0 (512 MB),
// più il campo RecordedAt (BSON Date) richiesto dall'indice TTL di MongoDB.
type PricePoint struct {
	ScryfallID string    `bson:"sid" json:"scryfall_id"`
	OracleID   string    `bson:"oid" json:"oracle_id"`
	Date       string    `bson:"d" json:"date"` // YYYY-MM-DD
	EUR        float64   `bson:"e" json:"eur"`
	EURFoil    float64   `bson:"ef,omitempty" json:"eur_foil,omitempty"`
	RecordedAt time.Time `bson:"ts" json:"recorded_at"`
}

// CardSearchVariant riassume una variante/edizione per l'autocomplete rapido.
type CardSearchVariant struct {
	ScryfallID      string  `json:"scryfall_id"`
	SetCode         string  `json:"set_code"`
	SetName         string  `json:"set_name"`
	CollectorNumber string  `json:"collector_number"`
	Rarity          string  `json:"rarity"`
	EUR             float64 `json:"eur"`
	EURFoil         float64 `json:"eur_foil,omitempty"`
	ImageURI        string  `json:"image_uri,omitempty"`
	CardmarketURI   string  `json:"cardmarket_uri,omitempty"`
}

// CardSearchResult raggruppa per oracle_id la stampa più economica e le sue varianti.
type CardSearchResult struct {
	OracleID         string              `json:"oracle_id"`
	Name             string              `json:"name"`
	TypeLine         string              `json:"type_line,omitempty"`
	ManaCost         string              `json:"mana_cost,omitempty"`
	CheapestEUR      float64             `json:"cheapest_eur"`
	CheapestPrinting CardSearchVariant   `json:"cheapest_printing"`
	Variants         []CardSearchVariant `json:"variants"`
}

// WatchlistType distingue gli alert su singola carta da quelli su intero mazzo.
type WatchlistType string

const (
	WatchlistCard WatchlistType = "card"
	WatchlistDeck WatchlistType = "deck"
)

// WatchlistItem identifica una carta (o stampa esatta) monitorata in una watchlist.
type WatchlistItem struct {
	OracleID        string `bson:"oracle_id" json:"oracle_id"`
	ScryfallID      string `bson:"scryfall_id,omitempty" json:"scryfall_id,omitempty"`
	CardName        string `bson:"card_name,omitempty" json:"card_name,omitempty"`
	SetCode         string `bson:"set_code,omitempty" json:"set_code,omitempty"`
	CollectorNumber string `bson:"collector_number,omitempty" json:"collector_number,omitempty"`
	Quantity        int    `bson:"quantity" json:"quantity"`
	// IsFoil: si sorveglia il prezzo foil, lo stesso usato nel totale mostrato all'utente.
	IsFoil bool `bson:"is_foil,omitempty" json:"is_foil,omitempty"`
}

// Watchlist rappresenta una soglia di prezzo monitorata da un utente Telegram.
type Watchlist struct {
	ID                string          `bson:"_id" json:"id"`
	TelegramChatID    string          `bson:"telegram_chat_id" json:"telegram_chat_id"`
	Type              WatchlistType   `bson:"type" json:"type"`
	Name              string          `bson:"name" json:"name"`
	TargetPriceEUR    float64         `bson:"target_price_eur" json:"target_price_eur"`
	Items             []WatchlistItem `bson:"items" json:"items"`
	LastKnownPriceEUR float64         `bson:"last_known_price_eur" json:"last_known_price_eur"`
	LastAlertedAt     *time.Time      `bson:"last_alerted_at,omitempty" json:"last_alerted_at,omitempty"`
	// LastAlertedPriceEUR è il prezzo dell'ultimo avviso inviato; 0 = l'alert è pronto ad avvisare.
	LastAlertedPriceEUR float64 `bson:"last_alerted_price_eur,omitempty" json:"last_alerted_price_eur,omitempty"`
	// MissingCards elenca le carte senza un prezzo attuale: finché ce ne sono l'alert è in pausa.
	MissingCards []string  `bson:"missing_cards,omitempty" json:"missing_cards,omitempty"`
	Active       bool      `bson:"active" json:"active"`
	CreatedAt    time.Time `bson:"created_at" json:"created_at"`
}

// ReferencePrice è il prezzo EUR di oggi di una stampa, con la finitura a cui si riferisce.
type ReferencePrice struct {
	EUR  float64
	Foil bool
}

// ETLStatus traccia lo stato dell'ultima esecuzione della pipeline Scryfall Bulk Data.
type ETLStatus struct {
	Running          bool       `bson:"running" json:"running"`
	LastRunAt        *time.Time `bson:"last_run_at,omitempty" json:"last_run_at,omitempty"`
	LastSuccessAt    *time.Time `bson:"last_success_at,omitempty" json:"last_success_at,omitempty"`
	CardsProcessed   int        `bson:"cards_processed" json:"cards_processed"`
	CardsStored      int        `bson:"cards_stored" json:"cards_stored"`
	SnapshotsWritten int        `bson:"snapshots_written" json:"snapshots_written"`
	DurationMs       int64      `bson:"duration_ms" json:"duration_ms"`
	LastError        string     `bson:"last_error,omitempty" json:"last_error,omitempty"`
	SourceUpdatedAt  string     `bson:"source_updated_at,omitempty" json:"source_updated_at,omitempty"`
}

// SetCollectorKey identifica univocamente una stampa per codice espansione e numero collezionista.
type SetCollectorKey struct {
	SetCode         string
	CollectorNumber string
}
