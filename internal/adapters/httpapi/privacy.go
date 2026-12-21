package httpapi

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/gigliofr/deck-drop/internal/adapters/mongodb"
	"github.com/gigliofr/deck-drop/internal/domain"
	"github.com/gigliofr/gokit/contentx"
	"github.com/gigliofr/gokit/httpx"
	"github.com/gigliofr/gokit/privacyx"
)

const policyUpdatedAt = "21 dicembre 2026"

var cmsPageTmpl = template.Must(template.New("cms_privacy").Parse(`<!doctype html>
<html lang="it">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{.Title}} · DeckDrop</title>
  <style>
    body { font-family: system-ui, -apple-system, sans-serif; background: #09090b; color: #e4e4e7; max-width: 760px; margin: 0 auto; padding: 2.5rem 1.25rem; line-height: 1.65; }
    a { color: #34d399; }
    h1, h2, h3 { color: #fafafa; }
    table { width: 100%; border-collapse: collapse; margin: 1rem 0; }
    th, td { border: 1px solid #27272a; padding: 0.5rem 0.75rem; text-align: left; }
  </style>
</head>
<body>
  <p><a href="/">← Torna a DeckDrop</a></p>
  <h1>{{.Title}}</h1>
  <div>{{.Body}}</div>
</body>
</html>`))

func (s *Server) buildPrivacyRegistry() *privacyx.Registry {
	reg := privacyx.New("deck-drop")

	reg.Export("watchlists", func(ctx context.Context, chatID string) (any, error) {
		return s.opts.Store.Watchlists().ListByChatID(ctx, chatID)
	})

	reg.Export("user_activity", func(ctx context.Context, chatID string) (any, error) {
		a, err := s.opts.Store.Activity().Get(ctx, chatID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil, nil
		}
		return a, err
	})
	reg.Erase("user_activity", func(ctx context.Context, chatID string) error {
		return s.opts.Store.Activity().Delete(ctx, chatID)
	})

	reg.Erase("watchlists", func(ctx context.Context, chatID string) error {
		list, err := s.opts.Store.Watchlists().ListByChatID(ctx, chatID)
		if err != nil {
			return err
		}
		for _, wl := range list {
			if err := s.opts.Store.Watchlists().Delete(ctx, chatID, wl.ID); err != nil {
				return err
			}
		}
		return nil
	})

	return reg
}

// handleErase cancella tutti i dati della chat collegata e chiude la sessione.
func (s *Server) handleErase(w http.ResponseWriter, r *http.Request) {
	chatID, _ := chatIDFromSession(r)
	report, err := s.privacy.EraseAll(r.Context(), chatID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "cancellazione dati non completata")
		return
	}
	s.clearSession(w)
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "completed": report.Completed})
}

// handlePrivacy serve /privacy leggendo prima da content-hub (se configurato e pubblicato)
// e usando altrimenti il modello strutturato GDPR artt. 13-14 di gokit/privacyx.
func (s *Server) handlePrivacy(w http.ResponseWriter, r *http.Request) {
	if s.cms != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		page, err := s.cms.Page(ctx, "privacy", "it")
		cancel()
		if err == nil && page.Title != "" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_ = cmsPageTmpl.Execute(w, map[string]any{
				"Title": page.Title,
				"Body":  page.SafeHTML(),
			})
			return
		}
	}

	p := s.defaultPrivacyPolicy()
	if err := p.Validate(); err != nil {
		http.Error(w, "informativa non disponibile", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_ = privacyx.RenderPolicy(w, p)
}

func (s *Server) defaultPrivacyPolicy() privacyx.Policy {
	ctrlName := strings.TrimSpace(s.opts.PrivacyControllerName)
	if ctrlName == "" {
		ctrlName = "Francesco Giglio"
	}
	ctrlEmail := strings.TrimSpace(s.opts.PrivacyContactEmail)
	if ctrlEmail == "" {
		ctrlEmail = "giglio.fr@gmail.com"
	}
	pubURL := strings.TrimRight(s.opts.PublicURL, "/")
	if pubURL == "" {
		pubURL = "https://deck-drop.geniuscrafters.it"
	}

	retDays := s.opts.RetentionDays
	if retDays <= 0 {
		retDays = 90
	}

	retention := []privacyx.RetentionText{
		{
			What:   "Alert di prezzo e Watchlist (Telegram Chat ID e carte monitorate)",
			Period: "Fino alla rimozione manuale dell'alert dalla web app (pulsante Alerts → Elimina) o cancellazione completa su richiesta.",
		},
		{
			What:   "Codici monouso per collegare il browser a Telegram (salvati solo come hash)",
			Period: "Cancellati all'uso o, se non usati, poco dopo la scadenza di 10 minuti.",
		},
		{
			What:   "Data della prima e dell'ultima visita di chi ha collegato Telegram",
			Period: fmt.Sprintf("Cancellate dopo %d giorni senza visite, o subito con la cancellazione completa.", int(domain.UsageRetention.Hours()/24)),
		},
		{
			What:   "Statistiche di navigazione aggregate (site-analytics)",
			Period: "Nessun cookie né salvataggio dell'indirizzo IP: hash giornaliero con salt cancellato ogni 24 ore; eventi aggregati conservati 90 giorni.",
		},
	}
	for _, rt := range mongodb.RetentionRules(retDays) {
		retention = append(retention, privacyx.RetentionText{
			What:   "Serie storica prezzi di mercato (" + rt.Collection + ")",
			Period: fmt.Sprintf("%d giorni tramite indice TTL automatico. %s", int(rt.After.Hours()/24), rt.Reason),
		})
	}

	return privacyx.Policy{
		App:        "DeckDrop",
		URL:        pubURL,
		Controller: privacyx.Party{Name: ctrlName, Email: ctrlEmail},
		Data: []string{
			"Telegram Chat ID (solo se scegli volontariamente di attivare un alert di prezzo)",
			"Data della prima e dell'ultima visita, solo se hai collegato Telegram",
			"Liste di carte / mazzi MTG inviati per il calcolo costi o salvati in una watchlist",
			"Log tecnici di sicurezza con indirizzi IP anonimizzati (ultimo ottetto azzerato tramite gokit/logx)",
		},
		Purposes: []privacyx.Purpose{
			{
				What:       "Analisi costi EUR delle decklist MTG e invio notifiche di ribasso su Telegram richieste dall'utente",
				LegalBasis: "Esecuzione del servizio richiesto dall'interessato (art. 6.1.b GDPR)",
			},
			{
				What:       "Capire quante persone collegate tornano a usare il servizio, solo in forma di conteggi",
				LegalBasis: "Legittimo interesse del titolare (art. 6.1.f GDPR)",
			},
			{
				What:       "Sicurezza dell'infrastruttura, rate limiting anti-abuso e monitoraggio operativo",
				LegalBasis: "Legittimo interesse del titolare (art. 6.1.f GDPR)",
			},
		},
		Recipients: []privacyx.Recipient{
			{Name: "MongoDB Inc. (Atlas)", Role: "Database cloud per carte e watchlist", Country: "UE", Safeguards: "Data Processing Agreement e Standard Contractual Clauses"},
			{Name: "Cloudflare Inc.", Role: "Rete CDN, tunnel HTTPS e analytics senza cookie (Workers + D1)", Country: "UE/USA", Safeguards: "EU-US Data Privacy Framework e Standard Contractual Clauses"},
			{Name: "Telegram Messenger Inc.", Role: "Consegna notifiche push per chi attiva gli alert", Country: "UE/extra UE", Safeguards: "Attivato esclusivamente su iniziativa dell'utente tramite Bot"},
			{Name: "Server self-hosted (Coolify)", Role: "Esecuzione applicativa backend/frontend", Country: "Italia (UE)"},
		},
		Retention: retention,
		Cookies: []privacyx.Cookie{
			{
				Name:      sessionCookie,
				Purpose:   "Riconoscere il browser che hai collegato alla tua chat Telegram, per mostrarti e farti gestire solo i tuoi alert (nessuna profilazione o tracciamento)",
				Duration:  "30 giorni, oppure fino a quando premi Disconnect",
				Technical: true,
			},
		},
		ExportURL: pubURL + "/#alerts",
		DeleteURL: pubURL + "/#alerts",
		UpdatedAt: policyUpdatedAt,
	}
}

func newContentHubClient(baseURL, space, key string) *contentx.Client {
	if strings.TrimSpace(baseURL) == "" {
		return nil
	}
	if strings.TrimSpace(space) == "" {
		space = "deck-drop"
	}
	return contentx.New(contentx.Options{
		BaseURL: strings.TrimSpace(baseURL),
		Space:   strings.TrimSpace(space),
		Key:     strings.TrimSpace(key),
	})
}
