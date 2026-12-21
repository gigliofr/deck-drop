package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gigliofr/deck-drop/internal/adapters/memory"
	"github.com/gigliofr/deck-drop/internal/domain"
)

// countingStore conta le letture dei prezzi e può simulare un guasto del database.
type countingStore struct {
	*memory.Store
	reads int
	fail  bool
}

type countingCards struct {
	domain.CardRepository
	s *countingStore
}

func (s *countingStore) Cards() domain.CardRepository { return countingCards{s.Store.Cards(), s} }

func (c countingCards) FindPricesByNames(ctx context.Context, names []string) ([]domain.Card, error) {
	c.s.reads++
	if c.s.fail {
		return nil, errors.New("database non raggiungibile")
	}
	return c.CardRepository.FindPricesByNames(ctx, names)
}

var preconETL = time.Date(2026, 12, 21, 4, 18, 0, 0, time.UTC)

func setETL(t *testing.T, st domain.Store, at time.Time) {
	t.Helper()
	if err := st.SystemState().SaveETLStatus(context.Background(), domain.ETLStatus{LastSuccessAt: &at}); err != nil {
		t.Fatal(err)
	}
}

func preconStore(t *testing.T) *countingStore {
	t.Helper()
	st := &countingStore{Store: memory.New()}
	card := func(id, name, set, num string, eur, foil float64) domain.Card {
		return domain.Card{
			ID: id, OracleID: "o-" + name, Name: name, SetCode: set, CollectorNumber: num, UpdatedAt: preconETL,
			CurrentPrices: domain.CurrentPrices{EUR: eur, EURFoil: foil},
		}
	}
	stale := card("vecchia", "Sol Ring", "old", "1", 0.01, 0)
	stale.UpdatedAt = preconETL.AddDate(0, 0, -5)
	if err := st.Cards().UpsertBatch(context.Background(), []domain.Card{
		card("p1", "Pantlaza, Sun-Favored", "lcc", "4", 4.50, 9.00),
		card("w1", "Akroma's Will", "lcc", "1", 16.50, 0),
		card("w2", "Akroma's Will", "cmr", "3", 12.00, 30.00), // ristampa più economica
		card("g1", "Beanstalk Giant // Fertile Footsteps", "lcc", "61", 3.00, 0),
		card("s1", "Sol Ring", "lcc", "3", 1.20, 0),
		card("f1", "Forest", "lci", "5", 0.10, 0),
		stale,
	}); err != nil {
		t.Fatal(err)
	}
	setETL(t, st, preconETL)
	return st
}

const preconCore = `1 Pantlaza, Sun-Favored (LCC) 4 *F*
1 Akroma's Will (LCC) 1
1 Beanstalk Giant // Fertile Footsteps (LCC) 61a
1 Sol Ring (LCC) 3
`

func TestPreconRebuildAndResaleAreDistinct(t *testing.T) {
	svc := NewPreconService(preconStore(t), []domain.PreconDeck{
		{ID: "dino", Name: "Dino", CommanderName: "Pantlaza, Sun-Favored", Decklist: preconCore + "96 Forest (LCI) 5"},
	})
	list, err := svc.ListEvaluated(context.Background())
	if err != nil || len(list) != 1 {
		t.Fatalf("lista: %v %v", list, err)
	}
	ev := list[0]
	// Rifarlo: 4.50 + 12.00 (ristampa) + 3.00 + 1.20 + 9.60; il Sol Ring con prezzo vecchio non conta.
	if ev.RebuildCostEUR != 30.30 {
		t.Errorf("costo per rifarlo %.2f, atteso 30.30", ev.RebuildCostEUR)
	}
	// Rivendita: 9.00 (foil) + 16.50 (stampa esatta) + 3.00 (61a -> 61) + 1.20 + 9.60
	if ev.ResaleValueEUR == nil || *ev.ResaleValueEUR != 39.30 {
		t.Errorf("valore di rivendita %v, atteso 39.30", ev.ResaleValueEUR)
	}
	if ev.CardsOver2EUR != 28.50 || ev.TopCards[0].Name != "Akroma's Will" {
		t.Errorf("carte principali: %.2f %+v", ev.CardsOver2EUR, ev.TopCards)
	}
	if ev.Verdict != "" || ev.SealedPriceEUR != 0 || ev.ROIPct != 0 {
		t.Errorf("senza prezzo del sigillato non deve esserci un giudizio: %+v", ev)
	}
}

func TestPreconCatalogIsComputedOncePerETL(t *testing.T) {
	st := preconStore(t)
	svc := NewPreconService(st, []domain.PreconDeck{{ID: "dino", Decklist: preconCore + "96 Forest"}})
	ctx := context.Background()
	for range 3 {
		if out, err := svc.ListEvaluated(ctx); err != nil || len(out) != 1 {
			t.Fatalf("%v %v", out, err)
		}
	}
	if st.reads != 1 {
		t.Fatalf("letture dal database: %d, attesa 1", st.reads)
	}

	st.fail = true
	setETL(t, st, preconETL.Add(24*time.Hour))
	if out, err := svc.ListEvaluated(ctx); err != nil || len(out) != 1 {
		t.Fatalf("con il database giù devono restare i valori precedenti: %v %v", out, err)
	}
	st.fail = false
	if _, err := svc.ListEvaluated(ctx); err != nil || st.reads != 3 {
		t.Fatalf("dopo il guasto si deve ricalcolare: letture %d, err %v", st.reads, err)
	}
}

func TestPreconCatalogPublishesOnlyCompleteLists(t *testing.T) {
	svc := NewPreconService(preconStore(t), []domain.PreconDeck{
		{ID: "corto", Decklist: preconCore},
		{ID: "senza-prezzi", Decklist: preconCore + "80 Forest\n16 Carta Inesistente"},
		{ID: "completo", Decklist: preconCore + "94 Forest\n2 Carta Inesistente"},
	})
	out, err := svc.ListEvaluated(context.Background())
	if err != nil || len(out) != 1 || out[0].ID != "completo" {
		t.Fatalf("attesa solo la lista completa: %+v %v", out, err)
	}
}

func TestPreconEvaluateCustom(t *testing.T) {
	svc := NewPreconService(preconStore(t), nil)
	eval := func(list string) *domain.PreconEvaluation {
		t.Helper()
		ev, err := svc.EvaluateCustom(context.Background(), EvaluatePreconInput{SealedPriceEUR: 25, Decklist: list})
		if err != nil {
			t.Fatal(err)
		}
		return ev
	}

	full := eval(preconCore + "96 Forest (LCI) 5")
	if full.Verdict != domain.VerdictStrongBuy || full.NetSpreadEUR != 5.30 || full.ROIPct != 21.2 {
		t.Errorf("lista completa: %+v", full)
	}
	if plain := eval("1 Akroma's Will\n99 Forest"); plain.ResaleValueEUR != nil || plain.Verdict == domain.VerdictIncomplete {
		t.Errorf("senza stampe indicate il valore di rivendita non si conosce: %+v", plain)
	}
	for name, list := range map[string]string{
		"99 carte": preconCore + "95 Forest", "101 carte": preconCore + "97 Forest",
		"3 senza prezzo": preconCore + "93 Forest\n3 Carta Inesistente",
	} {
		if ev := eval(list); ev.Verdict != domain.VerdictIncomplete || ev.ROIPct != 0 || ev.NetSpreadEUR != 0 {
			t.Errorf("%s: %+v", name, ev)
		}
	}
	if _, err := svc.EvaluateCustom(context.Background(), EvaluatePreconInput{SealedPriceEUR: 25, Decklist: "100 Carta Inesistente"}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("lista sconosciuta: %v", err)
	}
}
