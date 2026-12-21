package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gigliofr/deck-drop/internal/adapters/memory"
	"github.com/gigliofr/deck-drop/internal/domain"
)

type fakeSender struct {
	sent []string
	err  error
}

func (f *fakeSender) SendMessage(_ context.Context, _, text string) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, text)
	return nil
}

type alertWorld struct {
	t      *testing.T
	st     *memory.Store
	sender *fakeSender
	svc    *AlertService
	day    time.Time
}

func newAlertWorld(t *testing.T) *alertWorld {
	st, sender := memory.New(), &fakeSender{}
	return &alertWorld{t, st, sender, NewAlertService(st, sender, "", nil), time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC)}
}

func priced(id, oracle string, eur, foil float64) domain.Card {
	return domain.Card{ID: id, OracleID: oracle, Name: "Carta " + oracle, CurrentPrices: domain.CurrentPrices{EUR: eur, EURFoil: foil}}
}

// etl simula l'aggiornamento di un giorno: si aggiornano solo le carte indicate, le altre restano vecchie.
func (w *alertWorld) etl(cards ...domain.Card) {
	w.t.Helper()
	w.day = w.day.AddDate(0, 0, 1)
	for i := range cards {
		cards[i].UpdatedAt = w.day
	}
	if err := w.st.Cards().UpsertBatch(context.Background(), cards); err != nil {
		w.t.Fatal(err)
	}
	setETL(w.t, w.st, w.day)
}

func (w *alertWorld) evaluate() int {
	w.t.Helper()
	_, n, err := w.svc.EvaluateAll(context.Background())
	if err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *alertWorld) alert(target float64, items ...domain.WatchlistItem) domain.Watchlist {
	w.t.Helper()
	wl, err := w.svc.Create(context.Background(), CreateAlertInput{TelegramChatID: "1", Name: "Mazzo", TargetPriceEUR: target, Items: items})
	if err != nil {
		w.t.Fatal(err)
	}
	return *wl
}

func (w *alertWorld) saved() domain.Watchlist {
	list, _ := w.svc.ListByChatID(context.Background(), "1")
	return list[0]
}

func TestAlertPausesWhenACardLosesItsPrice(t *testing.T) {
	w := newAlertWorld(t)
	w.etl(priced("a", "oa", 30, 0), priced("b", "ob", 20, 0))
	w.alert(40, domain.WatchlistItem{OracleID: "oa", CardName: "Carta A"}, domain.WatchlistItem{OracleID: "ob", CardName: "Carta B"})

	// "b" non riceve più prezzi: dopo 48 ore il totale sarebbe 30, sotto la soglia di 40.
	for range 4 {
		w.etl(priced("a", "oa", 30, 0))
		if w.evaluate() != 0 {
			t.Fatal("avviso falso: una carta senza prezzo non è un ribasso")
		}
	}
	if s := w.saved(); len(s.MissingCards) != 1 || s.MissingCards[0] != "Carta B" || s.LastKnownPriceEUR != 50 {
		t.Fatalf("stato in pausa inatteso: %+v", s)
	}

	w.etl(priced("a", "oa", 30, 0), priced("b", "ob", 5, 0))
	if w.evaluate() != 1 || len(w.saved().MissingCards) != 0 {
		t.Fatal("quando il prezzo torna l'alert deve riprendere")
	}
}

func TestAlertIgnoresStalePrices(t *testing.T) {
	w := newAlertWorld(t)
	w.etl(priced("old", "o", 1, 0), priced("new", "o", 10, 0))
	for range 3 {
		w.etl(priced("new", "o", 10, 0))
	}
	if wl := w.alert(5, domain.WatchlistItem{OracleID: "o"}); wl.LastKnownPriceEUR != 10 {
		t.Fatalf("usato un prezzo vecchio: %.2f", wl.LastKnownPriceEUR)
	}
	if w.evaluate() != 0 {
		t.Fatal("avviso partito da un prezzo vecchio")
	}
}

func TestAlertExactPrintingNeverFallsBackToCheapest(t *testing.T) {
	w := newAlertWorld(t)
	w.etl(priced("special", "o", 50, 0), priced("common", "o", 1, 0))
	w.alert(40, domain.WatchlistItem{OracleID: "o", ScryfallID: "special"})
	for range 3 {
		w.etl(priced("common", "o", 1, 0))
	}
	if w.evaluate() != 0 {
		t.Fatal("la stampa economica è stata scambiata per un crollo di quella scelta")
	}
}

func TestAlertRepeatsOnlyOnNewDropAndRetriesFailedSends(t *testing.T) {
	w := newAlertWorld(t)
	w.etl(priced("a", "o", 12, 0))
	w.alert(10, domain.WatchlistItem{OracleID: "o"})

	w.etl(priced("a", "o", 9, 0))
	w.sender.err = errors.New("telegram non raggiungibile")
	if w.evaluate() != 0 {
		t.Fatal("un invio fallito non conta come avviso")
	}
	w.sender.err = nil
	for i, want := range []int{1, 0, 0} {
		w.etl(priced("a", "o", 9, 0))
		if got := w.evaluate(); got != want {
			t.Fatalf("giorno %d: %d avvisi, attesi %d", i+1, got, want)
		}
	}
	w.etl(priced("a", "o", 8, 0))
	if w.evaluate() != 1 || len(w.sender.sent) != 2 || !strings.Contains(w.sender.sent[1], "8.00") {
		t.Fatalf("un nuovo calo oltre il 10%% deve avvisare: %v", w.sender.sent)
	}
}

func TestAlertOnFoilDeckMatchesAnalyzerTotal(t *testing.T) {
	w := newAlertWorld(t)
	card := priced("a", "o", 3, 30)
	card.Name, card.SetCode, card.CollectorNumber = "Sol Ring", "cmm", "410"
	w.etl(card)
	for mode, want := range map[domain.PricingMode]float64{domain.ModeExactSet: 30, domain.ModeCheapestPrinting: 3} {
		out, err := NewDeckService(w.st).Analyze(context.Background(), AnalyzeDeckInput{Decklist: "1 Sol Ring (CMM) 410 *F*", PricingMode: mode})
		if err != nil || out.TotalEUR != want {
			t.Fatalf("%s: %+v %v", mode, out, err)
		}
		if wl := w.alert(want-1, out.WatchlistItems...); wl.LastKnownPriceEUR != want {
			t.Fatalf("%s: l'alert parte da %.2f, il totale mostrato è %.2f", mode, wl.LastKnownPriceEUR, want)
		}
	}
	if w.evaluate() != 0 {
		t.Fatal("avviso falso sul prezzo non foil")
	}
}

func TestCreateAlertRejectsCardsWithoutPrice(t *testing.T) {
	w := newAlertWorld(t)
	w.etl(priced("a", "o", 3, 0))
	_, err := w.svc.Create(context.Background(), CreateAlertInput{TelegramChatID: "1", Name: "x", TargetPriceEUR: 1,
		Items: []domain.WatchlistItem{{OracleID: "o"}, {OracleID: "ignota", CardName: "Ignota"}}})
	if !errors.Is(err, domain.ErrInvalidInput) || !strings.Contains(err.Error(), "Ignota") {
		t.Fatalf("atteso un errore che nomina la carta: %v", err)
	}
}

func TestAnalyzerPrefersFreshPricesAndFlagsOldOnes(t *testing.T) {
	w := newAlertWorld(t)
	named := func(c domain.Card, name string) domain.Card { c.Name = name; return c }
	w.etl(named(priced("old", "o", 1, 0), "Sol Ring"), named(priced("only", "p", 7, 0), "Counterspell"))
	for range 3 {
		w.etl(named(priced("new", "o", 10, 0), "Sol Ring"))
	}
	out, err := NewDeckService(w.st).Analyze(context.Background(), AnalyzeDeckInput{Decklist: "1 Sol Ring\n1 Counterspell"})
	if err != nil || out.TotalEUR != 17 {
		t.Fatalf("totale inatteso: %+v %v", out, err)
	}
	if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "Counterspell") {
		t.Fatalf("atteso un avviso sul prezzo vecchio: %v", out.Warnings)
	}
}
