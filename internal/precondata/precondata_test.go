package precondata

import (
	"slices"
	"testing"

	"github.com/gigliofr/deck-drop/internal/domain"
)

func TestCatalogHasOnlyCompleteDecks(t *testing.T) {
	decks, err := Catalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(decks) < 180 {
		t.Fatalf("catalogo troppo corto: %d precon", len(decks))
	}
	ids := map[string]bool{}
	for _, d := range decks {
		if ids[d.ID] {
			t.Errorf("ID duplicato: %s", d.ID)
		}
		ids[d.ID] = true
		entries := domain.ParseDecklist(d.Decklist)
		if n := domain.CountCards(entries); n != domain.PreconDeckSize {
			t.Errorf("%s ha %d carte", d.ID, n)
		}
		if d.Name == "" || d.CommanderName == "" || d.ReleasedAt == "" {
			t.Errorf("%s: dati mancanti %+v", d.ID, d)
		}
		for _, e := range entries {
			if e.SetCode == "" || e.CollectorNumber == "" {
				t.Errorf("%s: stampa non riconosciuta in %q", d.ID, e.RawLine)
			}
		}
	}
	if !slices.IsSortedFunc(decks, func(a, b domain.PreconDeck) int { return -cmpString(a.ReleasedAt, b.ReleasedAt) }) {
		t.Error("catalogo non ordinato dal più recente")
	}
}

func cmpString(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Confronto con la lista pubblicata: le due carte che il vecchio catalogo aveva aggiunto non ci sono.
func TestSquirreledAwayMatchesPublishedList(t *testing.T) {
	decks, _ := Catalog()
	i := slices.IndexFunc(decks, func(d domain.PreconDeck) bool { return d.ID == "blc-squirreled-away" })
	if i < 0 {
		t.Fatal("Squirreled Away assente")
	}
	qty := map[string]int{}
	for _, e := range domain.ParseDecklist(decks[i].Decklist) {
		qty[e.Name] += e.Quantity
	}
	for name, want := range map[string]int{
		"Hazel of the Rootbloom": 1, "Chatterfang, Squirrel General": 1, "Academy Manufactor": 1,
		"Swamp": 8, "Forest": 9, "Beast Within": 0, "Feed the Swarm": 0,
	} {
		if qty[name] != want {
			t.Errorf("%s: %d copie, attese %d", name, qty[name], want)
		}
	}
}
