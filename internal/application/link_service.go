package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
	"github.com/gigliofr/gokit/authx/onetime"
)

// LinkTTL è la validità del codice inviato dal bot con /start.
const LinkTTL = 10 * time.Minute

const linkPurpose = "telegram-link"

// ErrLinkInvalid indica un codice sconosciuto, già usato o scaduto.
var ErrLinkInvalid = errors.New("codice non valido o scaduto: invia di nuovo /start al bot")

// LinkService collega un browser a una chat Telegram con codici monouso:
// solo chi legge la chat riceve il codice, quindi possederlo prova di esserne il titolare.
type LinkService struct {
	tokens *onetime.Tokens
}

// NewLinkService crea un LinkService sullo store indicato.
func NewLinkService(store domain.Store) *LinkService {
	return &LinkService{tokens: onetime.New(store.LinkTokens(), LinkTTL)}
}

// Issue crea un codice monouso per chatID.
func (s *LinkService) Issue(ctx context.Context, chatID string) (string, error) {
	return s.tokens.Issue(ctx, linkPurpose, chatID)
}

// Redeem consuma il codice e restituisce il chat ID collegato.
func (s *LinkService) Redeem(ctx context.Context, code string) (string, error) {
	chatID, err := s.tokens.Redeem(ctx, linkPurpose, strings.TrimSpace(code))
	if errors.Is(err, onetime.ErrInvalid) || errors.Is(err, onetime.ErrExpired) {
		return "", ErrLinkInvalid
	}
	return chatID, err
}
