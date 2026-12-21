package application

import (
	"context"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
)

const (
	// MaxAlertsPerChat e MaxAlertItems limitano abusi e spazio occupato sul cluster condiviso.
	MaxAlertsPerChat = 30
	MaxAlertItems    = 150
)

// CreateAlertInput è il payload di POST /api/v1/alerts.
// TelegramChatID non arriva dal client: lo imposta il server dalla sessione.
type CreateAlertInput struct {
	TelegramChatID string                 `json:"-"`
	Type           domain.WatchlistType   `json:"type"`
	Name           string                 `json:"name"`
	TargetPriceEUR float64                `json:"target_price_eur"`
	Items          []domain.WatchlistItem `json:"items"`
}

// AlertService gestisce la creazione, lettura e valutazione giornaliera delle soglie di prezzo.
type AlertService struct {
	store     domain.Store
	sender    domain.TelegramSender
	publicURL string
	logger    *slog.Logger
	now       func() time.Time
}

// NewAlertService crea un nuovo AlertService.
func NewAlertService(store domain.Store, sender domain.TelegramSender, publicURL string, logger *slog.Logger) *AlertService {
	if logger == nil {
		logger = slog.Default()
	}
	return &AlertService{
		store:     store,
		sender:    sender,
		publicURL: strings.TrimRight(publicURL, "/"),
		logger:    logger,
		now:       time.Now,
	}
}

// Create valida e salva un nuovo alert calcolandone subito il prezzo attuale EUR.
func (s *AlertService) Create(ctx context.Context, in CreateAlertInput) (*domain.Watchlist, error) {
	chatID := strings.TrimSpace(in.TelegramChatID)
	if chatID == "" {
		return nil, fmt.Errorf("%w: telegram_chat_id obbligatorio", domain.ErrInvalidInput)
	}
	if in.TargetPriceEUR <= 0 {
		return nil, fmt.Errorf("%w: target_price_eur deve essere maggiore di zero", domain.ErrInvalidInput)
	}
	wlType := in.Type
	if wlType != domain.WatchlistCard && wlType != domain.WatchlistDeck {
		wlType = domain.WatchlistCard
		if len(in.Items) > 1 {
			wlType = domain.WatchlistDeck
		}
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: nome carta o mazzo obbligatorio", domain.ErrInvalidInput)
	}
	if len(in.Items) == 0 {
		return nil, fmt.Errorf("%w: specificare almeno un elemento da monitorare", domain.ErrInvalidInput)
	}

	if len(in.Items) > MaxAlertItems {
		return nil, fmt.Errorf("%w: massimo %d carte diverse per alert", domain.ErrInvalidInput, MaxAlertItems)
	}
	existing, err := s.store.Watchlists().ListByChatID(ctx, chatID)
	if err != nil {
		return nil, err
	}
	if len(existing) >= MaxAlertsPerChat {
		return nil, fmt.Errorf("%w: hai raggiunto il massimo di %d alert, eliminane uno per aggiungerne altri", domain.ErrInvalidInput, MaxAlertsPerChat)
	}

	cleanedItems := make([]domain.WatchlistItem, 0, len(in.Items))
	for _, it := range in.Items {
		if strings.TrimSpace(it.OracleID) == "" && strings.TrimSpace(it.ScryfallID) == "" {
			continue
		}
		if it.Quantity <= 0 {
			it.Quantity = 1
		}
		cleanedItems = append(cleanedItems, it)
	}
	if len(cleanedItems) == 0 {
		return nil, fmt.Errorf("%w: elementi privi di oracle_id/scryfall_id", domain.ErrInvalidInput)
	}

	priced, err := s.priceWatchlists(ctx, []domain.Watchlist{{Items: cleanedItems}})
	if err != nil {
		return nil, err
	}
	if missing := priced[0].missing; len(missing) > 0 {
		return nil, fmt.Errorf("%w: nessun prezzo attuale per %s, l'alert non sarebbe affidabile", domain.ErrInvalidInput, listNames(missing))
	}

	wl := &domain.Watchlist{
		TelegramChatID:    chatID,
		Type:              wlType,
		Name:              name,
		TargetPriceEUR:    domain.RoundEUR(in.TargetPriceEUR),
		Items:             cleanedItems,
		LastKnownPriceEUR: priced[0].totalEUR,
		Active:            true,
		CreatedAt:         s.now().UTC(),
	}
	if err := s.store.Watchlists().Create(ctx, wl); err != nil {
		return nil, err
	}
	return wl, nil
}

// ListByChatID restituisce tutti gli alert attivi associati a una chat Telegram.
func (s *AlertService) ListByChatID(ctx context.Context, chatID string) ([]domain.Watchlist, error) {
	if strings.TrimSpace(chatID) == "" {
		return []domain.Watchlist{}, nil
	}
	return s.store.Watchlists().ListByChatID(ctx, chatID)
}

// Delete rimuove un alert di chatID; quelli di altri utenti risultano inesistenti.
func (s *AlertService) Delete(ctx context.Context, chatID, id string) error {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(chatID) == "" {
		return domain.ErrInvalidInput
	}
	return s.store.Watchlists().Delete(ctx, chatID, id)
}

// EvaluateAll valuta tutti gli alert attivi (invocato subito dopo l'ETL giornaliero Scryfall).
// Quando avvisare lo decide domain.Watchlist.Evaluate.
func (s *AlertService) EvaluateAll(ctx context.Context) (evaluated int, triggered int, err error) {
	watchlists, err := s.store.Watchlists().ListActive(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("lettura watchlist attive: %w", err)
	}
	if len(watchlists) == 0 {
		return 0, 0, nil
	}

	priced, err := s.priceWatchlists(ctx, watchlists)
	if err != nil {
		return 0, 0, err
	}

	now := s.now().UTC()
	paused := 0
	for i, wl := range watchlists {
		evaluated++
		p := priced[i]

		var next domain.WatchlistEvaluation
		if len(p.missing) > 0 {
			// Un totale parziale sembrerebbe un ribasso: si mette in pausa senza toccare il resto dello stato.
			paused++
			next = domain.WatchlistEvaluation{
				LastKnownPriceEUR: wl.LastKnownPriceEUR, LastAlertedAt: wl.LastAlertedAt,
				LastAlertedPriceEUR: wl.LastAlertedPriceEUR, MissingCards: p.missing,
			}
		} else {
			var notify bool
			notify, next = wl.Evaluate(p.totalEUR, now)
			if notify {
				if s.sender == nil {
					continue
				}
				if sendErr := s.sender.SendMessage(ctx, wl.TelegramChatID, formatAlertMessage(wl, p.totalEUR, p.link, s.publicURL)); sendErr != nil {
					// Stato invariato: si riprova alla prossima valutazione.
					s.logger.Warn("invio alert Telegram fallito", "watchlist_id", wl.ID, "err", sendErr)
					continue
				}
				triggered++
			}
		}

		if updErr := s.store.Watchlists().UpdateEvaluation(ctx, wl.ID, next); updErr != nil {
			s.logger.Warn("aggiornamento stato watchlist fallito", "watchlist_id", wl.ID, "err", updErr)
		}
	}

	s.logger.Info("valutazione alert completata", "evaluated", evaluated, "triggered", triggered, "paused", paused)
	return evaluated, triggered, nil
}

type pricedWatchlist struct {
	totalEUR float64
	link     string
	// missing elenca le carte senza prezzo attuale: se non è vuoto il totale è parziale.
	missing []string
}

func (s *AlertService) priceWatchlists(ctx context.Context, wls []domain.Watchlist) ([]pricedWatchlist, error) {
	since, err := freshSince(ctx, s.store)
	if err != nil {
		return nil, err
	}

	var sids, oids []string
	seen := make(map[string]bool)
	for _, wl := range wls {
		for _, it := range wl.Items {
			switch {
			case it.ScryfallID != "":
				if !seen[it.ScryfallID] {
					seen[it.ScryfallID] = true
					sids = append(sids, it.ScryfallID)
				}
			case !seen[it.OracleID]:
				seen[it.OracleID] = true
				oids = append(oids, it.OracleID)
			}
		}
	}

	printings := make(map[string][]domain.Card, len(sids)+len(oids))
	if len(sids) > 0 {
		cards, err := s.store.Cards().GetByScryfallIDs(ctx, sids)
		if err != nil {
			return nil, err
		}
		for _, c := range onlyFresh(cards, since) {
			printings[c.ID] = []domain.Card{c}
		}
	}
	if len(oids) > 0 {
		cards, err := s.store.Cards().GetByOracleIDs(ctx, oids)
		if err != nil {
			return nil, err
		}
		for _, c := range onlyFresh(cards, since) {
			printings[c.OracleID] = append(printings[c.OracleID], c)
		}
	}

	out := make([]pricedWatchlist, len(wls))
	for i, wl := range wls {
		var sum float64
		for _, it := range wl.Items {
			// Per una stampa precisa non si ripiega sulla più economica: sembrerebbe un crollo di prezzo.
			key := it.ScryfallID
			if key == "" {
				key = it.OracleID
			}
			card, price, ok := domain.CheapestPrice(printings[key], it.IsFoil)
			if !ok {
				name := it.CardName
				if name == "" {
					name = wl.Name
				}
				out[i].missing = append(out[i].missing, name)
				continue
			}
			sum += price * float64(max(it.Quantity, 1))
			if out[i].link == "" {
				out[i].link = card.CardmarketURI
			}
		}
		out[i].totalEUR = domain.RoundEUR(sum)
	}
	return out, nil
}

// listNames abbrevia un elenco di carte per un messaggio.
func listNames(names []string) string {
	const shown = 3
	if len(names) <= shown {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s e altre %d", strings.Join(names[:shown], ", "), len(names)-shown)
}

func formatAlertMessage(wl domain.Watchlist, currentEUR float64, cardmarketURI, publicURL string) string {
	kindLabel := "Carta"
	if wl.Type == domain.WatchlistDeck {
		kindLabel = "Decklist"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "📉 <b>DeckDrop Alert — Soglia Raggiunta!</b>\n\n")
	fmt.Fprintf(&b, "• <b>%s:</b> %s\n", kindLabel, html.EscapeString(wl.Name))
	fmt.Fprintf(&b, "• <b>Prezzo attuale:</b> €%.2f\n", currentEUR)
	fmt.Fprintf(&b, "• <b>Tua soglia:</b> €%.2f\n", wl.TargetPriceEUR)
	if wl.LastKnownPriceEUR > currentEUR {
		diff := wl.LastKnownPriceEUR - currentEUR
		fmt.Fprintf(&b, "• <b>Ribasso rilevato:</b> -€%.2f\n", diff)
	}
	if wl.Type == domain.WatchlistCard && cardmarketURI != "" {
		fmt.Fprintf(&b, "\n🛒 <a href=\"%s\">Apri su Cardmarket</a>", html.EscapeString(cardmarketURI))
	} else if publicURL != "" {
		fmt.Fprintf(&b, "\n🔗 <a href=\"%s\">Apri DeckDrop</a>", html.EscapeString(publicURL))
	}
	fmt.Fprintf(&b, "\n\nTi riavviso solo se cala di un altro %.0f%%, o se risale sopra la soglia e poi scende di nuovo.", domain.AlertRepeatDropPct)
	return b.String()
}
