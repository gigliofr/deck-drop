package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gigliofr/deck-drop/internal/adapters/memory"
	"github.com/gigliofr/deck-drop/internal/adapters/telegram"
	"github.com/gigliofr/deck-drop/internal/application"
	"github.com/gigliofr/deck-drop/internal/domain"
)

func do(t *testing.T, h http.Handler, method, path, body string, cookie *http.Cookie, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// connectChat emette un codice come farebbe il bot e lo scambia con il cookie di sessione.
func connectChat(t *testing.T, h http.Handler, st domain.Store, chatID string) *http.Cookie {
	t.Helper()
	code, err := application.NewLinkService(st).Issue(context.Background(), chatID)
	if err != nil {
		t.Fatal(err)
	}
	rec := do(t, h, http.MethodPost, "/api/v1/session", `{"code":"`+code+`"}`, nil)
	if rec.Code != http.StatusOK || len(rec.Result().Cookies()) != 1 {
		t.Fatalf("collegamento fallito: %d %s", rec.Code, rec.Body)
	}
	return rec.Result().Cookies()[0]
}

func sessionServer(t *testing.T, opts ServerOptions) (http.Handler, domain.Store) {
	t.Helper()
	st := memory.New()
	if err := st.Cards().UpsertBatch(context.Background(), []domain.Card{
		{ID: "c1", OracleID: "o1", Name: "Sol Ring", CurrentPrices: domain.CurrentPrices{EUR: 2}},
	}); err != nil {
		t.Fatal(err)
	}
	opts.Store = st
	opts.AlertSvc = application.NewAlertService(st, nil, "", nil)
	opts.SessionSecret = "segreto-di-test"
	opts.SecureCookies = true
	return NewServer(opts).Router(), st
}

const alertJSON = `{"type":"card","name":"Sol Ring","target_price_eur":1,"items":[{"oracle_id":"o1","quantity":1}]}`

func TestPersonalEndpointsRequireSession(t *testing.T) {
	h, _ := sessionServer(t, ServerOptions{})
	for _, tc := range [][2]string{
		{http.MethodGet, "/api/v1/alerts?chat_id=111"},
		{http.MethodPost, "/api/v1/alerts"},
		{http.MethodDelete, "/api/v1/alerts/abc"},
		{http.MethodGet, "/api/v1/privacy/export?chat_id=111"},
		{http.MethodDelete, "/api/v1/privacy/erase?chat_id=111"},
	} {
		forged := &http.Cookie{Name: sessionCookie, Value: "MTEx.9999999999.firma-falsa"}
		for _, c := range []*http.Cookie{nil, forged} {
			if rec := do(t, h, tc[0], tc[1], alertJSON, c); rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s (cookie=%v): atteso 401, ottenuto %d", tc[0], tc[1], c != nil, rec.Code)
			}
		}
	}
}

func TestUserCannotReachAnotherUsersAlerts(t *testing.T) {
	h, st := sessionServer(t, ServerOptions{})
	a, b := connectChat(t, h, st, "111"), connectChat(t, h, st, "222")

	rec := do(t, h, http.MethodPost, "/api/v1/alerts", alertJSON, b)
	var owned domain.Watchlist
	if err := json.Unmarshal(rec.Body.Bytes(), &owned); err != nil || rec.Code != http.StatusCreated || owned.TelegramChatID != "222" {
		t.Fatalf("creazione: %d %s", rec.Code, rec.Body)
	}

	// Il chat_id nella richiesta non conta: vale solo la sessione.
	if rec := do(t, h, http.MethodGet, "/api/v1/alerts?chat_id=222", "", a); strings.Contains(rec.Body.String(), owned.ID) {
		t.Fatalf("A legge gli alert di B: %s", rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/privacy/export?chat_id=222", "", a); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), owned.ID) {
		t.Fatalf("A esporta i dati di B: %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, "/api/v1/alerts/"+owned.ID, "", a); rec.Code != http.StatusNotFound {
		t.Fatalf("A elimina l'alert di B: %d", rec.Code)
	}
	if rec := do(t, h, http.MethodDelete, "/api/v1/privacy/erase?chat_id=222", "", a); rec.Code != http.StatusOK {
		t.Fatalf("erase di A: %d", rec.Code)
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/alerts", `{"telegram_chat_id":"222",`+alertJSON[1:], a); rec.Code != http.StatusBadRequest {
		t.Fatalf("chat ID nel payload: atteso 400, ottenuto %d", rec.Code)
	}

	if rec := do(t, h, http.MethodGet, "/api/v1/alerts", "", b); !strings.Contains(rec.Body.String(), owned.ID) {
		t.Fatalf("l'alert di B è sparito: %s", rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, "/api/v1/alerts/"+owned.ID, "", b); rec.Code != http.StatusNoContent {
		t.Fatalf("B non elimina il proprio alert: %d", rec.Code)
	}
}

func TestLinkCodeIsSingleUseAndCookieIsProtected(t *testing.T) {
	h, st := sessionServer(t, ServerOptions{})
	code, _ := application.NewLinkService(st).Issue(context.Background(), "111")
	body := `{"code":"` + code + `"}`

	rec := do(t, h, http.MethodPost, "/api/v1/session", body, nil)
	c := rec.Result().Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie non protetto: %+v", c)
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/session", body, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("codice riusato accettato: %d", rec.Code)
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/session", `{"code":"inventato-ma-abbastanza-lungo"}`, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("codice inventato accettato: %d", rec.Code)
	}
}

func TestCrossSiteWritesAreRejected(t *testing.T) {
	h, st := sessionServer(t, ServerOptions{})
	c := connectChat(t, h, st, "111")
	for site, want := range map[string]int{"same-origin": 201, "same-site": 403, "cross-site": 403} {
		if rec := do(t, h, http.MethodPost, "/api/v1/alerts", alertJSON, c, "Sec-Fetch-Site", site); rec.Code != want {
			t.Errorf("%s: atteso %d, ottenuto %d", site, want, rec.Code)
		}
	}
}

func TestAlertLimits(t *testing.T) {
	h, st := sessionServer(t, ServerOptions{})
	svc := application.NewAlertService(st, nil, "", nil)
	in := application.CreateAlertInput{TelegramChatID: "111", Name: "Sol Ring", TargetPriceEUR: 1, Items: []domain.WatchlistItem{{OracleID: "o1"}}}
	for range application.MaxAlertsPerChat {
		if _, err := svc.Create(context.Background(), in); err != nil {
			t.Fatal(err)
		}
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/alerts", alertJSON, connectChat(t, h, st, "111")); rec.Code != http.StatusBadRequest {
		t.Fatalf("oltre il limite di alert: %d", rec.Code)
	}
	in.TelegramChatID, in.Items = "222", make([]domain.WatchlistItem, application.MaxAlertItems+1)
	if _, err := svc.Create(context.Background(), in); err == nil {
		t.Fatal("oltre il limite di carte accettato")
	}
}

func TestTelegramStartAndWebhook(t *testing.T) {
	var sent []string
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		sent = append(sent, fmt.Sprint(body["text"]))
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Header: http.Header{}}, nil
	})}
	newBot := func(secret string) *telegram.Bot {
		return telegram.NewBot(telegram.Config{Token: "tok", WebhookSecret: secret, PublicURL: "https://dd.test", BaseURL: "https://api.telegram.test", HTTPClient: client}, nil, nil)
	}
	const hook = "/api/v1/telegram/webhook"
	start := func(id int64) string {
		return fmt.Sprintf(`{"update_id":1,"message":{"message_id":1,"chat":{"id":%d},"text":"/start"}}`, id)
	}

	off, _ := sessionServer(t, ServerOptions{Bot: newBot("sec")})
	if rec := do(t, off, http.MethodPost, hook, start(111), nil, "X-Telegram-Bot-Api-Secret-Token", "sec"); rec.Code < 400 {
		t.Fatalf("webhook esposto in modalità polling: %d", rec.Code)
	}
	noSecret, _ := sessionServer(t, ServerOptions{Bot: newBot(""), TelegramWebhook: true})
	if rec := do(t, noSecret, http.MethodPost, hook, start(111), nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("webhook senza segreto: %d", rec.Code)
	}
	if len(sent) != 0 {
		t.Fatalf("messaggi inviati per richieste rifiutate: %v", sent)
	}

	bot := newBot("sec")
	h, st := sessionServer(t, ServerOptions{Bot: bot, TelegramWebhook: true})
	bot.SetLinkService(application.NewLinkService(st))
	do(t, h, http.MethodPost, hook, start(111), nil, "X-Telegram-Bot-Api-Secret-Token", "sec")
	do(t, h, http.MethodPost, hook, start(-500), nil, "X-Telegram-Bot-Api-Secret-Token", "sec")
	if len(sent) != 2 {
		t.Fatalf("attesi 2 messaggi: %v", sent)
	}
	m := regexp.MustCompile(`https://dd\.test/#link=([\w-]+)`).FindStringSubmatch(sent[0])
	if m == nil {
		t.Fatalf("link assente: %s", sent[0])
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/session", `{"code":"`+m[1]+`"}`, nil); rec.Code != http.StatusOK {
		t.Fatalf("codice del bot rifiutato: %d", rec.Code)
	}
	if strings.Contains(sent[1], "#link=") || strings.Contains(sent[1], "<code>") {
		t.Fatalf("codice pubblicato in un gruppo: %s", sent[1])
	}
}
