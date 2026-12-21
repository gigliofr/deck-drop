package application

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gigliofr/deck-drop/internal/adapters/memory"
	"github.com/gigliofr/deck-drop/internal/domain"
)

func preconTestService(t *testing.T) *PreconService {
	t.Helper()
	st := memory.New()
	if err := st.Cards().UpsertBatch(context.Background(), []domain.Card{
		{ID: "c1", OracleID: "o1", Name: "Akroma's Will", SetCode: "lcc", CollectorNumber: "1", CurrentPrices: domain.CurrentPrices{EUR: 16.50}},
		{ID: "c2", OracleID: "o2", Name: "Pantlaza, Sun-Favored", SetCode: "lcc", CollectorNumber: "4", CurrentPrices: domain.CurrentPrices{EUR: 4.50}},
		{ID: "c3", OracleID: "o3", Name: "Chandra's Ignition", SetCode: "lcc", CollectorNumber: "2", CurrentPrices: domain.CurrentPrices{EUR: 12.00}},
		{ID: "c4", OracleID: "o4", Name: "Sol Ring", SetCode: "lcc", CollectorNumber: "3", CurrentPrices: domain.CurrentPrices{EUR: 1.20}},
		{ID: "c5", OracleID: "o5", Name: "Forest", SetCode: "lcc", CollectorNumber: "5", CurrentPrices: domain.CurrentPrices{EUR: 0.10}},
	}); err != nil {
		t.Fatal(err)
	}
	return NewPreconService(NewDeckService(st))
}

const preconTestCore = "1 Pantlaza, Sun-Favored\n1 Akroma's Will\n1 Chandra's Ignition\n1 Sol Ring\n"

func TestPreconEvaluateCustomCompleteList(t *testing.T) {
	ev, err := preconTestService(t).EvaluateCustom(context.Background(), EvaluatePreconInput{
		Name: "Test Dino Precon", SealedPriceEUR: 25.00, Decklist: preconTestCore + "96 Forest",
	})
	if err != nil {
		t.Fatalf("EvaluateCustom: %v", err)
	}
	// 4.50 + 16.50 + 12.00 + 1.20 + 96*0.10 = 43.80; carte >= 2€ = 33.00 > 25.00 -> strong_buy
	if ev.TotalSinglesEUR != 43.80 || ev.CardsOver2EUR != 33.00 {
		t.Fatalf("totali inattesi: singles=%.2f over2=%.2f", ev.TotalSinglesEUR, ev.CardsOver2EUR)
	}
	if ev.Verdict != domain.VerdictStrongBuy || ev.ListedCards != 100 || ev.ROIPct != 75.2 {
		t.Fatalf("valutazione inattesa: %+v", ev)
	}
}

func TestPreconNoVerdictWithoutFullPricedList(t *testing.T) {
	svc := preconTestService(t)
	cases := []struct {
		name, list string
		incomplete bool
	}{
		{"4 carte", preconTestCore, true},
		{"99 carte", preconTestCore + "95 Forest", true},
		{"101 carte", preconTestCore + "97 Forest", true},
		{"2 senza prezzo", preconTestCore + "94 Forest\n2 Carta Inesistente", false},
		{"3 senza prezzo", preconTestCore + "93 Forest\n3 Carta Inesistente", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev, err := svc.EvaluateCustom(context.Background(), EvaluatePreconInput{SealedPriceEUR: 25, Decklist: tc.list})
			if err != nil {
				t.Fatal(err)
			}
			if got := ev.Verdict == domain.VerdictIncomplete; got != tc.incomplete {
				t.Fatalf("incomplete=%v, atteso %v (%+v)", got, tc.incomplete, ev)
			}
			if tc.incomplete && (ev.ROIPct != 0 || ev.NetSpreadEUR != 0 || ev.ValueRatio != 0) {
				t.Fatalf("una lista incompleta non deve esporre ROI o spread: %+v", ev)
			}
		})
	}
}

func TestPreconCatalogPublishesOnlyCompleteLists(t *testing.T) {
	svc := preconTestService(t)
	svc.catalog = []domain.PreconDeck{
		{ID: "corto", SealedPriceEUR: 25, Decklist: preconTestCore},
		{ID: "senza-prezzi", SealedPriceEUR: 25, Decklist: preconTestCore + "80 Forest\n16 Carta Inesistente"},
		{ID: "completo", SealedPriceEUR: 25, Decklist: preconTestCore + "96 Forest"},
	}
	out, err := svc.ListEvaluated(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "completo" {
		t.Fatalf("attesa solo la lista completa, ottenuto %+v", out)
	}
}

// Con tutte le carte del catalogo reale a prezzo pieno, ogni precon pubblicato deve avere 100 carte.
func TestDefaultPreconCatalogNeverPublishesPartialLists(t *testing.T) {
	st := memory.New()
	var cards []domain.Card
	seen := map[string]bool{}
	for _, p := range domain.DefaultPreconCatalog() {
		for _, e := range domain.ParseDecklist(p.Decklist) {
			if !seen[strings.ToLower(e.Name)] {
				seen[strings.ToLower(e.Name)] = true
				id := fmt.Sprintf("k%d", len(cards))
				cards = append(cards, domain.Card{ID: id, OracleID: "o" + id, Name: e.Name, CurrentPrices: domain.CurrentPrices{EUR: 5}})
			}
		}
	}
	_ = st.Cards().UpsertBatch(context.Background(), cards)
	out, err := NewPreconService(NewDeckService(st)).ListEvaluated(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range out {
		if ev.ListedCards != domain.PreconDeckSize {
			t.Errorf("%s pubblicato con %d carte", ev.ID, ev.ListedCards)
		}
	}
}
