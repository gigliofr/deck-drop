package scryfall

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
)

const (
	userAgent  = "DeckDrop/0.1 (https://github.com/gigliofr/deck-drop)"
	maxRetries = 3
)

// BulkMetadata descrive la risposta di https://api.scryfall.com/bulk-data/default-cards.
type BulkMetadata struct {
	Object      string `json:"object"`
	Type        string `json:"type"`
	UpdatedAt   string `json:"updated_at"`
	DownloadURI string `json:"download_uri"`
	Size        int64  `json:"size"`
}

type rawImageURIs struct {
	Normal string `json:"normal"`
	Large  string `json:"large"`
}

type rawCardFace struct {
	Name      string        `json:"name"`
	ManaCost  string        `json:"mana_cost"`
	TypeLine  string        `json:"type_line"`
	ImageURIs *rawImageURIs `json:"image_uris"`
}

type rawCard struct {
	ID              string        `json:"id"`
	OracleID        string        `json:"oracle_id"`
	OracleIDs       []string      `json:"card_faces_oracle_ids,omitempty"`
	Name            string        `json:"name"`
	Lang            string        `json:"lang"`
	ReleasedAt      string        `json:"released_at"`
	Layout          string        `json:"layout"`
	Digital         bool          `json:"digital"`
	SetCode         string        `json:"set"`
	SetName         string        `json:"set_name"`
	SetType         string        `json:"set_type"`
	CollectorNumber string        `json:"collector_number"`
	Rarity          string        `json:"rarity"`
	TypeLine        string        `json:"type_line"`
	ManaCost        string        `json:"mana_cost"`
	ScryfallURI     string        `json:"scryfall_uri"`
	ImageURIs       *rawImageURIs `json:"image_uris"`
	CardFaces       []rawCardFace `json:"card_faces"`
	Prices          struct {
		EUR     *string `json:"eur"`
		EURFoil *string `json:"eur_foil"`
		USD     *string `json:"usd"`
	} `json:"prices"`
	PurchaseURIs struct {
		Cardmarket string `json:"cardmarket"`
	} `json:"purchase_uris"`
}

// BulkClient scarica in streaming i Bulk Data di Scryfall con retry/backoff (pattern mana-wise).
type BulkClient struct {
	metaClient   *http.Client
	streamClient *http.Client
	bulkURL      string
}

// NewBulkClient crea un client Scryfall Bulk Data.
func NewBulkClient(bulkURL string) *BulkClient {
	if strings.TrimSpace(bulkURL) == "" {
		bulkURL = "https://api.scryfall.com/bulk-data/default-cards"
	}
	return &BulkClient{
		metaClient:   &http.Client{Timeout: 30 * time.Second},
		streamClient: &http.Client{Timeout: 15 * time.Minute},
		bulkURL:      strings.TrimSpace(bulkURL),
	}
}

// FetchMetadata recupera download_uri e timestamp dell'ultimo default-cards.
func (c *BulkClient) FetchMetadata(ctx context.Context) (*BulkMetadata, error) {
	body, err := c.getWithRetry(ctx, c.bulkURL)
	if err != nil {
		return nil, fmt.Errorf("scryfall bulk metadata: %w", err)
	}
	var meta BulkMetadata
	if err := json.Unmarshal(body, &meta); err != nil {
		return nil, fmt.Errorf("scryfall decode metadata: %w", err)
	}
	if strings.TrimSpace(meta.DownloadURI) == "" {
		return nil, errors.New("scryfall metadata: download_uri vuoto")
	}
	return &meta, nil
}

// OpenBulkStream apre lo stream HTTP verso downloadURI senza caricarlo in memoria.
func (c *BulkClient) OpenBulkStream(ctx context.Context, downloadURI string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURI, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.streamClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("scryfall bulk download: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("scryfall bulk download HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}

func (c *BulkClient) getWithRetry(ctx context.Context, endpoint string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "application/json")

		resp, err := c.metaClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode == http.StatusOK {
			return body, nil
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			if attempt < maxRetries {
				delay := time.Duration(math.Pow(2, float64(attempt))*300) * time.Millisecond
				if resp.StatusCode == http.StatusTooManyRequests && delay < time.Second {
					delay = time.Second
				}
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(delay):
				}
				continue
			}
		}
		return nil, fmt.Errorf("HTTP %d su %s", resp.StatusCode, endpoint)
	}
	return nil, lastErr
}

// StreamCards legge un array JSON di carte Scryfall token-per-token (< 100 MB RAM),
// filtra digital/token/memorabilia e le carte prive di prezzo EUR, invocando onCard per ogni carta valida.
func StreamCards(ctx context.Context, r io.Reader, now time.Time, onCard func(card domain.Card) error) (processed int, kept int, err error) {
	dec := json.NewDecoder(r)

	tok, err := dec.Token()
	if err != nil {
		return 0, 0, fmt.Errorf("apertura JSON array: %w", err)
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '[' {
		return 0, 0, fmt.Errorf("atteso array JSON '[' iniziale, trovato %v", tok)
	}

	ts := now.UTC()
	for dec.More() {
		if err := ctx.Err(); err != nil {
			return processed, kept, err
		}
		var rc rawCard
		if err := dec.Decode(&rc); err != nil {
			return processed, kept, fmt.Errorf("decodifica elemento #%d: %w", processed+1, err)
		}
		processed++

		card, ok := normalizeCard(&rc, ts)
		if !ok {
			continue
		}
		kept++
		if err := onCard(card); err != nil {
			return processed, kept, err
		}
	}

	// Consuma il token di chiusura ']'
	_, _ = dec.Token()
	return processed, kept, nil
}

func isExcludedLayoutOrSet(layout, setType string) bool {
	switch strings.ToLower(strings.TrimSpace(layout)) {
	case "token", "double_faced_token", "emblem", "art_series", "reversible_card":
		if layout != "reversible_card" {
			return true
		}
	}
	switch strings.ToLower(strings.TrimSpace(setType)) {
	case "memorabilia", "token", "minigame":
		return true
	}
	return false
}

func parsePricePtr(p *string) float64 {
	if p == nil {
		return 0
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(*p), 64)
	if err != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return domain.RoundEUR(v)
}

func normalizeCard(rc *rawCard, now time.Time) (domain.Card, bool) {
	if rc == nil || rc.Digital || rc.ID == "" || rc.Name == "" {
		return domain.Card{}, false
	}
	// default-cards contiene le stampe canoniche in inglese (o lingua primaria se non esiste inglese).
	if isExcludedLayoutOrSet(rc.Layout, rc.SetType) {
		return domain.Card{}, false
	}

	eur := parsePricePtr(rc.Prices.EUR)
	eurFoil := parsePricePtr(rc.Prices.EURFoil)
	if eur <= 0 && eurFoil <= 0 {
		return domain.Card{}, false
	}
	usd := parsePricePtr(rc.Prices.USD)

	imgURI := ""
	backImgURI := ""
	if rc.ImageURIs != nil {
		imgURI = rc.ImageURIs.Normal
		if imgURI == "" {
			imgURI = rc.ImageURIs.Large
		}
	}
	// Fallback carte bifronte (MDFC / Transform) come in mana-wise: image_uris risiede in card_faces.
	if imgURI == "" && len(rc.CardFaces) > 0 && rc.CardFaces[0].ImageURIs != nil {
		imgURI = rc.CardFaces[0].ImageURIs.Normal
		if imgURI == "" {
			imgURI = rc.CardFaces[0].ImageURIs.Large
		}
	}
	if len(rc.CardFaces) > 1 && rc.CardFaces[1].ImageURIs != nil {
		backImgURI = rc.CardFaces[1].ImageURIs.Normal
	}

	manaCost := rc.ManaCost
	if manaCost == "" && len(rc.CardFaces) > 0 {
		manaCost = rc.CardFaces[0].ManaCost
	}
	typeLine := rc.TypeLine
	if typeLine == "" && len(rc.CardFaces) > 0 {
		typeLine = rc.CardFaces[0].TypeLine
	}

	oracleID := rc.OracleID
	if oracleID == "" {
		// Alcune carte reversible hanno oracle_id vuoto al root; usiamo id come fallback deterministico.
		oracleID = rc.ID
	}

	c := domain.Card{
		ID:              rc.ID,
		OracleID:        oracleID,
		Name:            rc.Name,
		SetCode:         strings.ToLower(strings.TrimSpace(rc.SetCode)),
		SetName:         rc.SetName,
		CollectorNumber: strings.ToLower(strings.TrimSpace(rc.CollectorNumber)),
		Rarity:          strings.ToLower(strings.TrimSpace(rc.Rarity)),
		TypeLine:        typeLine,
		ManaCost:        manaCost,
		ImageURI:        imgURI,
		BackImageURI:    backImgURI,
		ScryfallURI:     rc.ScryfallURI,
		CardmarketURI:   rc.PurchaseURIs.Cardmarket,
		ReleasedAt:      rc.ReleasedAt,
		CurrentPrices: domain.CurrentPrices{
			EUR:     eur,
			EURFoil: eurFoil,
			USD:     usd,
		},
		UpdatedAt: now,
	}
	c.NormalizeNames()
	return c, true
}
