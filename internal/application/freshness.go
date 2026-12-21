package application

import (
	"context"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
)

// freshSince è l'ora prima della quale un prezzo è considerato vecchio; zero = nessun controllo.
// Le carte che perdono il prezzo EUR su Scryfall restano nel database con l'ultimo noto.
// Si parte dall'ultimo ETL riuscito e non da adesso: se l'ETL salta un giorno i prezzi restano validi.
func freshSince(ctx context.Context, store domain.Store) (time.Time, error) {
	st, err := store.SystemState().GetETLStatus(ctx)
	if err != nil || st.LastSuccessAt == nil {
		return time.Time{}, err
	}
	return st.LastSuccessAt.Add(-domain.MaxPriceAge), nil
}

func onlyFresh(cards []domain.Card, since time.Time) []domain.Card {
	if since.IsZero() {
		return cards
	}
	out := make([]domain.Card, 0, len(cards))
	for _, c := range cards {
		if !c.UpdatedAt.Before(since) {
			out = append(out, c)
		}
	}
	return out
}
