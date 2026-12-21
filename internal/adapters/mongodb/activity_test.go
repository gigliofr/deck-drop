package mongodb

import (
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func TestTouchActivityWritesOncePerDay(t *testing.T) {
	now := time.Date(2026, 12, 21, 17, 30, 0, 0, time.UTC)
	filter, update := touchActivity("111", now)
	if want := (bson.M{"_id": "111", "last_seen": bson.M{"$lt": time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)}}); !reflect.DeepEqual(filter, want) {
		t.Errorf("filtro: %v", filter)
	}
	if want := (bson.M{"$set": bson.M{"last_seen": now}, "$setOnInsert": bson.M{"first_seen": now}}); !reflect.DeepEqual(update, want) {
		t.Errorf("aggiornamento: %v", update)
	}
}
