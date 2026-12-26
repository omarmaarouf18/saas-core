package models

import "time"

// RoutePoint is one [latitude, longitude] pair of a road route.
type RoutePoint = [2]float64

// JobRoute is the pickup to drop-off road route of a job, stored apart from
// the job because Google allows route coordinates to be kept only temporarily.
type JobRoute struct {
	JobID     string       `bson:"_id"`
	UserID    string       `bson:"user_id"`
	Points    []RoutePoint `bson:"points"`
	CreatedAt time.Time    `bson:"created_at"`
}
