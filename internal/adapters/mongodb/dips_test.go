package mongodb

import (
	"reflect"
	"testing"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
	"go.mongodb.org/mongo-driver/bson"
)

func TestDipQueryMirrorsDomainFilter(t *testing.T) {
	now := time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC)
	priced := now.Add(-48 * time.Hour)
	base := func() bson.M {
		return bson.M{
			"stats.is_cheapest":  true,
			"stats.drop_pct_7d":  bson.M{"$lte": -15.0},
			"current_prices.eur": bson.M{"$gte": 2.0},
			"updated_at":         bson.M{"$gte": priced},
		}
	}
	f := domain.DipFilter{MaxDropPct: -15, Now: now, PricedAfter: priced}

	want := base()
	want["released_at"] = bson.M{"$lte": "2026-10-22"}
	want["stats.drop_pct_30d"] = bson.M{"$lte": -10.0}
	if got := dipQuery(f.Normalized()); !reflect.DeepEqual(got, want) {
		t.Errorf("cali reali:\n got %v\nwant %v", got, want)
	}

	f.Recent = true
	want = base()
	want["released_at"] = bson.M{"$gt": "2026-10-22"}
	if got := dipQuery(f.Normalized()); !reflect.DeepEqual(got, want) {
		t.Errorf("nuove uscite:\n got %v\nwant %v", got, want)
	}
}
