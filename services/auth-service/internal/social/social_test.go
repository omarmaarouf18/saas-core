package social_test

import (
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/project/auth-service/internal/social"
	"github.com/project/auth-service/internal/social/socialtest"
)

func TestVerify(t *testing.T) {
	p := socialtest.New(t)
	s := p.Service()
	for _, tc := range []struct {
		name, provider, email string
		extra                 map[string]any
		owned, private        bool
	}{
		{"gmail", social.Google, "a@Gmail.com", nil, true, false},
		{"workspace", social.Google, "a@company.eg", map[string]any{"hd": "company.eg"}, true, false},
		{"another mailbox at google", social.Google, "a@yahoo.com", nil, false, false},
		{"short issuer", social.Google, "a@gmail.com", map[string]any{"iss": "accounts.google.com"}, true, false},
		{"icloud", social.Apple, "a@icloud.com", nil, true, false},
		{"hidden address", social.Apple, "x1@privaterelay.appleid.com", map[string]any{"is_private_email": "true"}, true, true},
		{"another mailbox at apple", social.Apple, "a@gmail.com", map[string]any{"hd": "gmail.com"}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, err := s.Verify(t.Context(), tc.provider, p.Token(tc.provider, "sub-1", tc.email, tc.extra))
			if err != nil {
				t.Fatal(err)
			}
			if id.Key() != tc.provider+":sub-1" || id.Email != tc.email || !id.EmailVerified || id.EmailOwned != tc.owned || id.PrivateEmail != tc.private {
				t.Errorf("got %+v", id)
			}
		})
	}
	if p.KeyFetches != 2 {
		t.Errorf("the keys were fetched %d times, want once per provider", p.KeyFetches)
	}
	id, err := s.Verify(t.Context(), social.Google, p.Token(social.Google, "s", "a@gmail.com", map[string]any{"email_verified": false}))
	if err != nil || id.EmailVerified {
		t.Errorf("unverified address: %+v, %v", id, err)
	}
}

func TestVerify_Refusals(t *testing.T) {
	p := socialtest.New(t)
	s := p.Service()
	good := func(extra map[string]any) string { return p.Token(social.Google, "s", "a@gmail.com", extra) }
	sign := func(m jwt.SigningMethod, key any, kid string) string {
		tok := jwt.NewWithClaims(m, jwt.MapClaims{"iss": "https://accounts.google.com", "aud": socialtest.GoogleClientID, "sub": "s", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix()})
		tok.Header["kid"] = kid
		raw, err := tok.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	valid := good(nil)
	for name, raw := range map[string]string{
		"empty":            "",
		"garbage":          "a.b.c",
		"another app":      good(map[string]any{"aud": "evil.apps.googleusercontent.com"}),
		"two audiences":    good(map[string]any{"aud": []string{socialtest.GoogleClientID, "evil"}}),
		"no audience":      good(map[string]any{"aud": nil}),
		"another issuer":   good(map[string]any{"iss": "https://evil.example"}),
		"apple's token":    p.Token(social.Apple, "s", "a@icloud.com", nil),
		"expired":          good(map[string]any{"exp": time.Now().Add(-2 * time.Minute).Unix()}),
		"no expiry":        good(map[string]any{"exp": nil}),
		"no issue time":    good(map[string]any{"iat": nil}),
		"from the future":  good(map[string]any{"iat": time.Now().Add(10 * time.Minute).Unix()}),
		"no subject":       good(map[string]any{"sub": nil}),
		"another key":      sign(jwt.SigningMethodRS256, other, socialtest.KeyID),
		"unknown key ID":   sign(jwt.SigningMethodRS256, p.Key, "made-up"),
		"HMAC":             sign(jwt.SigningMethodHS256, []byte("k"), socialtest.KeyID),
		"unsigned":         sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, socialtest.KeyID),
		"broken signature": valid[:strings.LastIndex(valid, ".")+1] + "AAAA",
	} {
		if _, err := s.Verify(t.Context(), social.Google, raw); !errors.Is(err, social.ErrInvalidToken) {
			t.Errorf("%s: got %v, want ErrInvalidToken", name, err)
		}
	}
	if p.KeyFetches != 1 {
		t.Errorf("made-up key IDs caused %d key fetches, want 1", p.KeyFetches)
	}
	if _, err := s.Verify(t.Context(), "facebook", valid); !errors.Is(err, social.ErrInvalidToken) {
		t.Errorf("unknown provider: %v", err)
	}
}

func TestVerify_ProviderDown(t *testing.T) {
	p := socialtest.New(t)
	s := p.Service()
	raw := p.Token(social.Google, "s", "a@gmail.com", nil)
	p.SetStatus(http.StatusBadGateway)
	if _, err := s.Verify(t.Context(), social.Google, raw); !errors.Is(err, social.ErrUnavailable) {
		t.Errorf("got %v, want ErrUnavailable", err)
	}
	p.SetStatus(0)
	if _, err := s.Verify(t.Context(), social.Google, raw); err != nil {
		t.Errorf("after the provider came back: %v", err)
	}
}

func TestServiceOff(t *testing.T) {
	s, err := social.New(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []*social.Service{nil, s} {
		if s.Enabled(social.Google) || s.Enabled(social.Apple) {
			t.Error("a provider without configuration is on")
		}
		if _, err := s.Verify(t.Context(), social.Google, "x"); !errors.Is(err, social.ErrInvalidToken) {
			t.Errorf("verify: %v", err)
		}
		if _, err := s.ExchangeAppleCode(t.Context(), "c", "s"); !errors.Is(err, social.ErrRejected) {
			t.Errorf("exchange: %v", err)
		}
		if err := s.RevokeApple(t.Context(), "r"); !errors.Is(err, social.ErrRejected) {
			t.Errorf("revoke: %v", err)
		}
	}
	if _, err := social.New(nil, &social.AppleConfig{PrivateKey: "not a key"}); err == nil || strings.Contains(err.Error(), "not a key") {
		t.Errorf("a bad key: %v", err)
	}
}

func TestAppleTokens(t *testing.T) {
	p := socialtest.New(t)
	p.CodeSubject = "u1"
	s := p.Service()
	refresh, err := s.ExchangeAppleCode(t.Context(), "good-code", "u1")
	if err != nil || refresh != "refresh-u1" {
		t.Fatalf("exchange: %q, %v", refresh, err)
	}
	if err := s.RevokeApple(t.Context(), refresh); err != nil || len(p.Revoked) != 1 || p.Revoked[0] != refresh {
		t.Errorf("revoke: %v, %v", err, p.Revoked)
	}
	if _, err := s.ExchangeAppleCode(t.Context(), "bad-code", "u1"); !errors.Is(err, social.ErrRejected) {
		t.Errorf("a bad code: %v", err)
	}
	if _, err := s.ExchangeAppleCode(t.Context(), "good-code", "u2"); !errors.Is(err, social.ErrRejected) {
		t.Errorf("a code of another user: %v", err)
	}
	p.SetStatus(http.StatusServiceUnavailable)
	if _, err := s.ExchangeAppleCode(t.Context(), "good-code", "u1"); !errors.Is(err, social.ErrUnavailable) {
		t.Errorf("Apple down: %v", err)
	}
	if err := s.RevokeApple(t.Context(), refresh); !errors.Is(err, social.ErrUnavailable) {
		t.Errorf("Apple down, revoke: %v", err)
	}
}
