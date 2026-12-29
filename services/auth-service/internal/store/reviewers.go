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

// RenewReviewerToken replaces a reviewer's token and the secret of their
// authenticator app, and ends a stop. The old token, app, backup codes and
// sessions stop working, and the new app has to be registered. It returns
// mongo.ErrNoDocuments when the reviewer does not exist.
func (s *MongoDB) RenewReviewerToken(ctx context.Context, id, token, appSecret string, now time.Time) error {
	encrypted, err := s.encryptAppSecret(appSecret)
	if err != nil {
		return err
	}
	res, err := s.reviewers.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
		"$set": bson.M{"token": hashToken(token), "token_issued_at": now, "app_secret": encrypted},
		"$unset": bson.M{
			"stopped_at": "", "stopped_by": "",
			"app_registered_at": "", "app_last_step": "", "backup_codes": "",
		},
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
