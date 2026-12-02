package application

import (
	"bytes"
	"compress/gzip"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gigliofr/deck-drop/internal/adapters/memory"
	"github.com/gigliofr/deck-drop/internal/domain"
)

func TestETLServiceStreamingFiltersStatsAndHook(t *testing.T) {
	ctx := context.Background()
	st := memory.New()

	day1 := time.Date(2026, 11, 23, 4, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 11, 30, 4, 0, 0, 0, time.UTC)
	currentNow := day1

	hookCalled := 0
	etl := NewETLService(st, nil, ETLOptions{
		MinHistoryEUR: 0.50,
		BatchSize:     2,
		Now:           func() time.Time { return currentNow },
		OnComplete: func(context.Context) error {
			hookCalled++
			return nil
		},
	})

	payloadDay1 := `[
		{
			"id": "card-ragavan",
			"oracle_id": "ora-ragavan",
			"name": "Ragavan, Nimble Pilferer",
			"set": "mh2",
			"set_name": "Modern Horizons 2",
			"set_type": "draft_innovation",
			"collector_number": "138",
			"rarity": "mythic",
			"layout": "normal",
			"digital": false,
			"image_uris": {"normal": "https://img.scryfall.example/ragavan.jpg"},
			"scryfall_uri": "https://scryfall.com/card/mh2/138",
			"purchase_uris": {"cardmarket": "https://www.cardmarket.com/en/Magic/Products/Singles/Modern-Horizons-2/Ragavan"},
			"prices": {"eur": "40.00", "eur_foil": "55.00", "usd": "45.00"}
		},
		{
			"id": "card-fable-dfc",
			"oracle_id": "ora-fable",
			"name": "Fable of the Mirror-Breaker // Reflection of Kiki-Jiki",
			"set": "neo",
			"set_name": "Kamigawa: Neon Dynasty",
			"set_type": "expansion",
			"collector_number": "141",
			"rarity": "rare",
			"layout": "transform",
			"digital": false,
			"card_faces": [
				{"name": "Fable of the Mirror-Breaker", "mana_cost": "{2}{R}", "type_line": "Enchantment — Saga", "image_uris": {"normal": "https://img.scryfall.example/fable-front.jpg"}},
				{"name": "Reflection of Kiki-Jiki", "type_line": "Enchantment Creature", "image_uris": {"normal": "https://img.scryfall.example/fable-back.jpg"}}
			],
			"prices": {"eur": "15.00"}
		},
		{
			"id": "card-penny",
			"oracle_id": "ora-penny",
			"name": "Giant Growth",
			"set": "fdn",
			"set_name": "Foundations",
			"set_type": "core",
			"collector_number": "100",
			"rarity": "common",
			"layout": "normal",
			"digital": false,
			"prices": {"eur": "0.10"}
		},
		{
			"id": "card-digital",
			"oracle_id": "ora-digital",
			"name": "Arena Only Card",
			"set": "ymkm",
			"digital": true,
			"prices": {"eur": "5.00"}
		},
		{
			"id": "card-token",
			"oracle_id": "ora-token",
			"name": "Treasure",
			"set": "tneo",
			"layout": "token",
			"set_type": "token",
			"digital": false,
			"prices": {"eur": "0.80"}
		}
	]`

	status1, err := etl.RunFromReader(ctx, strings.NewReader(payloadDay1), "2026-11-23T04:00:00Z")
	if err != nil {
		t.Fatalf("day1 ETL failed: %v", err)
	}
	if status1.CardsProcessed != 5 || status1.CardsStored != 3 {
		t.Fatalf("expected 5 processed / 3 stored, got %+v", status1)
	}
	// Solo Ragavan (40€) e Fable (15€) hanno eur >= 0.50; Giant Growth (0.10€) è esclusa da price_history!
	if status1.SnapshotsWritten != 2 {
		t.Fatalf("expected 2 snapshots written (>=0.50€), got %d", status1.SnapshotsWritten)
	}

	// Verifica estrazione immagine carta bifronte (DFC)
	fable, err := st.Cards().GetByScryfallID(ctx, "card-fable-dfc")
	if err != nil {
		t.Fatalf("expected DFC card stored: %v", err)
	}
	if fable.ImageURI != "https://img.scryfall.example/fable-front.jpg" || fable.BackImageURI != "https://img.scryfall.example/fable-back.jpg" {
		t.Fatalf("unexpected DFC images: front=%q back=%q", fable.ImageURI, fable.BackImageURI)
	}

	// Giorno 2 (+7 giorni): Ragavan scende da 40€ a 30€ (-25.00%).
	currentNow = day2
	payloadDay2 := `[
		{
			"id": "card-ragavan",
			"oracle_id": "ora-ragavan",
			"name": "Ragavan, Nimble Pilferer",
			"set": "mh2",
			"set_name": "Modern Horizons 2",
			"set_type": "draft_innovation",
			"collector_number": "138",
			"rarity": "mythic",
			"layout": "normal",
			"digital": false,
			"prices": {"eur": "30.00", "eur_foil": "52.00"}
		}
	]`
	if _, err := etl.RunFromReader(ctx, strings.NewReader(payloadDay2), "2026-11-30T04:00:00Z"); err != nil {
		t.Fatalf("day2 ETL failed: %v", err)
	}
	if hookCalled != 2 {
		t.Fatalf("expected OnComplete hook called twice, got %d", hookCalled)
	}

	dips, err := st.Cards().ListTopDips(ctx, domain.DipFilter{MinPrice: 2.0, MaxDropPct: -15.0, Limit: 5})
	if err != nil {
		t.Fatalf("ListTopDips failed: %v", err)
	}
	if len(dips) != 1 || dips[0].ID != "card-ragavan" || dips[0].Stats.DropPct7d != -25.0 {
		t.Fatalf("expected Ragavan with -25%% drop, got %+v", dips)
	}

	// Verifica formato Scryfall 2026: archivio compresso .jsonl.gz (un JSON per riga senza parentesi quadre).
	jsonlRaw := `{"id":"card-sol-ring","oracle_id":"ora-sol","name":"Sol Ring","set":"cmm","set_name":"Commander Masters","collector_number":"410","rarity":"uncommon","layout":"normal","digital":false,"prices":{"eur":"1.35"}}` + "\n" +
		`{"id":"card-bolt-jsonl","oracle_id":"ora-bolt","name":"Lightning Bolt","set":"2x2","set_name":"Double Masters 2022","collector_number":"117","rarity":"uncommon","layout":"normal","digital":false,"prices":{"eur":"1.60"}}` + "\n"
	var gzBuf bytes.Buffer
	gzw := gzip.NewWriter(&gzBuf)
	_, _ = gzw.Write([]byte(jsonlRaw))
	_ = gzw.Close()

	statusGZ, err := etl.RunFromReader(ctx, &gzBuf, "2026-12-01T04:00:00Z")
	if err != nil {
		t.Fatalf("gzipped JSONL ETL failed: %v", err)
	}
	if statusGZ.CardsProcessed != 2 || statusGZ.CardsStored != 2 {
		t.Fatalf("expected 2 JSONL.gz cards stored, got %+v", statusGZ)
	}
}
