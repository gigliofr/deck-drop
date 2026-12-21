package memory

import (
	"context"
	"testing"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
)

func TestStoreAutocompleteStatsAndDips(t *testing.T) {
	ctx := context.Background()
	st := New()

	cards := []domain.Card{
		{
			ID:              "bolt-2x2",
			OracleID:        "ora-bolt",
			Name:            "Lightning Bolt",
			SetCode:         "2x2",
			SetName:         "Double Masters 2022",
			CollectorNumber: "117",
			Rarity:          "uncommon",
			CurrentPrices:   domain.CurrentPrices{EUR: 1.80},
			UpdatedAt:       time.Now().UTC(),
		},
		{
			ID:              "bolt-sta",
			OracleID:        "ora-bolt",
			Name:            "Lightning Bolt",
			SetCode:         "sta",
			SetName:         "Strixhaven Mystical Archive",
			CollectorNumber: "42",
			Rarity:          "rare",
			CurrentPrices:   domain.CurrentPrices{EUR: 4.50},
			UpdatedAt:       time.Now().UTC(),
		},
		{
			ID:              "sheoldred-dmu",
			OracleID:        "ora-sheoldred",
			Name:            "Sheoldred, the Apocalypse",
			SetCode:         "dmu",
			SetName:         "Dominaria United",
			CollectorNumber: "107",
			Rarity:          "mythic",
			CurrentPrices:   domain.CurrentPrices{EUR: 51.00},
			UpdatedAt:       time.Now().UTC(),
		},
	}

	if err := st.Cards().UpsertBatch(ctx, cards); err != nil {
		t.Fatalf("UpsertBatch failed: %v", err)
	}

	results, err := st.Cards().SearchAutocomplete(ctx, "lightning", 10)
	if err != nil {
		t.Fatalf("SearchAutocomplete failed: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 grouped oracle result, got %d", len(results))
	}
	if results[0].CheapestEUR != 1.80 || results[0].CheapestPrinting.ScryfallID != "bolt-2x2" {
		t.Fatalf("expected cheapest bolt 1.80 (bolt-2x2), got %+v", results[0])
	}
	if len(results[0].Variants) != 2 {
		t.Fatalf("expected 2 variants, got %d", len(results[0].Variants))
	}

	// Simuliamo serie storica per Sheoldred: da 65€ (7 giorni fa) a 51€ oggi (-21.54%).
	now := time.Date(2026, 11, 30, 4, 0, 0, 0, time.UTC)
	points := []domain.PricePoint{
		{ScryfallID: "sheoldred-dmu", OracleID: "ora-sheoldred", Date: "2026-11-15", EUR: 68.00, RecordedAt: now},
		{ScryfallID: "sheoldred-dmu", OracleID: "ora-sheoldred", Date: "2026-11-23", EUR: 65.00, RecordedAt: now},
		{ScryfallID: "sheoldred-dmu", OracleID: "ora-sheoldred", Date: "2026-11-30", EUR: 51.00, RecordedAt: now},
	}
	if err := st.PriceHistory().UpsertDailyBatch(ctx, points); err != nil {
		t.Fatalf("UpsertDailyBatch failed: %v", err)
	}

	statsMap, err := st.PriceHistory().ComputeStats(ctx, map[string]domain.ReferencePrice{"sheoldred-dmu": {EUR: 51.00}}, "2026-09-01", "2026-10-31", "2026-11-23")
	if err != nil {
		t.Fatalf("ComputeStats failed: %v", err)
	}
	tracker := domain.NewCheapestTracker()
	for _, c := range cards {
		tracker.Add(c)
	}
	tracker.Mark(statsMap)
	if err := st.Cards().UpdateStatsBatch(ctx, statsMap); err != nil {
		t.Fatalf("UpdateStatsBatch failed: %v", err)
	}

	dips, err := st.Cards().ListTopDips(ctx, domain.DipFilter{MinPrice: 2.0, MaxDropPct: -15.0, Limit: 10})
	if err != nil {
		t.Fatalf("ListTopDips failed: %v", err)
	}
	if len(dips) != 1 || dips[0].ID != "sheoldred-dmu" {
		t.Fatalf("expected sheoldred-dmu in top dips, got %+v", dips)
	}
	if dips[0].Stats.DropPct7d != -21.54 {
		t.Fatalf("expected drop -21.54%%, got %.2f%%", dips[0].Stats.DropPct7d)
	}
}
