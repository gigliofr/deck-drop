package memory

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
	"github.com/gigliofr/gokit/authx/onetime"
)

// Store implementa domain.Store interamente in memoria per test e sviluppo locale (APP_ENV=development).
type Store struct {
	mu         sync.RWMutex
	cards      map[string]domain.Card
	history    map[string]map[string]domain.PricePoint // scryfallID -> date -> point
	watchlists map[string]domain.Watchlist
	etlStatus  domain.ETLStatus
	linkTokens *onetime.Memory
}

// New crea uno Store in-memory vuoto e thread-safe.
func New() *Store {
	return &Store{
		cards:      make(map[string]domain.Card),
		history:    make(map[string]map[string]domain.PricePoint),
		watchlists: make(map[string]domain.Watchlist),
		linkTokens: onetime.NewMemory(),
	}
}

func (s *Store) Cards() domain.CardRepository                { return &memCards{s} }
func (s *Store) PriceHistory() domain.PriceHistoryRepository { return &memHistory{s} }
func (s *Store) Watchlists() domain.WatchlistRepository      { return &memWatchlists{s} }
func (s *Store) SystemState() domain.SystemStateRepository   { return &memState{s} }
func (s *Store) LinkTokens() onetime.Store                   { return s.linkTokens }
func (s *Store) Ping(context.Context) error                  { return nil }

type memCards struct{ s *Store }

func (r *memCards) UpsertBatch(_ context.Context, cards []domain.Card) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, c := range cards {
		c.NormalizeNames()
		if existing, ok := r.s.cards[c.ID]; ok && c.Stats == (domain.CardStats{}) {
			c.Stats = existing.Stats
		}
		r.s.cards[c.ID] = c
	}
	return nil
}

func (r *memCards) UpdateStatsBatch(_ context.Context, stats map[string]domain.CardStats) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for id, st := range stats {
		if c, ok := r.s.cards[id]; ok {
			c.Stats = st
			r.s.cards[id] = c
		}
	}
	return nil
}

func (r *memCards) GetByScryfallID(_ context.Context, id string) (*domain.Card, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	c, ok := r.s.cards[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	copyCard := c
	return &copyCard, nil
}

func (r *memCards) GetByScryfallIDs(_ context.Context, ids []string) ([]domain.Card, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	out := make([]domain.Card, 0, len(ids))
	for _, id := range ids {
		if c, ok := r.s.cards[id]; ok {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r *memCards) GetByOracleID(_ context.Context, oracleID string) ([]domain.Card, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	var out []domain.Card
	for _, c := range r.s.cards {
		if c.OracleID == oracleID {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return nil, domain.ErrNotFound
	}
	domain.SortPrintingsCheapestFirst(out)
	return out, nil
}

func (r *memCards) GetByOracleIDs(_ context.Context, oracleIDs []string) ([]domain.Card, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	set := make(map[string]bool, len(oracleIDs))
	for _, id := range oracleIDs {
		set[id] = true
	}
	var out []domain.Card
	for _, c := range r.s.cards {
		if set[c.OracleID] {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r *memCards) FindByNames(_ context.Context, lowerNames []string) ([]domain.Card, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	set := make(map[string]bool, len(lowerNames))
	for _, n := range lowerNames {
		set[strings.ToLower(strings.TrimSpace(n))] = true
	}
	var out []domain.Card
	for _, c := range r.s.cards {
		if set[c.NameLower] || (c.FrontNameLower != "" && set[c.FrontNameLower]) {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r *memCards) FindPricesByNames(ctx context.Context, lowerNames []string) ([]domain.Card, error) {
	return r.FindByNames(ctx, lowerNames)
}

func (r *memCards) FindBySetCollectors(_ context.Context, keys []domain.SetCollectorKey) ([]domain.Card, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	set := make(map[string]bool, len(keys))
	for _, k := range keys {
		set[strings.ToLower(strings.TrimSpace(k.SetCode))+"#"+strings.ToLower(strings.TrimSpace(k.CollectorNumber))] = true
	}
	var out []domain.Card
	for _, c := range r.s.cards {
		if set[c.SetCode+"#"+c.CollectorNumber] {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r *memCards) SearchAutocomplete(_ context.Context, query string, limit int) ([]domain.CardSearchResult, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return []domain.CardSearchResult{}, nil
	}
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()

	matchedOracles := make(map[string]bool)
	for _, c := range r.s.cards {
		if strings.Contains(c.NameLower, q) {
			oid := c.OracleID
			if oid == "" {
				oid = c.NameLower
			}
			matchedOracles[oid] = true
		}
	}
	var matched []domain.Card
	for _, c := range r.s.cards {
		oid := c.OracleID
		if oid == "" {
			oid = c.NameLower
		}
		if matchedOracles[oid] {
			matched = append(matched, c)
		}
	}
	return domain.GroupCardsForSearch(matched, q, limit), nil
}

func (r *memCards) ListTopDips(_ context.Context, filter domain.DipFilter) ([]domain.Card, error) {
	minPrice := filter.MinPrice
	if minPrice <= 0 {
		minPrice = 2.0
	}
	limit := filter.Limit
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	maxDrop := filter.MaxDropPct
	if maxDrop >= 0 {
		maxDrop = -0.01
	}
	raritySet := make(map[string]bool, len(filter.Rarities))
	for _, rar := range filter.Rarities {
		raritySet[strings.ToLower(rar)] = true
	}

	r.s.mu.RLock()
	var candidates []domain.Card
	for _, c := range r.s.cards {
		if c.CurrentPrices.EUR < minPrice || c.Stats.DropPct7d > maxDrop {
			continue
		}
		if len(raritySet) > 0 && !raritySet[strings.ToLower(c.Rarity)] {
			continue
		}
		candidates = append(candidates, c)
	}
	r.s.mu.RUnlock()

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Stats.DropPct7d != candidates[j].Stats.DropPct7d {
			return candidates[i].Stats.DropPct7d < candidates[j].Stats.DropPct7d
		}
		return candidates[i].CurrentPrices.EUR > candidates[j].CurrentPrices.EUR
	})

	seenOracle := make(map[string]bool, limit)
	out := make([]domain.Card, 0, limit)
	for _, c := range candidates {
		key := c.OracleID
		if key == "" {
			key = c.ID
		}
		if seenOracle[key] {
			continue
		}
		seenOracle[key] = true
		out = append(out, c)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (r *memCards) Count(_ context.Context) (int64, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	return int64(len(r.s.cards)), nil
}

type memHistory struct{ s *Store }

func (r *memHistory) UpsertDailyBatch(_ context.Context, points []domain.PricePoint) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, p := range points {
		byDate, ok := r.s.history[p.ScryfallID]
		if !ok {
			byDate = make(map[string]domain.PricePoint)
			r.s.history[p.ScryfallID] = byDate
		}
		byDate[p.Date] = p
	}
	return nil
}

func (r *memHistory) GetByOracleID(_ context.Context, oracleID string, sinceDate string) ([]domain.PricePoint, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	var out []domain.PricePoint
	for _, byDate := range r.s.history {
		for _, p := range byDate {
			if p.OracleID == oracleID && (sinceDate == "" || p.Date >= sinceDate) {
				out = append(out, p)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out, nil
}

func (r *memHistory) GetByScryfallIDs(_ context.Context, ids []string, sinceDate string) (map[string][]domain.PricePoint, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	out := make(map[string][]domain.PricePoint, len(ids))
	for _, id := range ids {
		byDate, ok := r.s.history[id]
		if !ok {
			continue
		}
		pts := make([]domain.PricePoint, 0, len(byDate))
		for _, p := range byDate {
			if sinceDate == "" || p.Date >= sinceDate {
				pts = append(pts, p)
			}
		}
		sort.Slice(pts, func(i, j int) bool { return pts[i].Date < pts[j].Date })
		out[id] = pts
	}
	return out, nil
}

func (r *memHistory) ComputeStats(_ context.Context, currentPrices map[string]float64, since90d, since30d, since7d string) (map[string]domain.CardStats, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	out := make(map[string]domain.CardStats, len(currentPrices))
	for sid, curr := range currentPrices {
		var pts []domain.PricePoint
		if byDate, ok := r.s.history[sid]; ok {
			pts = make([]domain.PricePoint, 0, len(byDate))
			for _, p := range byDate {
				if since90d == "" || p.Date >= since90d {
					pts = append(pts, p)
				}
			}
		}
		out[sid] = domain.CalculateCardStats(curr, pts, since90d, since30d, since7d)
	}
	return out, nil
}

type memWatchlists struct{ s *Store }

func newHexID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (r *memWatchlists) Create(_ context.Context, wl *domain.Watchlist) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if wl.ID == "" {
		wl.ID = newHexID()
	}
	if wl.CreatedAt.IsZero() {
		wl.CreatedAt = time.Now().UTC()
	}
	copyWL := *wl
	copyWL.Items = append([]domain.WatchlistItem(nil), wl.Items...)
	r.s.watchlists[wl.ID] = copyWL
	return nil
}

func (r *memWatchlists) GetByID(_ context.Context, id string) (*domain.Watchlist, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	wl, ok := r.s.watchlists[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	copyWL := wl
	copyWL.Items = append([]domain.WatchlistItem(nil), wl.Items...)
	return &copyWL, nil
}

func (r *memWatchlists) ListByChatID(_ context.Context, chatID string) ([]domain.Watchlist, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	target := strings.TrimSpace(chatID)
	var out []domain.Watchlist
	for _, wl := range r.s.watchlists {
		if wl.Active && wl.TelegramChatID == target {
			copyWL := wl
			copyWL.Items = append([]domain.WatchlistItem(nil), wl.Items...)
			out = append(out, copyWL)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (r *memWatchlists) ListActive(_ context.Context) ([]domain.Watchlist, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	var out []domain.Watchlist
	for _, wl := range r.s.watchlists {
		if wl.Active {
			copyWL := wl
			copyWL.Items = append([]domain.WatchlistItem(nil), wl.Items...)
			out = append(out, copyWL)
		}
	}
	return out, nil
}

func (r *memWatchlists) UpdateEvaluation(_ context.Context, id string, lastKnownPrice float64, alertedAt *time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	wl, ok := r.s.watchlists[id]
	if !ok {
		return domain.ErrNotFound
	}
	wl.LastKnownPriceEUR = lastKnownPrice
	if alertedAt != nil {
		t := *alertedAt
		wl.LastAlertedAt = &t
	}
	r.s.watchlists[id] = wl
	return nil
}

func (r *memWatchlists) Delete(_ context.Context, chatID, id string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if wl, ok := r.s.watchlists[id]; !ok || wl.TelegramChatID != chatID {
		return domain.ErrNotFound
	}
	delete(r.s.watchlists, id)
	return nil
}

type memState struct{ s *Store }

func (r *memState) GetETLStatus(_ context.Context) (domain.ETLStatus, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	return r.s.etlStatus, nil
}

func (r *memState) SaveETLStatus(_ context.Context, st domain.ETLStatus) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.etlStatus = st
	return nil
}
