package domain

import "time"

const (
	// AlertRepeatDropPct: dopo un avviso se ne manda un altro solo se il prezzo cala ancora di questa quota.
	AlertRepeatDropPct = 10.0
	// AlertRearmPct: l'alert si riattiva quando il prezzo supera la soglia di questa quota.
	// Senza margine, un prezzo che oscilla attorno alla soglia farebbe partire un avviso ogni volta.
	AlertRearmPct = 3.0
)

// WatchlistEvaluation è l'esito di una valutazione, da salvare per intero.
type WatchlistEvaluation struct {
	LastKnownPriceEUR   float64
	LastAlertedAt       *time.Time
	LastAlertedPriceEUR float64
	MissingCards        []string
}

// alertedPrice è il prezzo dell'ultimo avviso ancora valido, 0 se l'alert è pronto.
func (w Watchlist) alertedPrice() float64 {
	if w.LastAlertedPriceEUR > 0 {
		return w.LastAlertedPriceEUR
	}
	// Alert avvisati prima che il prezzo venisse salvato: se sono ancora sotto soglia non vanno ripetuti.
	if w.LastAlertedAt != nil && w.LastKnownPriceEUR > 0 && w.LastKnownPriceEUR <= w.TargetPriceEUR {
		return w.LastKnownPriceEUR
	}
	return 0
}

// Evaluate decide se avvisare al prezzo indicato e restituisce lo stato da salvare se l'avviso riesce.
func (w Watchlist) Evaluate(priceEUR float64, now time.Time) (notify bool, next WatchlistEvaluation) {
	last := w.alertedPrice()
	next = WatchlistEvaluation{LastKnownPriceEUR: priceEUR, LastAlertedAt: w.LastAlertedAt, LastAlertedPriceEUR: last}

	switch {
	case priceEUR > w.TargetPriceEUR*(1+AlertRearmPct/100):
		next.LastAlertedPriceEUR = 0
	case priceEUR <= w.TargetPriceEUR && (last == 0 || priceEUR <= last*(1-AlertRepeatDropPct/100)):
		notify = true
		next.LastAlertedAt, next.LastAlertedPriceEUR = &now, priceEUR
	}
	return notify, next
}

// CheapestPrice sceglie la stampa più economica nella finitura richiesta.
// Per le non foil vale EffectiveEUR, perché alcune carte esistono solo foil.
func CheapestPrice(cards []Card, foil bool) (Card, float64, bool) {
	var best Card
	var bestPrice float64
	sorted := append([]Card(nil), cards...)
	SortPrintingsCheapestFirst(sorted)
	if !foil {
		if len(sorted) == 0 || sorted[0].EffectiveEUR() <= 0 {
			return Card{}, 0, false
		}
		return sorted[0], sorted[0].EffectiveEUR(), true
	}
	for _, c := range sorted {
		if p := c.CurrentPrices.EURFoil; p > 0 && (bestPrice == 0 || p < bestPrice) {
			best, bestPrice = c, p
		}
	}
	return best, bestPrice, bestPrice > 0
}
