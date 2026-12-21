package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gigliofr/deck-drop/internal/adapters/memory"
	"github.com/gigliofr/deck-drop/internal/adapters/telegram"
	"github.com/gigliofr/deck-drop/internal/application"
	"github.com/gigliofr/deck-drop/internal/domain"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type recordedMsg struct {
	chatID string
	text   string
}

type mockTelegramSender struct {
	mu   sync.Mutex
	msgs []recordedMsg
}

func (m *mockTelegramSender) SendMessage(_ context.Context, chatID, htmlText string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.msgs = append(m.msgs, recordedMsg{chatID: chatID, text: htmlText})
	return nil
}

func TestRESTEndpointsAndAlertEvaluation(t *testing.T) {
	ctx := context.Background()
	st := memory.New()
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

	_ = st.Cards().UpsertBatch(ctx, []domain.Card{
		{
			ID: "sheoldred-dmu", OracleID: "ora-sheoldred", Name: "Sheoldred, the Apocalypse",
			SetCode: "dmu", SetName: "Dominaria United", CollectorNumber: "107", Rarity: "mythic",
			CurrentPrices: domain.CurrentPrices{EUR: 49.00},
			Stats:         domain.CardStats{Avg30dEUR: 62.00, Min90dEUR: 49.00, Max90dEUR: 70.00, DropPct7d: -20.97, DropPct30d: -20.97, IsCheapest: true},
			UpdatedAt:     now,
		},
		{
			ID: "bolt-2x2", OracleID: "ora-bolt", Name: "Lightning Bolt",
			SetCode: "2x2", SetName: "Double Masters 2022", CollectorNumber: "117", Rarity: "uncommon",
			CurrentPrices: domain.CurrentPrices{EUR: 1.50},
			UpdatedAt:     now,
		},
	})

	sender := &mockTelegramSender{}
	cardSvc := application.NewCardService(st)
	deckSvc := application.NewDeckService(st)
	alertSvc := application.NewAlertService(st, sender, "https://deckdrop.example.it", nil)

	// Mock HTTP transport in-memory per verificare il webhook /status senza aprire socket di rete
	var botSent []string
	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if txt, ok := body["text"].(string); ok {
				botSent = append(botSent, txt)
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	bot := telegram.NewBot(telegram.Config{
		Token:         "test-token",
		WebhookSecret: "sec-123",
		PublicURL:     "https://deckdrop.example.it",
		BaseURL:       "https://api.telegram.test",
		HTTPClient:    mockClient,
	}, cardSvc, alertSvc)

	srv := NewServer(ServerOptions{
		Store:    st,
		CardSvc:  cardSvc,
		DeckSvc:  deckSvc,
		AlertSvc: alertSvc,
		Bot:      bot,

		TelegramWebhook: true,
	})
	router := srv.Router()

	// 1. GET /api/v1/health
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health expected 200, got %d", rec.Code)
	}

	// 2. GET /api/v1/market/dips
	req = httptest.NewRequest(http.MethodGet, "/api/v1/market/dips?min_price=2.0&limit=10", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Sheoldred") {
		t.Fatalf("dips expected Sheoldred, got status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 3. POST /api/v1/decks/analyze
	analyzeBody := `{"decklist":"2 Sheoldred, the Apocalypse\n4 Lightning Bolt","pricing_mode":"cheapest_printing"}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/decks/analyze", strings.NewReader(analyzeBody))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("analyze expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. POST /api/v1/alerts + EvaluateAll (con verifica cooldown 24h)
	cookie := connectChat(t, router, st, "998877")
	alertBody := `{"type":"card","name":"Sheoldred, the Apocalypse","target_price_eur":50.00,"items":[{"oracle_id":"ora-sheoldred","quantity":1}]}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/alerts", bytes.NewBufferString(alertBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create alert expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var created domain.Watchlist
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	evalCount, trigCount, err := alertSvc.EvaluateAll(ctx)
	if err != nil || evalCount != 1 || trigCount != 1 {
		t.Fatalf("expected 1 evaluated / 1 triggered, got eval=%d trig=%d err=%v", evalCount, trigCount, err)
	}
	// Seconda valutazione immediata: deve scattare il cooldown 24h (0 notifiche duplicate)
	_, trigCount2, _ := alertSvc.EvaluateAll(ctx)
	if trigCount2 != 0 {
		t.Fatalf("expected 0 triggered due to 24h cooldown, got %d", trigCount2)
	}

	// 5. Webhook Telegram /start e /status
	webhookPayload := `{"update_id":1,"message":{"message_id":10,"chat":{"id":998877},"text":"/status"}}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/telegram/webhook", strings.NewReader(webhookPayload))
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "sec-123")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || len(botSent) != 1 || !strings.Contains(botSent[0], "Sheoldred") {
		t.Fatalf("telegram /status failed: code=%d sent=%+v", rec.Code, botSent)
	}

	// 6. DELETE /api/v1/alerts/{id}
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/alerts/"+created.ID, nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete alert expected 204, got %d", rec.Code)
	}

	// 7. GET /privacy (gokit/privacyx)
	req = httptest.NewRequest(http.MethodGet, "/privacy", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "DeckDrop") {
		t.Fatalf("privacy expected 200 HTML with DeckDrop, got %d", rec.Code)
	}
}
