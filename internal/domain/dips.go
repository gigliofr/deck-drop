package domain

import (
	"strings"
	"time"
)

const (
	// DipSettleDays: sotto questa età il prezzo si sta ancora assestando dopo l'uscita,
	// quindi un calo non è un'occasione ma il normale andamento post-lancio.
	DipSettleDays = 60
	// DipMinBelowAvgPct: un calo settimanale conta solo se il prezzo è anche sotto la media a 30 giorni,
	// altrimenti è solo il rientro da un picco.
	DipMinBelowAvgPct = -10.0
	// DipMaxPriceAge: le carte che perdono il prezzo EUR su Scryfall restano nel database con quello vecchio.
	DipMaxPriceAge = 48 * time.Hour

	defaultDipMinPrice = 2.0
	defaultDipLimit    = 25
	maxDipLimit        = 100
)

// DipFilter seleziona i ribassi utili a chi compra: solo la stampa più economica di ogni carta.
type DipFilter struct {
	MinPrice   float64
	MaxDropPct float64 // es. -15.0 per cali >= 15% (0 = tutti i valori negativi)
	Limit      int
	// Recent inverte il filtro sull'età: solo le uscite più giovani di DipSettleDays,
	// senza confronto con la media (hanno troppo poco storico).
	Recent bool
	// Now è la data di riferimento per l'età della stampa.
	Now time.Time
	// PricedAfter scarta i prezzi più vecchi; zero = nessun controllo.
	PricedAfter time.Time
}

// Normalized applica i valori predefiniti e i limiti.
func (f DipFilter) Normalized() DipFilter {
	if f.MinPrice <= 0 {
		f.MinPrice = defaultDipMinPrice
	}
	if f.Limit <= 0 || f.Limit > maxDipLimit {
		f.Limit = defaultDipLimit
	}
	if f.MaxDropPct >= 0 {
		f.MaxDropPct = -0.01 // qualsiasi ribasso effettivo
	}
	if f.Now.IsZero() {
		f.Now = time.Now()
	}
	return f
}

// ReleaseCutoff è l'ultima data di uscita (YYYY-MM-DD) considerata assestata.
func (f DipFilter) ReleaseCutoff() string {
	return f.Now.UTC().AddDate(0, 0, -DipSettleDays).Format("2006-01-02")
}

// MaxBelowAvgPct è la soglia sulla media a 30 giorni. Se si chiedono anche i cali piccoli si allenta di conseguenza.
func (f DipFilter) MaxBelowAvgPct() float64 {
	return max(f.MaxDropPct, DipMinBelowAvgPct)
}

// Matches applica il filtro a una carta. La query MongoDB di ListTopDips deve restare equivalente.
func (f DipFilter) Matches(c Card) bool {
	if !c.Stats.IsCheapest || c.CurrentPrices.EUR < f.MinPrice || c.Stats.DropPct7d > f.MaxDropPct {
		return false
	}
	if !f.PricedAfter.IsZero() && c.UpdatedAt.Before(f.PricedAfter) {
		return false
	}
	if f.Recent {
		return c.ReleasedAt > f.ReleaseCutoff()
	}
	return c.ReleasedAt <= f.ReleaseCutoff() && c.Stats.DropPct30d <= f.MaxBelowAvgPct()
}

// CheapestTracker individua, durante lo stream dell'ETL, la stampa non foil più economica di ogni carta.
type CheapestTracker struct {
	best map[string]cheapestEntry
}

type cheapestEntry struct {
	id  string
	eur float64
}

// NewCheapestTracker crea un tracker vuoto.
func NewCheapestTracker() *CheapestTracker {
	return &CheapestTracker{best: make(map[string]cheapestEntry, 40000)}
}

// Add considera una stampa. A parità di prezzo vince l'ID minore, così il risultato non dipende dall'ordine.
func (t *CheapestTracker) Add(c Card) {
	if c.CurrentPrices.EUR <= 0 {
		return
	}
	key := cheapestKey(c)
	b, ok := t.best[key]
	if !ok || c.CurrentPrices.EUR < b.eur || (c.CurrentPrices.EUR == b.eur && c.ID < b.id) {
		t.best[key] = cheapestEntry{id: c.ID, eur: c.CurrentPrices.EUR}
	}
}

// Mark imposta IsCheapest nelle statistiche appena calcolate.
func (t *CheapestTracker) Mark(stats map[string]CardStats) {
	for _, b := range t.best {
		if st, ok := stats[b.id]; ok {
			st.IsCheapest = true
			stats[b.id] = st
		}
	}
}

func cheapestKey(c Card) string {
	if c.OracleID != "" {
		return c.OracleID
	}
	return "name:" + strings.ToLower(strings.TrimSpace(c.Name))
}
