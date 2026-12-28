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

// TicketTrends counts the tickets opened and resolved in the last seven days
// and in the seven before, with the average minutes until they were resolved,
// and says how long the oldest ticket has waited for someone to take it. A
// time that does not exist, such as the average of no tickets, is left out.
func (s *MongoDB) TicketTrends(ctx context.Context, now time.Time) (map[string]int64, error) {
	stats := map[string]int64{}
	for name, end := range map[string]time.Time{"7d": now, "prev_7d": now.AddDate(0, 0, -7)} {
		period := bson.M{"$gte": end.AddDate(0, 0, -7), "$lt": end}
		opened, err := s.tickets.CountDocuments(ctx, bson.M{"created_at": period})
		if err != nil {
			return nil, fmt.Errorf("store: count opened tickets: %w", err)
		}
		cursor, err := s.tickets.Aggregate(ctx, bson.A{
			bson.M{"$match": bson.M{"status": "resolved", "resolved_at": period}},
			bson.M{"$group": bson.M{"_id": nil, "n": bson.M{"$sum": 1}, "ms": bson.M{"$avg": bson.M{"$subtract": bson.A{"$resolved_at", "$created_at"}}}}},
		})
		if err != nil {
			return nil, fmt.Errorf("store: count resolved tickets: %w", err)
		}
		var rows []struct {
			N  int64   `bson:"n"`
			Ms float64 `bson:"ms"`
		}
		if err := cursor.All(ctx, &rows); err != nil {
			return nil, fmt.Errorf("store: decode resolved tickets: %w", err)
		}
		stats["tickets_"+name] = opened
		stats["resolved_"+name] = 0
		if len(rows) > 0 {
			stats["resolved_"+name] = rows[0].N
			stats["resolve_minutes_"+name] = int64(rows[0].Ms / 60000)
		}
	}

	var oldest ComplaintTicket
	err := s.tickets.FindOne(ctx, bson.M{"status": bson.M{"$in": []string{"pending", "open"}}},
		options.FindOne().SetSort(bson.M{"created_at": 1})).Decode(&oldest)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return stats, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: find the oldest waiting ticket: %w", err)
	}
	stats["oldest_waiting_minutes"] = int64(now.Sub(oldest.CreatedAt).Minutes())
	return stats, nil
}
