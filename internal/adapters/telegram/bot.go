package telegram

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gigliofr/deck-drop/internal/application"
	"github.com/gigliofr/deck-drop/internal/domain"
	"github.com/gigliofr/gokit/httpx"
	"github.com/gigliofr/gokit/notifyx"
)

// Bot gestisce sia l'invio messaggi (tramite gokit/notifyx) sia i comandi in ingresso (/start, /dips, /status)
// tramite Long Polling o Webhook HTTP.
type Bot struct {
	token         string
	webhookSecret string
	publicURL     string
	baseURL       string
	httpClient    *http.Client
	cardSvc       *application.CardService
	preconSvc     *application.PreconService
	alertSvc      *application.AlertService
	linkSvc       *application.LinkService
	logger        *slog.Logger
}

// Config configura il Bot Telegram di DeckDrop.
type Config struct {
	Token         string
	WebhookSecret string
	PublicURL     string
	BaseURL       string       // sostituibile nei test (default notifyx.TelegramAPI)
	HTTPClient    *http.Client // sostituibile nei test (es. RoundTripper in-memory)
	Logger        *slog.Logger
}

// NewBot costruisce il Bot Telegram. Se Token è vuoto, Enabled() restituirà false (no-op sicuro).
func NewBot(cfg Config, cardSvc *application.CardService, alertSvc *application.AlertService) *Bot {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = notifyx.TelegramAPI
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 35 * time.Second}
	}
	return &Bot{
		token:         strings.TrimSpace(cfg.Token),
		webhookSecret: strings.TrimSpace(cfg.WebhookSecret),
		publicURL:     strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/"),
		baseURL:       base,
		httpClient:    hc,
		cardSvc:       cardSvc,
		alertSvc:      alertSvc,
		logger:        logger,
	}
}

// SetPreconService collega il servizio di analisi EV dei precon Commander per il comando /precons.
func (b *Bot) SetPreconService(ps *application.PreconService) {
	if b != nil {
		b.preconSvc = ps
	}
}

// SetLinkService abilita in /start il link monouso che collega il browser a questa chat.
func (b *Bot) SetLinkService(ls *application.LinkService) {
	if b != nil {
		b.linkSvc = ls
	}
}

// Enabled indica se il bot ha un token configurato.
func (b *Bot) Enabled() bool {
	return b != nil && b.token != ""
}

// SendMessage invia un messaggio formattato HTML a qualsiasi chat_id riutilizzando gokit/notifyx.Telegram.
func (b *Bot) SendMessage(ctx context.Context, chatID string, htmlText string) error {
	if !b.Enabled() {
		return nil
	}
	tg := notifyx.NewTelegram(b.token, chatID)
	tg.ParseMode = "HTML"
	tg.BaseURL = b.baseURL
	tg.Client = b.httpClient
	return tg.Notify(ctx, htmlText)
}

// Update rappresenta il payload essenziale di un aggiornamento Telegram Bot API.
type Update struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		MessageID int64 `json:"message_id"`
		Chat      struct {
			ID int64 `json:"id"`
		} `json:"chat"`
		Text string `json:"text"`
	} `json:"message"`
}

// StartPolling avvia il loop di Long Polling (getUpdates) in background fino alla cancellazione di ctx.
func (b *Bot) StartPolling(ctx context.Context) {
	if !b.Enabled() {
		b.logger.Info("telegram bot disattivato: TELEGRAM_BOT_TOKEN non impostato")
		return
	}
	go func() {
		b.logger.Info("telegram bot avviato in modalità long-polling")
		var offset int64
		for {
			if ctx.Err() != nil {
				return
			}
			updates, err := b.fetchUpdates(ctx, offset)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				b.logger.Warn("telegram getUpdates fallito, nuovo tentativo tra 5s", "err", err)
				select {
				case <-ctx.Done():
					return
				case <-time.After(5 * time.Second):
				}
				continue
			}
			for _, u := range updates {
				if u.UpdateID >= offset {
					offset = u.UpdateID + 1
				}
				b.HandleUpdate(ctx, u)
			}
		}
	}()
}

func (b *Bot) fetchUpdates(ctx context.Context, offset int64) ([]Update, error) {
	endpoint := fmt.Sprintf("%s/bot%s/getUpdates?timeout=25&allowed_updates=%s",
		b.baseURL, b.token, url.QueryEscape(`["message"]`))
	if offset > 0 {
		endpoint += "&offset=" + strconv.FormatInt(offset, 10)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := b.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("telegram network error")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("telegram getUpdates HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		OK     bool     `json:"ok"`
		Result []Update `json:"result"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	return parsed.Result, nil
}

// WebhookHandler espone un http.Handler per POST /api/v1/telegram/webhook (quando TELEGRAM_MODE=webhook).
func (b *Bot) WebhookHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !b.Enabled() {
			httpx.Error(w, http.StatusServiceUnavailable, "bot Telegram non configurato")
			return
		}
		// Senza segreto configurato si rifiuta tutto: chiunque potrebbe fingersi Telegram.
		got := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
		if b.webhookSecret == "" || subtle.ConstantTimeCompare([]byte(got), []byte(b.webhookSecret)) != 1 {
			httpx.Error(w, http.StatusUnauthorized, "secret webhook non valido")
			return
		}
		var upd Update
		if err := httpx.Decode(w, r, &upd, httpx.DecodeOptions{AllowUnknownFields: true}); err != nil {
			httpx.Error(w, http.StatusBadRequest, "payload webhook non valido")
			return
		}
		b.HandleUpdate(r.Context(), upd)
		httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// HandleUpdate processa i comandi /start, /dips e /status.
func (b *Bot) HandleUpdate(ctx context.Context, upd Update) {
	if upd.Message == nil {
		return
	}
	text := strings.TrimSpace(upd.Message.Text)
	if !strings.HasPrefix(text, "/") {
		return
	}
	chatID := strconv.FormatInt(upd.Message.Chat.ID, 10)

	cmd := strings.Fields(text)[0]
	// Rimuove eventuale suffisso @NomeBot nei gruppi (es. "/dips@DeckDropBot")
	if at := strings.IndexByte(cmd, '@'); at > 0 {
		cmd = cmd[:at]
	}

	var reply string
	switch strings.ToLower(cmd) {
	case "/start", "/help":
		reply = b.buildStartReply(ctx, upd.Message.Chat.ID)
	case "/dips":
		reply = b.buildDipsReply(ctx)
	case "/precons":
		reply = b.buildPreconsReply(ctx)
	case "/status":
		reply = b.buildStatusReply(ctx, chatID)
	default:
		reply = "Comandi disponibili:\n• /start — Collega il sito a questa chat per gestire gli alert\n• /dips — Top 5 cali di prezzo MTG di oggi\n• /precons — Sotto che prezzo convengono gli ultimi precon\n• /status — I tuoi alert di prezzo attivi"
	}

	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := b.SendMessage(cctx, chatID, reply); err != nil {
		b.logger.Warn("invio risposta comando Telegram fallito", "cmd", cmd, "err", err)
	}
}

func (b *Bot) buildStartReply(ctx context.Context, chatID int64) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "👋 <b>Benvenuto su DeckDrop!</b>\n\n")
	b.writeLinkSection(ctx, &sb, chatID)
	fmt.Fprintf(&sb, "Comandi rapidi:\n• /dips — Top 5 cali settimanali\n• /precons — Quando convengono gli ultimi precon\n• /status — Stato dei tuoi alert attivi")
	return sb.String()
}

// writeLinkSection aggiunge il codice monouso. Nei gruppi (ID negativo) non viene emesso:
// lo leggerebbero tutti i membri, che potrebbero gestire gli alert al posto di chi l'ha chiesto.
func (b *Bot) writeLinkSection(ctx context.Context, sb *strings.Builder, chatID int64) {
	if chatID <= 0 {
		sb.WriteString("Per gestire gli alert scrivimi /start in una chat privata.\n\n")
		return
	}
	if b.linkSvc == nil {
		sb.WriteString("Il collegamento al sito non è disponibile in questo momento.\n\n")
		return
	}
	code, err := b.linkSvc.Issue(ctx, strconv.FormatInt(chatID, 10))
	if err != nil {
		b.logger.Error("emissione codice di collegamento fallita", "err", err)
		sb.WriteString("Non riesco a creare il link di accesso. Riprova tra poco con /start.\n\n")
		return
	}
	if b.publicURL != "" {
		// Il codice sta nel frammento (#): il browser non lo invia al server, quindi non finisce nei log.
		fmt.Fprintf(sb, "🔗 <a href=\"%s\">Collega DeckDrop a questa chat</a>\n\n", html.EscapeString(b.publicURL+"/#link="+code))
	}
	fmt.Fprintf(sb, "Oppure incolla questo codice sul sito, in <b>Alerts</b>:\n<code>%s</code>\n\n", html.EscapeString(code))
	fmt.Fprintf(sb, "Vale %d minuti e una volta sola. Non condividerlo: permette di gestire i tuoi alert.\n\n", int(application.LinkTTL.Minutes()))
}

func (b *Bot) buildDipsReply(ctx context.Context) string {
	if b.cardSvc == nil {
		return "Servizio prezzi temporaneamente non disponibile."
	}
	dips, err := b.cardSvc.ListDips(ctx, 2.0, -15.0, 5, false)
	if err != nil {
		return "Errore nel recupero dei cali di prezzo."
	}
	if len(dips) == 0 {
		// Fallback a qualsiasi calo settimanale disponibile se nessuna carta supera -15%.
		dips, _ = b.cardSvc.ListDips(ctx, 2.0, -0.01, 5, false)
	}
	if len(dips) == 0 {
		return "📊 Nessun calo rilevante sopra €2.00 registrato oggi. Riprova dopo il prossimo aggiornamento Scryfall!"
	}

	var sb strings.Builder
	sb.WriteString("📉 <b>Top 5 Price Dips di oggi (EUR):</b>\nSolo la stampa più economica di ogni carta, uscite recenti escluse.\n\n")
	for i, c := range dips {
		fmt.Fprintf(&sb, "%d. <b>%s</b> (%s) — <b>€%.2f</b> (<b>%.1f%%</b> · media 30g €%.2f)",
			i+1,
			html.EscapeString(c.Name),
			strings.ToUpper(html.EscapeString(c.SetCode)),
			c.CurrentPrices.EUR,
			c.Stats.DropPct7d,
			c.Stats.Avg30dEUR,
		)
		if c.CardmarketURI != "" {
			fmt.Fprintf(&sb, " · <a href=\"%s\">Cardmarket</a>", html.EscapeString(c.CardmarketURI))
		}
		if u := domain.CardTraderSearchURL(c.Name); u != "" {
			fmt.Fprintf(&sb, " · <a href=\"%s\">CardTrader</a>", html.EscapeString(u))
		}
		if c.ScryfallURI != "" {
			fmt.Fprintf(&sb, " · <a href=\"%s\">Scryfall</a>", html.EscapeString(c.ScryfallURI))
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

func (b *Bot) buildStatusReply(ctx context.Context, chatID string) string {
	if b.alertSvc == nil {
		return "Servizio alert non disponibile."
	}
	list, err := b.alertSvc.ListByChatID(ctx, chatID)
	if err != nil {
		return "Errore nella lettura dei tuoi alert."
	}
	if len(list) == 0 {
		return "🔔 Non hai alert attivi. Usa /start per collegare il sito e impostarne uno."
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "🔔 <b>I tuoi Alert attivi (%d):</b>\n\n", len(list))
	for i, wl := range list {
		icon := "🃏"
		if wl.Type == "deck" {
			icon = "📦"
		}
		fmt.Fprintf(&sb, "%d. %s <b>%s</b>\n   Attuale: <b>€%.2f</b> · Target: <b>≤ €%.2f</b>\n",
			i+1,
			icon,
			html.EscapeString(wl.Name),
			wl.LastKnownPriceEUR,
			wl.TargetPriceEUR,
		)
		if n := len(wl.MissingCards); n > 0 {
			fmt.Fprintf(&sb, "   ⏸ In pausa: nessun prezzo attuale per %s\n", html.EscapeString(wl.MissingCards[0]))
		}
	}
	return sb.String()
}

func (b *Bot) buildPreconsReply(ctx context.Context) string {
	if b.preconSvc == nil {
		return "Servizio Precon EV non disponibile."
	}
	list, err := b.preconSvc.ListEvaluated(ctx)
	if err != nil || len(list) == 0 {
		return "📦 Nessun precon valutabile al momento: riprova dopo il prossimo aggiornamento dei prezzi."
	}
	var sb strings.Builder
	sb.WriteString("📦 <b>Ultimi precon: sotto che prezzo convengono</b>\n\n")
	for i, p := range list[:min(5, len(list))] {
		fmt.Fprintf(&sb, "%d. <b>%s</b> (%s)\n   Conviene la scatola sotto <b>€%.2f</b>", i+1, html.EscapeString(p.Name), html.EscapeString(p.SetCode), p.RebuildCostEUR)
		if p.ResaleValueEUR != nil {
			fmt.Fprintf(&sb, " · valore delle carte €%.2f", *p.ResaleValueEUR)
		}
		sb.WriteString("\n")
	}
	sb.WriteString("\nÈ il costo per rifarlo con le stampe più economiche, spedizioni escluse.")
	return sb.String()
}
