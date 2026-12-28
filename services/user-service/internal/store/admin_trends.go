package store

import (
	"context"
	"fmt"
	"time"

	"github.com/project/user-service/internal/models"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// JobPeriod sums up the jobs that were booked in one period.
type JobPeriod struct {
	Total     int64 `json:"total"     bson:"total"`
	Delivered int64 `json:"delivered" bson:"delivered"`
	Cancelled int64 `json:"cancelled" bson:"cancelled"`
	Cash      int64 `json:"cash"      bson:"cash"` // paid on delivery
	Customers int64 `json:"customers" bson:"customers"`
	Owners    int64 `json:"owners"    bson:"owners"`
	// DeliveryMinutes is the average from booking to delivery, nil when no job
	// of the period was delivered.
	DeliveryMinutes *float64 `json:"delivery_minutes,omitempty" bson:"delivery_minutes"`
	// Value is what customers paid for the delivered jobs.
	Value float64 `json:"-" bson:"value"`
}

// JobDay counts the jobs booked on one day.
type JobDay struct {
	Date      string `json:"date"      bson:"_id"` // YYYY-MM-DD in Egypt
	Total     int64  `json:"total"     bson:"total"`
	Delivered int64  `json:"delivered" bson:"delivered"`
	Cancelled int64  `json:"cancelled" bson:"cancelled"`
}

// OwnerDeliveries is how many jobs a business delivered.
type OwnerDeliveries struct {
	OwnerID   string `json:"owner_id"  bson:"_id"`
	Delivered int64  `json:"delivered" bson:"delivered"`
}

// SubscriptionCounts are the paid plans that run now, and those of them that
// end within a week.
type SubscriptionCounts struct {
	Paid     int64 `json:"paid"`
	EndingIn int64 `json:"ending_7d"`
}

const overviewZone = "Africa/Cairo"

func countIf(status models.JobStatus) bson.M {
	return bson.M{"$sum": bson.M{"$cond": bson.A{bson.M{"$eq": bson.A{"$status", status}}, 1, 0}}}
}

// JobPeriodStats sums up the jobs booked from from until before to.
func (s *MongoDB) JobPeriodStats(ctx context.Context, from, to time.Time) (*JobPeriod, error) {
	delivered := bson.M{"$eq": bson.A{"$status", models.JobStatusCompleted}}
	deliveredAt := bson.M{"$max": bson.M{"$map": bson.M{
		"input": bson.M{"$filter": bson.M{
			"input": bson.M{"$ifNull": bson.A{"$status_history", bson.A{}}},
			"cond":  bson.M{"$eq": bson.A{"$$this.status", models.JobStatusCompleted}},
		}},
		"in": "$$this.at",
	}}}
	cursor, err := s.jobs.Aggregate(ctx, bson.A{
		bson.M{"$match": bson.M{"created_at": bson.M{"$gte": from, "$lt": to}}},
		bson.M{"$group": bson.M{
			"_id":       nil,
			"total":     bson.M{"$sum": 1},
			"delivered": countIf(models.JobStatusCompleted),
			"cancelled": countIf(models.JobStatusCancelled),
			"cash":      bson.M{"$sum": bson.M{"$cond": bson.A{bson.M{"$eq": bson.A{"$payment_method", "cod"}}, 1, 0}}},
			"value": bson.M{"$sum": bson.M{"$cond": bson.A{delivered, bson.M{"$ifNull": bson.A{
				"$actual_cash_amount", "$agreed_price", "$trip_price", "$suggested_price", 0,
			}}, 0}}},
			// A job from before the status history has no delivery time, and
			// $avg leaves it out.
			"delivery_minutes": bson.M{"$avg": bson.M{"$cond": bson.A{delivered, bson.M{"$divide": bson.A{bson.M{"$subtract": bson.A{deliveredAt, "$created_at"}}, 60000}}, nil}}},
			"customer_ids":     bson.M{"$addToSet": "$user_id"},
			"owner_ids":        bson.M{"$addToSet": "$owner_id"},
		}},
		bson.M{"$set": bson.M{"customers": bson.M{"$size": "$customer_ids"}, "owners": bson.M{"$size": "$owner_ids"}}},
		bson.M{"$unset": bson.A{"customer_ids", "owner_ids"}},
	})
	if err != nil {
		return nil, fmt.Errorf("store: sum up jobs: %w", err)
	}
	var rows []JobPeriod
	if err := cursor.All(ctx, &rows); err != nil {
		return nil, fmt.Errorf("store: decode job sums: %w", err)
	}
	if len(rows) == 0 {
		return &JobPeriod{}, nil
	}
	return &rows[0], nil
}

// JobsPerDay counts the jobs booked since from under each day in Egypt, oldest
// first. A day without a job is not in the list.
func (s *MongoDB) JobsPerDay(ctx context.Context, from time.Time) ([]JobDay, error) {
	cursor, err := s.jobs.Aggregate(ctx, bson.A{
		bson.M{"$match": bson.M{"created_at": bson.M{"$gte": from}}},
		bson.M{"$group": bson.M{
			"_id":       bson.M{"$dateToString": bson.M{"date": "$created_at", "format": "%Y-%m-%d", "timezone": overviewZone}},
			"total":     bson.M{"$sum": 1},
			"delivered": countIf(models.JobStatusCompleted),
			"cancelled": countIf(models.JobStatusCancelled),
		}},
		bson.M{"$sort": bson.M{"_id": 1}},
	})
	if err != nil {
		return nil, fmt.Errorf("store: count jobs per day: %w", err)
	}
	days := []JobDay{}
	if err := cursor.All(ctx, &days); err != nil {
		return nil, fmt.Errorf("store: decode jobs per day: %w", err)
	}
	return days, nil
}

// TopOwners lists the businesses that delivered the most of the jobs booked
// since from.
func (s *MongoDB) TopOwners(ctx context.Context, from time.Time, limit int) ([]OwnerDeliveries, error) {
	cursor, err := s.jobs.Aggregate(ctx, bson.A{
		bson.M{"$match": bson.M{"created_at": bson.M{"$gte": from}, "status": models.JobStatusCompleted}},
		bson.M{"$group": bson.M{"_id": "$owner_id", "delivered": bson.M{"$sum": 1}}},
		bson.M{"$sort": bson.D{{Key: "delivered", Value: -1}, {Key: "_id", Value: 1}}},
		bson.M{"$limit": limit},
	})
	if err != nil {
		return nil, fmt.Errorf("store: find top owners: %w", err)
	}
	owners := []OwnerDeliveries{}
	if err := cursor.All(ctx, &owners); err != nil {
		return nil, fmt.Errorf("store: decode top owners: %w", err)
	}
	return owners, nil
}

// CountSubscriptions counts the paid plans at now.
func (s *MongoDB) CountSubscriptions(ctx context.Context, now time.Time) (*SubscriptionCounts, error) {
	paid, err := s.subscriptions.CountDocuments(ctx, bson.M{"tier": models.PlanPaid, "expires_at": bson.M{"$gt": now}})
	if err != nil {
		return nil, fmt.Errorf("store: count paid subscriptions: %w", err)
	}
	ending, err := s.subscriptions.CountDocuments(ctx, bson.M{"tier": models.PlanPaid, "expires_at": bson.M{"$gt": now, "$lte": now.AddDate(0, 0, 7)}})
	if err != nil {
		return nil, fmt.Errorf("store: count ending subscriptions: %w", err)
	}
	return &SubscriptionCounts{Paid: paid, EndingIn: ending}, nil
}
