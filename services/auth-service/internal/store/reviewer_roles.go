package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/project/auth-service/internal/models"
	"github.com/project/shared/infra/reviewerauth"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// reviewerRolesCollection holds the custom console roles (ADR-0033).
const reviewerRolesCollection = "reviewer_roles"

func (s *MongoDB) ensureReviewerRoleIndexes(ctx context.Context) error {
	_, err := s.db.Collection(reviewerRolesCollection).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "name", Value: 1}},
		Options: options.Index().SetUnique(true).SetCollation(&options.Collation{Locale: "en", Strength: 2}),
	})
	if err != nil {
		return fmt.Errorf("store: reviewer_roles name index: %w", err)
	}
	return nil
}

// AddCustomRole stores a new role. A name that is in use gives a duplicate key
// error.
func (s *MongoDB) AddCustomRole(ctx context.Context, role *models.CustomRole) error {
	if _, err := s.db.Collection(reviewerRolesCollection).InsertOne(ctx, role); err != nil {
		return fmt.Errorf("store: add custom role: %w", err)
	}
	return nil
}

// UpdateCustomRole replaces the name and permissions of role.ID. It returns
// mongo.ErrNoDocuments when there is no such role.
func (s *MongoDB) UpdateCustomRole(ctx context.Context, role *models.CustomRole) error {
	res, err := s.db.Collection(reviewerRolesCollection).UpdateOne(ctx, bson.M{"_id": role.ID}, bson.M{"$set": bson.M{
		"name": role.Name, "permissions": role.Permissions, "updated_at": role.UpdatedAt, "updated_by": role.UpdatedBy,
	}})
	if err != nil {
		return fmt.Errorf("store: update custom role: %w", err)
	}
	if res.MatchedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return nil
}

// DeleteCustomRole removes a role. A reviewer who still has it can do nothing.
func (s *MongoDB) DeleteCustomRole(ctx context.Context, id string) error {
	if _, err := s.db.Collection(reviewerRolesCollection).DeleteOne(ctx, bson.M{"_id": id}); err != nil {
		return fmt.Errorf("store: delete custom role: %w", err)
	}
	return nil
}

// GetCustomRole returns one role, or mongo.ErrNoDocuments.
func (s *MongoDB) GetCustomRole(ctx context.Context, id string) (*models.CustomRole, error) {
	var role models.CustomRole
	if err := s.db.Collection(reviewerRolesCollection).FindOne(ctx, bson.M{"_id": id}).Decode(&role); err != nil {
		return nil, err
	}
	return &role, nil
}

// ListCustomRoles returns every role ordered by name.
func (s *MongoDB) ListCustomRoles(ctx context.Context) ([]models.CustomRole, error) {
	cur, err := s.db.Collection(reviewerRolesCollection).Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "name", Value: 1}}))
	if err != nil {
		return nil, fmt.Errorf("store: list custom roles: %w", err)
	}
	roles := []models.CustomRole{}
	if err := cur.All(ctx, &roles); err != nil {
		return nil, fmt.Errorf("store: decode custom roles: %w", err)
	}
	return roles, nil
}

// LoadReviewerRole fills rev.CustomRole when they have a custom role. One that
// no longer exists leaves it nil, which gives them nothing.
func (s *MongoDB) LoadReviewerRole(ctx context.Context, rev *models.Reviewer) error {
	if rev.Role != reviewerauth.RoleCustom {
		return nil
	}
	role, err := s.GetCustomRole(ctx, rev.CustomRoleID)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: load custom role: %w", err)
	}
	rev.CustomRole = role
	return nil
}

// ListReviewersWithRoles is ListReviewers with CustomRole filled in.
func (s *MongoDB) ListReviewersWithRoles(ctx context.Context) ([]models.Reviewer, error) {
	reviewers, err := s.ListReviewers(ctx)
	if err != nil {
		return nil, err
	}
	roles, err := s.ListCustomRoles(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*models.CustomRole, len(roles))
	for i := range roles {
		byID[roles[i].ID] = &roles[i]
	}
	for i := range reviewers {
		if reviewers[i].Role == reviewerauth.RoleCustom {
			reviewers[i].CustomRole = byID[reviewers[i].CustomRoleID]
		}
	}
	return reviewers, nil
}
