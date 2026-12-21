package domain

// PreconDeck è un mazzo Commander precostruito con la lista completa, stampe e finiture comprese.
type PreconDeck struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	ReleaseName   string `json:"release_name"`
	SetCode       string `json:"set_code"`
	ReleasedAt    string `json:"released_at"` // YYYY-MM-DD
	CommanderName string `json:"commander_name"`
	// Decklist in formato Arena/Moxfield: "1 Sol Ring (BLC) 129", con "*F*" per le foil.
	Decklist string `json:"decklist"`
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

// PreconMinExactShare è la quota minima di carte con prezzo della stampa esatta per mostrare il valore di rivendita.
const PreconMinExactShare = 0.9

// PreconEvaluation dà i due valori di un precon, che rispondono a domande diverse:
//   - RebuildCostEUR: quanto costa rifarlo comprando le singole nella stampa più economica.
//     Se la scatola costa meno, conviene la scatola;
//   - ResaleValueEUR: quanto valgono le stampe esatte che si trovano nella scatola.
//
// Verdict, spread, ratio e ROI ci sono solo se si conosce il prezzo del sigillato e la lista è completa.
type PreconEvaluation struct {
	ID                   string  `json:"id"`
	Name                 string  `json:"name"`
	ReleaseName          string  `json:"release_name,omitempty"`
	SetCode              string  `json:"set_code,omitempty"`
	ReleasedAt           string  `json:"released_at,omitempty"`
	CommanderName        string  `json:"commander_name,omitempty"`
	CommanderImageURI    string  `json:"commander_image_uri,omitempty"`
	CardmarketProductURI string  `json:"cardmarket_product_uri,omitempty"`
	RebuildCostEUR       float64 `json:"rebuild_cost_eur"`
	// ResaleValueEUR è assente se troppe stampe esatte non hanno un prezzo.
	ResaleValueEUR *float64        `json:"resale_value_eur,omitempty"`
	CardsOver2EUR  float64         `json:"cards_over_2_eur"`
	ListedCards    int             `json:"listed_cards"`
	ResolvedCards  int             `json:"resolved_cards"`
	Unresolved     []string        `json:"unresolved,omitempty"`
	SealedPriceEUR float64         `json:"sealed_price_eur,omitempty"`
	NetSpreadEUR   float64         `json:"net_spread_eur,omitempty"`
	ValueRatio     float64         `json:"value_ratio,omitempty"`
	ROIPct         float64         `json:"roi_pct,omitempty"`
	Verdict        PreconVerdict   `json:"verdict,omitempty"`
	TopCards       []PreconTopCard `json:"top_cards"`
}

// PreconCardLine è una carta del precon con i due prezzi a confronto.
type PreconCardLine struct {
	Name            string  `json:"name"`
	OracleID        string  `json:"oracle_id,omitempty"` // vuoto se la carta non ha un prezzo attuale
	Quantity        int     `json:"quantity"`
	SetCode         string  `json:"set_code"`
	CollectorNumber string  `json:"collector_number"`
	IsFoil          bool    `json:"is_foil,omitempty"`
	CheapestEUR     float64 `json:"cheapest_eur,omitempty"`
	// ExactEUR è il prezzo della stampa contenuta nella scatola; assente se non è noto.
	ExactEUR float64 `json:"exact_eur,omitempty"`
}

// PreconDetail è la valutazione di un precon con la lista completa.
type PreconDetail struct {
	PreconEvaluation
	Cards []PreconCardLine `json:"cards"`
}
