package store

import (
	"context"
	"testing"
)

func TestRevocationMarkerMemory(t *testing.T) {
	s, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	if known, err := s.RevocationMarkerKnown(ctx); err != nil || known {
		t.Fatalf("new database: known = %v, err = %v", known, err)
	}
	for range 2 {
		if err := s.RememberRevocationMarker(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if known, err := s.RevocationMarkerKnown(ctx); err != nil || !known {
		t.Fatalf("after remembering: known = %v, err = %v", known, err)
	}
}
