// Command precons rigenera internal/precondata/precons.json con le liste dei precon Commander.
//
//	go run ./cmd/precons              # scarica la fonte
//	go run ./cmd/precons -in file.json
//
// La fonte è github.com/taw/magic-preconstructed-decks-data, la stessa da cui MTGJSON ricava i suoi mazzi.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
)

const sourceURL = "https://raw.githubusercontent.com/taw/magic-preconstructed-decks-data/master/decks_v2.json"

type sourceCard struct {
	Name    string `json:"name"`
	SetCode string `json:"set_code"`
	Number  string `json:"number"`
	Foil    bool   `json:"foil"`
	Count   int    `json:"count"`
}

type sourceDeck struct {
	Name        string       `json:"name"`
	Type        string       `json:"type"`
	SetCode     string       `json:"set_code"`
	SetName     string       `json:"set_name"`
	ReleaseDate string       `json:"release_date"`
	Commander   []sourceCard `json:"commander"`
	Cards       []sourceCard `json:"cards"`
}

func main() {
	in := flag.String("in", "", "file decks_v2.json locale (vuoto = scarica la fonte)")
	out := flag.String("out", "internal/precondata/precons.json", "file da scrivere")
	flag.Parse()
	if err := run(*in, *out); err != nil {
		fmt.Fprintln(os.Stderr, "precons:", err)
		os.Exit(1)
	}
}

func run(in, out string) error {
	src, err := open(in)
	if err != nil {
		return err
	}
	defer src.Close()

	var decks []sourceDeck
	if err := json.NewDecoder(src).Decode(&decks); err != nil {
		return fmt.Errorf("lettura fonte: %w", err)
	}
	catalog, skipped := convert(decks)
	for _, s := range skipped {
		fmt.Fprintln(os.Stderr, "saltato:", s)
	}
	if len(catalog) == 0 {
		return fmt.Errorf("nessun precon valido: il formato della fonte è cambiato?")
	}

	f, err := os.Create(out)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(catalog); err != nil {
		f.Close()
		return err
	}
	fmt.Printf("%d precon scritti in %s\n", len(catalog), out)
	return f.Close()
}

func open(in string) (io.ReadCloser, error) {
	if in != "" {
		return os.Open(in)
	}
	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get(sourceURL)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("download fonte: HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}

// convert tiene i precon Commander completi. Le Collector's Edition sono escluse:
// hanno le stesse carte della versione normale, in stampe foil spesso senza prezzo EUR.
func convert(decks []sourceDeck) (catalog []domain.PreconDeck, skipped []string) {
	seen := map[string]bool{}
	for _, d := range decks {
		if d.Type != "Commander Deck" || strings.Contains(d.Name, "Collector's Edition") {
			continue
		}
		id := strings.ToLower(d.SetCode) + "-" + slug(d.Name)
		lines := make([]string, 0, len(d.Commander)+len(d.Cards))
		total := 0
		for _, c := range append(append([]sourceCard(nil), d.Commander...), d.Cards...) {
			lines = append(lines, cardLine(c))
			total += c.Count
		}
		switch {
		case total != domain.PreconDeckSize:
			skipped = append(skipped, fmt.Sprintf("%s: %d carte", id, total))
			continue
		case len(d.Commander) == 0:
			skipped = append(skipped, id+": senza comandante")
			continue
		case seen[id]:
			skipped = append(skipped, id+": duplicato")
			continue
		}
		seen[id] = true
		catalog = append(catalog, domain.PreconDeck{
			ID: id, Name: d.Name, ReleaseName: d.SetName, SetCode: strings.ToLower(d.SetCode),
			ReleasedAt: d.ReleaseDate, CommanderName: cleanName(d.Commander[0].Name),
			Decklist: strings.Join(lines, "\n"),
		})
	}
	sort.Slice(catalog, func(i, j int) bool {
		if catalog[i].ReleasedAt != catalog[j].ReleasedAt {
			return catalog[i].ReleasedAt > catalog[j].ReleasedAt
		}
		return catalog[i].ID < catalog[j].ID
	})
	return catalog, skipped
}

func cardLine(c sourceCard) string {
	line := fmt.Sprintf("%d %s (%s) %s", c.Count, cleanName(c.Name), strings.ToUpper(c.SetCode), c.Number)
	if c.Foil {
		line += " *F*"
	}
	return line
}

// cleanName toglie l'annotazione "(Prepared)", che non fa parte del nome su Scryfall.
func cleanName(name string) string {
	return strings.TrimSpace(strings.TrimSuffix(name, "(Prepared)"))
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	s = strings.ReplaceAll(strings.ToLower(s), "'", "")
	return strings.Trim(nonSlug.ReplaceAllString(s, "-"), "-")
}
