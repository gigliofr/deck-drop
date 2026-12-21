package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
)

// seedDevData popola lo store in-memory in APP_ENV=development con carte staple reali
// e 30 giorni di storico simulato, così l'interfaccia web è subito esplorabile senza attendere il download Scryfall.
func seedDevData(ctx context.Context, st domain.Store, log *slog.Logger) {
	now := time.Now().UTC()
	demoCards := []domain.Card{
		{
			ID: "928a1ebe-6859-4c9b-908c-2807a49575c9", OracleID: "ora-sheoldred",
			Name: "Sheoldred, the Apocalypse", SetCode: "dmu", SetName: "Dominaria United", CollectorNumber: "107",
			Rarity: "mythic", TypeLine: "Legendary Creature — Phyrexian Praetor", ManaCost: "{2}{B}{B}",
			ImageURI:      "https://cards.scryfall.io/normal/front/d/6/d67be074-cdd4-41d9-ac89-0a0456c4e4b2.jpg",
			CardmarketURI: "https://www.cardmarket.com/en/Magic/Products/Singles/Dominaria-United/Sheoldred-the-Apocalypse",
			ScryfallURI:   "https://scryfall.com/card/dmu/107/sheoldred-the-apocalypse",
			CurrentPrices: domain.CurrentPrices{EUR: 54.90, EURFoil: 68.00, USD: 69.50},
			Stats:         domain.CardStats{Avg30dEUR: 66.40, Min90dEUR: 54.90, Max90dEUR: 74.00, DropPct7d: -19.26, DropPct30d: -17.32},
			UpdatedAt:     now,
		},
		{
			ID: "b0faa7f2-b547-42c4-a810-839da50dadfe", OracleID: "ora-one-ring",
			Name: "The One Ring", SetCode: "ltr", SetName: "The Lord of the Rings: Tales of Middle-earth", CollectorNumber: "246",
			Rarity: "mythic", TypeLine: "Legendary Artifact", ManaCost: "{4}",
			ImageURI:      "https://cards.scryfall.io/normal/front/d/5/d5806e68-1054-458e-866d-1f2470f682b2.jpg",
			CardmarketURI: "https://www.cardmarket.com/en/Magic/Products/Singles/The-Lord-of-the-Rings-Tales-of-Middle-earth/The-One-Ring",
			ScryfallURI:   "https://scryfall.com/card/ltr/246/the-one-ring",
			CurrentPrices: domain.CurrentPrices{EUR: 48.50, EURFoil: 62.00, USD: 58.00},
			Stats:         domain.CardStats{Avg30dEUR: 64.20, Min90dEUR: 48.50, Max90dEUR: 82.00, DropPct7d: -24.80, DropPct30d: -24.45},
			UpdatedAt:     now,
		},
		{
			ID: "maha-blb-100", OracleID: "ora-maha",
			Name: "Maha, Its Feathers Night", SetCode: "blb", SetName: "Bloomburrow", CollectorNumber: "100",
			Rarity: "mythic", TypeLine: "Legendary Creature — Elemental Bird", ManaCost: "{3}{B}{B}",
			ImageURI:      "https://cards.scryfall.io/normal/front/c/f/cf3320ec-c4e8-405a-982d-e009c58c9e21.jpg",
			CardmarketURI: "https://www.cardmarket.com/en/Magic/Products/Singles/Bloomburrow/Maha-Its-Feathers-Night",
			ScryfallURI:   "https://scryfall.com/card/blb/100/maha-its-feathers-night",
			CurrentPrices: domain.CurrentPrices{EUR: 14.80, EURFoil: 19.50, USD: 17.20},
			Stats:         domain.CardStats{Avg30dEUR: 18.60, Min90dEUR: 14.80, Max90dEUR: 24.00, DropPct7d: -18.68, DropPct30d: -20.43},
			UpdatedAt:     now,
		},
		{
			ID: "orcish-bowmasters-ltr", OracleID: "ora-bowmasters",
			Name: "Orcish Bowmasters", SetCode: "ltr", SetName: "The Lord of the Rings: Tales of Middle-earth", CollectorNumber: "103",
			Rarity: "rare", TypeLine: "Creature — Orc Archer", ManaCost: "{1}{B}",
			ImageURI:      "https://cards.scryfall.io/normal/front/7/c/7c024bd2-fd76-4511-a9fb-a0b9c220b20c.jpg",
			CardmarketURI: "https://www.cardmarket.com/en/Magic/Products/Singles/The-Lord-of-the-Rings-Tales-of-Middle-earth/Orcish-Bowmasters",
			ScryfallURI:   "https://scryfall.com/card/ltr/103/orcish-bowmasters",
			CurrentPrices: domain.CurrentPrices{EUR: 32.00, EURFoil: 41.00, USD: 39.00},
			Stats:         domain.CardStats{Avg30dEUR: 39.10, Min90dEUR: 32.00, Max90dEUR: 45.00, DropPct7d: -16.88, DropPct30d: -18.16},
			UpdatedAt:     now,
		},
		{
			ID: "bolt-2x2", OracleID: "ora-bolt",
			Name: "Lightning Bolt", SetCode: "2x2", SetName: "Double Masters 2022", CollectorNumber: "117",
			Rarity: "uncommon", TypeLine: "Instant", ManaCost: "{R}",
			ImageURI:      "https://cards.scryfall.io/normal/front/f/2/f29ba16f-c8fb-42fe-aabf-87089cb214a7.jpg",
			CardmarketURI: "https://www.cardmarket.com/en/Magic/Products/Singles/Double-Masters-2022/Lightning-Bolt",
			ScryfallURI:   "https://scryfall.com/card/2x2/117/lightning-bolt",
			CurrentPrices: domain.CurrentPrices{EUR: 1.45, EURFoil: 2.80, USD: 1.90},
			Stats:         domain.CardStats{Avg30dEUR: 1.55, Min90dEUR: 1.35, Max90dEUR: 1.90, DropPct7d: -6.45},
			UpdatedAt:     now,
		},
		{
			ID: "bolt-sta", OracleID: "ora-bolt",
			Name: "Lightning Bolt", SetCode: "sta", SetName: "Strixhaven Mystical Archive", CollectorNumber: "42",
			Rarity: "rare", TypeLine: "Instant", ManaCost: "{R}",
			ImageURI:      "https://cards.scryfall.io/normal/front/c/e/ce711943-c1a1-43a0-8b89-8d169cfb8e06.jpg",
			CardmarketURI: "https://www.cardmarket.com/en/Magic/Products/Singles/Strixhaven-Mystical-Archive/Lightning-Bolt",
			CurrentPrices: domain.CurrentPrices{EUR: 3.90, EURFoil: 9.50, USD: 4.50},
			Stats:         domain.CardStats{Avg30dEUR: 4.10, Min90dEUR: 3.70, Max90dEUR: 4.80, DropPct7d: -4.88},
			UpdatedAt:     now,
		},
		{
			ID: "fatal-push-2xm", OracleID: "ora-push",
			Name: "Fatal Push", SetCode: "2xm", SetName: "Double Masters", CollectorNumber: "93",
			Rarity: "uncommon", TypeLine: "Instant", ManaCost: "{B}",
			ImageURI:      "https://cards.scryfall.io/normal/front/6/e/6e9d8fe4-fd9b-4923-92bf-7dd6b8fa02e7.jpg",
			CardmarketURI: "https://www.cardmarket.com/en/Magic/Products/Singles/Double-Masters/Fatal-Push",
			CurrentPrices: domain.CurrentPrices{EUR: 2.20, EURFoil: 4.50, USD: 3.10},
			Stats:         domain.CardStats{Avg30dEUR: 2.75, Min90dEUR: 2.15, Max90dEUR: 3.40, DropPct7d: -18.52},
			UpdatedAt:     now,
		},
		{
			ID: "thoughtseize-2xm", OracleID: "ora-thoughtseize",
			Name: "Thoughtseize", SetCode: "2xm", SetName: "Double Masters", CollectorNumber: "109",
			Rarity: "rare", TypeLine: "Sorcery", ManaCost: "{B}",
			ImageURI:      "https://cards.scryfall.io/normal/front/b/2/b281a308-ab6b-47b6-bec7-632c9aaecede.jpg",
			CardmarketURI: "https://www.cardmarket.com/en/Magic/Products/Singles/Double-Masters/Thoughtseize",
			CurrentPrices: domain.CurrentPrices{EUR: 11.90, EURFoil: 18.00, USD: 15.00},
			Stats:         domain.CardStats{Avg30dEUR: 14.50, Min90dEUR: 11.90, Max90dEUR: 16.80, DropPct7d: -16.20},
			UpdatedAt:     now,
		},
		{
			ID: "swamp-fdn", OracleID: "ora-swamp",
			Name: "Swamp", SetCode: "fdn", SetName: "Foundations", CollectorNumber: "276",
			Rarity: "common", TypeLine: "Basic Land — Swamp",
			ImageURI:      "https://cards.scryfall.io/normal/front/0/4/040d064e-b023-4750-afeb-1f58e36bc4ab.jpg",
			CardmarketURI: "https://www.cardmarket.com/en/Magic/Products/Singles/Foundations/Swamp",
			CurrentPrices: domain.CurrentPrices{EUR: 0.05},
			Stats:         domain.CardStats{Avg30dEUR: 0.05, Min90dEUR: 0.05, Max90dEUR: 0.08},
			UpdatedAt:     now,
		},
		// Carte chase per il catalogo Precon EV in modalità sviluppo locale
		{
			ID: "hazel-blc", OracleID: "ora-hazel",
			Name: "Hazel of the Rootbloom", SetCode: "blc", SetName: "Bloomburrow Commander", CollectorNumber: "2",
			Rarity: "mythic", TypeLine: "Legendary Creature — Squirrel Druid",
			ImageURI:      "https://cards.scryfall.io/normal/front/1/2/1269ca79-907e-4932-9e77-a9a5d2929060.jpg",
			CardmarketURI: "https://www.cardmarket.com/en/Magic/Products/Singles/Bloomburrow-Commander/Hazel-of-the-Rootbloom",
			CurrentPrices: domain.CurrentPrices{EUR: 6.80},
			Stats:         domain.CardStats{Avg30dEUR: 7.40, Min90dEUR: 6.50, Max90dEUR: 9.00, DropPct7d: -8.10},
			UpdatedAt:     now,
		},
		{
			ID: "chatterfang-mh2", OracleID: "ora-chatterfang",
			Name: "Chatterfang, Squirrel General", SetCode: "mh2", SetName: "Modern Horizons 2", CollectorNumber: "151",
			Rarity: "mythic", TypeLine: "Legendary Creature — Squirrel Warrior",
			ImageURI:      "https://cards.scryfall.io/normal/front/1/7/1785cf85-1ac0-4246-9b89-1a8221a8e1b2.jpg",
			CardmarketURI: "https://www.cardmarket.com/en/Magic/Products/Singles/Modern-Horizons-2/Chatterfang-Squirrel-General",
			CurrentPrices: domain.CurrentPrices{EUR: 8.90},
			Stats:         domain.CardStats{Avg30dEUR: 9.50, Min90dEUR: 8.50, Max90dEUR: 12.00},
			UpdatedAt:     now,
		},
		{
			ID: "saw-in-half-unf", OracleID: "ora-saw-in-half",
			Name: "Saw in Half", SetCode: "blc", SetName: "Bloomburrow Commander", CollectorNumber: "85",
			Rarity: "rare", TypeLine: "Instant",
			CurrentPrices: domain.CurrentPrices{EUR: 28.50},
			Stats:         domain.CardStats{Avg30dEUR: 31.00, Min90dEUR: 26.00, Max90dEUR: 35.00, DropPct7d: -8.06},
			UpdatedAt:     now,
		},
		{
			ID: "swarmyard-tsr", OracleID: "ora-swarmyard",
			Name: "Swarmyard", SetCode: "blc", SetName: "Bloomburrow Commander", CollectorNumber: "180",
			Rarity: "rare", TypeLine: "Land",
			CurrentPrices: domain.CurrentPrices{EUR: 11.40},
			Stats:         domain.CardStats{Avg30dEUR: 12.00, Min90dEUR: 10.50, Max90dEUR: 14.00},
			UpdatedAt:     now,
		},
		{
			ID: "skullclamp-cmm", OracleID: "ora-skullclamp",
			Name: "Skullclamp", SetCode: "blc", SetName: "Bloomburrow Commander", CollectorNumber: "210",
			Rarity: "uncommon", TypeLine: "Artifact — Equipment",
			CurrentPrices: domain.CurrentPrices{EUR: 6.20},
			Stats:         domain.CardStats{Avg30dEUR: 6.40, Min90dEUR: 5.80, Max90dEUR: 7.20},
			UpdatedAt:     now,
		},
		{
			ID: "valgavoth-dsc", OracleID: "ora-valgavoth",
			Name: "Valgavoth, Harrower of Souls", SetCode: "dsc", SetName: "Duskmourn Commander", CollectorNumber: "6",
			Rarity: "mythic", TypeLine: "Legendary Creature — Elder Demon",
			ImageURI:      "https://cards.scryfall.io/normal/front/8/d/8d7c1f6c-3466-4c6f-a511-eef5b8fb119f.jpg",
			CardmarketURI: "https://www.cardmarket.com/en/Magic/Products/Singles/Duskmourn-House-of-Horror-Commander/Valgavoth-Harrower-of-Souls",
			CurrentPrices: domain.CurrentPrices{EUR: 19.50},
			Stats:         domain.CardStats{Avg30dEUR: 22.00, Min90dEUR: 18.00, Max90dEUR: 26.00},
			UpdatedAt:     now,
		},
		{
			ID: "lord-of-pain-dsc", OracleID: "ora-lord-pain",
			Name: "The Lord of Pain", SetCode: "dsc", SetName: "Duskmourn Commander", CollectorNumber: "3",
			Rarity: "mythic", TypeLine: "Legendary Creature — Human Assassin",
			CurrentPrices: domain.CurrentPrices{EUR: 24.00},
			Stats:         domain.CardStats{Avg30dEUR: 26.50, Min90dEUR: 21.00, Max90dEUR: 29.00},
			UpdatedAt:     now,
		},
		{
			ID: "pantlaza-lcc", OracleID: "ora-pantlaza",
			Name: "Pantlaza, Sun-Favored", SetCode: "lcc", SetName: "Lost Caverns of Ixalan Commander", CollectorNumber: "4",
			Rarity: "mythic", TypeLine: "Legendary Creature — Dinosaur",
			ImageURI:      "https://cards.scryfall.io/normal/front/2/5/2524645e-b066-4351-885b-10faa8d819d7.jpg",
			CurrentPrices: domain.CurrentPrices{EUR: 4.90},
			Stats:         domain.CardStats{Avg30dEUR: 5.20, Min90dEUR: 4.50, Max90dEUR: 6.50},
			UpdatedAt:     now,
		},
		{
			ID: "akromas-will-lcc", OracleID: "ora-akroma-will",
			Name: "Akroma's Will", SetCode: "lcc", SetName: "Lost Caverns of Ixalan Commander", CollectorNumber: "125",
			Rarity: "rare", TypeLine: "Instant",
			CurrentPrices: domain.CurrentPrices{EUR: 16.90},
			Stats:         domain.CardStats{Avg30dEUR: 17.80, Min90dEUR: 15.00, Max90dEUR: 19.50},
			UpdatedAt:     now,
		},
		{
			ID: "chandras-ignition-lcc", OracleID: "ora-chandra-ig",
			Name: "Chandra's Ignition", SetCode: "lcc", SetName: "Lost Caverns of Ixalan Commander", CollectorNumber: "220",
			Rarity: "rare", TypeLine: "Sorcery",
			CurrentPrices: domain.CurrentPrices{EUR: 14.20},
			Stats:         domain.CardStats{Avg30dEUR: 15.00, Min90dEUR: 13.00, Max90dEUR: 16.50},
			UpdatedAt:     now,
		},
		{
			ID: "zacama-lcc", OracleID: "ora-zacama",
			Name: "Zacama, Primal Calamity", SetCode: "lcc", SetName: "Lost Caverns of Ixalan Commander", CollectorNumber: "296",
			Rarity: "mythic", TypeLine: "Legendary Creature — Elder Dinosaur",
			CurrentPrices: domain.CurrentPrices{EUR: 8.50},
			Stats:         domain.CardStats{Avg30dEUR: 9.00, Min90dEUR: 7.90, Max90dEUR: 10.50},
			UpdatedAt:     now,
		},
		{
			ID: "sauron-ltc", OracleID: "ora-sauron-cmd",
			Name: "Sauron, Lord of the Rings", SetCode: "ltc", SetName: "Tales of Middle-earth Commander", CollectorNumber: "4",
			Rarity: "mythic", TypeLine: "Legendary Creature — Avatar Horror",
			ImageURI:      "https://cards.scryfall.io/normal/front/f/c/fc53dec0-79fe-4f6f-9d5b-cf298588f08c.jpg",
			CurrentPrices: domain.CurrentPrices{EUR: 5.50},
			Stats:         domain.CardStats{Avg30dEUR: 6.00, Min90dEUR: 5.00, Max90dEUR: 7.00},
			UpdatedAt:     now,
		},
		{
			ID: "cavern-hoard-ltc", OracleID: "ora-cavern-dragon",
			Name: "Cavern-Hoard Dragon", SetCode: "ltc", SetName: "Tales of Middle-earth Commander", CollectorNumber: "31",
			Rarity: "rare", TypeLine: "Creature — Dragon",
			CurrentPrices: domain.CurrentPrices{EUR: 24.50},
			Stats:         domain.CardStats{Avg30dEUR: 26.00, Min90dEUR: 22.00, Max90dEUR: 28.00},
			UpdatedAt:     now,
		},
		{
			ID: "reanimate-ltc", OracleID: "ora-reanimate",
			Name: "Reanimate", SetCode: "ltc", SetName: "Tales of Middle-earth Commander", CollectorNumber: "206",
			Rarity: "rare", TypeLine: "Sorcery",
			CurrentPrices: domain.CurrentPrices{EUR: 9.80},
			Stats:         domain.CardStats{Avg30dEUR: 10.50, Min90dEUR: 9.00, Max90dEUR: 12.00},
			UpdatedAt:     now,
		},
		{
			ID: "toxic-deluge-ltc", OracleID: "ora-toxic-deluge",
			Name: "Toxic Deluge", SetCode: "ltc", SetName: "Tales of Middle-earth Commander", CollectorNumber: "209",
			Rarity: "rare", TypeLine: "Sorcery",
			CurrentPrices: domain.CurrentPrices{EUR: 7.40},
			Stats:         domain.CardStats{Avg30dEUR: 8.10, Min90dEUR: 6.90, Max90dEUR: 9.50},
			UpdatedAt:     now,
		},
		{
			ID: "sol-ring-cmm", OracleID: "ora-sol-ring",
			Name: "Sol Ring", SetCode: "cmm", SetName: "Commander Masters", CollectorNumber: "410",
			Rarity: "uncommon", TypeLine: "Artifact",
			CurrentPrices: domain.CurrentPrices{EUR: 1.25},
			Stats:         domain.CardStats{Avg30dEUR: 1.30, Min90dEUR: 1.10, Max90dEUR: 1.50},
			UpdatedAt:     now,
		},
		{
			ID: "arcane-signet-cmm", OracleID: "ora-arcane-signet",
			Name: "Arcane Signet", SetCode: "cmm", SetName: "Commander Masters", CollectorNumber: "367",
			Rarity: "common", TypeLine: "Artifact",
			CurrentPrices: domain.CurrentPrices{EUR: 0.70},
			Stats:         domain.CardStats{Avg30dEUR: 0.75, Min90dEUR: 0.60, Max90dEUR: 0.90},
			UpdatedAt:     now,
		},
	}

	tracker := domain.NewCheapestTracker()
	stats := make(map[string]domain.CardStats, len(demoCards))
	for _, c := range demoCards {
		tracker.Add(c)
		if avg := c.Stats.Avg30dEUR; avg > 0 {
			c.Stats.DropPct30d = domain.RoundEUR((c.CurrentPrices.EUR - avg) / avg * 100)
		}
		stats[c.ID] = c.Stats
	}
	tracker.Mark(stats)
	_ = st.Cards().UpsertBatch(ctx, demoCards)
	_ = st.Cards().UpdateStatsBatch(ctx, stats)

	var points []domain.PricePoint
	for _, c := range demoCards {
		if c.CurrentPrices.EUR < 0.50 {
			continue
		}
		startPrice := c.Stats.Avg30dEUR * 1.06
		if startPrice <= 0 {
			startPrice = c.CurrentPrices.EUR
		}
		for dayOffset := 29; dayOffset >= 0; dayOffset-- {
			d := now.AddDate(0, 0, -dayOffset)
			progress := float64(29-dayOffset) / 29.0
			interpolated := domain.RoundEUR(startPrice + (c.CurrentPrices.EUR-startPrice)*progress)
			points = append(points, domain.PricePoint{
				ScryfallID: c.ID,
				OracleID:   c.OracleID,
				Date:       d.Format("2006-01-02"),
				EUR:        interpolated,
				RecordedAt: d,
			})
		}
	}
	_ = st.PriceHistory().UpsertDailyBatch(ctx, points)
	_ = st.SystemState().SaveETLStatus(ctx, domain.ETLStatus{
		LastRunAt:        &now,
		LastSuccessAt:    &now,
		CardsProcessed:   len(demoCards),
		CardsStored:      len(demoCards),
		SnapshotsWritten: len(points),
		SourceUpdatedAt:  "demo-seed",
	})
	log.Info("seed sviluppo completato", "cards", len(demoCards), "history_points", len(points))
}
