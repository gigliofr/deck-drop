package application

import (
	"context"
	"fmt"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
)

// UsageService misura se chi collega Telegram poi torna.
// Le visite anonime le conta già site-analytics.
type UsageService struct {
	store domain.Store
	now   func() time.Time
}

// NewUsageService crea un UsageService.
func NewUsageService(store domain.Store) *UsageService {
	return &UsageService{store: store, now: time.Now}
}

// Touch registra la visita di un utente collegato.
func (s *UsageService) Touch(ctx context.Context, chatID string) error {
	return s.store.Activity().Touch(ctx, chatID, s.now().UTC())
}

// Report restituisce il riepilogo leggibile da mandare al gestore.
func (s *UsageService) Report(ctx context.Context) (string, error) {
	activity, err := s.store.Activity().List(ctx)
	if err != nil {
		return "", err
	}
	alerts, err := s.store.Watchlists().ListActive(ctx)
	if err != nil {
		return "", err
	}
	st := domain.ComputeUsage(activity, alerts, s.now())
	return fmt.Sprintf(
		"Nuovi collegati (7 giorni): %d\nAttivi (30 giorni): %d\nTornati dopo almeno una settimana: %d\nAlert attivi: %d, di %d utenti",
		st.NewUsers7d, st.ActiveUsers30d, st.Returning30d, st.ActiveAlerts, st.UsersWithAlerts), nil
}
