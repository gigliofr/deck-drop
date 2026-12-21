package mongodb

import (
	"context"
	"errors"
	"time"

	"github.com/gigliofr/deck-drop/internal/domain"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type activityRepo struct {
	coll *mongo.Collection
}

func (r *activityRepo) Touch(ctx context.Context, chatID string, now time.Time) error {
	filter, update := touchActivity(chatID, now)
	_, err := r.coll.UpdateOne(ctx, filter, update, options.Update().SetUpsert(true))
	if mongo.IsDuplicateKeyError(err) {
		return nil // già registrato oggi: il filtro non trova il documento e l'upsert urta sull'_id
	}
	return err
}

func touchActivity(chatID string, now time.Time) (filter, update bson.M) {
	dayStart := now.UTC().Truncate(24 * time.Hour)
	return bson.M{"_id": chatID, "last_seen": bson.M{"$lt": dayStart}},
		bson.M{"$set": bson.M{"last_seen": now}, "$setOnInsert": bson.M{"first_seen": now}}
}

func (r *activityRepo) List(ctx context.Context) ([]domain.UserActivity, error) {
	cur, err := r.coll.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []domain.UserActivity
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *activityRepo) Get(ctx context.Context, chatID string) (*domain.UserActivity, error) {
	var a domain.UserActivity
	err := r.coll.FindOne(ctx, bson.M{"_id": chatID}).Decode(&a)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *activityRepo) Delete(ctx context.Context, chatID string) error {
	_, err := r.coll.DeleteOne(ctx, bson.M{"_id": chatID})
	return err
}
