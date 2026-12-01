package application

import (
	"context"
	"testing"

	"github.com/gigliofr/deck-drop/internal/adapters/memory"
	"github.com/gigliofr/deck-drop/internal/domain"
)

func TestPreconServiceEvaluateCustomAndCatalog(t *testing.T) {
	ctx := context.Background()
	st := memory.New()

	_ = st.Cards().UpsertBatch(ctx, []domain.Card{
		{
			ID: "c1", OracleID: "o1", Name: "Akroma's Will", SetCode: "lcc", CollectorNumber: "1",
			CurrentPrices: domain.CurrentPrices{EUR: 16.50},
		},
		{
			ID: "c2", OracleID: "o2", Name: "Pantlaza, Sun-Favored", SetCode: "lcc", CollectorNumber: "4",
			CurrentPrices: domain.CurrentPrices{EUR: 4.50},
		},
		{
			ID: "c3", OracleID: "o3", Name: "Chandra's Ignition", SetCode: "lcc", CollectorNumber: "2",
			CurrentPrices: domain.CurrentPrices{EUR: 12.00},
		},
		{
			ID: "c4", OracleID: "o4", Name: "Sol Ring", SetCode: "lcc", CollectorNumber: "3",
			CurrentPrices: domain.CurrentPrices{EUR: 1.20},
		},
	})

	preconSvc := NewPreconService(NewDeckService(st))

	ev, err := preconSvc.EvaluateCustom(ctx, EvaluatePreconInput{
		Name:           "Test Dino Precon",
		SealedPriceEUR: 25.00,
		Decklist:       "1 Pantlaza, Sun-Favored\n1 Akroma's Will\n1 Chandra's Ignition\n1 Sol Ring",
	})
	if err != nil {
		t.Fatalf("EvaluateCustom failed: %v", err)
	}
	// Totale singole = 4.50 + 16.50 + 12.00 + 1.20 = 34.20€; carte >= 2€ = 33.00€ > 25.00€ -> strong_buy!
	if ev.TotalSinglesEUR != 34.20 || ev.CardsOver2EUR != 33.00 {
		t.Fatalf("unexpected totals: singles=%.2f over2=%.2f", ev.TotalSinglesEUR, ev.CardsOver2EUR)
	}
	if ev.Verdict != domain.VerdictStrongBuy {
		t.Fatalf("expected verdict strong_buy, got %s", ev.Verdict)
	}

	catalogList, err := preconSvc.ListEvaluated(ctx)
	if err != nil {
		t.Fatalf("ListEvaluated failed: %v", err)
	}
	if len(catalogList) == 0 {
		t.Fatalf("expected at least 1 evaluated precon from catalog")
	}
}
