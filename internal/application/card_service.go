package application

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
)

// CardDetailOutput rappresenta il dettaglio completo di GET /api/v1/cards/:oracle_id.
type CardDetailOutput struct {
	OracleID       string             `json:"oracle_id"`
	Name           string             `json:"name"`
	TypeLine       string             `json:"type_line,omitempty"`
	ManaCost       string             `json:"mana_cost,omitempty"`
	CheapestEUR    float64            `json:"cheapest_eur"`
	ReferenceStats domain.CardStats   `json:"stats"`
	Printings      []domain.Card      `json:"printings"`
	PriceHistory   []CardHistoryPoint `json:"price_history"`
}

// CardHistoryPoint aggrega per data il prezzo EUR minimo tra le stampe di un oracle_id.
type CardHistoryPoint struct {
	Date string  `json:"date"`
	EUR  float64 `json:"eur"`
}

// CardService espone ricerca autocomplete, scheda dettaglio 90d e radar dei ribassi.
type CardService struct {
	store domain.Store
	now   func() time.Time
}

// NewCardService crea un nuovo CardService.
func NewCardService(store domain.Store) *CardService {
	return &CardService{store: store, now: time.Now}
}

// Search esegue l'autocomplete veloce restituendo stampa più economica + varianti.
func (s *CardService) Search(ctx context.Context, query string, limit int) ([]domain.CardSearchResult, error) {
	q := strings.TrimSpace(query)
	if len(q) < 2 {
		return []domain.CardSearchResult{}, nil
	}
	return s.store.Cards().SearchAutocomplete(ctx, q, limit)
}

// GetByOracleID restituisce tutte le ristampe ordinate per prezzo crescente e la serie storica a 90 giorni.
func (s *CardService) GetByOracleID(ctx context.Context, oracleID string) (*CardDetailOutput, error) {
	oid := strings.TrimSpace(oracleID)
	if oid == "" {
		return nil, fmt.Errorf("%w: oracle_id obbligatorio", domain.ErrInvalidInput)
	}

	printings, err := s.store.Cards().GetByOracleID(ctx, oid)
	if err != nil {
		return nil, err
	}

	since90d := s.now().UTC().AddDate(0, 0, -90).Format("2006-01-02")
	rawPoints, err := s.store.PriceHistory().GetByOracleID(ctx, oid, since90d)
	if err != nil {
		return nil, err
	}

	// Per ogni data mostriamo il miglior prezzo EUR disponibile tra le stampe registrate.
	minByDate := make(map[string]float64)
	for _, p := range rawPoints {
		price := p.EUR
		if price <= 0 {
			price = p.EURFoil
		}
		if price <= 0 {
			continue
		}
		if curr, exists := minByDate[p.Date]; !exists || price < curr {
			minByDate[p.Date] = price
		}
	}

	history := make([]CardHistoryPoint, 0, len(minByDate))
	for d, eur := range minByDate {
		history = append(history, CardHistoryPoint{Date: d, EUR: domain.RoundEUR(eur)})
	}
	sort.Slice(history, func(i, j int) bool { return history[i].Date < history[j].Date })

	cheapest := printings[0]
	return &CardDetailOutput{
		OracleID:       oid,
		Name:           cheapest.Name,
		TypeLine:       cheapest.TypeLine,
		ManaCost:       cheapest.ManaCost,
		CheapestEUR:    cheapest.EffectiveEUR(),
		ReferenceStats: cheapest.Stats,
		Printings:      printings,
		PriceHistory:   history,
	}, nil
}

// ListDips restituisce i cali di prezzo utili a chi compra (vedi domain.DipFilter).
// Con recent = true elenca invece gli assestamenti delle uscite più recenti.
func (s *CardService) ListDips(ctx context.Context, minPrice, maxDropPct float64, limit int, recent bool) ([]domain.Card, error) {
	filter := domain.DipFilter{
		MinPrice:   minPrice,
		MaxDropPct: maxDropPct,
		Limit:      limit,
		Recent:     recent,
		Now:        s.now(),
	}
	// Si parte dall'ultimo ETL riuscito e non da adesso: se l'ETL salta un giorno il radar non si svuota.
	st, err := s.store.SystemState().GetETLStatus(ctx)
	if err != nil {
		return nil, err
	}
	if st.LastSuccessAt != nil {
		filter.PricedAfter = st.LastSuccessAt.Add(-domain.DipMaxPriceAge)
	}
	return s.store.Cards().ListTopDips(ctx, filter)
}
