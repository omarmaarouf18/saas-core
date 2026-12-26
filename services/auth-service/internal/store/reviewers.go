package store

import (
	"context"
	"fmt"
	"time"

	"github.com/project/auth-service/internal/models"
	"github.com/project/shared/infra/reviewerauth"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// StopReviewer ends a reviewer's access. It reports false when they were
// already stopped, and mongo.ErrNoDocuments when they do not exist.
func (s *MongoDB) StopReviewer(ctx context.Context, id, stoppedBy string, now time.Time) (bool, error) {
	res, err := s.reviewers.UpdateOne(ctx,
		bson.M{"_id": id, "stopped_at": nil},
		bson.M{"$set": bson.M{"stopped_at": now, "stopped_by": stoppedBy}})
	if err != nil {
		return false, fmt.Errorf("store: stop reviewer: %w", err)
	}
	if res.MatchedCount > 0 {
		return true, nil
	}
	if _, err := s.GetReviewerByID(ctx, id); err != nil {
		return false, err
	}
	return false, nil
}

// UndoStopReviewer gives a stopped reviewer their access back with the token
// they had.
func (s *MongoDB) UndoStopReviewer(ctx context.Context, id string) error {
	_, err := s.reviewers.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$unset": bson.M{"stopped_at": "", "stopped_by": ""}})
	if err != nil {
		return fmt.Errorf("store: undo stop reviewer: %w", err)
	}
	return nil
}

// RenewReviewerToken replaces a reviewer's token, so the old one stops
// working, and ends a stop. It returns mongo.ErrNoDocuments when the reviewer
// does not exist.
func (s *MongoDB) RenewReviewerToken(ctx context.Context, id, token string, now time.Time) error {
	res, err := s.reviewers.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
		"$set":   bson.M{"token": hashToken(token), "token_issued_at": now},
		"$unset": bson.M{"stopped_at": "", "stopped_by": ""},
	})
	if err != nil {
		return fmt.Errorf("store: renew reviewer token: %w", err)
	}
	if res.MatchedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return nil
}

// StartReviewerTokenClock dates a token issued before tokens expired, unless
// another request already did.
func (s *MongoDB) StartReviewerTokenClock(ctx context.Context, id string, now time.Time) error {
	_, err := s.reviewers.UpdateOne(ctx,
		bson.M{"_id": id, "token_issued_at": nil},
		bson.M{"$set": bson.M{"token_issued_at": now}})
	if err != nil {
		return fmt.Errorf("store: date reviewer token: %w", err)
	}
	return nil
}

// HasActiveAdmin reports whether any admin can still sign in.
func (s *MongoDB) HasActiveAdmin(ctx context.Context, now time.Time) (bool, error) {
	reviewers, err := s.ListReviewers(ctx)
	if err != nil {
		return false, err
	}
	for i := range reviewers {
		if rev := &reviewers[i]; rev.Role == reviewerauth.RoleAdmin && rev.Access(now) == models.ReviewerActive {
			return true, nil
		}
	}
	return false, nil
}
