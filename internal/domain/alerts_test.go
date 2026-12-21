package domain

import (
	"testing"
	"time"
)

// Simula giorni consecutivi: per ogni prezzo si indica se deve partire un avviso.
func TestWatchlistEvaluateOverTime(t *testing.T) {
	type day struct {
		price  float64
		notify bool
	}
	cases := []struct {
		name string
		days []day
	}{
		{"sotto soglia avvisa una volta sola", []day{{12, false}, {9.5, true}, {9.5, false}, {9.4, false}, {9.6, false}}},
		{"nuovo calo netto", []day{{10, true}, {9.1, false}, {9, true}, {8.2, false}, {8.1, true}}},
		{"oscillazione attorno alla soglia", []day{{9.9, true}, {10.1, false}, {9.9, false}, {10.3, false}, {9.95, false}}},
		{"risale e poi scende di nuovo", []day{{9.9, true}, {10.4, false}, {10.1, false}, {9.9, true}}},
		{"mai sotto soglia", []day{{10.01, false}, {50, false}}},
	}
	for _, tc := range cases {
		wl := Watchlist{TargetPriceEUR: 10, LastKnownPriceEUR: 20}
		for i, d := range tc.days {
			notify, next := wl.Evaluate(d.price, time.Now())
			if notify != d.notify {
				t.Errorf("%s, giorno %d (€%.2f): avviso=%v, atteso %v", tc.name, i+1, d.price, notify, d.notify)
			}
			wl.LastKnownPriceEUR, wl.LastAlertedAt, wl.LastAlertedPriceEUR = next.LastKnownPriceEUR, next.LastAlertedAt, next.LastAlertedPriceEUR
		}
	}
}

func TestWatchlistEvaluateAlertsSentBeforeThisVersion(t *testing.T) {
	yesterday := time.Now().Add(-24 * time.Hour)
	wl := Watchlist{TargetPriceEUR: 10, LastKnownPriceEUR: 9, LastAlertedAt: &yesterday}
	notify, next := wl.Evaluate(9, time.Now())
	if notify || next.LastAlertedPriceEUR != 9 {
		t.Errorf("già avvisato ieri a 9: avviso=%v stato=%+v", notify, next)
	}
	if notify, _ := wl.Evaluate(8, time.Now()); !notify {
		t.Error("un altro calo oltre il 10% deve avvisare")
	}
}

func TestCheapestPrice(t *testing.T) {
	cards := []Card{
		{ID: "a", CurrentPrices: CurrentPrices{EUR: 2, EURFoil: 9}},
		{ID: "b", CurrentPrices: CurrentPrices{EUR: 5, EURFoil: 6}},
	}
	if c, p, ok := CheapestPrice(cards, false); !ok || c.ID != "a" || p != 2 {
		t.Errorf("non foil: %s %.2f", c.ID, p)
	}
	if c, p, ok := CheapestPrice(cards, true); !ok || c.ID != "b" || p != 6 {
		t.Errorf("foil: %s %.2f", c.ID, p)
	}
	if _, _, ok := CheapestPrice([]Card{{CurrentPrices: CurrentPrices{EUR: 2}}}, true); ok {
		t.Error("senza prezzo foil non deve ripiegare sul non foil")
	}
}
