// Package reviewerauth authenticates ops console reviewers in the services
// that rely on auth-service's GET /auth/reviewer/verify (ADR-0021, ADR-0023).
//
// auth-service answers that endpoint from its own store and rate limiter, so
// it shares only HasInternalToken and the header names.
package reviewerauth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

const (
	// InternalTokenHeader carries the secret shared by the services on saas-net.
	InternalTokenHeader = "X-Internal-Token" // #nosec G101 -- header name
	// ReviewerTokenHeader carries the reviewer's own credential.
	ReviewerTokenHeader = "X-Reviewer-Token" // #nosec G101 -- header name
	// ConsoleClientIPHeader carries the reviewer's browser IP, set by the
	// console. auth-service keys its per-IP reviewer rate limit on it.
	ConsoleClientIPHeader = "X-Console-Client-IP"
)

var (
	// ErrUnauthorized means the internal token or the reviewer token is
	// missing or was rejected.
	ErrUnauthorized = errors.New("unauthorized reviewer")
	// ErrUnavailable means auth-service gave no verdict: it is unreachable,
	// rate limiting, failing or answering nonsense.
	ErrUnavailable = errors.New("reviewer verification unavailable")
)

// Identity is a verified reviewer. Role is always a known level: an answer
// without one is read as RoleSupport.
type Identity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role Role   `json:"role"`
}

// Doer is satisfied by *http.Client and *resilience.ResilienceClient.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Verifier checks reviewer credentials against auth-service.
type Verifier struct {
	AuthServiceURL string
	InternalToken  string
	Client         Doer
	// AllowAuthorizationHeader also accepts the reviewer token in the
	// Authorization header, with or without "Bearer ", when X-Reviewer-Token
	// is absent.
	AllowAuthorizationHeader bool
}

// HasInternalToken reports whether r presents the configured internal token.
// It is false for every request when no token is configured.
func HasInternalToken(r *http.Request, configured string) bool {
	return configured != "" &&
		subtle.ConstantTimeCompare([]byte(r.Header.Get(InternalTokenHeader)), []byte(configured)) == 1
}

// Authenticate requires a valid internal token and a reviewer token that
// auth-service accepts. The error wraps ErrUnauthorized or ErrUnavailable.
//
// It forwards X-Console-Client-IP, which the internal token vouches for, and
// never X-Forwarded-For or X-Real-IP: rotating those would reset the
// reviewer rate limit.
func (v Verifier) Authenticate(r *http.Request) (*Identity, error) {
	if !HasInternalToken(r, v.InternalToken) {
		return nil, fmt.Errorf("%w: missing or invalid internal token", ErrUnauthorized)
	}
	token := r.Header.Get(ReviewerTokenHeader)
	if token == "" && v.AllowAuthorizationHeader {
		token = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	return v.verify(r.Context(), token, r.Header.Get(ConsoleClientIPHeader))
}

// VerifyToken checks a reviewer token that did not arrive on a request
// vouched for by the internal token, such as a WebSocket handshake.
func (v Verifier) VerifyToken(ctx context.Context, reviewerToken string) (*Identity, error) {
	return v.verify(ctx, reviewerToken, "")
}

func (v Verifier) verify(ctx context.Context, reviewerToken, consoleClientIP string) (*Identity, error) {
	if reviewerToken == "" {
		return nil, fmt.Errorf("%w: missing reviewer token", ErrUnauthorized)
	}

	verifyURL := strings.TrimSuffix(v.AuthServiceURL, "/") + "/auth/reviewer/verify"
	// #nosec G704 //nolint:gosec -- verifyURL is built from trusted internal config
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, verifyURL, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: create request: %w", ErrUnavailable, err)
	}
	req.Header.Set(InternalTokenHeader, v.InternalToken)
	req.Header.Set(ReviewerTokenHeader, reviewerToken)
	if consoleClientIP != "" {
		req.Header.Set(ConsoleClientIPHeader, consoleClientIP)
	}

	resp, err := v.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: reach auth-service: %w", ErrUnavailable, err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, fmt.Errorf("%w: auth-service status %d", ErrUnauthorized, resp.StatusCode)
	default:
		return nil, fmt.Errorf("%w: auth-service status %d", ErrUnavailable, resp.StatusCode)
	}

	var identity Identity
	if err := json.NewDecoder(resp.Body).Decode(&identity); err != nil {
		return nil, fmt.Errorf("%w: decode identity: %w", ErrUnavailable, err)
	}
	if identity.ID == "" {
		return nil, fmt.Errorf("%w: empty reviewer id", ErrUnavailable)
	}
	identity.Role = identity.Role.Normalize()
	return &identity, nil
}
