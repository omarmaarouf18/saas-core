package handlers

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/project/auth-service/internal/models"
	"github.com/project/shared/infra/reviewerauth"
)

// peerTLS is the connection state of a caller whose client certificate the
// server verified, named by its first DNS SAN like infrastructure/certs.
func peerTLS(name string) *tls.ConnectionState {
	cert := &x509.Certificate{DNSNames: []string{name}}
	return &tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}, VerifiedChains: [][]*x509.Certificate{{cert}}}
}

// CHAT-WEFT: the weft chat service calls GET /auth/user and GET
// /auth/reviewer/verify with its mTLS certificate and no X-Internal-Token.
// Only a verified chat-service certificate stands in for the token, and only
// on those two routes; the gateway's certificate does not.
func TestChatServiceCertificateStandsInForInternalToken(t *testing.T) {
	a, mongoStore, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	ctx := context.Background()

	user := &models.User{
		ID: "user-chat-cert-1", Email: "chatcert@example.com", Username: "chatcert",
		Password: "Password123!", Role: models.RoleUser, IsActive: true, TenantID: "tenant-chat-cert",
		CreatedAt: time.Now().UTC(),
	}
	if err := mongoStore.CreateUser(ctx, user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	const reviewerToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if err := mongoStore.AddReviewer(ctx, &models.Reviewer{ID: "rev-chat-cert", Name: "Chat Cert Reviewer", Token: reviewerToken, Role: reviewerauth.RoleAdmin}); err != nil {
		t.Fatalf("add reviewer: %v", err)
	}

	getUser := func(state *tls.ConnectionState) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/auth/user?id="+user.ID, nil)
		req.TLS = state
		rec := httptest.NewRecorder()
		a.GetUser(rec, req)
		return rec
	}
	rec := getUser(peerTLS("chat-service"))
	if rec.Code != http.StatusOK {
		t.Fatalf("chat-service certificate: GET /auth/user = %d %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["tenant_id"] != "tenant-chat-cert" {
		t.Fatalf("chat-service certificate did not get the internal view: %v", body)
	}
	unverified := peerTLS("chat-service")
	unverified.VerifiedChains = nil
	for name, state := range map[string]*tls.ConnectionState{
		"api-gateway certificate": peerTLS("api-gateway"),
		"unverified certificate":  unverified,
		"no TLS":                  nil,
	} {
		// Without the internal view, id is read as a user JWT and refused.
		if rec := getUser(state); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: GET /auth/user = %d, want 401", name, rec.Code)
		}
	}

	verify := func(state *tls.ConnectionState) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/auth/reviewer/verify", nil)
		req.RemoteAddr = "172.20.0.9:50000"
		req.TLS = state
		req.Header.Set("X-Reviewer-Token", reviewerToken)
		rec := httptest.NewRecorder()
		a.VerifyReviewer(rec, req)
		return rec
	}
	if rec := verify(peerTLS("chat-service")); rec.Code != http.StatusOK {
		t.Fatalf("chat-service certificate: GET /auth/reviewer/verify = %d %s", rec.Code, rec.Body.String())
	}
	if rec := verify(peerTLS("api-gateway")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("api-gateway certificate: GET /auth/reviewer/verify = %d, want 401", rec.Code)
	}

	// The reviewer write endpoints keep requiring the internal token.
	req := httptest.NewRequest(http.MethodGet, "/auth/kyb-kye/pending", nil)
	req.TLS = peerTLS("chat-service")
	req.Header.Set("X-Reviewer-Token", reviewerToken)
	if _, err := a.authenticateReviewer(req); err == nil {
		t.Fatal("a chat-service certificate authenticated a reviewer outside /auth/reviewer/verify")
	}
}
