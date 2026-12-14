package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gigliofr/deck-drop/internal/adapters/telegram"
	"github.com/gigliofr/deck-drop/internal/application"
	"github.com/gigliofr/deck-drop/internal/domain"
	"github.com/gigliofr/gokit/analyticsx"
	"github.com/gigliofr/gokit/contentx"
	"github.com/gigliofr/gokit/httpx"
	"github.com/gigliofr/gokit/logx"
	"github.com/gigliofr/gokit/mw"
	"github.com/gigliofr/gokit/privacyx"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// ServerOptions raccoglie le dipendenze e le opzioni HTTP di DeckDrop.
type ServerOptions struct {
	Store                 domain.Store
	CardSvc               *application.CardService
	DeckSvc               *application.DeckService
	PreconSvc             *application.PreconService
	AlertSvc              *application.AlertService
	Bot                   *telegram.Bot
	TelegramBotUsername   string
	PublicURL             string
	RetentionDays         int
	PrivacyControllerName string
	PrivacyContactEmail   string
	ContentHubURL         string
	ContentHubSpace       string
	ContentHubKey         string
	WebDistDir            string
	CORSOrigins           []string
	TrustProxy            bool
	Logger                *slog.Logger
	Analytics             *analyticsx.Client
	PanicHook             mw.PanicHook
}

// Server espone le REST API /api/v1, /healthz, /privacy e gli asset statici della SPA React.
type Server struct {
	opts    ServerOptions
	privacy *privacyx.Registry
	cms     *contentx.Client
}

// NewServer costruisce un nuovo Server HTTP.
func NewServer(opts ServerOptions) *Server {
	if opts.WebDistDir == "" {
		opts.WebDistDir = "./web/dist"
	}
	if len(opts.CORSOrigins) == 0 {
		opts.CORSOrigins = []string{"*"}
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	s := &Server{
		opts: opts,
		cms:  newContentHubClient(opts.ContentHubURL, opts.ContentHubSpace, opts.ContentHubKey),
	}
	s.privacy = s.buildPrivacyRegistry()
	return s
}

// Router restituisce l'http.Handler completo con middleware di sicurezza, log e rate limit.
// contentSecurityPolicy limita ciò che la SPA può caricare: tutto dal sito
// stesso, più le immagini delle carte servite da Scryfall. I link verso i
// marketplace sono semplici <a> e non passano dalla CSP.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self'; " +
	"img-src 'self' data: https://cards.scryfall.io; " +
	"font-src 'self' data:; " +
	"connect-src 'self'; " +
	"manifest-src 'self'; " +
	"worker-src 'self'; " +
	"frame-ancestors 'self'; " +
	"base-uri 'self'; " +
	"form-action 'self'; " +
	"object-src 'none'"

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()

	r.Use(logx.Middleware(s.opts.Logger, logx.MiddlewareOptions{
		SkipPaths:  []string{"/api/v1/health", "/healthz"},
		TrustProxy: s.opts.TrustProxy,
	}))
	if s.opts.TrustProxy {
		r.Use(mw.RealIP)
	}
	r.Use(mw.Recover(s.opts.PanicHook))
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(mw.CORS(mw.CORSOptions{
		AllowedOrigins: s.opts.CORSOrigins,
		AllowedMethods: []string{"GET", "POST", "DELETE", "OPTIONS"},
	}))
	r.Use(mw.SecurityHeaders(mw.SecurityOptions{
		FrameOptions:          "SAMEORIGIN",
		ContentSecurityPolicy: contentSecurityPolicy,
		PermissionsPolicy:     "camera=(), microphone=(), geolocation=(), payment=(), usb=()",
	}))
	if s.opts.Analytics != nil {
		r.Use(s.opts.Analytics.Middleware)
	}

	analyzeLimit := mw.RateLimit(mw.RateLimitOptions{Requests: 30, Window: time.Minute})
	alertsLimit := mw.RateLimit(mw.RateLimitOptions{Requests: 20, Window: time.Minute})

	// Endpoint healthcheck standard Coolify/Uptime Kuma + endpoint specifica /api/v1/health
	r.Get("/healthz", s.handleHealth)

	r.Route("/api/v1", func(api chi.Router) {
		api.Get("/health", s.handleHealth)
		api.Get("/cards/search", s.handleSearchCards)
		api.Get("/cards/{oracle_id}", s.handleGetCardDetail)
		api.Get("/market/dips", s.handleListDips)
		api.With(analyzeLimit).Post("/decks/analyze", s.handleAnalyzeDeck)
		api.Get("/precons", s.handleListPrecons)
		api.With(analyzeLimit).Post("/precons/evaluate", s.handleEvaluatePrecon)

		api.Get("/alerts", s.handleListAlerts)
		api.With(alertsLimit).Post("/alerts", s.handleCreateAlert)
		api.With(alertsLimit).Delete("/alerts/{id}", s.handleDeleteAlert)

		// GDPR (gokit/privacyx): esportazione JSON e cancellazione completa per chat_id
		api.Method(http.MethodGet, "/privacy/export", s.privacy.ExportHandler(chatIDFromQuery))
		api.With(alertsLimit).Delete("/privacy/erase", s.handleEraseByChatID)

		if s.opts.Bot != nil && s.opts.Bot.Enabled() {
			api.Post("/telegram/webhook", s.opts.Bot.WebhookHandler())
		}
	})

	// Pagina informativa privacy pubblica (content-hub o gokit/privacyx)
	r.Get("/privacy", s.handlePrivacy)

	// Serve SPA static files con fallback su index.html (pattern quota-zero)
	r.Get("/*", s.handleSPA)

	return r
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	if err := s.opts.Store.Ping(ctx); err != nil {
		httpx.JSON(w, http.StatusServiceUnavailable, map[string]any{
			"status": "degraded",
			"db":     "unreachable",
		})
		return
	}

	etlStatus, _ := s.opts.Store.SystemState().GetETLStatus(ctx)
	count, _ := s.opts.Store.Cards().Count(ctx)

	httpx.JSON(w, http.StatusOK, map[string]any{
		"status":                "ok",
		"db":                    "connected",
		"cards_indexed":         count,
		"etl":                   etlStatus,
		"telegram_bot_enabled":  s.opts.Bot != nil && s.opts.Bot.Enabled(),
		"telegram_bot_username": s.opts.TelegramBotUsername,
		"timestamp":             time.Now().UTC(),
	})
}

func (s *Server) handleSearchCards(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	limit := parseQueryInt(r, "limit", 15)
	results, err := s.opts.CardSvc.Search(r.Context(), q, limit)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) handleGetCardDetail(w http.ResponseWriter, r *http.Request) {
	oracleID := chi.URLParam(r, "oracle_id")
	detail, err := s.opts.CardSvc.GetByOracleID(r.Context(), oracleID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, detail)
}

func (s *Server) handleListDips(w http.ResponseWriter, r *http.Request) {
	minPrice := parseQueryFloat(r, "min_price", 2.0)
	maxDrop := parseQueryFloat(r, "max_drop", -15.0)
	limit := parseQueryInt(r, "limit", 25)

	dips, err := s.opts.CardSvc.ListDips(r.Context(), minPrice, maxDrop, limit)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"min_price": minPrice,
		"max_drop":  maxDrop,
		"count":     len(dips),
		"items":     dips,
	})
}

func (s *Server) handleAnalyzeDeck(w http.ResponseWriter, r *http.Request) {
	var in application.AnalyzeDeckInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "payload JSON non valido: "+err.Error())
		return
	}
	out, err := s.opts.DeckSvc.Analyze(r.Context(), in)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if s.opts.Analytics != nil {
		s.opts.Analytics.Track(r, "deck_analyzed", map[string]any{
			"mode":        string(out.PricingMode),
			"total_cards": out.TotalCards,
			"total_eur":   out.TotalEUR,
		})
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (s *Server) handleListPrecons(w http.ResponseWriter, r *http.Request) {
	if s.opts.PreconSvc == nil {
		httpx.JSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	items, err := s.opts.PreconSvc.ListEvaluated(r.Context())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleEvaluatePrecon(w http.ResponseWriter, r *http.Request) {
	if s.opts.PreconSvc == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "servizio precon non disponibile")
		return
	}
	var in application.EvaluatePreconInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "payload JSON non valido: "+err.Error())
		return
	}
	ev, err := s.opts.PreconSvc.EvaluateCustom(r.Context(), in)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if s.opts.Analytics != nil {
		s.opts.Analytics.Track(r, "precon_evaluated", map[string]any{
			"sealed_eur": ev.SealedPriceEUR,
			"roi_pct":    ev.ROIPct,
			"verdict":    string(ev.Verdict),
		})
	}
	httpx.JSON(w, http.StatusOK, ev)
}

func (s *Server) handleListAlerts(w http.ResponseWriter, r *http.Request) {
	chatID := strings.TrimSpace(r.URL.Query().Get("chat_id"))
	if chatID == "" {
		httpx.Error(w, http.StatusBadRequest, "parametro chat_id obbligatorio")
		return
	}
	list, err := s.opts.AlertSvc.ListByChatID(r.Context(), chatID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleCreateAlert(w http.ResponseWriter, r *http.Request) {
	var in application.CreateAlertInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "payload JSON non valido: "+err.Error())
		return
	}
	wl, err := s.opts.AlertSvc.Create(r.Context(), in)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if s.opts.Analytics != nil {
		s.opts.Analytics.Track(r, "alert_created", map[string]any{
			"type":       string(wl.Type),
			"target_eur": wl.TargetPriceEUR,
		})
	}
	httpx.JSON(w, http.StatusCreated, wl)
}

func (s *Server) handleDeleteAlert(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.opts.AlertSvc.Delete(r.Context(), id); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		httpx.Error(w, http.StatusNotFound, "endpoint API non trovato")
		return
	}
	cleanPath := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
	if cleanPath == "." {
		cleanPath = "index.html"
	}
	full := filepath.Join(s.opts.WebDistDir, cleanPath)
	if info, err := os.Stat(full); err == nil && !info.IsDir() {
		if strings.HasSuffix(cleanPath, "sw.js") || strings.HasSuffix(cleanPath, "index.html") {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFile(w, r, full)
		return
	}
	indexPath := filepath.Join(s.opts.WebDistDir, "index.html")
	if _, err := os.Stat(indexPath); err != nil {
		httpx.JSON(w, http.StatusOK, map[string]string{
			"service": "deck-drop",
			"message": "Frontend non ancora compilato. Esegui 'npm run build' nella cartella web/.",
		})
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, indexPath)
}

func writeDomainError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		httpx.Error(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrConflict):
		httpx.Error(w, http.StatusConflict, err.Error())
	default:
		httpx.Error(w, http.StatusInternalServerError, "errore interno del server")
	}
}

func parseQueryInt(r *http.Request, key string, def int) int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}

func parseQueryFloat(r *http.Request, key string, def float64) float64 {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return def
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return def
	}
	return v
}
