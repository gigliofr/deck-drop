package application

import (
	"context"
	"testing"
	"time"

	"github.com/gigliofr/deck-drop/internal/adapters/memory"
	"github.com/gigliofr/deck-drop/internal/domain"
)

func TestDeckParserAndAnalyzerCheapestVsExactSet(t *testing.T) {
	ctx := context.Background()
	st := memory.New()

	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	cards := []domain.Card{
		{
			ID:              "bolt-2x2",
			OracleID:        "ora-bolt",
			Name:            "Lightning Bolt",
			SetCode:         "2x2",
			SetName:         "Double Masters 2022",
			CollectorNumber: "117",
			Rarity:          "uncommon",
			CurrentPrices:   domain.CurrentPrices{EUR: 1.50},
		},
		{
			ID:              "bolt-sta",
			OracleID:        "ora-bolt",
			Name:            "Lightning Bolt",
			SetCode:         "sta",
			SetName:         "Strixhaven Mystical Archive",
			CollectorNumber: "42",
			Rarity:          "rare",
			CurrentPrices:   domain.CurrentPrices{EUR: 5.00, EURFoil: 12.00},
		},
		{
			ID:              "maha-blb",
			OracleID:        "ora-maha",
			Name:            "Maha, Its Feathers Night",
			SetCode:         "blb",
			SetName:         "Bloomburrow",
			CollectorNumber: "100",
			Rarity:          "mythic",
			CurrentPrices:   domain.CurrentPrices{EUR: 18.00},
		},
		{
			ID:              "fire-ice-mh2",
			OracleID:        "ora-fire-ice",
			Name:            "Fire // Ice",
			SetCode:         "mh2",
			SetName:         "Modern Horizons 2",
			CollectorNumber: "290",
			Rarity:          "uncommon",
			CurrentPrices:   domain.CurrentPrices{EUR: 0.40},
		},
	}
	if err := st.Cards().UpsertBatch(ctx, cards); err != nil {
		t.Fatalf("UpsertBatch failed: %v", err)
	}

	_ = st.PriceHistory().UpsertDailyBatch(ctx, []domain.PricePoint{
		{ScryfallID: "bolt-2x2", OracleID: "ora-bolt", Date: "2026-11-20", EUR: 2.00, RecordedAt: now},
		{ScryfallID: "maha-blb", OracleID: "ora-maha", Date: "2026-11-20", EUR: 22.00, RecordedAt: now},
		{ScryfallID: "bolt-2x2", OracleID: "ora-bolt", Date: "2026-11-30", EUR: 1.50, RecordedAt: now},
		{ScryfallID: "maha-blb", OracleID: "ora-maha", Date: "2026-11-30", EUR: 18.00, RecordedAt: now},
	})

	svc := NewDeckService(st)
	svc.now = func() time.Time { return now }

	rawDeck := `
Deck
4x Lightning Bolt (STA) 42 *F*
1 Maha, Its Feathers Night (BLB) 100 [Threat]
2 Fire / Ice

Maybeboard
1 Black Lotus

Sideboard
1 Unknown Mythic Card
`

	// 1. Modalità cheapest_printing: ignora STA foil (12€) e sceglie 2X2 (1.50€ * 4 = 6.00€) + Maha (18.00€) + Fire // Ice (0.80€) = 24.80€.
	cheapOut, err := svc.Analyze(ctx, AnalyzeDeckInput{
		Decklist:    rawDeck,
		PricingMode: domain.ModeCheapestPrinting,
	})
	if err != nil {
		t.Fatalf("Analyze cheapest failed: %v", err)
	}
	if cheapOut.TotalEUR != 24.80 {
		t.Fatalf("expected cheapest total 24.80€, got %.2f€", cheapOut.TotalEUR)
	}
	if cheapOut.TotalCards != 7 {
		t.Fatalf("expected 7 resolved cards (excluding Maybeboard & Unknown), got %d", cheapOut.TotalCards)
	}
	if len(cheapOut.Unresolved) != 1 || cheapOut.Unresolved[0] != "Unknown Mythic Card" {
		t.Fatalf("expected Unknown Mythic Card in unresolved, got %+v", cheapOut.Unresolved)
	}
	if cheapOut.CostDrivers[0].Name != "Maha, Its Feathers Night" {
		t.Fatalf("expected Maha as #1 cost driver, got %s", cheapOut.CostDrivers[0].Name)
	}
	if len(cheapOut.History30d) != 2 || cheapOut.History30d[0].TotalEUR != 30.80 {
		t.Fatalf("expected 30d history starting at 30.80€ (4*2 + 22 + 2*0.40), got %+v", cheapOut.History30d)
	}

	// 2. Modalità exact_set: rispetta STA #42 *F* (12.00€ * 4 = 48.00€) + Maha (18.00€) + Fire // Ice (0.80€) = 66.80€.
	exactOut, err := svc.Analyze(ctx, AnalyzeDeckInput{
		Decklist:    rawDeck,
		PricingMode: domain.ModeExactSet,
	})
	if err != nil {
		t.Fatalf("Analyze exact_set failed: %v", err)
	}
	if exactOut.TotalEUR != 66.80 {
		t.Fatalf("expected exact_set total 66.80€, got %.2f€", exactOut.TotalEUR)
	}
}
