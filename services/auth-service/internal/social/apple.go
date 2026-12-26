package social

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// appleClient calls Apple's token endpoints. Apple requires an app that offers
// Sign in with Apple to revoke the user's tokens when the account is deleted.
// https://developer.apple.com/documentation/technotes/tn3194-handling-account-deletions-and-revoking-tokens-for-sign-in-with-apple
type appleClient struct {
	cfg     AppleConfig
	key     *ecdsa.PrivateKey
	http    *http.Client
	baseURL string
}

// ExchangeAppleCode trades the one-time authorization code of a sign-in for
// the refresh token that RevokeApple needs later. The code must belong to the
// user named by subject.
func (s *Service) ExchangeAppleCode(ctx context.Context, code, subject string) (string, error) {
	if s == nil || s.client == nil {
		return "", fmt.Errorf("%w: Apple is not configured", ErrRejected)
	}
	body, err := s.client.post(ctx, "/auth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}})
	if err != nil {
		return "", err
	}
	var reply struct {
		RefreshToken string `json:"refresh_token"`
		IDToken      string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &reply); err != nil || reply.RefreshToken == "" {
		return "", fmt.Errorf("%w: no refresh token in the answer", ErrRejected)
	}
	id, err := s.Verify(ctx, Apple, reply.IDToken)
	if err != nil {
		return "", err
	}
	if id.Subject != subject {
		return "", fmt.Errorf("%w: the code belongs to another user", ErrRejected)
	}
	return reply.RefreshToken, nil
}

// RevokeApple ends the link between the user's Apple account and the app.
// A token that is already invalid is a success.
func (s *Service) RevokeApple(ctx context.Context, refreshToken string) error {
	if s == nil || s.client == nil {
		return fmt.Errorf("%w: Apple is not configured", ErrRejected)
	}
	_, err := s.client.post(ctx, "/auth/revoke", url.Values{"token": {refreshToken}, "token_type_hint": {"refresh_token"}})
	return err
}

func (c *appleClient) post(ctx context.Context, path string, form url.Values) ([]byte, error) {
	now := time.Now()
	t := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.RegisteredClaims{
		Issuer:    c.cfg.TeamID,
		Subject:   c.cfg.BundleID,
		Audience:  jwt.ClaimStrings{appleBaseURL},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(5 * time.Minute)),
	})
	t.Header["kid"] = c.cfg.KeyID
	secret, err := t.SignedString(c.key)
	if err != nil {
		return nil, fmt.Errorf("social: sign the Apple client secret: %w", err)
	}
	form.Set("client_id", c.cfg.BundleID)
	form.Set("client_secret", secret)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReplyBytes))
	switch {
	case err != nil:
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	case resp.StatusCode == http.StatusOK:
		return body, nil
	case resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests:
		return nil, fmt.Errorf("%w: %s answered %d", ErrUnavailable, path, resp.StatusCode)
	}
	var reply struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(body, &reply)
	return nil, fmt.Errorf("%w: %s answered %d %q", ErrRejected, path, resp.StatusCode, reply.Error)
}
