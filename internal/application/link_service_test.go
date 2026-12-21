package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gigliofr/deck-drop/internal/adapters/memory"
	"github.com/gigliofr/gokit/authx/onetime"
)

func TestLinkServiceRejectsExpiredCode(t *testing.T) {
	st := memory.New()
	code := "codice-di-prova-gia-scaduto"
	_ = st.LinkTokens().Save(context.Background(), onetime.Record{
		Purpose: linkPurpose, Hash: onetime.Hash(code), Subject: "111", ExpiresAt: time.Now().Add(-time.Second),
	})
	if _, err := NewLinkService(st).Redeem(context.Background(), code); !errors.Is(err, ErrLinkInvalid) {
		t.Fatalf("codice scaduto: atteso ErrLinkInvalid, ottenuto %v", err)
	}
}
