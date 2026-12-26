package store

import (
	"context"
	"fmt"
	"time"

	"github.com/project/auth-service/internal/models"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// AccountTrends counts the accounts of each role, how many of the businesses
// and couriers are verified, and how many accounts are from the seven days
// before the last seven, to compare with.
func (s *MongoDB) AccountTrends(ctx context.Context, now time.Time) (map[string]int64, error) {
	before, err := s.users.CountDocuments(ctx, bson.M{"created_at": bson.M{"$gte": now.AddDate(0, 0, -14), "$lt": now.AddDate(0, 0, -7)}})
	if err != nil {
		return nil, fmt.Errorf("store: count new accounts: %w", err)
	}
	approved := func(field string) bson.M {
		return bson.M{"$sum": bson.M{"$cond": bson.A{bson.M{"$eq": bson.A{field, models.KYCApproved}}, 1, 0}}}
	}
	cursor, err := s.users.Aggregate(ctx, bson.A{
		bson.M{"$group": bson.M{"_id": "$role", "n": bson.M{"$sum": 1}, "kyc": approved("$kyc_status"), "kye": approved("$kye_status")}},
	})
	if err != nil {
		return nil, fmt.Errorf("store: count accounts by role: %w", err)
	}
	var rows []struct {
		Role models.Role `bson:"_id"`
		N    int64       `bson:"n"`
		KYC  int64       `bson:"kyc"`
		KYE  int64       `bson:"kye"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		return nil, fmt.Errorf("store: decode accounts by role: %w", err)
	}
	stats := map[string]int64{"new_accounts_prev_7d": before, "customers": 0, "owners": 0, "owners_verified": 0, "employees": 0, "employees_verified": 0}
	for _, row := range rows {
		switch row.Role {
		case models.RoleUser:
			stats["customers"] = row.N
		case models.RoleOwner:
			stats["owners"], stats["owners_verified"] = row.N, row.KYC
		case models.RoleEmployee:
			stats["employees"], stats["employees_verified"] = row.N, row.KYE
		}
	}
	return stats, nil
}
