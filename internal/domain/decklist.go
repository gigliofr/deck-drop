package domain

import (
	"regexp"
	"strconv"
	"strings"
)

// PricingMode governa la selezione della stampa nel calcolo costo mazzo.
type PricingMode string

const (
	PricingCheapest      PrintingModeAlias = iota
	ModeCheapestPrinting PricingMode       = "cheapest_printing"
	ModeExactSet         PricingMode       = "exact_set"
)

type PrintingModeAlias int

// DeckSection distingue mainboard, commander e sideboard.
type DeckSection string

const (
	SectionMain      DeckSection = "main"
	SectionCommander DeckSection = "commander"
	SectionSideboard DeckSection = "sideboard"
)

// ParsedDeckEntry rappresenta una riga parsata da una decklist Arena / Moxfield / MTGO / testo.
type ParsedDeckEntry struct {
	Quantity        int         `json:"quantity"`
	Name            string      `json:"name"`
	NameLower       string      `json:"-"`
	SetCode         string      `json:"set_code,omitempty"`
	CollectorNumber string      `json:"collector_number,omitempty"`
	IsFoil          bool        `json:"is_foil,omitempty"`
	Section         DeckSection `json:"section"`
	RawLine         string      `json:"raw_line,omitempty"`
}

// Espressioni regolari derivate e raffinate da mana-wise (usecase/analyze_deck.go e import_export_util.go).
var (
	// Formato Arena / Moxfield / MTGO: "Name (SET) 123", "Name (SET) #123", "Name (PLST) M15-7", "Name (FIC) 247p"
	arenaSetCollectorRe = regexp.MustCompile(`(?i)^(.*?)\s*\(([a-z0-9]{2,10})\)\s*#?([a-z0-9][a-z0-9★†-]*)$`)
	// Solo codice espansione: "Name (CMM)"
	setOnlySuffixRe = regexp.MustCompile(`(?i)^(.*?)\s*\(([a-z0-9]{2,10})\)\s*$`)
	// Marker foil/etched in coda: "*F*", "*E*", "*Foil*", "(F)"
	foilMarkerRe = regexp.MustCompile(`(?i)\s*(?:\*(?:f|e|foil|etched)\*|\((?:f|foil|etched)\))\s*$`)
	// Tag categoria Archidekt/Moxfield: "[Removal]", "[Commander{top}]"
	trailingDeckTagRe  = regexp.MustCompile(`\s*\[[^\]]+\]\s*$`)
	commanderDeckTagRe = regexp.MustCompile(`(?i)\[[^\]]*commander[^\]]*\]`)
	// Separatore carte split / MDFC scritto con singolo slash: "Fire / Ice" -> "Fire // Ice"
	singleSlashFacesRe = regexp.MustCompile(`\s+/\s+`)
	// Quantità a inizio riga: "4 ", "4x ", "4X "
	leadingQtyRe = regexp.MustCompile(`(?i)^(\d+)x?\s+(.+)$`)
)

// ParseDecklist converte una lista mazzo testuale (Arena, MTGO, Moxfield, Archidekt, testo semplice)
// in una sequenza strutturata e aggregata di ParsedDeckEntry.
func ParseDecklist(raw string) []ParsedDeckEntry {
	var parsed []ParsedDeckEntry
	section := SectionMain

	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)

		switch lower {
		case "deck", "deck:", "mazzo", "mazzo:", "main", "main:", "mainboard", "mainboard:":
			section = SectionMain
			continue
		case "commander", "commander:", "comandante", "comandante:":
			section = SectionCommander
			continue
		case "sideboard", "sideboard:", "sb", "sb:":
			section = SectionSideboard
			continue
		case "maybeboard", "maybeboard:", "maybe", "maybe:", "considering", "considering:", "forse", "forse:":
			section = "maybe"
			continue
		case "companion", "companion:":
			section = SectionSideboard
			continue
		}

		if section == "maybe" {
			continue
		}
		if strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") {
			continue
		}
		// Intestazioni tipo "Creatures (24):" o "About" senza quantità
		if strings.HasSuffix(lower, ":") || lower == "about" {
			continue
		}
		if strings.HasPrefix(lower, "name ") && section == SectionMain && len(parsed) == 0 {
			// Riga "Name My Deck" negli export Arena "About\nName ..."
			continue
		}

		currSection := section
		if commanderDeckTagRe.MatchString(line) {
			currSection = SectionCommander
		}

		// Supporto prefisso MTGO inline "SB: 2 Surgical Extraction"
		if strings.HasPrefix(lower, "sb:") {
			currSection = SectionSideboard
			line = strings.TrimSpace(line[3:])
		}

		qty := 1
		rest := line
		if m := leadingQtyRe.FindStringSubmatch(line); len(m) == 3 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
				qty = n
				rest = strings.TrimSpace(m[2])
			}
		}

		name, setCode, collector, isFoil := extractCardDescriptor(rest)
		if name == "" {
			continue
		}

		parsed = append(parsed, ParsedDeckEntry{
			Quantity:        qty,
			Name:            name,
			NameLower:       strings.ToLower(name),
			SetCode:         setCode,
			CollectorNumber: collector,
			IsFoil:          isFoil,
			Section:         currSection,
			RawLine:         strings.TrimSpace(rawLine),
		})
	}

	return mergeDuplicateEntries(parsed)
}

func extractCardDescriptor(raw string) (name, setCode, collector string, isFoil bool) {
	cleaned := strings.TrimSpace(raw)
	for cleaned != "" {
		if foilMarkerRe.MatchString(cleaned) {
			isFoil = true
			cleaned = strings.TrimSpace(foilMarkerRe.ReplaceAllString(cleaned, ""))
			continue
		}
		next := strings.TrimSpace(trailingDeckTagRe.ReplaceAllString(cleaned, ""))
		if next == cleaned {
			break
		}
		cleaned = next
	}

	if cleaned == "" {
		return "", "", "", isFoil
	}

	if m := arenaSetCollectorRe.FindStringSubmatch(cleaned); len(m) == 4 {
		cName := normalizeCardFaceSlash(strings.TrimSpace(m[1]))
		if cName != "" {
			return cName, strings.ToLower(strings.TrimSpace(m[2])), strings.ToLower(strings.TrimSpace(m[3])), isFoil
		}
	}

	if m := setOnlySuffixRe.FindStringSubmatch(cleaned); len(m) == 3 {
		cName := normalizeCardFaceSlash(strings.TrimSpace(m[1]))
		if cName != "" {
			return cName, strings.ToLower(strings.TrimSpace(m[2])), "", isFoil
		}
	}

	return normalizeCardFaceSlash(strings.Join(strings.Fields(cleaned), " ")), "", "", isFoil
}

func normalizeCardFaceSlash(name string) string {
	if strings.Contains(name, "//") {
		parts := strings.Split(name, "//")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return strings.Join(parts, " // ")
	}
	return singleSlashFacesRe.ReplaceAllString(name, " // ")
}

func mergeDuplicateEntries(entries []ParsedDeckEntry) []ParsedDeckEntry {
	type key struct {
		nameLower string
		setCode   string
		collector string
		isFoil    bool
		section   DeckSection
	}
	idxMap := make(map[key]int, len(entries))
	out := make([]ParsedDeckEntry, 0, len(entries))

	for _, e := range entries {
		k := key{
			nameLower: e.NameLower,
			setCode:   e.SetCode,
			collector: e.CollectorNumber,
			isFoil:    e.IsFoil,
			section:   e.Section,
		}
		if pos, ok := idxMap[k]; ok {
			out[pos].Quantity += e.Quantity
			continue
		}
		idxMap[k] = len(out)
		out = append(out, e)
	}
	return out
}
