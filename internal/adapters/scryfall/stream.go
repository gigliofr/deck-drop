package scryfall

import (
	"bufio"
	"compress/gzip"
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
	"unicode"

	"github.com/gigliofr/deck-drop/internal/domain"
)

const (
	userAgent  = "DeckDrop/0.1 (https://github.com/gigliofr/deck-drop)"
	maxRetries = 3
)

// BulkMetadata descrive la risposta di https://api.scryfall.com/bulk-data/default-cards.
// Supporta sia il formato corrente Scryfall (.jsonl.gz in jsonl_download_uri) sia il formato legacy JSON array (download_uri).
type BulkMetadata struct {
	Object           string `json:"object"`
	Type             string `json:"type"`
	UpdatedAt        string `json:"updated_at"`
	DownloadURI      string `json:"download_uri"`
	JSONLDownloadURI string `json:"jsonl_download_uri"`
	Size             int64  `json:"size"`
	CompressedSize   int64  `json:"compressed_size"`
}

// EffectiveURI restituisce l'URI di download preferendo l'archivio compresso .jsonl.gz.
func (m BulkMetadata) EffectiveURI() string {
	if u := strings.TrimSpace(m.JSONLDownloadURI); u != "" {
		return u
	}
	return strings.TrimSpace(m.DownloadURI)
}

// EffectiveSize restituisce la dimensione nota del payload (compressa o non compressa).
func (m BulkMetadata) EffectiveSize() int64 {
	if m.CompressedSize > 0 {
		return m.CompressedSize
	}
	return m.Size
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

// FetchMetadata recupera jsonl_download_uri / download_uri e timestamp dell'ultimo default-cards.
func (c *BulkClient) FetchMetadata(ctx context.Context) (*BulkMetadata, error) {
	body, err := c.getWithRetry(ctx, c.bulkURL)
	if err != nil {
		return nil, fmt.Errorf("scryfall bulk metadata: %w", err)
	}
	var meta BulkMetadata
	if err := json.Unmarshal(body, &meta); err != nil {
		return nil, fmt.Errorf("scryfall decode metadata: %w", err)
	}
	if meta.EffectiveURI() == "" && meta.Object == "list" {
		var list struct {
			Data []BulkMetadata `json:"data"`
		}
		if err := json.Unmarshal(body, &list); err == nil {
			for _, item := range list.Data {
				if item.Type == "default_cards" && item.EffectiveURI() != "" {
					return &item, nil
				}
			}
		}
	}
	if meta.EffectiveURI() == "" {
		return nil, errors.New("scryfall metadata: jsonl_download_uri/download_uri vuoto")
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
	req.Header.Set("Accept", "*/*")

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

// StreamCards legge sia un flusso JSONL (.jsonl / .jsonl.gz, un oggetto per riga) sia un array JSON ([...]),
// decomprimendo automaticamente eventuali stream gzip (magic header 0x1f 0x8b) con RAM < 50 MB.
func StreamCards(ctx context.Context, r io.Reader, now time.Time, onCard func(card domain.Card) error) (processed int, kept int, err error) {
	br := bufio.NewReaderSize(r, 64<<10)

	// Rileva automaticamente compressione gzip (es. default-cards-*.jsonl.gz di Scryfall).
	if magic, peekErr := br.Peek(2); peekErr == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		gz, gzErr := gzip.NewReader(br)
		if gzErr != nil {
			return 0, 0, fmt.Errorf("apertura stream gzip: %w", gzErr)
		}
		defer gz.Close()
		br = bufio.NewReaderSize(gz, 64<<10)
	}

	firstByte, err := peekFirstNonSpace(br)
	if errors.Is(err, io.EOF) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, fmt.Errorf("lettura inizio stream: %w", err)
	}

	dec := json.NewDecoder(br)
	ts := now.UTC()

	handleRaw := func(rc *rawCard) error {
		processed++
		card, ok := normalizeCard(rc, ts)
		if !ok {
			return nil
		}
		kept++
		return onCard(card)
	}

	// Caso A: Array JSON classico [ {...}, {...} ]
	if firstByte == '[' {
		tok, err := dec.Token()
		if err != nil {
			return 0, 0, fmt.Errorf("apertura JSON array: %w", err)
		}
		if delim, ok := tok.(json.Delim); !ok || delim != '[' {
			return 0, 0, fmt.Errorf("atteso '[', trovato %v", tok)
		}
		for dec.More() {
			if err := ctx.Err(); err != nil {
				return processed, kept, err
			}
			var rc rawCard
			if err := dec.Decode(&rc); err != nil {
				return processed, kept, fmt.Errorf("decodifica elemento #%d: %w", processed+1, err)
			}
			if err := handleRaw(&rc); err != nil {
				return processed, kept, err
			}
		}
		_, _ = dec.Token()
		return processed, kept, nil
	}

	// Caso B: JSON Lines (.jsonl), un oggetto JSON autonomo per riga.
	for {
		if err := ctx.Err(); err != nil {
			return processed, kept, err
		}
		var rc rawCard
		if err := dec.Decode(&rc); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return processed, kept, fmt.Errorf("decodifica JSONL riga #%d: %w", processed+1, err)
		}
		if err := handleRaw(&rc); err != nil {
			return processed, kept, err
		}
	}
	return processed, kept, nil
}

func peekFirstNonSpace(br *bufio.Reader) (byte, error) {
	for {
		b, err := br.ReadByte()
		if err != nil {
			return 0, err
		}
		if !unicode.IsSpace(rune(b)) {
			if err := br.UnreadByte(); err != nil {
				return 0, err
			}
			return b, nil
		}
	}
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
