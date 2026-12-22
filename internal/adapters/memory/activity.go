package memory

import (
	"context"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
)

type memActivity struct{ s *Store }

func (r *memActivity) Touch(_ context.Context, chatID string, now time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	a, ok := r.s.activity[chatID]
	if !ok {
		a = domain.UserActivity{ChatID: chatID, FirstSeen: now}
	}
	a.LastSeen = now
	r.s.activity[chatID] = a
	return nil
}

func (r *memActivity) List(context.Context) ([]domain.UserActivity, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	out := make([]domain.UserActivity, 0, len(r.s.activity))
	for _, a := range r.s.activity {
		out = append(out, a)
	}
	return out, nil
}

func (r *memActivity) Get(_ context.Context, chatID string) (*domain.UserActivity, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	a, ok := r.s.activity[chatID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &a, nil
}

func (r *memActivity) Delete(_ context.Context, chatID string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	delete(r.s.activity, chatID)
	return nil
}
