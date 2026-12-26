package handlers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/project/auth-service/internal/models"
	"github.com/project/shared/infra/reviewerauth"
)

// The chat service relays tokens from public routes, so anyone can make it
// call GET /auth/reviewer/verify with made-up ones. Those failures lock only
// the client that caused them: not a reviewer on another address, not the
// console, and not everyone through the global ceiling.
func TestRelayedReviewerFailuresStayWithTheirClient(t *testing.T) {
	a, mongoStore, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	const token = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
	if err := mongoStore.AddReviewer(context.Background(), &models.Reviewer{ID: "rev-relayed", Name: "Relayed", Token: token, Role: reviewerauth.RoleAdmin}); err != nil {
		t.Fatalf("add reviewer: %v", err)
	}

	verify := func(relayed bool, clientIP, token string) int {
		req := httptest.NewRequest(http.MethodGet, "/auth/reviewer/verify", nil)
		req.RemoteAddr = "172.20.0.9:50000"
		if relayed {
			req.TLS = peerTLS("chat-service")
		} else {
			req.Header.Set("X-Internal-Token", a.internalServiceToken)
		}
		if clientIP != "" {
			req.Header.Set(ConsoleClientIPHeader, clientIP)
		}
		req.Header.Set("X-Reviewer-Token", token)
		rec := httptest.NewRecorder()
		a.VerifyReviewer(rec, req)
		return rec.Code
	}

	// Ten addresses, three made-up tokens each: past the global ceiling of 20.
	for i := range 30 {
		verify(true, fmt.Sprintf("203.0.113.%d", i/3+1), fmt.Sprintf("made-up-%d", i))
	}
	if got := verify(true, "203.0.113.1", token); got != http.StatusTooManyRequests {
		t.Errorf("the client that failed three times = %d, want 429", got)
	}
	if got := verify(true, "198.51.100.1", token); got != http.StatusOK {
		t.Errorf("a reviewer on another address, through chat = %d, want 200", got)
	}
	if got := verify(false, "203.0.113.1", token); got != http.StatusOK {
		t.Errorf("a reviewer in the console, same address as a locked chat client = %d, want 200", got)
	}

	// A chat image that does not send the client's address keeps working, and
	// its shared key still limits guessing.
	if got := verify(true, "", token); got != http.StatusOK {
		t.Errorf("chat without the client address = %d, want 200", got)
	}
	for i := range 3 {
		verify(true, "", fmt.Sprintf("made-up-no-ip-%d", i))
	}
	if got := verify(true, "", token); got != http.StatusTooManyRequests {
		t.Errorf("chat without the client address, after three failures = %d, want 429", got)
	}
}
