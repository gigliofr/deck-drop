package domain

import (
	"math"
	"sort"
	"strings"
)

// RoundEUR arrotonda un importo in euro a 2 cifre decimali.
func RoundEUR(v float64) float64 {
	return math.Round(v*100) / 100
}

// CalculateCardStats calcola avg_30d_eur, min_90d_eur, max_90d_eur, drop_pct_7d e drop_pct_30d
// partendo dal prezzo attuale e dalla serie storica ordinata o non ordinata di una stampa.
// Confronta sempre la stessa finitura del prezzo attuale: mescolare foil e non foil creerebbe cali o rialzi finti.
func CalculateCardStats(current ReferencePrice, points []PricePoint, since90d, since30d, since7d string) CardStats {
	currentEUR := current.EUR
	var (
		sum30   float64
		count30 int
		min90   float64
		max90   float64
		has90   bool

		ref7dDate string
		ref7dEUR  float64
	)

	if currentEUR > 0 {
		min90 = currentEUR
		max90 = currentEUR
		has90 = true
	}

	// Cerchiamo per il calcolo 7d il punto storico più vicino a <= since7d,
	// oppure (se lo storico ha meno di 7 giorni) il punto più vecchio disponibile < oggi.
	var oldestDate string
	var oldestEUR float64

	for _, p := range points {
		price := p.EUR
		if current.Foil {
			price = p.EURFoil
		}
		if price <= 0 {
			continue
		}

		if p.Date >= since90d {
			if !has90 || price < min90 {
				min90 = price
			}
			if !has90 || price > max90 {
				max90 = price
			}
			has90 = true
		}

		if p.Date >= since30d {
			sum30 += price
			count30++
		}

		if p.Date <= since7d {
			if ref7dDate == "" || p.Date > ref7dDate {
				ref7dDate = p.Date
				ref7dEUR = price
			}
		}

		if oldestDate == "" || p.Date < oldestDate {
			oldestDate = p.Date
			oldestEUR = price
		}
	}

	var stats CardStats
	if has90 {
		stats.Min90dEUR = RoundEUR(min90)
		stats.Max90dEUR = RoundEUR(max90)
	}

	if count30 > 0 {
		stats.Avg30dEUR = RoundEUR(sum30 / float64(count30))
	} else if currentEUR > 0 {
		stats.Avg30dEUR = RoundEUR(currentEUR)
	}

	baseline7d := ref7dEUR
	if baseline7d <= 0 && oldestEUR > 0 {
		baseline7d = oldestEUR
	}
	if currentEUR > 0 && baseline7d > 0 {
		stats.DropPct7d = RoundEUR(((currentEUR - baseline7d) / baseline7d) * 100)
	}

	if currentEUR > 0 && stats.Avg30dEUR > 0 {
		stats.DropPct30d = RoundEUR(((currentEUR - stats.Avg30dEUR) / stats.Avg30dEUR) * 100)
	}

	return stats
}

// GroupCardsForSearch raggruppa le stampe per oracle_id ordinando le varianti
// dalla più economica (EUR > 0) e restituendo al massimo limit risultati.
func GroupCardsForSearch(cards []Card, query string, limit int) []CardSearchResult {
	if limit <= 0 {
		limit = 15
	}
	qLower := strings.ToLower(strings.TrimSpace(query))

	type group struct {
		oracleID string
		name     string
		typeLine string
		manaCost string
		cards    []Card
	}

	groupsMap := make(map[string]*group)
	order := make([]string, 0)

	for _, c := range cards {
		oid := c.OracleID
		if oid == "" {
			oid = c.NameLower
		}
		g, ok := groupsMap[oid]
		if !ok {
			g = &group{
				oracleID: c.OracleID,
				name:     c.Name,
				typeLine: c.TypeLine,
				manaCost: c.ManaCost,
			}
			groupsMap[oid] = g
			order = append(order, oid)
		}
		g.cards = append(g.cards, c)
	}

	// Ordina i gruppi: exact match -> prefix match -> alfabetico.
	sort.SliceStable(order, func(i, j int) bool {
		gi, gj := groupsMap[order[i]], groupsMap[order[j]]
		ni, nj := strings.ToLower(gi.name), strings.ToLower(gj.name)
		ei, ej := ni == qLower, nj == qLower
		if ei != ej {
			return ei
		}
		pi, pj := strings.HasPrefix(ni, qLower), strings.HasPrefix(nj, qLower)
		if pi != pj {
			return pi
		}
		return ni < nj
	})

	if len(order) > limit {
		order = order[:limit]
	}

	results := make([]CardSearchResult, 0, len(order))
	for _, oid := range order {
		g := groupsMap[oid]
		SortPrintingsCheapestFirst(g.cards)

		variants := make([]CardSearchVariant, 0, len(g.cards))
		for _, c := range g.cards {
			variants = append(variants, CardSearchVariant{
				ScryfallID:      c.ID,
				SetCode:         strings.ToUpper(c.SetCode),
				SetName:         c.SetName,
				CollectorNumber: c.CollectorNumber,
				Rarity:          c.Rarity,
				EUR:             c.CurrentPrices.EUR,
				EURFoil:         c.CurrentPrices.EURFoil,
				ImageURI:        c.ImageURI,
				CardmarketURI:   c.CardmarketURI,
			})
		}

		cheapest := variants[0]
		cheapestEUR := cheapest.EUR
		if cheapestEUR <= 0 {
			cheapestEUR = cheapest.EURFoil
		}

		results = append(results, CardSearchResult{
			OracleID:         g.oracleID,
			Name:             g.name,
			TypeLine:         g.typeLine,
			ManaCost:         g.manaCost,
			CheapestEUR:      cheapestEUR,
			CheapestPrinting: cheapest,
			Variants:         variants,
		})
	}

	return results
}

// SortPrintingsCheapestFirst ordina le stampe mettendo prima quelle con prezzo EUR non-foil > 0 crescente,
// poi quelle solo EUR foil > 0 crescente, infine quelle senza prezzo EUR.
func SortPrintingsCheapestFirst(cards []Card) {
	sort.SliceStable(cards, func(i, j int) bool {
		ci, cj := cards[i], cards[j]
		hasEURi, hasEURj := ci.CurrentPrices.EUR > 0, cj.CurrentPrices.EUR > 0
		if hasEURi != hasEURj {
			return hasEURi
		}
		if hasEURi && ci.CurrentPrices.EUR != cj.CurrentPrices.EUR {
			return ci.CurrentPrices.EUR < cj.CurrentPrices.EUR
		}
		effI, effJ := ci.EffectiveEUR(), cj.EffectiveEUR()
		if (effI > 0) != (effJ > 0) {
			return effI > 0
		}
		if effI != effJ {
			return effI < effJ
		}
		return ci.SetCode < cj.SetCode
	})
}
