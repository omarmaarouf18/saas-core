package store

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/project/user-service/internal/models"
)

func TestJobRoutes_SaveReplaceGet(t *testing.T) {
	s, cleanup := setupTestMongoDB(t)
	if s == nil {
		return
	}
	defer cleanup()
	ctx := context.Background()

	if got, err := s.GetJobRoute(ctx, "none"); err != nil || got != nil {
		t.Fatalf("missing route = %v, %v; want nil, nil", got, err)
	}
	for _, points := range [][]models.RoutePoint{
		{{30.1, 31.1}, {30.2, 31.2}},
		{{30.1, 31.1}, {30.15, 31.3}, {30.2, 31.2}},
	} {
		if err := s.SaveJobRoute(ctx, &models.JobRoute{JobID: "j", UserID: "u", Points: points, CreatedAt: time.Now()}); err != nil {
			t.Fatalf("SaveJobRoute: %v", err)
		}
		got, err := s.GetJobRoute(ctx, "j")
		if err != nil || got == nil || !reflect.DeepEqual(got.Points, points) {
			t.Fatalf("GetJobRoute = %+v, %v; want %v", got, err, points)
		}
	}
}

// Google allows route coordinates to be kept for at most 30 days, so the
// expiry is part of the contract, not a cleanup detail.
func TestJobRoutes_ExpireWithinGoogleLimit(t *testing.T) {
	s, cleanup := setupTestMongoDB(t)
	if s == nil {
		return
	}
	defer cleanup()

	specs, err := s.jobRoutes.Indexes().ListSpecifications(context.Background())
	if err != nil {
		t.Fatalf("list job_routes indexes: %v", err)
	}
	for _, spec := range specs {
		if spec.ExpireAfterSeconds == nil {
			continue
		}
		ttl := time.Duration(*spec.ExpireAfterSeconds) * time.Second
		if ttl <= 0 || ttl > 30*24*time.Hour {
			t.Errorf("job_routes TTL = %v, want at most 30 days", ttl)
		}
		return
	}
	t.Error("job_routes has no TTL index")
}
