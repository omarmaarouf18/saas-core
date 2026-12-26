package handlers

import (
	"context"
	"log"
	"time"

	"github.com/project/user-service/internal/geo"
	"github.com/project/user-service/internal/models"
)

// routePointsFrom decodes the line Google returned with the trip distance. A
// missing or broken line only costs the drawing, never the price.
func routePointsFrom(route geo.Route) []models.RoutePoint {
	points, err := geo.DecodePolyline(route.EncodedPolyline)
	if err != nil {
		log.Printf("[USER] Routes API returned an unreadable polyline, no route line for this trip")
		return nil
	}
	if len(points) < 2 {
		return nil
	}
	return points
}

// saveJobRoute keeps the route the job was priced on, so that the apps can draw
// it without another Routes API call. Best effort: a booking or an acceptance
// never fails on it.
func (u *UserService) saveJobRoute(ctx context.Context, job *models.Job, tp TripPrice) {
	if len(tp.RoutePoints) == 0 {
		return
	}
	if err := u.store.SaveJobRoute(ctx, &models.JobRoute{
		JobID:     job.ID,
		UserID:    job.UserID,
		Points:    tp.RoutePoints,
		CreatedAt: time.Now().UTC(),
	}); err != nil {
		// #nosec G706 //nolint:gosec -- job.ID is system-generated, log injection not possible
		log.Printf("[USER] Failed to save the route of job %s: %v", job.ID, err)
	}
}

// jobRoutePoints returns the stored route of a job that is still running, or
// nil. The caller has already authorized the requester for the job.
func (u *UserService) jobRoutePoints(ctx context.Context, job *models.Job) []models.RoutePoint {
	if job.DistanceSource != models.DistanceSourceRoad {
		return nil
	}
	switch job.Status {
	case models.JobStatusCompleted, models.JobStatusCancelled, models.JobStatusUnavailable:
		return nil
	}
	route, err := u.store.GetJobRoute(ctx, job.ID)
	if err != nil {
		// #nosec G706 //nolint:gosec -- job.ID is read back from the database, log injection not possible
		log.Printf("[USER] Failed to read the route of job %s: %v", job.ID, err)
		return nil
	}
	if route == nil {
		return nil
	}
	return route.Points
}
