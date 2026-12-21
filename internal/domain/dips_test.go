package domain

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

var dipsNow = time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC)

func loadProductionDips(t *testing.T) []Card {
	t.Helper()
	raw, err := os.ReadFile("testdata/dips_2026-12-21.psv")
	if err != nil {
		t.Fatal(err)
	}
	num := func(s string) float64 {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	var out []Card
	for line := range strings.Lines(string(raw)) {
		f := strings.Split(strings.TrimSpace(line), "|")
		if strings.HasPrefix(line, "#") || len(f) != 7 {
			continue
		}
		out = append(out, Card{
			Name: f[0], ReleasedAt: f[2], UpdatedAt: dipsNow,
			CurrentPrices: CurrentPrices{EUR: num(f[3])},
			Stats:         CardStats{DropPct7d: num(f[4]), DropPct30d: num(f[5]), IsCheapest: f[1] == f[6]},
		})
	}
	return out
}

func matchingNames(cards []Card, f DipFilter) []string {
	var out []string
	for _, c := range cards {
		if f.Matches(c) {
			out = append(out, c.Name)
		}
	}
	return out
}

func TestDipFilterOnProductionData(t *testing.T) {
	cards := loadProductionDips(t)
	if len(cards) != 38 {
		t.Fatalf("attese 38 carte, lette %d", len(cards))
	}

	got := matchingNames(cards, DipFilter{MaxDropPct: -15, Now: dipsNow}.Normalized())
	want := []string{"Raffine, Scheming Seer", "Darksteel Monolith", "Lord Skitter, Sewer King", "Rin and Seri, Inseparable"}
	if !slices.Equal(got, want) {
		t.Errorf("cali reali:\n got %q\nwant %q", got, want)
	}

	got = matchingNames(cards, DipFilter{MaxDropPct: -15, Now: dipsNow, Recent: true}.Normalized())
	want = []string{"Reverend Mother Jessica", "Paul Atreides, Ducal Heir", "Mohiam, Imperial Truthsayer",
		"Chani, Blade of Sietch Tabr", "Scotty, Chief Engineer", "Devastation", "Spock, Voice of Reason"}
	if !slices.Equal(got, want) {
		t.Errorf("nuove uscite:\n got %q\nwant %q", got, want)
	}
}

func TestDipFilterRules(t *testing.T) {
	good := Card{
		ReleasedAt: "2020-01-01", UpdatedAt: dipsNow, CurrentPrices: CurrentPrices{EUR: 5},
		Stats: CardStats{DropPct7d: -20, DropPct30d: -12, IsCheapest: true},
	}
	f := DipFilter{MaxDropPct: -15, Now: dipsNow, PricedAfter: dipsNow.Add(-DipMaxPriceAge)}.Normalized()
	cases := []struct {
		name string
		edit func(*Card)
		want bool
	}{
		{"calo valido", func(*Card) {}, true},
		{"non è la più economica", func(c *Card) { c.Stats.IsCheapest = false }, false},
		{"uscita 60 giorni fa", func(c *Card) { c.ReleasedAt = "2026-10-22" }, true},
		{"uscita 59 giorni fa", func(c *Card) { c.ReleasedAt = "2026-10-23" }, false},
		{"rientro da un picco", func(c *Card) { c.Stats.DropPct30d = -9 }, false},
		{"prezzo vecchio", func(c *Card) { c.UpdatedAt = dipsNow.Add(-72 * time.Hour) }, false},
		{"sotto il prezzo minimo", func(c *Card) { c.CurrentPrices.EUR = 1.99 }, false},
	}
	for _, tc := range cases {
		c := good
		tc.edit(&c)
		if got := f.Matches(c); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}

	// "Showing All Weekly Drops": anche i cali piccoli, purché sotto la media.
	small := good
	small.Stats.DropPct7d, small.Stats.DropPct30d = -3, -2
	if !(DipFilter{MaxDropPct: -0.01, Now: dipsNow}).Normalized().Matches(small) {
		t.Error("con tutti i cali attivi un -3% deve comparire")
	}
}

func TestCardStatsDoNotMixFinishes(t *testing.T) {
	points := []PricePoint{
		{Date: "2026-12-10", EURFoil: 40},          // prima esisteva solo il prezzo foil
		{Date: "2026-12-14", EUR: 10, EURFoil: 40}, // poi arriva anche il non foil
		{Date: "2026-12-21", EUR: 10, EURFoil: 40},
	}
	st := CalculateCardStats(ReferencePrice{EUR: 10}, points, "2026-09-22", "2026-11-21", "2026-12-14")
	if st.DropPct7d != 0 || st.Avg30dEUR != 10 || st.Max90dEUR != 10 {
		t.Errorf("non foil confrontato con il foil: %+v", st)
	}
	st = CalculateCardStats(ReferencePrice{EUR: 20, Foil: true}, points, "2026-09-22", "2026-11-21", "2026-12-14")
	if st.DropPct7d != -50 {
		t.Errorf("carta solo foil: atteso -50, ottenuto %+v", st)
	}
}

func TestCheapestTracker(t *testing.T) {
	tr := NewCheapestTracker()
	for _, c := range []Card{
		{ID: "b", OracleID: "o", CurrentPrices: CurrentPrices{EUR: 1}},
		{ID: "a", OracleID: "o", CurrentPrices: CurrentPrices{EUR: 1}},
		{ID: "c", OracleID: "o", CurrentPrices: CurrentPrices{EUR: 9}},
		{ID: "foil", OracleID: "o", CurrentPrices: CurrentPrices{EURFoil: 0.5}},
	} {
		tr.Add(c)
	}
	stats := map[string]CardStats{"a": {}, "b": {}, "c": {}, "foil": {}}
	tr.Mark(stats)
	for id, st := range stats {
		if st.IsCheapest != (id == "a") {
			t.Errorf("%s: IsCheapest=%v", id, st.IsCheapest)
		}
	}
}
