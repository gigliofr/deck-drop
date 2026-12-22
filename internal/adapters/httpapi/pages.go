package httpapi

import (
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gigliofr/deck-drop/internal/domain"
	"github.com/go-chi/chi/v5"
)

// La SPA ha un solo index.html: qui il server vi inserisce titolo, descrizione e contenuto della pagina
// richiesta, così motori di ricerca e anteprime dei link li vedono senza eseguire JavaScript.
// React sostituisce il contenuto di #root appena parte.

type pageMeta struct {
	path, title, description, image string
	body                            string // HTML già sicuro da mettere in #root
	noindex                         bool
	status                          int
}

var (
	titleRe = regexp.MustCompile(`(?s)<title>.*?</title>`)
	descRe  = regexp.MustCompile(`(?s)<meta\s+name="description"\s+content="[^"]*"\s*/?>`)
)

const rootTag = `<div id="root"></div>`

func (s *Server) publicURL() string { return strings.TrimRight(s.opts.PublicURL, "/") }

func (s *Server) renderPage(w http.ResponseWriter, p pageMeta) {
	raw, err := os.ReadFile(filepath.Join(s.opts.WebDistDir, "index.html"))
	if err != nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintln(w, "Frontend non ancora compilato. Esegui 'npm run build' nella cartella web/.")
		return
	}
	esc := html.EscapeString
	var head strings.Builder
	fmt.Fprintf(&head, `<title>%s</title>`, esc(p.title))
	if p.noindex {
		head.WriteString("\n    <meta name=\"robots\" content=\"noindex\" />")
	} else {
		u := esc(s.publicURL() + p.path)
		fmt.Fprintf(&head, "\n    <link rel=\"canonical\" href=\"%s\" />", u)
		fmt.Fprintf(&head, "\n    <meta property=\"og:url\" content=\"%s\" />", u)
	}
	fmt.Fprintf(&head, "\n    <meta property=\"og:site_name\" content=\"DeckDrop\" />\n    <meta property=\"og:type\" content=\"website\" />")
	fmt.Fprintf(&head, "\n    <meta property=\"og:title\" content=\"%s\" />", esc(p.title))
	fmt.Fprintf(&head, "\n    <meta property=\"og:description\" content=\"%s\" />", esc(p.description))
	if p.image != "" {
		fmt.Fprintf(&head, "\n    <meta property=\"og:image\" content=\"%s\" />", esc(p.image))
	}

	doc := titleRe.ReplaceAllLiteralString(string(raw), head.String())
	doc = descRe.ReplaceAllLiteralString(doc, fmt.Sprintf(`<meta name="description" content="%s" />`, esc(p.description)))
	if p.body != "" {
		doc = strings.Replace(doc, rootTag, `<div id="root"><main class="mx-auto max-w-7xl px-4 py-6">`+p.body+`</main></div>`, 1)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if p.status != 0 {
		w.WriteHeader(p.status)
	}
	_, _ = w.Write([]byte(doc))
}

func (s *Server) handleHomePage(w http.ResponseWriter, _ *http.Request) {
	s.renderPage(w, pageMeta{
		path: "/", title: "DeckDrop · MTG deck prices in EUR and price drop alerts",
		description: "Paste a Magic: The Gathering decklist to see what it costs in EUR, which cards drive the price, and get a Telegram alert when it drops.",
		body:        `<h1>DeckDrop</h1><p>MTG deck prices in EUR, weekly price dips and Telegram alerts.</p><p><a href="/precons">Commander precons</a> · <a href="/dips">Price dips</a></p>`,
	})
}

func (s *Server) handleDipsPage(w http.ResponseWriter, _ *http.Request) {
	s.renderPage(w, pageMeta{
		path: "/dips", title: "MTG price dips this week in EUR · DeckDrop",
		description: "Magic: The Gathering cards whose cheapest printing dropped this week, well below their 30-day average. Updated daily.",
		body:        `<h1>MTG price dips this week</h1><p><a href="/">Deck analyzer</a> · <a href="/precons">Commander precons</a></p>`,
	})
}

func (s *Server) handlePreconsPage(w http.ResponseWriter, _ *http.Request) {
	var b strings.Builder
	b.WriteString(`<h1>Commander precons: buy the box or the singles?</h1><ul>`)
	if s.opts.PreconSvc != nil {
		for _, d := range s.opts.PreconSvc.Catalog() {
			fmt.Fprintf(&b, `<li><a href="/precons/%s">%s</a> (%s, %s)</li>`,
				html.EscapeString(d.ID), html.EscapeString(d.Name), html.EscapeString(d.ReleaseName), releaseYear(d.ReleasedAt))
		}
	}
	b.WriteString(`</ul>`)
	s.renderPage(w, pageMeta{
		path: "/precons", title: "Commander precons: buy the box or the singles? · DeckDrop",
		description: "Every MTG Commander precon with its full 100-card list, what it costs to rebuild from singles in EUR and what its cards are worth.",
		body:        b.String(),
	})
}

func (s *Server) handlePreconPage(w http.ResponseWriter, r *http.Request) {
	if s.opts.PreconSvc == nil {
		s.renderNotFound(w)
		return
	}
	d, err := s.opts.PreconSvc.Detail(r.Context(), chi.URLParam(r, "id"))
	if errors.Is(err, domain.ErrNotFound) {
		s.renderNotFound(w)
		return
	}
	if err != nil {
		s.opts.Logger.Error("pagina precon non disponibile", "err", err)
		s.renderPage(w, pageMeta{title: "DeckDrop", description: "Temporarily unavailable.", noindex: true, status: http.StatusServiceUnavailable})
		return
	}
	s.renderPage(w, preconPage(d))
}

func preconPage(d *domain.PreconDetail) pageMeta {
	year := releaseYear(d.ReleasedAt)
	desc := fmt.Sprintf("%s, Commander precon led by %s (%s, %s): full 100-card decklist with EUR prices.", d.Name, d.CommanderName, d.ReleaseName, year)
	priced := d.Verdict != domain.VerdictIncomplete
	if priced {
		desc = fmt.Sprintf("%s (%s, %s): buy the box below €%.2f, buy singles above.", d.Name, d.ReleaseName, year, d.RebuildCostEUR)
		if d.ResaleValueEUR != nil {
			desc += fmt.Sprintf(" Its cards are worth €%.2f.", *d.ResaleValueEUR)
		}
		desc += " Full 100-card decklist with EUR prices."
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<p><a href="/precons">All precons</a></p><h1>%s</h1><p>%s</p><h2>Decklist</h2><ul>`, html.EscapeString(d.Name), html.EscapeString(desc))
	for _, c := range d.Cards {
		fmt.Fprintf(&b, `<li>%d %s`, c.Quantity, html.EscapeString(c.Name))
		if c.CheapestEUR > 0 {
			fmt.Fprintf(&b, ` · €%.2f`, c.CheapestEUR)
		}
		b.WriteString(`</li>`)
	}
	b.WriteString(`</ul>`)
	return pageMeta{
		path:        "/precons/" + d.ID,
		title:       fmt.Sprintf("%s (%s) precon: decklist and EUR value · DeckDrop", d.Name, year),
		description: desc, image: d.CommanderImageURI, body: b.String(),
	}
}

func (s *Server) renderNotFound(w http.ResponseWriter) {
	s.renderPage(w, pageMeta{
		title: "Page not found · DeckDrop", description: "This page does not exist.", noindex: true, status: http.StatusNotFound,
		body: `<h1>Page not found</h1><p><a href="/">Go to DeckDrop</a></p>`,
	})
}

func releaseYear(date string) string {
	if len(date) < 4 {
		return ""
	}
	return date[:4]
}

func (s *Server) handleRobots(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(w, "User-agent: *\nDisallow: /api/\n\nSitemap: %s/sitemap.xml\n", s.publicURL())
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

func (s *Server) handleSitemap(w http.ResponseWriter, r *http.Request) {
	// I prezzi di tutte le pagine cambiano con l'ETL: la sua data è quella dell'ultima modifica.
	lastMod := ""
	if st, err := s.opts.Store.SystemState().GetETLStatus(r.Context()); err == nil && st.LastSuccessAt != nil {
		lastMod = st.LastSuccessAt.UTC().Format("2006-01-02")
	}
	set := struct {
		XMLName xml.Name     `xml:"urlset"`
		NS      string       `xml:"xmlns,attr"`
		URLs    []sitemapURL `xml:"url"`
	}{NS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	for _, p := range []string{"/", "/dips", "/precons"} {
		set.URLs = append(set.URLs, sitemapURL{s.publicURL() + p, lastMod})
	}
	if s.opts.PreconSvc != nil {
		for _, d := range s.opts.PreconSvc.Catalog() {
			set.URLs = append(set.URLs, sitemapURL{s.publicURL() + "/precons/" + d.ID, lastMod})
		}
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write([]byte(xml.Header))
	_ = xml.NewEncoder(w).Encode(set)
}
