package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/store"
	"github.com/project/auth-service/internal/testmongo"
	"github.com/project/shared/infra/reviewerauth"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestOnboardReviewerIntegration(t *testing.T) {
	mongoURI := testmongo.URI(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbName := fmt.Sprintf("auth_platform_onboard_test_%d", time.Now().UnixNano())
	mongoStore, err := store.NewMongoDB(ctx, mongoURI, dbName, nil)
	if err != nil {
		t.Fatalf("failed to open the test store: %v", err)
	}
	defer func() {
		_ = mongoStore.DropDatabase(context.Background())
		_ = mongoStore.Close(context.Background())
	}()

	reviewerID := "reviewer_test_duplicate"

	// 1. Seed a reviewer
	rev := &models.Reviewer{
		ID:    reviewerID,
		Name:  "Test Reviewer",
		Token: "test-token-456",
	}
	if err := mongoStore.AddReviewer(ctx, rev); err != nil {
		t.Fatalf("failed to add reviewer: %v", err)
	}

	// 2. Try to query it and verify it exists
	existingRev, err := mongoStore.GetReviewerByID(ctx, reviewerID)
	if err != nil {
		t.Fatalf("failed to fetch seeded reviewer: %v", err)
	}
	if existingRev.ID != reviewerID {
		t.Errorf("expected reviewer ID %s, got %s", reviewerID, existingRev.ID)
	}

	// 3. Check sparse unique token lookup
	revByToken, err := mongoStore.GetReviewerByToken(ctx, "test-token-456")
	if err != nil {
		t.Fatalf("failed to fetch reviewer by token: %v", err)
	}
	if revByToken.ID != reviewerID {
		t.Errorf("expected reviewer ID %s, got %s", reviewerID, revByToken.ID)
	}

	// 4. Test missing reviewer returns ErrNoDocuments
	_, err3 := mongoStore.GetReviewerByID(ctx, "non_existent_reviewer")
	if !errors.Is(err3, mongo.ErrNoDocuments) {
		t.Errorf("expected ErrNoDocuments for non-existent reviewer, got: %v", err3)
	}
}

func TestChangeRoleAndPrint(t *testing.T) {
	mongoURI := testmongo.URI(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	s, err := store.NewMongoDB(ctx, mongoURI, fmt.Sprintf("auth_platform_role_test_%d", time.Now().UnixNano()), nil)
	if err != nil {
		t.Fatalf("failed to open the test store: %v", err)
	}
	defer func() {
		_ = s.DropDatabase(context.Background())
		_ = s.Close(context.Background())
	}()

	// Stored before levels existed.
	if err := s.AddReviewer(ctx, &models.Reviewer{ID: "rev", Name: "Sara", Token: "raw-token-value"}); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := changeRole(ctx, s, "rev", reviewerauth.RoleAdmin, &out); err != nil {
		t.Fatal(err)
	}
	if want := "Reviewer \"rev\": admin, was support\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
	rev, err := s.GetReviewerByToken(ctx, "raw-token-value")
	if err != nil || rev.Role != reviewerauth.RoleAdmin {
		t.Errorf("after the change: %+v, %v", rev, err)
	}

	out.Reset()
	if err := printReviewers(ctx, s, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "admin\trev\tSara\tactive\n" {
		t.Errorf("list = %q", out.String())
	}

	// Renewing prints a new token, retires the old one and ends a stop.
	if _, err := s.StopReviewer(ctx, "rev", "boss", time.Now()); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := renew(ctx, s, "rev", &out); err != nil {
		t.Fatal(err)
	}
	_, after, _ := strings.Cut(out.String(), "Generated Reviewer Token: ")
	token, _, _ := strings.Cut(after, "\n")
	rev, err = s.GetReviewerByToken(ctx, token)
	if err != nil || rev.ID != "rev" || rev.Access(time.Now()) != models.ReviewerActive {
		t.Errorf("renewed reviewer: %+v %v", rev, err)
	}
	if _, err := s.GetReviewerByToken(ctx, "raw-token-value"); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Errorf("the old token still matches: %v", err)
	}
	if err := renew(ctx, s, "nobody", &out); err == nil {
		t.Error("renewing a missing reviewer succeeded")
	}

	if err := changeRole(ctx, s, "nobody", reviewerauth.RoleAdmin, &out); err == nil {
		t.Error("changing a missing reviewer succeeded")
	}
}
