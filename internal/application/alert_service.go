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
	alertCooldown = 24 * time.Hour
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

	currentPrice, _, err := s.computeWatchlistsPrices(ctx, []domain.Watchlist{{Items: cleanedItems}})
	if err != nil {
		return nil, err
	}

	wl := &domain.Watchlist{
		TelegramChatID:    chatID,
		Type:              wlType,
		Name:              name,
		TargetPriceEUR:    domain.RoundEUR(in.TargetPriceEUR),
		Items:             cleanedItems,
		LastKnownPriceEUR: currentPrice[0],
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

// EvaluateAll valuta tutti gli alert attivi (invocato subito dopo l'ETL giornaliero Scryfall)
// rispettando il cooldown di 24h per singola watchlist.
func (s *AlertService) EvaluateAll(ctx context.Context) (evaluated int, triggered int, err error) {
	watchlists, err := s.store.Watchlists().ListActive(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("lettura watchlist attive: %w", err)
	}
	if len(watchlists) == 0 {
		return 0, 0, nil
	}

	prices, links, err := s.computeWatchlistsPrices(ctx, watchlists)
	if err != nil {
		return 0, 0, err
	}

	now := s.now().UTC()
	for i, wl := range watchlists {
		evaluated++
		currEUR := prices[i]
		if currEUR <= 0 {
			continue
		}

		cooldownActive := wl.LastAlertedAt != nil && now.Sub(*wl.LastAlertedAt) < alertCooldown
		shouldAlert := currEUR <= wl.TargetPriceEUR && !cooldownActive

		var alertedAt *time.Time
		if shouldAlert && s.sender != nil {
			msg := formatAlertMessage(wl, currEUR, links[i], s.publicURL)
			if sendErr := s.sender.SendMessage(ctx, wl.TelegramChatID, msg); sendErr != nil {
				s.logger.Warn("invio alert Telegram fallito", "watchlist_id", wl.ID, "err", sendErr)
			} else {
				alertedAt = &now
				triggered++
			}
		}

		if updErr := s.store.Watchlists().UpdateEvaluation(ctx, wl.ID, currEUR, alertedAt); updErr != nil {
			s.logger.Warn("aggiornamento stato watchlist fallito", "watchlist_id", wl.ID, "err", updErr)
		}
	}

	s.logger.Info("valutazione alert completata", "evaluated", evaluated, "triggered", triggered)
	return evaluated, triggered, nil
}

func (s *AlertService) computeWatchlistsPrices(ctx context.Context, wls []domain.Watchlist) ([]float64, []string, error) {
	sidSet := make(map[string]bool)
	oidSet := make(map[string]bool)
	var sids, oids []string

	for _, wl := range wls {
		for _, it := range wl.Items {
			if it.ScryfallID != "" && !sidSet[it.ScryfallID] {
				sidSet[it.ScryfallID] = true
				sids = append(sids, it.ScryfallID)
			}
			if it.OracleID != "" && !oidSet[it.OracleID] {
				oidSet[it.OracleID] = true
				oids = append(oids, it.OracleID)
			}
		}
	}

	bySID := make(map[string]domain.Card, len(sids))
	if len(sids) > 0 {
		cards, err := s.store.Cards().GetByScryfallIDs(ctx, sids)
		if err != nil {
			return nil, nil, err
		}
		for _, c := range cards {
			bySID[c.ID] = c
		}
	}

	cheapestByOID := make(map[string]domain.Card, len(oids))
	if len(oids) > 0 {
		cards, err := s.store.Cards().GetByOracleIDs(ctx, oids)
		if err != nil {
			return nil, nil, err
		}
		grouped := make(map[string][]domain.Card)
		for _, c := range cards {
			grouped[c.OracleID] = append(grouped[c.OracleID], c)
		}
		for oid, list := range grouped {
			domain.SortPrintingsCheapestFirst(list)
			if len(list) > 0 {
				cheapestByOID[oid] = list[0]
			}
		}
	}

	totals := make([]float64, len(wls))
	primaryLink := make([]string, len(wls))

	for i, wl := range wls {
		var sum float64
		for _, it := range wl.Items {
			qty := it.Quantity
			if qty <= 0 {
				qty = 1
			}
			var card domain.Card
			var found bool
			if it.ScryfallID != "" {
				card, found = bySID[it.ScryfallID]
			}
			if !found && it.OracleID != "" {
				card, found = cheapestByOID[it.OracleID]
			}
			if !found {
				continue
			}
			price := card.CurrentPrices.EUR
			if price <= 0 {
				price = card.CurrentPrices.EURFoil
			}
			sum += price * float64(qty)
			if primaryLink[i] == "" && card.CardmarketURI != "" {
				primaryLink[i] = card.CardmarketURI
			}
		}
		totals[i] = domain.RoundEUR(sum)
	}
	return totals, primaryLink, nil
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
	return b.String()
}
