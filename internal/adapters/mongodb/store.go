package mongodb

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
	"github.com/gigliofr/gokit/authx/onetime"
	"github.com/gigliofr/gokit/mongox"
	"github.com/gigliofr/gokit/privacyx"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	collCards        = "cards"
	collPriceHistory = "price_history"
	collWatchlists   = "watchlists"
	collSystemState  = "system_state"
	collLinkTokens   = "link_tokens"
	collActivity     = "user_activity"
	etlStateDocID    = "scryfall_etl"
)

// RetentionRules restituisce la regola TTL per price_history usata anche per l'informativa privacy.
func RetentionRules(retentionDays int) []privacyx.Retention {
	if retentionDays <= 0 {
		retentionDays = 90
	}
	return []privacyx.Retention{
		{
			Collection: collPriceHistory,
			Field:      "ts",
			After:      time.Duration(retentionDays) * 24 * time.Hour,
			Reason:     "Conservazione serie storica prezzi EUR entro i limiti del cluster MongoDB Atlas.",
		},
	}
}

// MongoStore implementa domain.Store su MongoDB tramite gokit/mongox.
type MongoStore struct {
	client       *mongo.Client
	db           *mongo.Database
	cards        *cardRepo
	priceHistory *priceHistoryRepo
	watchlists   *watchlistRepo
	systemState  *systemStateRepo
	linkTokens   *linkTokenRepo
	activity     *activityRepo
}

// New crea un MongoStore e garantisce tutti gli indici operativi + TTL retention.
func New(ctx context.Context, client *mongo.Client, dbName string, retentionDays int) (*MongoStore, error) {
	if client == nil {
		return nil, errors.New("mongodb: client nil")
	}
	if strings.TrimSpace(dbName) == "" {
		dbName = "deckdrop"
	}
	db := client.Database(dbName)

	idx := mongox.Indexes{
		collCards: {
			{Keys: bson.D{{Key: "oracle_id", Value: 1}}},
			{Keys: bson.D{{Key: "name_lower", Value: 1}}},
			{Keys: bson.D{{Key: "front_name_lower", Value: 1}}, Options: options.Index().SetSparse(true)},
			{Keys: bson.D{{Key: "set_code", Value: 1}, {Key: "collector_number", Value: 1}}},
			{
				// Radar dei cali: indicizza solo la stampa più economica di ogni carta.
				Keys: bson.D{{Key: "stats.is_cheapest", Value: 1}, {Key: "stats.drop_pct_7d", Value: 1}, {Key: "current_prices.eur", Value: -1}},
				Options: options.Index().SetName("idx_dips_cheapest").
					SetPartialFilterExpression(bson.M{"stats.is_cheapest": true}),
			},
		},
		collPriceHistory: {
			{
				Keys:    bson.D{{Key: "sid", Value: 1}, {Key: "d", Value: -1}},
				Options: options.Index().SetUnique(true).SetName("uniq_sid_date"),
			},
			{
				Keys:    bson.D{{Key: "oid", Value: 1}, {Key: "d", Value: -1}},
				Options: options.Index().SetName("idx_oid_date"),
			},
		},
		collWatchlists: {
			{Keys: bson.D{{Key: "telegram_chat_id", Value: 1}, {Key: "active", Value: 1}}},
			{Keys: bson.D{{Key: "active", Value: 1}}},
		},
		collActivity: {
			{
				// Chi non torna per UsageRetention sparisce da solo.
				Keys:    bson.D{{Key: "last_seen", Value: 1}},
				Options: options.Index().SetExpireAfterSeconds(int32(domain.UsageRetention.Seconds())).SetName("ttl_last_seen"),
			},
		},
		collLinkTokens: {
			{
				Keys:    bson.D{{Key: "purpose", Value: 1}, {Key: "hash", Value: 1}},
				Options: options.Index().SetUnique(true).SetName("uniq_purpose_hash"),
			},
			{
				// I codici mai usati spariscono da soli alla scadenza.
				Keys:    bson.D{{Key: "expires_at", Value: 1}},
				Options: options.Index().SetExpireAfterSeconds(0).SetName("ttl_expires_at"),
			},
		},
	}

	if err := mongox.EnsureIndexes(ctx, db, idx); err != nil {
		return nil, err
	}
	if err := mongox.EnsureRetention(ctx, db, RetentionRules(retentionDays)...); err != nil {
		return nil, err
	}

	return &MongoStore{
		client:       client,
		db:           db,
		cards:        &cardRepo{coll: db.Collection(collCards)},
		priceHistory: &priceHistoryRepo{coll: db.Collection(collPriceHistory)},
		watchlists:   &watchlistRepo{coll: db.Collection(collWatchlists)},
		systemState:  &systemStateRepo{coll: db.Collection(collSystemState)},
		linkTokens:   &linkTokenRepo{coll: db.Collection(collLinkTokens)},
		activity:     &activityRepo{coll: db.Collection(collActivity)},
	}, nil
}

func (s *MongoStore) Cards() domain.CardRepository                { return s.cards }
func (s *MongoStore) PriceHistory() domain.PriceHistoryRepository { return s.priceHistory }
func (s *MongoStore) Watchlists() domain.WatchlistRepository      { return s.watchlists }
func (s *MongoStore) SystemState() domain.SystemStateRepository   { return s.systemState }
func (s *MongoStore) LinkTokens() onetime.Store                   { return s.linkTokens }
func (s *MongoStore) Activity() domain.ActivityRepository         { return s.activity }
func (s *MongoStore) Ping(ctx context.Context) error              { return mongox.Ping(ctx, s.client) }

// ---------------------------------------------------------------------------
// CardRepository
// ---------------------------------------------------------------------------

type cardRepo struct {
	coll *mongo.Collection
}

func (r *cardRepo) UpsertBatch(ctx context.Context, cards []domain.Card) error {
	if len(cards) == 0 {
		return nil
	}
	models := make([]mongo.WriteModel, 0, len(cards))
	for i := range cards {
		c := cards[i]
		c.NormalizeNames()
		doc := bson.M{
			"$set": bson.M{
				"oracle_id":        c.OracleID,
				"name":             c.Name,
				"name_lower":       c.NameLower,
				"front_name_lower": c.FrontNameLower,
				"set_code":         c.SetCode,
				"set_name":         c.SetName,
				"collector_number": c.CollectorNumber,
				"rarity":           c.Rarity,
				"type_line":        c.TypeLine,
				"mana_cost":        c.ManaCost,
				"image_uri":        c.ImageURI,
				"back_image_uri":   c.BackImageURI,
				"scryfall_uri":     c.ScryfallURI,
				"cardmarket_uri":   c.CardmarketURI,
				"released_at":      c.ReleasedAt,
				"current_prices":   c.CurrentPrices,
				"updated_at":       c.UpdatedAt,
			},
			"$setOnInsert": bson.M{
				"stats": c.Stats,
			},
		}
		models = append(models, mongo.NewUpdateOneModel().
			SetFilter(bson.M{"_id": c.ID}).
			SetUpdate(doc).
			SetUpsert(true))
	}
	_, err := r.coll.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
	return err
}

func (r *cardRepo) UpdateStatsBatch(ctx context.Context, stats map[string]domain.CardStats) error {
	if len(stats) == 0 {
		return nil
	}
	const chunkSize = 1000
	models := make([]mongo.WriteModel, 0, chunkSize)
	flush := func() error {
		if len(models) == 0 {
			return nil
		}
		_, err := r.coll.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
		models = models[:0]
		return err
	}

	for scryfallID, st := range stats {
		models = append(models, mongo.NewUpdateOneModel().
			SetFilter(bson.M{"_id": scryfallID}).
			SetUpdate(bson.M{"$set": bson.M{"stats": st}}))
		if len(models) >= chunkSize {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	return flush()
}

func (r *cardRepo) GetByScryfallID(ctx context.Context, scryfallID string) (*domain.Card, error) {
	var c domain.Card
	err := r.coll.FindOne(ctx, bson.M{"_id": scryfallID}).Decode(&c)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *cardRepo) GetByScryfallIDs(ctx context.Context, scryfallIDs []string) ([]domain.Card, error) {
	if len(scryfallIDs) == 0 {
		return nil, nil
	}
	cur, err := r.coll.Find(ctx, bson.M{"_id": bson.M{"$in": scryfallIDs}})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []domain.Card
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *cardRepo) GetByOracleID(ctx context.Context, oracleID string) ([]domain.Card, error) {
	cur, err := r.coll.Find(ctx, bson.M{"oracle_id": oracleID})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []domain.Card
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, domain.ErrNotFound
	}
	domain.SortPrintingsCheapestFirst(out)
	return out, nil
}

func (r *cardRepo) GetByOracleIDs(ctx context.Context, oracleIDs []string) ([]domain.Card, error) {
	if len(oracleIDs) == 0 {
		return nil, nil
	}
	cur, err := r.coll.Find(ctx, bson.M{"oracle_id": bson.M{"$in": oracleIDs}})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []domain.Card
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *cardRepo) FindByNames(ctx context.Context, lowerNames []string) ([]domain.Card, error) {
	return r.findByNames(ctx, lowerNames, options.Find())
}

func (r *cardRepo) FindPricesByNames(ctx context.Context, lowerNames []string) ([]domain.Card, error) {
	return r.findByNames(ctx, lowerNames, options.Find().SetProjection(bson.M{
		"oracle_id": 1, "name": 1, "set_code": 1, "collector_number": 1,
		"image_uri": 1, "current_prices": 1, "updated_at": 1,
	}))
}

func (r *cardRepo) findByNames(ctx context.Context, lowerNames []string, opts *options.FindOptions) ([]domain.Card, error) {
	if len(lowerNames) == 0 {
		return nil, nil
	}
	filter := bson.M{
		"$or": []bson.M{
			{"name_lower": bson.M{"$in": lowerNames}},
			{"front_name_lower": bson.M{"$in": lowerNames}},
		},
	}
	cur, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []domain.Card
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *cardRepo) FindBySetCollectors(ctx context.Context, keys []domain.SetCollectorKey) ([]domain.Card, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	clauses := make([]bson.M, 0, len(keys))
	for _, k := range keys {
		clauses = append(clauses, bson.M{
			"set_code":         strings.ToLower(strings.TrimSpace(k.SetCode)),
			"collector_number": strings.ToLower(strings.TrimSpace(k.CollectorNumber)),
		})
	}
	cur, err := r.coll.Find(ctx, bson.M{"$or": clauses})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []domain.Card
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *cardRepo) SearchAutocomplete(ctx context.Context, query string, limit int) ([]domain.CardSearchResult, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return []domain.CardSearchResult{}, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 15
	}

	escaped := regexp.QuoteMeta(q)
	// Prima cerchiamo per prefisso su name_lower (sfrutta l'indice B-tree con ^...).
	prefixFilter := bson.M{"name_lower": primitive.Regex{Pattern: "^" + escaped}}
	cur, err := r.coll.Find(ctx, prefixFilter, options.Find().SetLimit(250))
	if err != nil {
		return nil, err
	}
	var matched []domain.Card
	err = cur.All(ctx, &matched)
	cur.Close(ctx)
	if err != nil {
		return nil, err
	}

	// Se il prefisso trova poche carte, estendiamo a sottostringa per coprire ricerche parziali.
	if len(matched) < limit*2 && len(q) >= 3 {
		subFilter := bson.M{"name_lower": primitive.Regex{Pattern: escaped}}
		cur2, err := r.coll.Find(ctx, subFilter, options.Find().SetLimit(250))
		if err == nil {
			var extra []domain.Card
			_ = cur2.All(ctx, &extra)
			cur2.Close(ctx)
			seen := make(map[string]bool, len(matched))
			for _, c := range matched {
				seen[c.ID] = true
			}
			for _, c := range extra {
				if !seen[c.ID] {
					matched = append(matched, c)
					seen[c.ID] = true
				}
			}
		}
	}

	// Recuperiamo tutte le ristampe degli oracle_id trovati per determinare davvero la più economica.
	oracleSet := make(map[string]bool)
	oracleIDs := make([]string, 0, limit*2)
	for _, c := range matched {
		if c.OracleID != "" && !oracleSet[c.OracleID] {
			oracleSet[c.OracleID] = true
			oracleIDs = append(oracleIDs, c.OracleID)
			if len(oracleIDs) >= limit*2 {
				break
			}
		}
	}
	if len(oracleIDs) > 0 {
		if allPrintings, err := r.GetByOracleIDs(ctx, oracleIDs); err == nil && len(allPrintings) > 0 {
			matched = allPrintings
		}
	}

	return domain.GroupCardsForSearch(matched, q, limit), nil
}

// ListTopDips traduce in query DipFilter.Matches: le due versioni devono restare equivalenti.
func (r *cardRepo) ListTopDips(ctx context.Context, filter domain.DipFilter) ([]domain.Card, error) {
	filter = filter.Normalized()
	opts := options.Find().
		SetSort(bson.D{{Key: "stats.drop_pct_7d", Value: 1}, {Key: "current_prices.eur", Value: -1}}).
		SetLimit(int64(filter.Limit))

	cur, err := r.coll.Find(ctx, dipQuery(filter), opts)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	out := make([]domain.Card, 0, filter.Limit)
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func dipQuery(f domain.DipFilter) bson.M {
	q := bson.M{
		"stats.is_cheapest":  true,
		"stats.drop_pct_7d":  bson.M{"$lte": f.MaxDropPct},
		"current_prices.eur": bson.M{"$gte": f.MinPrice},
	}
	if !f.PricedAfter.IsZero() {
		q["updated_at"] = bson.M{"$gte": f.PricedAfter}
	}
	if f.Recent {
		q["released_at"] = bson.M{"$gt": f.ReleaseCutoff()}
	} else {
		q["released_at"] = bson.M{"$lte": f.ReleaseCutoff()}
		q["stats.drop_pct_30d"] = bson.M{"$lte": f.MaxBelowAvgPct()}
	}
	return q
}

func (r *cardRepo) Count(ctx context.Context) (int64, error) {
	return r.coll.EstimatedDocumentCount(ctx)
}

// ---------------------------------------------------------------------------
// PriceHistoryRepository
// ---------------------------------------------------------------------------

type priceHistoryRepo struct {
	coll *mongo.Collection
}

func (r *priceHistoryRepo) UpsertDailyBatch(ctx context.Context, points []domain.PricePoint) error {
	if len(points) == 0 {
		return nil
	}
	models := make([]mongo.WriteModel, 0, len(points))
	for _, p := range points {
		models = append(models, mongo.NewUpdateOneModel().
			SetFilter(bson.M{"sid": p.ScryfallID, "d": p.Date}).
			SetUpdate(bson.M{
				"$set": bson.M{
					"oid": p.OracleID,
					"e":   p.EUR,
					"ef":  p.EURFoil,
					"ts":  p.RecordedAt,
				},
			}).
			SetUpsert(true))
	}
	_, err := r.coll.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
	return err
}

func (r *priceHistoryRepo) GetByOracleID(ctx context.Context, oracleID string, sinceDate string) ([]domain.PricePoint, error) {
	filter := bson.M{"oid": oracleID}
	if sinceDate != "" {
		filter["d"] = bson.M{"$gte": sinceDate}
	}
	opts := options.Find().SetSort(bson.D{{Key: "d", Value: 1}})
	cur, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []domain.PricePoint
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *priceHistoryRepo) GetByScryfallIDs(ctx context.Context, scryfallIDs []string, sinceDate string) (map[string][]domain.PricePoint, error) {
	out := make(map[string][]domain.PricePoint, len(scryfallIDs))
	if len(scryfallIDs) == 0 {
		return out, nil
	}
	filter := bson.M{"sid": bson.M{"$in": scryfallIDs}}
	if sinceDate != "" {
		filter["d"] = bson.M{"$gte": sinceDate}
	}
	opts := options.Find().SetSort(bson.D{{Key: "d", Value: 1}})
	cur, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	for cur.Next(ctx) {
		var p domain.PricePoint
		if err := cur.Decode(&p); err != nil {
			return nil, err
		}
		out[p.ScryfallID] = append(out[p.ScryfallID], p)
	}
	return out, cur.Err()
}

// ComputeStats legge in streaming price_history ordinato per sid (sfruttando l'indice uniq_sid_date)
// così da accumulare in RAM una sola carta alla volta (< 5 MB di allocazioni anche su milioni di punti).
func (r *priceHistoryRepo) ComputeStats(ctx context.Context, currentPrices map[string]domain.ReferencePrice, since90d, since30d, since7d string) (map[string]domain.CardStats, error) {
	result := make(map[string]domain.CardStats, len(currentPrices))
	if len(currentPrices) == 0 {
		return result, nil
	}

	filter := bson.M{}
	if since90d != "" {
		filter["d"] = bson.M{"$gte": since90d}
	}
	opts := options.Find().SetSort(bson.D{{Key: "sid", Value: 1}, {Key: "d", Value: -1}})
	cur, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("price_history stream: %w", err)
	}
	defer cur.Close(ctx)

	var currentSID string
	buf := make([]domain.PricePoint, 0, 96)

	flushCard := func(sid string, pts []domain.PricePoint) {
		if sid == "" {
			return
		}
		curr, ok := currentPrices[sid]
		if !ok {
			return
		}
		result[sid] = domain.CalculateCardStats(curr, pts, since90d, since30d, since7d)
	}

	for cur.Next(ctx) {
		var p domain.PricePoint
		if err := cur.Decode(&p); err != nil {
			return nil, err
		}
		if p.ScryfallID != currentSID {
			flushCard(currentSID, buf)
			currentSID = p.ScryfallID
			buf = buf[:0]
		}
		buf = append(buf, p)
	}
	flushCard(currentSID, buf)
	if err := cur.Err(); err != nil {
		return nil, err
	}

	// Carte con prezzo attuale ma senza punti storici precedenti (es. primo giorno o < soglia storico).
	for sid, curr := range currentPrices {
		if _, computed := result[sid]; !computed && curr.EUR > 0 {
			result[sid] = domain.CalculateCardStats(curr, nil, since90d, since30d, since7d)
		}
	}

	return result, nil
}

// ---------------------------------------------------------------------------
// WatchlistRepository
// ---------------------------------------------------------------------------

type watchlistRepo struct {
	coll *mongo.Collection
}

func (r *watchlistRepo) Create(ctx context.Context, wl *domain.Watchlist) error {
	if wl.ID == "" {
		wl.ID = primitive.NewObjectID().Hex()
	}
	if wl.CreatedAt.IsZero() {
		wl.CreatedAt = time.Now().UTC()
	}
	_, err := r.coll.InsertOne(ctx, wl)
	return err
}

func (r *watchlistRepo) GetByID(ctx context.Context, id string) (*domain.Watchlist, error) {
	var wl domain.Watchlist
	err := r.coll.FindOne(ctx, bson.M{"_id": id}).Decode(&wl)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &wl, nil
}

func (r *watchlistRepo) ListByChatID(ctx context.Context, chatID string) ([]domain.Watchlist, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cur, err := r.coll.Find(ctx, bson.M{"telegram_chat_id": strings.TrimSpace(chatID), "active": true}, opts)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []domain.Watchlist
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *watchlistRepo) ListActive(ctx context.Context) ([]domain.Watchlist, error) {
	cur, err := r.coll.Find(ctx, bson.M{"active": true})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []domain.Watchlist
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *watchlistRepo) UpdateEvaluation(ctx context.Context, id string, ev domain.WatchlistEvaluation) error {
	res, err := r.coll.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{
		"last_known_price_eur":   ev.LastKnownPriceEUR,
		"last_alerted_at":        ev.LastAlertedAt,
		"last_alerted_price_eur": ev.LastAlertedPriceEUR,
		"missing_cards":          ev.MissingCards,
	}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *watchlistRepo) Delete(ctx context.Context, chatID, id string) error {
	res, err := r.coll.DeleteOne(ctx, bson.M{"_id": id, "telegram_chat_id": chatID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// Codici monouso (gokit/authx/onetime)
// ---------------------------------------------------------------------------

type linkTokenRepo struct {
	coll *mongo.Collection
}

func (r *linkTokenRepo) Save(ctx context.Context, rec onetime.Record) error {
	_, err := r.coll.InsertOne(ctx, rec)
	return err
}

// Take legge e cancella in un solo passo: due richieste contemporanee non possono usare lo stesso codice.
func (r *linkTokenRepo) Take(ctx context.Context, purpose, hash string) (onetime.Record, error) {
	var rec onetime.Record
	err := r.coll.FindOneAndDelete(ctx, bson.M{"purpose": purpose, "hash": hash}).Decode(&rec)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return onetime.Record{}, onetime.ErrNotFound
	}
	return rec, err
}

// ---------------------------------------------------------------------------
// SystemStateRepository
// ---------------------------------------------------------------------------

type systemStateRepo struct {
	coll *mongo.Collection
}

func (r *systemStateRepo) GetETLStatus(ctx context.Context) (domain.ETLStatus, error) {
	var st domain.ETLStatus
	err := r.coll.FindOne(ctx, bson.M{"_id": etlStateDocID}).Decode(&st)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return domain.ETLStatus{}, nil
	}
	return st, err
}

func (r *systemStateRepo) SaveETLStatus(ctx context.Context, status domain.ETLStatus) error {
	doc := bson.M{
		"running":           status.Running,
		"last_run_at":       status.LastRunAt,
		"last_success_at":   status.LastSuccessAt,
		"cards_processed":   status.CardsProcessed,
		"cards_stored":      status.CardsStored,
		"snapshots_written": status.SnapshotsWritten,
		"duration_ms":       status.DurationMs,
		"last_error":        status.LastError,
		"source_updated_at": status.SourceUpdatedAt,
	}
	_, err := r.coll.UpdateOne(
		ctx,
		bson.M{"_id": etlStateDocID},
		bson.M{"$set": doc},
		options.Update().SetUpsert(true),
	)
	return err
}
