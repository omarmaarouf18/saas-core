package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/project/user-service/internal/models"
)

// jobRouteTTL is how long a route is kept. Google's service terms let the
// latitude/longitude values of the Routes API be cached for at most 30 days;
// a trip needs far less.
const jobRouteTTL = 7 * 24 * time.Hour

// SaveJobRoute stores the road route of a job, replacing an earlier one.
func (s *MongoDB) SaveJobRoute(ctx context.Context, route *models.JobRoute) error {
	if _, err := s.jobRoutes.ReplaceOne(ctx, bson.M{"_id": route.JobID}, route, options.Replace().SetUpsert(true)); err != nil {
		return fmt.Errorf("store: save job route: %w", err)
	}
	return nil
}

// GetJobRoute returns the road route of a job, or nil when there is none.
func (s *MongoDB) GetJobRoute(ctx context.Context, jobID string) (*models.JobRoute, error) {
	var route models.JobRoute
	err := s.jobRoutes.FindOne(ctx, bson.M{"_id": jobID}).Decode(&route)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: get job route: %w", err)
	}
	return &route, nil
}
