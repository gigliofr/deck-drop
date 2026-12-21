package domain

import "time"

// PreconDeck rappresenta un mazzo pre-costruito sigillato (es. Commander Precon) con il suo prezzo di riferimento EUR.
type PreconDeck struct {
	ID                   string    `bson:"_id" json:"id"`
	Name                 string    `bson:"name" json:"name"`
	ReleaseName          string    `bson:"release_name" json:"release_name"`
	SetCode              string    `bson:"set_code" json:"set_code"`
	ReleaseYear          int       `bson:"release_year" json:"release_year"`
	Colors               []string  `bson:"colors" json:"colors"`
	CommanderName        string    `bson:"commander_name" json:"commander_name"`
	SealedPriceEUR       float64   `bson:"sealed_price_eur" json:"sealed_price_eur"`
	CardmarketProductURI string    `bson:"cardmarket_product_uri,omitempty" json:"cardmarket_product_uri,omitempty"`
	Decklist             string    `bson:"decklist" json:"decklist,omitempty"`
	UpdatedAt            time.Time `bson:"updated_at" json:"updated_at"`
}

// PreconTopCard riassume una singola carta "chase" ad alto valore contenuta nel precon.
type PreconTopCard struct {
	Name          string  `json:"name"`
	OracleID      string  `json:"oracle_id"`
	Quantity      int     `json:"quantity"`
	UnitEUR       float64 `json:"unit_eur"`
	LineEUR       float64 `json:"line_eur"`
	ImageURI      string  `json:"image_uri,omitempty"`
	CardmarketURI string  `json:"cardmarket_uri,omitempty"`
}

// PreconVerdict classifica la convenienza del precon sigillato rispetto alle singole carte.
type PreconVerdict string

const (
	VerdictStrongBuy  PreconVerdict = "strong_buy"
	VerdictGoodValue  PreconVerdict = "good_value"
	VerdictFair       PreconVerdict = "fair"
	VerdictOverpriced PreconVerdict = "overpriced"
	// VerdictIncomplete: la lista non è completa o mancano troppi prezzi, quindi nessun giudizio di convenienza.
	VerdictIncomplete PreconVerdict = "incomplete"
)

const (
	// PreconDeckSize è il numero di carte di un mazzo Commander, comandante incluso.
	PreconDeckSize = 100
	// PreconMaxUnpriced è il numero massimo di carte senza prezzo EUR tollerato per dare un verdetto.
	PreconMaxUnpriced = 2
)

// PreconListComplete indica se una lista ha tutte le carte e abbastanza prezzi per confrontarla col sigillato.
func PreconListComplete(listed, priced int) bool {
	return listed == PreconDeckSize && listed-priced <= PreconMaxUnpriced
}

// CountCards somma le quantità di una decklist parsata.
func CountCards(entries []ParsedDeckEntry) int {
	total := 0
	for _, e := range entries {
		total += e.Quantity
	}
	return total
}

// PreconEvaluation confronta il costo sigillato EUR con il valore totale delle singole carte e l'EV realizzabile (>= €2).
// Con Verdict = incomplete i totali sono parziali e spread, ratio e ROI restano a zero.
type PreconEvaluation struct {
	ID                   string          `json:"id"`
	Name                 string          `json:"name"`
	ReleaseName          string          `json:"release_name,omitempty"`
	SetCode              string          `json:"set_code,omitempty"`
	ReleaseYear          int             `json:"release_year,omitempty"`
	Colors               []string        `json:"colors,omitempty"`
	CommanderName        string          `json:"commander_name,omitempty"`
	CommanderImageURI    string          `json:"commander_image_uri,omitempty"`
	CardmarketProductURI string          `json:"cardmarket_product_uri,omitempty"`
	SealedPriceEUR       float64         `json:"sealed_price_eur"`
	TotalSinglesEUR      float64         `json:"total_singles_eur"`
	CardsOver2EUR        float64         `json:"cards_over_2_eur"`
	ListedCards          int             `json:"listed_cards"`
	ResolvedCards        int             `json:"resolved_cards"`
	Unresolved           []string        `json:"unresolved,omitempty"`
	NetSpreadEUR         float64         `json:"net_spread_eur"`
	RealizableSpreadEUR  float64         `json:"realizable_spread_eur"`
	ValueRatio           float64         `json:"value_ratio"`
	ROIPct               float64         `json:"roi_pct"`
	Verdict              PreconVerdict   `json:"verdict"`
	TopCards             []PreconTopCard `json:"top_cards"`
}

// DefaultPreconCatalog fornisce una selezione curata di mazzi Commander pre-costruiti popolari
// valutati dinamicamente sui prezzi EUR correnti delle singole carte Scryfall/Cardmarket.
func DefaultPreconCatalog() []PreconDeck {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	return []PreconDeck{
		{
			ID:                   "blc-squirreled-away",
			Name:                 "Squirreled Away",
			ReleaseName:          "Bloomburrow Commander",
			SetCode:              "blc",
			ReleaseYear:          2024,
			Colors:               []string{"B", "G"},
			CommanderName:        "Hazel of the Rootbloom",
			SealedPriceEUR:       54.90,
			CardmarketProductURI: "https://www.cardmarket.com/en/Magic/Products/Preconstructed-Decks/Bloomburrow-Commander-Squirreled-Away-Deck",
			UpdatedAt:            now,
			Decklist: `Commander
1 Hazel of the Rootbloom
Deck
1 Chatterfang, Squirrel General
1 Saw in Half
1 Swarmyard
1 Skullclamp
1 Beast Within
1 Feed the Swarm
1 Arcane Signet
1 Sol Ring
1 Command Tower
12 Swamp
12 Forest`,
		},
		{
			ID:                   "dsc-endless-punishment",
			Name:                 "Endless Punishment",
			ReleaseName:          "Duskmourn: House of Horror Commander",
			SetCode:              "dsc",
			ReleaseYear:          2024,
			Colors:               []string{"B", "R"},
			CommanderName:        "Valgavoth, Harrower of Souls",
			SealedPriceEUR:       64.90,
			CardmarketProductURI: "https://www.cardmarket.com/en/Magic/Products/Preconstructed-Decks/Duskmourn-House-of-Horror-Commander-Endless-Punishment-Deck",
			UpdatedAt:            now,
			Decklist: `Commander
1 Valgavoth, Harrower of Souls
Deck
1 The Lord of Pain
1 Brash Taunter
1 Blood Artist
1 Blasphemous Act
1 Chaos Warp
1 Rakdos Charm
1 Feed the Swarm
1 Lightning Bolt
1 Thoughtseize
1 Fatal Push
1 Sol Ring
1 Arcane Signet
1 Talisman of Indulgence
1 Command Tower
1 Dragonskull Summit
13 Swamp
12 Mountain`,
		},
		{
			ID:                   "lcc-velociramptor",
			Name:                 "Veloci-ramp-tor",
			ReleaseName:          "The Lost Caverns of Ixalan Commander",
			SetCode:              "lcc",
			ReleaseYear:          2023,
			Colors:               []string{"R", "G", "W"},
			CommanderName:        "Pantlaza, Sun-Favored",
			SealedPriceEUR:       59.90,
			CardmarketProductURI: "https://www.cardmarket.com/en/Magic/Products/Preconstructed-Decks/The-Lost-Caverns-of-Ixalan-Commander-Veloci-ramp-tor-Deck",
			UpdatedAt:            now,
			Decklist: `Commander
1 Pantlaza, Sun-Favored
Deck
1 Akroma's Will
1 Chandra's Ignition
1 Zacama, Primal Calamity
1 Apex Altisaur
1 Rhythm of the Wild
1 Farseek
1 Cultivate
1 Path to Exile
1 Generous Gift
1 Sol Ring
1 Arcane Signet
1 Command Tower
1 Jungle Shrine
1 Canopy Vista
1 Cinder Glade`,
		},
		{
			ID:                   "ltc-hosts-of-mordor",
			Name:                 "The Hosts of Mordor",
			ReleaseName:          "Tales of Middle-earth Commander",
			SetCode:              "ltc",
			ReleaseYear:          2023,
			Colors:               []string{"U", "B", "R"},
			CommanderName:        "Sauron, Lord of the Rings",
			SealedPriceEUR:       58.00,
			CardmarketProductURI: "https://www.cardmarket.com/en/Magic/Products/Preconstructed-Decks/The-Lord-of-the-Rings-Tales-of-Middle-earth-Commander-The-Hosts-of-Mordor-Deck",
			UpdatedAt:            now,
			Decklist: `Commander
1 Sauron, Lord of the Rings
Deck
1 Cavern-Hoard Dragon
1 Reanimate
1 Toxic Deluge
1 Blasphemous Act
1 Orcish Bowmasters
1 Anger
1 Living Death
1 Sol Ring
1 Arcane Signet
1 Command Tower
1 Crumbling Necropolis
1 Sulfur Falls
1 Dragonskull Summit`,
		},
	}
}
