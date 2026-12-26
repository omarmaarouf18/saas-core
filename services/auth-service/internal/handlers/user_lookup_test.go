package handlers

import (
	"context"
	"testing"

	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/store"
)

// userByID reads a user, or nil if there is none, and fails the test if the
// database does not answer.
func userByID(t testing.TB, s *store.MongoDB, id string) *models.User {
	t.Helper()
	user, err := s.GetByID(context.Background(), id)
	if err != nil {
		t.Fatalf("GetByID(%q): %v", id, err)
	}
	return user
}
