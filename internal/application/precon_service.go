package application

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/gigliofr/deck-drop/internal/domain"
)

// EvaluatePreconInput è il payload per valutare qualsiasi mazzo sigillato custom su POST /api/v1/precons/evaluate.
type EvaluatePreconInput struct {
	Name           string  `json:"name"`
	SealedPriceEUR float64 `json:"sealed_price_eur"`
	Decklist       string  `json:"decklist"`
}

// PreconService confronta il prezzo sigillato dei mazzi pre-costruiti con il valore di mercato delle singole carte.
type PreconService struct {
	deckSvc *DeckService
	catalog []domain.PreconDeck
}

// NewPreconService crea un PreconService inizializzato con il catalogo precon di riferimento.
func NewPreconService(deckSvc *DeckService) *PreconService {
	return &PreconService{
		deckSvc: deckSvc,
		catalog: domain.DefaultPreconCatalog(),
	}
}

// ListEvaluated valuta tutti i precon del catalogo rispetto ai prezzi EUR correnti,
// ordinandoli dal miglior ROI % (più sottovalutati rispetto alle singole carte).
// I precon con lista incompleta o troppi prezzi mancanti non vengono pubblicati.
func (s *PreconService) ListEvaluated(ctx context.Context) ([]domain.PreconEvaluation, error) {
	out := make([]domain.PreconEvaluation, 0, len(s.catalog))
	for _, p := range s.catalog {
		// Controllo sulla sola lista: evita query al DB per precon che verrebbero comunque scartati.
		if domain.CountCards(domain.ParseDecklist(p.Decklist)) != domain.PreconDeckSize {
			continue
		}
		ev, err := s.evaluatePreconDeck(ctx, p)
		if err != nil {
			// Se il DB non contiene ancora nessuna carta di uno specifico precon, lo saltiamo senza fallire la pagina.
			continue
		}
		if ev.Verdict == domain.VerdictIncomplete {
			continue
		}
		out = append(out, *ev)
	}

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].ROIPct > out[j].ROIPct
	})
	return out, nil
}

// EvaluateCustom calcola al volo EV totale, carte >= €2.00, spread e verdetto per qualsiasi lista + prezzo sigillato.
func (s *PreconService) EvaluateCustom(ctx context.Context, in EvaluatePreconInput) (*domain.PreconEvaluation, error) {
	if in.SealedPriceEUR <= 0 {
		return nil, fmt.Errorf("%w: sealed_price_eur deve essere maggiore di zero", domain.ErrInvalidInput)
	}
	if strings.TrimSpace(in.Decklist) == "" {
		return nil, fmt.Errorf("%w: decklist obbligatoria", domain.ErrInvalidInput)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "Custom Sealed Precon"
	}

	return s.evaluatePreconDeck(ctx, domain.PreconDeck{
		ID:             "custom",
		Name:           name,
		SealedPriceEUR: in.SealedPriceEUR,
		Decklist:       in.Decklist,
	})
}

func (s *PreconService) evaluatePreconDeck(ctx context.Context, p domain.PreconDeck) (*domain.PreconEvaluation, error) {
	analysis, err := s.deckSvc.Analyze(ctx, AnalyzeDeckInput{
		Decklist:    p.Decklist,
		PricingMode: domain.ModeCheapestPrinting,
	})
	if err != nil {
		return nil, err
	}

	var over2EUR float64
	var cmdImage string
	cmdLower := strings.ToLower(strings.TrimSpace(p.CommanderName))

	for _, item := range analysis.Items {
		if item.UnitEUR >= 2.00 {
			over2EUR += item.LineEUR
		}
		if cmdImage == "" && cmdLower != "" && strings.EqualFold(item.Name, p.CommanderName) {
			cmdImage = item.ImageURI
		}
	}
	if cmdImage == "" && len(analysis.CostDrivers) > 0 {
		cmdImage = analysis.CostDrivers[0].ImageURI
	}

	over2EUR = domain.RoundEUR(over2EUR)
	sealed := domain.RoundEUR(p.SealedPriceEUR)
	totalSingles := analysis.TotalEUR
	listed := domain.CountCards(domain.ParseDecklist(p.Decklist))

	verdict := domain.VerdictIncomplete
	var netSpread, realizableSpread, ratio, roiPct float64
	if domain.PreconListComplete(listed, analysis.TotalCards) {
		netSpread = domain.RoundEUR(totalSingles - sealed)
		realizableSpread = domain.RoundEUR(over2EUR - sealed)
		if sealed > 0 {
			ratio = domain.RoundEUR(totalSingles / sealed)
			roiPct = domain.RoundEUR(((totalSingles - sealed) / sealed) * 100)
		}
		verdict = classifyVerdict(sealed, over2EUR, roiPct)
	}

	topCards := make([]domain.PreconTopCard, 0, len(analysis.CostDrivers))
	for _, drv := range analysis.CostDrivers {
		topCards = append(topCards, domain.PreconTopCard{
			Name:          drv.Name,
			OracleID:      drv.OracleID,
			Quantity:      drv.Quantity,
			UnitEUR:       drv.UnitEUR,
			LineEUR:       drv.LineEUR,
			ImageURI:      drv.ImageURI,
			CardmarketURI: drv.CardmarketURI,
		})
	}

	return &domain.PreconEvaluation{
		ID:                   p.ID,
		Name:                 p.Name,
		ReleaseName:          p.ReleaseName,
		SetCode:              strings.ToUpper(p.SetCode),
		ReleaseYear:          p.ReleaseYear,
		Colors:               p.Colors,
		CommanderName:        p.CommanderName,
		CommanderImageURI:    cmdImage,
		CardmarketProductURI: p.CardmarketProductURI,
		SealedPriceEUR:       sealed,
		TotalSinglesEUR:      totalSingles,
		CardsOver2EUR:        over2EUR,
		ListedCards:          listed,
		ResolvedCards:        analysis.TotalCards,
		Unresolved:           analysis.Unresolved,
		NetSpreadEUR:         netSpread,
		RealizableSpreadEUR:  realizableSpread,
		ValueRatio:           ratio,
		ROIPct:               roiPct,
		Verdict:              verdict,
		TopCards:             topCards,
	}, nil
}

func classifyVerdict(sealedEUR, over2EUR, roiPct float64) domain.PreconVerdict {
	if over2EUR >= sealedEUR || roiPct >= 40.0 {
		return domain.VerdictStrongBuy
	}
	if roiPct >= 12.0 {
		return domain.VerdictGoodValue
	}
	if roiPct >= -15.0 {
		return domain.VerdictFair
	}
	return domain.VerdictOverpriced
}
