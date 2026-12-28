package store

import (
	"context"
	"fmt"
	"math"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// JobParty is the field of a job that says who or what it belongs to.
type JobParty string

const (
	JobsOfCustomer JobParty = "user_id"
	JobsOfCourier  JobParty = "employee_id"
	JobsOfOwner    JobParty = "owner_id"
	JobsOfService  JobParty = "service_id"
)

// CountJobsByStatus counts the jobs of one customer, courier, owner or
// service under each status.
func (s *MongoDB) CountJobsByStatus(ctx context.Context, party JobParty, id string) (map[string]int64, error) {
	cursor, err := s.jobs.Aggregate(ctx, bson.A{
		bson.M{"$match": bson.M{string(party): id}},
		bson.M{"$group": bson.M{"_id": "$status", "n": bson.M{"$sum": 1}}},
	})
	if err != nil {
		return nil, fmt.Errorf("store: count jobs by status: %w", err)
	}
	var rows []struct {
		Status string `bson:"_id"`
		N      int64  `bson:"n"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		return nil, fmt.Errorf("store: decode job counts: %w", err)
	}
	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		counts[row.Status] = row.N
	}
	return counts, nil
}

// RatingAverage returns the average stars a user received, to one decimal,
// and how many ratings that is.
func (s *MongoDB) RatingAverage(ctx context.Context, userID string) (average float64, count int64, err error) {
	cursor, err := s.ratings.Aggregate(ctx, bson.A{
		bson.M{"$match": bson.M{"rated_user": userID}},
		bson.M{"$group": bson.M{"_id": nil, "avg": bson.M{"$avg": "$stars"}, "n": bson.M{"$sum": 1}}},
	})
	if err != nil {
		return 0, 0, fmt.Errorf("store: rating average: %w", err)
	}
	var rows []struct {
		Avg float64 `bson:"avg"`
		N   int64   `bson:"n"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		return 0, 0, fmt.Errorf("store: decode rating average: %w", err)
	}
	if len(rows) == 0 {
		return 0, 0, nil
	}
	return math.Round(rows[0].Avg*10) / 10, rows[0].N, nil
}
