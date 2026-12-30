package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/project/auth-service/internal/models"
	"github.com/project/shared/infra/reviewerauth"
)

// TestAuthenticateReviewer_RawTokenAgainstDigestRow checks that AddReviewer
// stores only the SHA-256 digest of a raw token and that presenting the raw
// value matches the digest row (answering 401 code_required, whereas a made-up
// token answers plain 401 unauthorized without a code).
func TestAuthenticateReviewer_RawTokenAgainstDigestRow(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()

	ctx := context.Background()
	now := time.Now().UTC()
	rawToken := "raw-reviewer-credential-real-world-flow-0123456789abcdef"
	reviewer := &models.Reviewer{
		ID:              "rev-raw-flow",
		Name:            "Raw Flow Reviewer",
		Token:           rawToken,
		Role:            reviewerauth.RoleAdmin,
		AppSecret:       "JBSWY3DPEHPK3PXP",
		TokenIssuedAt:   &now,
		AppRegisteredAt: &now,
	}
	if err := s.AddReviewer(ctx, reviewer); err != nil {
		t.Fatalf("AddReviewer failed: %v", err)
	}

	if reviewer.Token == rawToken {
		t.Fatalf("precondition violated: AddReviewer stored the token in plaintext form")
	}

	req := httptest.NewRequest(http.MethodGet, "/auth/kyb-kye/pending", nil)
	req.Header.Set("X-Internal-Token", a.internalServiceToken)
	req.Header.Set("X-Reviewer-Token", rawToken)
	rec := httptest.NewRecorder()
	a.GetPendingKYBKYESubmissions(rec, req)

	var body map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusUnauthorized || body["code"] != "code_required" {
		t.Fatalf("expected 401 code_required for matched raw credential, got %d: %s", rec.Code, rec.Body.String())
	}

	reqFake := httptest.NewRequest(http.MethodGet, "/auth/kyb-kye/pending", nil)
	reqFake.Header.Set("X-Internal-Token", a.internalServiceToken)
	reqFake.Header.Set("X-Reviewer-Token", "made-up-reviewer-token")
	recFake := httptest.NewRecorder()
	a.GetPendingKYBKYESubmissions(recFake, reqFake)

	var fakeBody map[string]string
	_ = json.Unmarshal(recFake.Body.Bytes(), &fakeBody)
	if recFake.Code != http.StatusUnauthorized || fakeBody["code"] != "" {
		t.Fatalf("expected plain 401 unauthorized without code for made-up token, got %d: %s", recFake.Code, recFake.Body.String())
	}
}

// Legacy rows written before the at-rest hashing migration store the raw
// token; presenting the raw value still matches via the plaintext fallback
// path and answers 401 code_required, whereas a made-up token answers plain
// 401 unauthorized without a code.
func TestAuthenticateReviewer_LegacyPlaintextRowStillAuthenticates(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()

	now := time.Now().UTC()
	legacyRaw := "legacy-plaintext-reviewer-token-pre-migration"
	if _, err := s.DatabaseForTesting().Collection("reviewers").
		InsertOne(context.Background(), &models.Reviewer{
			ID:              "rev-legacy",
			Name:            "Legacy",
			Token:           legacyRaw,
			Role:            reviewerauth.RoleAdmin,
			AppSecret:       "seeded",
			TokenIssuedAt:   &now,
			AppRegisteredAt: &now,
		}); err != nil {
		t.Fatalf("failed to insert legacy plaintext row: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/auth/kyb-kye/pending", nil)
	req.Header.Set("X-Internal-Token", a.internalServiceToken)
	req.Header.Set("X-Reviewer-Token", legacyRaw)
	rec := httptest.NewRecorder()
	a.GetPendingKYBKYESubmissions(rec, req)

	var body map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusUnauthorized || body["code"] != "code_required" {
		t.Fatalf("expected 401 code_required for matched legacy plaintext credential, got %d: %s", rec.Code, rec.Body.String())
	}

	reqFake := httptest.NewRequest(http.MethodGet, "/auth/kyb-kye/pending", nil)
	reqFake.Header.Set("X-Internal-Token", a.internalServiceToken)
	reqFake.Header.Set("X-Reviewer-Token", "made-up-legacy-token")
	recFake := httptest.NewRecorder()
	a.GetPendingKYBKYESubmissions(recFake, reqFake)

	var fakeBody map[string]string
	_ = json.Unmarshal(recFake.Body.Bytes(), &fakeBody)
	if recFake.Code != http.StatusUnauthorized || fakeBody["code"] != "" {
		t.Fatalf("expected plain 401 unauthorized without code for made-up token, got %d: %s", recFake.Code, recFake.Body.String())
	}
}
