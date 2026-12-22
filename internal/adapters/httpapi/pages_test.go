package httpapi

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gigliofr/deck-drop/internal/application"
	"github.com/gigliofr/deck-drop/internal/domain"
)

func pagesServer(t *testing.T) (http.Handler, domain.Store) {
	t.Helper()
	// Si usa l'index.html vero: se cambia in modo incompatibile con pages.go il test se ne accorge.
	index, err := os.ReadFile("../../../web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	dist := t.TempDir()
	if err := os.WriteFile(filepath.Join(dist, "index.html"), index, 0o600); err != nil {
		t.Fatal(err)
	}
	h, st := sessionServer(t, ServerOptions{WebDistDir: dist})
	return h, st
}

func preconServer(t *testing.T) http.Handler {
	t.Helper()
	_, st := pagesServer(t)
	dist := t.TempDir()
	index, _ := os.ReadFile("../../../web/index.html")
	_ = os.WriteFile(filepath.Join(dist, "index.html"), index, 0o600)
	svc := application.NewPreconService(st, []domain.PreconDeck{
		{ID: "x-ring", Name: `Ring "<Party>"`, ReleaseName: "Test Set", ReleasedAt: "2024-08-02", CommanderName: "Sol Ring", Decklist: "100 Sol Ring (CMM) 1"},
		{ID: "x-ignoto", Name: "Ignoto", ReleasedAt: "2023-01-01", CommanderName: "Boh", Decklist: "100 Carta Ignota (CMM) 2"},
	})
	return NewServer(ServerOptions{Store: st, PreconSvc: svc, WebDistDir: dist, PublicURL: "https://dd.test/"}).Router()
}

func TestPreconPageForSearchEngines(t *testing.T) {
	h := preconServer(t)
	rec := do(t, h, http.MethodGet, "/precons/x-ring", "", nil)
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	for _, want := range []string{
		`<title>Ring &#34;&lt;Party&gt;&#34; (2024) precon`,
		`<link rel="canonical" href="https://dd.test/precons/x-ring" />`,
		`buy the box below €200.00`, `<li>100 Sol Ring · €2.00</li>`, `src="/src/main.tsx"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("manca %q", want)
		}
	}
	if strings.Contains(body, "<Party>") {
		t.Error("nome del precon inserito senza escape")
	}
	if strings.Count(body, "<title>") != 1 || strings.Count(body, `name="description"`) != 1 {
		t.Error("titolo o descrizione duplicati")
	}
}

func TestPreconWithoutPricesKeepsItsPage(t *testing.T) {
	h := preconServer(t)
	body := do(t, h, http.MethodGet, "/precons/x-ignoto", "", nil).Body.String()
	if !strings.Contains(body, "100 Carta Ignota") || strings.Contains(body, "€0.00") {
		t.Fatalf("pagina senza prezzi inattesa: %s", body)
	}
	var d domain.PreconDetail
	rec := do(t, h, http.MethodGet, "/api/v1/precons/x-ring", "", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil || d.RebuildCostEUR != 200 || len(d.Cards) != 1 {
		t.Fatalf("API: %v %+v", err, d)
	}
}

func TestUnknownPagesAreNotIndexed(t *testing.T) {
	h := preconServer(t)
	for _, path := range []string{"/precons/inesistente", "/pagina-a-caso", "/foto.txt"} {
		rec := do(t, h, http.MethodGet, path, "", nil)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `content="noindex"`) {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/precons/inesistente", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("API: %d", rec.Code)
	}
	for _, path := range []string{"/", "/dips", "/precons"} {
		if rec := do(t, h, http.MethodHead, path, "", nil); rec.Code != http.StatusOK {
			t.Errorf("HEAD %s: %d", path, rec.Code)
		}
	}
}

func TestRobotsAndSitemap(t *testing.T) {
	h := preconServer(t)
	robots := do(t, h, http.MethodGet, "/robots.txt", "", nil)
	if strings.Contains(robots.Body.String(), "<") || !strings.Contains(robots.Body.String(), "Sitemap: https://dd.test/sitemap.xml") {
		t.Errorf("robots.txt: %s", robots.Body)
	}
	var set struct {
		URLs []struct {
			Loc string `xml:"loc"`
		} `xml:"url"`
	}
	rec := do(t, h, http.MethodGet, "/sitemap.xml", "", nil)
	if err := xml.Unmarshal(rec.Body.Bytes(), &set); err != nil || len(set.URLs) != 5 || set.URLs[3].Loc != "https://dd.test/precons/x-ring" {
		t.Errorf("sitemap: %v %+v", err, set)
	}
	// Ogni indirizzo della sitemap deve esistere.
	for _, u := range set.URLs {
		if rec := do(t, h, http.MethodGet, strings.TrimPrefix(u.Loc, "https://dd.test"), "", nil); rec.Code != http.StatusOK {
			t.Errorf("%s: %d", u.Loc, rec.Code)
		}
	}
}

func TestActivityFollowsTheUserRights(t *testing.T) {
	h, st := pagesServer(t)
	ctx := context.Background()
	do(t, h, http.MethodGet, "/api/v1/session", "", nil)
	if list, _ := st.Activity().List(ctx); len(list) != 0 {
		t.Fatal("un visitatore anonimo non va registrato")
	}
	c := connectChat(t, h, st, "111")
	if list, _ := st.Activity().List(ctx); len(list) != 1 || list[0].ChatID != "111" {
		t.Fatalf("visita non registrata: %v", list)
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/privacy/export", "", c); !strings.Contains(rec.Body.String(), "first_seen") {
		t.Errorf("export senza attività: %s", rec.Body)
	}
	do(t, h, http.MethodDelete, "/api/v1/privacy/erase", "", c)
	if list, _ := st.Activity().List(ctx); len(list) != 0 {
		t.Error("attività non cancellata con i dati dell'utente")
	}
}
