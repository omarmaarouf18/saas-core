package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// The service_state document that remembers that Redis had its revocation
// marker. It has to live outside Redis: it is how the next start tells a Redis
// that lost its data from one that never had the marker.
const (
	serviceStateCollection = "service_state"
	revocationMarkerID     = "revocation_marker"
)

// RevocationMarkerKnown reports whether an earlier start saw the marker.
func (s *MongoDB) RevocationMarkerKnown(ctx context.Context) (bool, error) {
	err := s.db.Collection(serviceStateCollection).FindOne(ctx, bson.M{"_id": revocationMarkerID}).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: read the revocation marker state: %w", err)
	}
	return true, nil
}

// RememberRevocationMarker records that the marker exists.
func (s *MongoDB) RememberRevocationMarker(ctx context.Context) error {
	_, err := s.db.Collection(serviceStateCollection).UpdateOne(ctx,
		bson.M{"_id": revocationMarkerID},
		bson.M{"$setOnInsert": bson.M{"since": time.Now().UTC()}},
		options.UpdateOne().SetUpsert(true))
	if err != nil {
		return fmt.Errorf("store: remember the revocation marker: %w", err)
	}
	return nil
}
