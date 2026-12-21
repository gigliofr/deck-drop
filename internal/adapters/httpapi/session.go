package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/gigliofr/deck-drop/internal/application"
	"github.com/gigliofr/gokit/authx/session"
	"github.com/gigliofr/gokit/httpx"
)

const (
	sessionCookie = "deckdrop_session"
	sessionTTL    = 30 * 24 * time.Hour
)

type chatIDKey struct{}

// newSessionSigner ricava la chiave di firma dal segreto dell'app. Senza segreto (sviluppo)
// usa una chiave casuale: le sessioni durano fino al riavvio.
func newSessionSigner(secret string, secure bool) *session.Signer {
	var key []byte
	if secret != "" {
		m := hmac.New(sha256.New, []byte(secret))
		m.Write([]byte("deckdrop-session-v1"))
		key = m.Sum(nil)
	} else {
		key = make([]byte, 32)
		_, _ = rand.Read(key)
	}
	// 64 caratteri esadecimali: sempre oltre il minimo richiesto da gokit.
	signer, err := session.NewSigner(hex.EncodeToString(key), secure)
	if err != nil {
		panic(err)
	}
	return signer
}

// requireSession lascia passare solo i browser collegati e mette il chat ID nel context.
func (s *Server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chatID, ok := s.sessions.Get(r, sessionCookie)
		if !ok || chatID == "" {
			httpx.Error(w, http.StatusUnauthorized, "collega Telegram per gestire i tuoi alert")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), chatIDKey{}, chatID)))
	})
}

func chatIDFromSession(r *http.Request) (string, bool) {
	id, _ := r.Context().Value(chatIDKey{}).(string)
	return id, id != ""
}

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request) {
	chatID, ok := s.sessions.Get(r, sessionCookie)
	connected := ok && chatID != ""
	if connected {
		s.touch(r, chatID)
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"connected": connected})
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "payload JSON non valido")
		return
	}
	chatID, err := s.links.Redeem(r.Context(), in.Code)
	if errors.Is(err, application.ErrLinkInvalid) {
		httpx.Error(w, http.StatusUnauthorized, err.Error())
		return
	}
	if err != nil {
		s.opts.Logger.Error("riscatto codice di collegamento fallito", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "errore interno del server")
		return
	}
	s.sessions.Set(w, sessionCookie, chatID, sessionTTL)
	s.touch(r, chatID)
	s.opts.Analytics.Track(r, "telegram_connected", nil)
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"connected": true})
}

// touch registra la visita. Un errore non deve impedire l'uso del sito.
func (s *Server) touch(r *http.Request, chatID string) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.usage.Touch(ctx, chatID); err != nil {
		s.opts.Logger.Warn("visita non registrata", "err", err)
	}
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, _ *http.Request) {
	s.clearSession(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.opts.SecureCookies, SameSite: http.SameSiteLaxMode,
	})
}
