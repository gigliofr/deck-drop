package application

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
)

const (
	preconNamesPerQuery = 400
	preconTopCards      = 5
)

// EvaluatePreconInput è il payload per valutare qualsiasi mazzo sigillato custom su POST /api/v1/precons/evaluate.
type EvaluatePreconInput struct {
	Name           string  `json:"name"`
	SealedPriceEUR float64 `json:"sealed_price_eur"`
	Decklist       string  `json:"decklist"`
}

// PreconService calcola quanto costa rifare un precon con le singole e quanto valgono le sue stampe esatte.
type PreconService struct {
	store   domain.Store
	catalog []parsedPrecon

	// Il catalogo si valuta tutto insieme, una volta per ETL: i prezzi cambiano solo allora.
	mu       sync.Mutex
	cached   []domain.PreconEvaluation
	details  map[string]*domain.PreconDetail
	cachedAt time.Time // LastSuccessAt dell'ETL a cui si riferisce cached
}

type parsedPrecon struct {
	deck    domain.PreconDeck
	entries []domain.ParsedDeckEntry
}

// NewPreconService crea un PreconService. I mazzi senza 100 carte vengono scartati subito.
func NewPreconService(store domain.Store, catalog []domain.PreconDeck) *PreconService {
	s := &PreconService{store: store}
	for _, d := range catalog {
		entries := domain.ParseDecklist(d.Decklist)
		if domain.CountCards(entries) != domain.PreconDeckSize {
			continue
		}
		d.Decklist = "" // già parsata: non serve tenerla due volte in memoria
		s.catalog = append(s.catalog, parsedPrecon{deck: d, entries: entries})
	}
	return s
}

// ListEvaluated restituisce i precon valutabili, dal più recente. Quelli con troppi prezzi mancanti non compaiono.
func (s *PreconService) ListEvaluated(ctx context.Context) ([]domain.PreconEvaluation, error) {
	// Il lock copre anche il calcolo: richieste contemporanee non lo ripetono.
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refresh(ctx); err != nil {
		return nil, err
	}
	return s.cached, nil
}

// Detail restituisce un precon con tutte le carte. Se i prezzi non sono disponibili dà comunque la lista,
// con Verdict = incomplete: la pagina pubblica deve restare raggiungibile.
func (s *PreconService) Detail(ctx context.Context, id string) (*domain.PreconDetail, error) {
	i := slices.IndexFunc(s.catalog, func(p parsedPrecon) bool { return p.deck.ID == id })
	if i < 0 {
		return nil, fmt.Errorf("%w: precon %q", domain.ErrNotFound, id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refresh(ctx); err != nil {
		p := s.catalog[i]
		ev, cards := evaluatePrecon(p.deck, p.entries, &preconPrices{}, 0)
		return &domain.PreconDetail{PreconEvaluation: ev, Cards: cards}, nil
	}
	return s.details[id], nil
}

// Catalog elenca tutti i precon con la lista completa, dal più recente.
func (s *PreconService) Catalog() []domain.PreconDeck {
	out := make([]domain.PreconDeck, len(s.catalog))
	for i, p := range s.catalog {
		out[i] = p.deck
	}
	return out
}

// refresh rivaluta il catalogo se l'ETL ha portato prezzi nuovi. Va chiamata con il lock preso.
func (s *PreconService) refresh(ctx context.Context) error {
	etlAt, err := s.lastETL(ctx)
	if err != nil {
		if len(s.cached) > 0 {
			return nil // meglio i valori di ieri che una pagina vuota
		}
		return err
	}
	if len(s.cached) > 0 && s.cachedAt.Equal(etlAt) {
		return nil
	}

	lists := make([][]domain.ParsedDeckEntry, len(s.catalog))
	for i, p := range s.catalog {
		lists[i] = p.entries
	}
	prices, err := s.loadPrices(ctx, lists, etlAt)
	if err != nil {
		if len(s.cached) > 0 {
			return nil
		}
		return err
	}
	details := make(map[string]*domain.PreconDetail, len(s.catalog))
	out := make([]domain.PreconEvaluation, 0, len(s.catalog))
	for _, p := range s.catalog {
		ev, cards := evaluatePrecon(p.deck, p.entries, prices, 0)
		details[p.deck.ID] = &domain.PreconDetail{PreconEvaluation: ev, Cards: cards}
		if ev.Verdict != domain.VerdictIncomplete {
			out = append(out, ev)
		}
	}
	s.cached, s.details, s.cachedAt = out, details, etlAt
	return nil
}

// lastETL è l'ora dell'ultimo aggiornamento prezzi riuscito; zero se non ce n'è ancora stato uno.
func (s *PreconService) lastETL(ctx context.Context) (time.Time, error) {
	st, err := s.store.SystemState().GetETLStatus(ctx)
	if err != nil || st.LastSuccessAt == nil {
		return time.Time{}, err
	}
	return *st.LastSuccessAt, nil
}

// EvaluateCustom valuta una lista qualsiasi rispetto al prezzo del sigillato.
func (s *PreconService) EvaluateCustom(ctx context.Context, in EvaluatePreconInput) (*domain.PreconEvaluation, error) {
	if in.SealedPriceEUR <= 0 {
		return nil, fmt.Errorf("%w: sealed_price_eur deve essere maggiore di zero", domain.ErrInvalidInput)
	}
	entries := domain.ParseDecklist(in.Decklist)
	if len(entries) == 0 {
		return nil, fmt.Errorf("%w: decklist obbligatoria", domain.ErrInvalidInput)
	}
	if len(entries) > MaxAlertItems {
		return nil, fmt.Errorf("%w: massimo %d carte diverse", domain.ErrInvalidInput, MaxAlertItems)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "Custom Sealed Precon"
	}
	etlAt, err := s.lastETL(ctx)
	if err != nil {
		return nil, err
	}
	prices, err := s.loadPrices(ctx, [][]domain.ParsedDeckEntry{entries}, etlAt)
	if err != nil {
		return nil, err
	}
	ev, _ := evaluatePrecon(domain.PreconDeck{ID: "custom", Name: name}, entries, prices, in.SealedPriceEUR)
	if ev.ResolvedCards == 0 {
		return nil, fmt.Errorf("%w: nessuna carta della lista è presente nel database", domain.ErrNotFound)
	}
	return &ev, nil
}

// preconPrices contiene solo i prezzi che servono alle liste richieste.
type preconPrices struct {
	cheapest map[string]domain.Card // nome -> stampa più economica
	exact    map[string]domain.Card // nome#set#numero -> stampa esatta
}

func exactKey(name, set, number string) string { return name + "#" + set + "#" + number }

// exactKeys elenca le chiavi da provare. La fonte delle liste aggiunge una "a" al numero
// delle carte a due facce ("61a"), che su Scryfall non c'è.
func exactKeys(e domain.ParsedDeckEntry) []string {
	if e.SetCode == "" || e.CollectorNumber == "" {
		return nil
	}
	keys := []string{exactKey(e.NameLower, e.SetCode, e.CollectorNumber)}
	if n, ok := strings.CutSuffix(e.CollectorNumber, "a"); ok && n != "" {
		keys = append(keys, exactKey(e.NameLower, e.SetCode, n))
	}
	return keys
}

func (s *PreconService) loadPrices(ctx context.Context, lists [][]domain.ParsedDeckEntry, etlAt time.Time) (*preconPrices, error) {
	wantExact := map[string]bool{}
	seen := map[string]bool{}
	var names []string
	for _, entries := range lists {
		for _, e := range entries {
			for _, k := range exactKeys(e) {
				wantExact[k] = true
			}
			if !seen[e.NameLower] {
				seen[e.NameLower] = true
				names = append(names, e.NameLower)
			}
		}
	}

	p := &preconPrices{cheapest: make(map[string]domain.Card, len(names)), exact: make(map[string]domain.Card, len(wantExact))}
	for start := 0; start < len(names); start += preconNamesPerQuery {
		chunk := names[start:min(start+preconNamesPerQuery, len(names))]
		cards, err := s.store.Cards().FindPricesByNames(ctx, chunk)
		if err != nil {
			return nil, fmt.Errorf("prezzi precon: %w", err)
		}
		for _, c := range cards {
			if c.EffectiveEUR() <= 0 || (!etlAt.IsZero() && c.UpdatedAt.Before(etlAt.Add(-domain.MaxPriceAge))) {
				continue
			}
			c.NormalizeNames()
			for _, name := range []string{c.NameLower, c.FrontNameLower} {
				if name == "" || !seen[name] {
					continue
				}
				if best, ok := p.cheapest[name]; !ok || cheaperToBuy(c, best) {
					p.cheapest[name] = c
				}
				if k := exactKey(name, c.SetCode, c.CollectorNumber); wantExact[k] {
					p.exact[k] = c
				}
			}
		}
	}
	return p, nil
}

func cheaperToBuy(a, b domain.Card) bool {
	if a.EffectiveEUR() != b.EffectiveEUR() {
		return a.EffectiveEUR() < b.EffectiveEUR()
	}
	return a.ID < b.ID
}

// exactPrice restituisce la stampa esatta con il prezzo della finitura giusta.
func (p *preconPrices) exactPrice(e domain.ParsedDeckEntry) (domain.Card, float64, bool) {
	for _, k := range exactKeys(e) {
		c, ok := p.exact[k]
		if !ok {
			continue
		}
		price := c.CurrentPrices.EUR
		if e.IsFoil {
			price = c.CurrentPrices.EURFoil
		}
		if price > 0 {
			return c, price, true
		}
	}
	return domain.Card{}, 0, false
}

// evaluatePrecon è puro: stessi prezzi, stesso risultato. sealed = 0 significa prezzo del sigillato sconosciuto.
func evaluatePrecon(d domain.PreconDeck, entries []domain.ParsedDeckEntry, prices *preconPrices, sealed float64) (domain.PreconEvaluation, []domain.PreconCardLine) {
	ev := domain.PreconEvaluation{
		ID: d.ID, Name: d.Name, ReleaseName: d.ReleaseName, SetCode: strings.ToUpper(d.SetCode),
		ReleasedAt: d.ReleasedAt, CommanderName: d.CommanderName,
		ListedCards: domain.CountCards(entries), SealedPriceEUR: domain.RoundEUR(sealed),
		TopCards: []domain.PreconTopCard{},
	}
	if d.ID != "custom" {
		ev.CardmarketProductURI = domain.CardmarketSearchURL(d.Name)
	}

	var rebuild, resale, over2 float64
	exactCards := 0
	lines := make([]domain.PreconCardLine, len(entries))
	for i, e := range entries {
		lines[i] = domain.PreconCardLine{
			Name: e.Name, Quantity: e.Quantity, SetCode: strings.ToUpper(e.SetCode),
			CollectorNumber: e.CollectorNumber, IsFoil: e.IsFoil,
		}
		cheapest, ok := prices.cheapest[e.NameLower]
		if !ok {
			ev.Unresolved = append(ev.Unresolved, e.Name)
			continue
		}
		qty := float64(e.Quantity)
		ev.ResolvedCards += e.Quantity
		rebuild += cheapest.EffectiveEUR() * qty
		lines[i].Name, lines[i].OracleID, lines[i].CheapestEUR = cheapest.Name, cheapest.OracleID, cheapest.EffectiveEUR()

		// Senza prezzo della stampa esatta si usa la più economica: una stima prudente.
		card, unit := cheapest, cheapest.EffectiveEUR()
		if c, price, ok := prices.exactPrice(e); ok {
			card, unit = c, price
			exactCards += e.Quantity
			lines[i].ExactEUR = price
		}
		line := domain.RoundEUR(unit * qty)
		resale += line
		if unit >= 2 {
			over2 += line
		}
		if ev.CommanderImageURI == "" && strings.EqualFold(e.Name, d.CommanderName) {
			ev.CommanderImageURI = card.ImageURI
		}
		ev.TopCards = append(ev.TopCards, domain.PreconTopCard{
			Name: card.Name, OracleID: card.OracleID, Quantity: e.Quantity, UnitEUR: unit, LineEUR: line,
			ImageURI: card.ImageURI, CardmarketURI: domain.CardmarketSearchURL(card.Name),
		})
	}

	sort.SliceStable(ev.TopCards, func(i, j int) bool { return ev.TopCards[i].LineEUR > ev.TopCards[j].LineEUR })
	ev.TopCards = ev.TopCards[:min(preconTopCards, len(ev.TopCards))]
	ev.RebuildCostEUR = domain.RoundEUR(rebuild)
	ev.CardsOver2EUR = domain.RoundEUR(over2)
	if float64(exactCards) >= domain.PreconMinExactShare*float64(ev.ListedCards) {
		v := domain.RoundEUR(resale)
		ev.ResaleValueEUR = &v
	}

	switch {
	case !domain.PreconListComplete(ev.ListedCards, ev.ResolvedCards):
		ev.Verdict = domain.VerdictIncomplete
	case sealed > 0:
		ev.NetSpreadEUR = domain.RoundEUR(rebuild - sealed)
		ev.ValueRatio = domain.RoundEUR(rebuild / sealed)
		ev.ROIPct = domain.RoundEUR((rebuild - sealed) / sealed * 100)
		ev.Verdict = classifyVerdict(sealed, ev.CardsOver2EUR, ev.ROIPct)
	}
	return ev, lines
}

func classifyVerdict(sealedEUR, over2EUR, roiPct float64) domain.PreconVerdict {
	if over2EUR >= sealedEUR || roiPct >= 40.0 {
		return domain.VerdictStrongBuy
	}
	if roiPct >= 12.0 {
		return domain.VerdictGoodValue
	}
	if roiPct >= -15.0 {
		return domain.VerdictFair
	}
	return domain.VerdictOverpriced
}
