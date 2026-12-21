package application

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
)

// AnalyzeDeckInput rappresenta il payload di POST /api/v1/decks/analyze.
type AnalyzeDeckInput struct {
	Decklist    string             `json:"decklist"`
	PricingMode domain.PricingMode `json:"pricing_mode"`
}

// DeckLineBreakdown contiene il dettaglio di costo e mercato per singola riga del mazzo.
type DeckLineBreakdown struct {
	Quantity        int                `json:"quantity"`
	Name            string             `json:"name"`
	OracleID        string             `json:"oracle_id"`
	ScryfallID      string             `json:"scryfall_id"`
	SetCode         string             `json:"set_code"`
	SetName         string             `json:"set_name"`
	CollectorNumber string             `json:"collector_number"`
	Rarity          string             `json:"rarity"`
	Section         domain.DeckSection `json:"section"`
	IsFoil          bool               `json:"is_foil,omitempty"`
	ExactMatch      bool               `json:"exact_match"`
	UnitEUR         float64            `json:"unit_eur"`
	LineEUR         float64            `json:"line_eur"`
	PctOfTotal      float64            `json:"pct_of_total"`
	Avg30dEUR       float64            `json:"avg_30d_eur"`
	DropPct7d       float64            `json:"drop_pct_7d"`
	ImageURI        string             `json:"image_uri,omitempty"`
	BackImageURI    string             `json:"back_image_uri,omitempty"`
	CardmarketURI   string             `json:"cardmarket_uri,omitempty"`
	ScryfallURI     string             `json:"scryfall_uri,omitempty"`
}

// DeckHistoryPoint rappresenta il valore aggregato del mazzo in una data YYYY-MM-DD.
type DeckHistoryPoint struct {
	Date     string  `json:"date"`
	TotalEUR float64 `json:"total_eur"`
}

// AnalyzeDeckOutput restituisce il breakdown completo, i Top 5 Cost Drivers e il trend a 30 giorni.
type AnalyzeDeckOutput struct {
	PricingMode    domain.PricingMode     `json:"pricing_mode"`
	TotalEUR       float64                `json:"total_eur"`
	TotalCards     int                    `json:"total_cards"`
	UniqueCards    int                    `json:"unique_cards"`
	Items          []DeckLineBreakdown    `json:"items"`
	CostDrivers    []DeckLineBreakdown    `json:"cost_drivers"`
	History30d     []DeckHistoryPoint     `json:"history_30d"`
	Unresolved     []string               `json:"unresolved,omitempty"`
	Warnings       []string               `json:"warnings,omitempty"`
	WatchlistItems []domain.WatchlistItem `json:"watchlist_items"`
}

// DeckService risolve e valuta il costo attuale e storico di una decklist MTG.
type DeckService struct {
	store domain.Store
	now   func() time.Time
}

// NewDeckService crea un nuovo DeckService.
func NewDeckService(store domain.Store) *DeckService {
	return &DeckService{store: store, now: time.Now}
}

// Analyze analizza una decklist testuale in modalità cheapest_printing o exact_set.
func (s *DeckService) Analyze(ctx context.Context, in AnalyzeDeckInput) (*AnalyzeDeckOutput, error) {
	if strings.TrimSpace(in.Decklist) == "" {
		return nil, fmt.Errorf("%w: decklist vuota", domain.ErrInvalidInput)
	}

	mode := in.PricingMode
	if mode != domain.ModeExactSet {
		mode = domain.ModeCheapestPrinting
	}

	entries := domain.ParseDecklist(in.Decklist)
	if len(entries) == 0 {
		return nil, fmt.Errorf("%w: nessuna carta valida trovata nella decklist", domain.ErrInvalidInput)
	}

	// Raccogliamo tutti i nomi univoci e le coppie (set, collector) per 1-2 query batch al DB.
	nameSet := make(map[string]bool, len(entries))
	names := make([]string, 0, len(entries))
	var setCollectors []domain.SetCollectorKey
	scSeen := make(map[string]bool)

	for _, e := range entries {
		if !nameSet[e.NameLower] {
			nameSet[e.NameLower] = true
			names = append(names, e.NameLower)
		}
		if idx := strings.Index(e.NameLower, " // "); idx > 0 {
			front := strings.TrimSpace(e.NameLower[:idx])
			if front != "" && !nameSet[front] {
				nameSet[front] = true
				names = append(names, front)
			}
		}
		if mode == domain.ModeExactSet && e.SetCode != "" && e.CollectorNumber != "" {
			k := e.SetCode + "#" + e.CollectorNumber
			if !scSeen[k] {
				scSeen[k] = true
				setCollectors = append(setCollectors, domain.SetCollectorKey{
					SetCode:         e.SetCode,
					CollectorNumber: e.CollectorNumber,
				})
			}
		}
	}

	byNameCards, err := s.store.Cards().FindByNames(ctx, names)
	if err != nil {
		return nil, fmt.Errorf("ricerca carte per nome: %w", err)
	}

	// Indicizziamo tutte le ristampe per nome canonico e per faccia frontale (MDFC/split).
	printingsByName := make(map[string][]domain.Card, len(names))
	seenCardInBucket := make(map[string]bool)
	addBucket := func(key string, c domain.Card) {
		if key == "" {
			return
		}
		ck := key + "|" + c.ID
		if seenCardInBucket[ck] {
			return
		}
		seenCardInBucket[ck] = true
		printingsByName[key] = append(printingsByName[key], c)
	}

	since, err := freshSince(ctx, s.store)
	if err != nil {
		return nil, err
	}
	for _, c := range byNameCards {
		c.NormalizeNames()
		addBucket(c.NameLower, c)
		if c.FrontNameLower != "" {
			addBucket(c.FrontNameLower, c)
		}
	}
	for k, list := range printingsByName {
		// Meglio un prezzo vecchio, segnalato, che una carta mancante dal totale.
		if fresh := onlyFresh(list, since); len(fresh) > 0 {
			list = fresh
		}
		domain.SortPrintingsCheapestFirst(list)
		printingsByName[k] = list
	}

	exactBySetCollector := make(map[string]domain.Card, len(setCollectors))
	if len(setCollectors) > 0 {
		exactCards, err := s.store.Cards().FindBySetCollectors(ctx, setCollectors)
		if err != nil {
			return nil, fmt.Errorf("ricerca carte per set/collector: %w", err)
		}
		for _, c := range onlyFresh(exactCards, since) {
			c.NormalizeNames()
			exactBySetCollector[c.SetCode+"#"+c.CollectorNumber] = c
		}
	}

	items := make([]DeckLineBreakdown, 0, len(entries))
	watchlistItems := make([]domain.WatchlistItem, 0, len(entries))
	var unresolved []string
	var warnings []string
	var totalEUR float64
	totalCards := 0

	scryfallQty := make(map[string]int, len(entries))
	scryfallUnitFallback := make(map[string]float64, len(entries))
	resolvedIDs := make([]string, 0, len(entries))

	for _, e := range entries {
		chosen, exact, ok := pickPrintingForEntry(e, mode, printingsByName, exactBySetCollector)
		if !ok {
			unresolved = append(unresolved, e.Name)
			continue
		}
		if mode == domain.ModeExactSet && e.SetCode != "" && !exact {
			warnings = append(warnings, fmt.Sprintf("%s (%s): edizione richiesta non disponibile con prezzo EUR, usata %s",
				chosen.Name, strings.ToUpper(e.SetCode), strings.ToUpper(chosen.SetCode)))
		}

		if chosen.UpdatedAt.Before(since) {
			warnings = append(warnings, fmt.Sprintf("%s: prezzo non aggiornato, ultimo noto del %s",
				chosen.Name, chosen.UpdatedAt.Format("02/01/2006")))
		}

		unitEUR := chosen.EffectiveEUR()
		// "Stampa più economica" vuol dire anche ignorare la finitura richiesta.
		pricedFoil := mode == domain.ModeExactSet && e.IsFoil && chosen.CurrentPrices.EURFoil > 0
		if pricedFoil {
			unitEUR = chosen.CurrentPrices.EURFoil
		}
		unitEUR = domain.RoundEUR(unitEUR)
		lineEUR := domain.RoundEUR(unitEUR * float64(e.Quantity))

		totalEUR += lineEUR
		totalCards += e.Quantity

		items = append(items, DeckLineBreakdown{
			Quantity:        e.Quantity,
			Name:            chosen.Name,
			OracleID:        chosen.OracleID,
			ScryfallID:      chosen.ID,
			SetCode:         strings.ToUpper(chosen.SetCode),
			SetName:         chosen.SetName,
			CollectorNumber: chosen.CollectorNumber,
			Rarity:          chosen.Rarity,
			Section:         e.Section,
			IsFoil:          e.IsFoil,
			ExactMatch:      exact,
			UnitEUR:         unitEUR,
			LineEUR:         lineEUR,
			Avg30dEUR:       chosen.Stats.Avg30dEUR,
			DropPct7d:       chosen.Stats.DropPct7d,
			ImageURI:        chosen.ImageURI,
			BackImageURI:    chosen.BackImageURI,
			CardmarketURI:   chosen.CardmarketURI,
			ScryfallURI:     chosen.ScryfallURI,
		})

		wlItem := domain.WatchlistItem{
			OracleID: chosen.OracleID,
			CardName: chosen.Name,
			Quantity: e.Quantity,
			IsFoil:   pricedFoil,
		}
		if mode == domain.ModeExactSet {
			wlItem.ScryfallID = chosen.ID
			wlItem.SetCode = chosen.SetCode
			wlItem.CollectorNumber = chosen.CollectorNumber
		}
		watchlistItems = append(watchlistItems, wlItem)

		if _, seen := scryfallQty[chosen.ID]; !seen {
			resolvedIDs = append(resolvedIDs, chosen.ID)
		}
		scryfallQty[chosen.ID] += e.Quantity
		scryfallUnitFallback[chosen.ID] = unitEUR
	}

	if len(items) == 0 {
		return nil, fmt.Errorf("%w: nessuna carta della lista è presente nel database (esegui prima l'ETL Scryfall)", domain.ErrNotFound)
	}

	totalEUR = domain.RoundEUR(totalEUR)
	for i := range items {
		if totalEUR > 0 {
			items[i].PctOfTotal = domain.RoundEUR((items[i].LineEUR / totalEUR) * 100)
		}
	}

	// Top 5 Cost Drivers ordinati per impatto totale sulla lista (LineEUR decrescente).
	sortedByCost := make([]DeckLineBreakdown, len(items))
	copy(sortedByCost, items)
	sort.SliceStable(sortedByCost, func(i, j int) bool {
		if sortedByCost[i].LineEUR != sortedByCost[j].LineEUR {
			return sortedByCost[i].LineEUR > sortedByCost[j].LineEUR
		}
		return sortedByCost[i].UnitEUR > sortedByCost[j].UnitEUR
	})
	topN := 5
	if len(sortedByCost) < topN {
		topN = len(sortedByCost)
	}
	costDrivers := sortedByCost[:topN]

	// Calcolo andamento storico aggregato del mazzo negli ultimi 30 giorni.
	since30d := s.now().UTC().AddDate(0, 0, -30).Format("2006-01-02")
	historyMap, err := s.store.PriceHistory().GetByScryfallIDs(ctx, resolvedIDs, since30d)
	if err != nil {
		return nil, fmt.Errorf("lettura storico mazzo: %w", err)
	}
	history30d := buildDeckHistorySeries(resolvedIDs, scryfallQty, scryfallUnitFallback, historyMap, s.now().UTC().Format("2006-01-02"), totalEUR)

	return &AnalyzeDeckOutput{
		PricingMode:    mode,
		TotalEUR:       totalEUR,
		TotalCards:     totalCards,
		UniqueCards:    len(items),
		Items:          items,
		CostDrivers:    costDrivers,
		History30d:     history30d,
		Unresolved:     unresolved,
		Warnings:       warnings,
		WatchlistItems: watchlistItems,
	}, nil
}

func pickPrintingForEntry(
	e domain.ParsedDeckEntry,
	mode domain.PricingMode,
	byName map[string][]domain.Card,
	bySetCollector map[string]domain.Card,
) (domain.Card, bool, bool) {
	candidates := byName[e.NameLower]
	if len(candidates) == 0 {
		if idx := strings.Index(e.NameLower, " // "); idx > 0 {
			candidates = byName[strings.TrimSpace(e.NameLower[:idx])]
		}
	}

	if mode == domain.ModeExactSet {
		if e.SetCode != "" && e.CollectorNumber != "" {
			if c, ok := bySetCollector[e.SetCode+"#"+e.CollectorNumber]; ok && c.EffectiveEUR() > 0 {
				return c, true, true
			}
		}
		if e.SetCode != "" {
			for _, c := range candidates {
				if strings.EqualFold(c.SetCode, e.SetCode) && c.EffectiveEUR() > 0 {
					exact := e.CollectorNumber == "" || strings.EqualFold(c.CollectorNumber, e.CollectorNumber)
					return c, exact, true
				}
			}
		}
	}

	if len(candidates) == 0 {
		return domain.Card{}, false, false
	}
	return candidates[0], mode != domain.ModeExactSet || e.SetCode == "", true
}

// buildDeckHistorySeries aggrega i prezzi storici giornalieri delle carte del mazzo,
// propagando in avanti (carry-forward) o indietro (primo valore noto / prezzo attuale per carte < €0.50)
// in modo da evitare falsi crolli nelle date parziali.
func buildDeckHistorySeries(
	cardIDs []string,
	quantities map[string]int,
	fallbackUnitEUR map[string]float64,
	historyMap map[string][]domain.PricePoint,
	today string,
	currentTotalEUR float64,
) []DeckHistoryPoint {
	dateSet := make(map[string]bool)
	cardDatePrice := make(map[string]map[string]float64, len(cardIDs))
	firstKnownPrice := make(map[string]float64, len(cardIDs))

	for _, id := range cardIDs {
		pts := historyMap[id]
		if len(pts) == 0 {
			firstKnownPrice[id] = fallbackUnitEUR[id]
			continue
		}
		m := make(map[string]float64, len(pts))
		for _, p := range pts {
			price := p.EUR
			if price <= 0 {
				price = p.EURFoil
			}
			if price <= 0 {
				continue
			}
			dateSet[p.Date] = true
			m[p.Date] = price
			if firstKnownPrice[id] == 0 {
				firstKnownPrice[id] = price
			}
		}
		if firstKnownPrice[id] == 0 {
			firstKnownPrice[id] = fallbackUnitEUR[id]
		}
		cardDatePrice[id] = m
	}

	if len(dateSet) == 0 {
		return []DeckHistoryPoint{{Date: today, TotalEUR: currentTotalEUR}}
	}

	dates := make([]string, 0, len(dateSet)+1)
	for d := range dateSet {
		dates = append(dates, d)
	}
	if !dateSet[today] {
		dates = append(dates, today)
	}
	sort.Strings(dates)

	lastPrice := make(map[string]float64, len(cardIDs))
	for _, id := range cardIDs {
		lastPrice[id] = firstKnownPrice[id]
	}

	series := make([]DeckHistoryPoint, 0, len(dates))
	for _, d := range dates {
		if d == today && !dateSet[today] {
			series = append(series, DeckHistoryPoint{Date: today, TotalEUR: currentTotalEUR})
			continue
		}
		var sum float64
		for _, id := range cardIDs {
			if m, ok := cardDatePrice[id]; ok {
				if p, hasDate := m[d]; hasDate && p > 0 {
					lastPrice[id] = p
				}
			}
			sum += lastPrice[id] * float64(quantities[id])
		}
		series = append(series, DeckHistoryPoint{
			Date:     d,
			TotalEUR: domain.RoundEUR(sum),
		})
	}
	return series
}
