// Package social checks the ID tokens of "Sign in with Google" and "Sign in
// with Apple" (issue #12) and talks to Apple about the tokens that must be
// revoked when an account is erased.
package social

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// The providers, as the app names them and as they are stored.
const (
	Google = "google"
	Apple  = "apple"
)

const (
	googleKeysURL = "https://www.googleapis.com/oauth2/v3/certs"
	appleBaseURL  = "https://appleid.apple.com"

	callTimeout = 8 * time.Second
	// maxReplyBytes bounds a reply of a provider.
	maxReplyBytes = 256 << 10
	// keysTTL is how long fetched keys are used; keysMinAge is how soon an
	// unknown key ID may cause another fetch, so that made-up tokens cannot
	// make us hammer the provider.
	keysTTL    = time.Hour
	keysMinAge = time.Minute
	clockSkew  = time.Minute
)

var (
	// ErrInvalidToken: the token is not a valid one for our apps.
	ErrInvalidToken = errors.New("social: invalid ID token")
	// ErrUnavailable: the provider could not be reached; try again later.
	ErrUnavailable = errors.New("social: provider unavailable")
	// ErrRejected: Apple refused the request; repeating it will not help.
	ErrRejected = errors.New("social: refused by the provider")
)

// Identity is what a valid ID token says about the user.
type Identity struct {
	Provider string
	// Subject identifies the account at the provider and never changes. The
	// e-mail address can.
	Subject       string
	Email         string
	EmailVerified bool
	// EmailOwned: the provider runs the mailbox itself, so holding the account
	// today proves holding the address today. For any other address the
	// provider only checked it once in the past.
	// https://developers.google.com/identity/gsi/web/guides/verify-google-id-token
	EmailOwned bool
	// PrivateEmail: an Apple relay address that hides the real one.
	PrivateEmail bool
	Name         string
	IssuedAt     time.Time
	ExpiresAt    time.Time
}

// Key is the unique name of the identity over both providers.
func (i Identity) Key() string { return i.Provider + ":" + i.Subject }

// AppleConfig holds the Sign in with Apple key.
type AppleConfig struct {
	BundleID   string // the App ID, which is also the client ID
	TeamID     string
	KeyID      string
	PrivateKey string // PEM, the content of the .p8 file
}

// Service checks tokens. A provider that is not configured is off.
type Service struct {
	google *issuer
	apple  *issuer
	client *appleClient
}

// New builds the service. googleClientIDs are the audiences accepted from
// Google; apple is nil to leave Apple off.
func New(googleClientIDs []string, apple *AppleConfig) (*Service, error) {
	return NewAt(googleKeysURL, appleBaseURL, googleClientIDs, apple)
}

// NewAt is New with other addresses of the providers, for tests.
func NewAt(googleKeys, appleBase string, googleClientIDs []string, apple *AppleConfig) (*Service, error) {
	s := &Service{}
	httpClient := &http.Client{Timeout: callTimeout}
	if len(googleClientIDs) > 0 {
		s.google = &issuer{
			names:     []string{"https://accounts.google.com", "accounts.google.com"},
			audiences: googleClientIDs,
			keys:      &keySet{url: googleKeys, http: httpClient},
		}
	}
	if apple != nil {
		key, err := jwt.ParseECPrivateKeyFromPEM([]byte(apple.PrivateKey))
		if err != nil {
			return nil, errors.New("social: the Apple private key is not a valid .p8 key")
		}
		s.apple = &issuer{
			names:     []string{appleBaseURL},
			audiences: []string{apple.BundleID},
			keys:      &keySet{url: appleBase + "/auth/keys", http: httpClient},
		}
		s.client = &appleClient{cfg: *apple, key: key, http: httpClient, baseURL: appleBase}
	}
	return s, nil
}

func (s *Service) issuer(provider string) *issuer {
	if s == nil {
		return nil
	}
	switch provider {
	case Google:
		return s.google
	case Apple:
		return s.apple
	}
	return nil
}

// Enabled reports whether users can sign in with the provider.
func (s *Service) Enabled(provider string) bool { return s.issuer(provider) != nil }

// Verify checks the ID token and returns who it is about.
func (s *Service) Verify(ctx context.Context, provider, idToken string) (Identity, error) {
	iss := s.issuer(provider)
	if iss == nil {
		return Identity{}, fmt.Errorf("%w: %s is not configured", ErrInvalidToken, provider)
	}
	c, err := iss.verify(ctx, idToken)
	if err != nil {
		return Identity{}, err
	}
	id := Identity{
		Provider:      provider,
		Subject:       c.Subject,
		Email:         strings.TrimSpace(c.Email),
		EmailVerified: bool(c.EmailVerified),
		PrivateEmail:  bool(c.IsPrivateEmail),
		Name:          c.Name,
		IssuedAt:      c.IssuedAt.Time,
		ExpiresAt:     c.ExpiresAt.Time,
	}
	_, domain, _ := strings.Cut(strings.ToLower(id.Email), "@")
	switch provider {
	case Google:
		id.EmailOwned = domain == "gmail.com" || domain == "googlemail.com" || c.HostedDomain != ""
	case Apple:
		id.EmailOwned = slices.Contains([]string{"privaterelay.appleid.com", "icloud.com", "me.com", "mac.com"}, domain)
	}
	return id, nil
}

// flexBool reads true and "true": Apple sends both forms.
type flexBool bool

func (b *flexBool) UnmarshalJSON(data []byte) error {
	*b = strings.Trim(string(data), `"`) == "true"
	return nil
}

type idClaims struct {
	jwt.RegisteredClaims
	Email          string   `json:"email"`
	EmailVerified  flexBool `json:"email_verified"`
	IsPrivateEmail flexBool `json:"is_private_email"`
	HostedDomain   string   `json:"hd"`
	Name           string   `json:"name"`
}

type issuer struct {
	names     []string
	audiences []string
	keys      *keySet
}

func (i *issuer) verify(ctx context.Context, raw string) (*idClaims, error) {
	var c idClaims
	parser := jwt.NewParser(jwt.WithValidMethods([]string{"RS256"}), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithLeeway(clockSkew))
	_, err := parser.ParseWithClaims(raw, &c, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		return i.keys.get(ctx, kid)
	})
	if errors.Is(err, ErrUnavailable) {
		return nil, err
	}
	switch {
	case err != nil:
		return nil, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	case !slices.Contains(i.names, c.Issuer):
		return nil, fmt.Errorf("%w: unexpected issuer", ErrInvalidToken)
	case len(c.Audience) != 1 || !slices.Contains(i.audiences, c.Audience[0]):
		return nil, fmt.Errorf("%w: issued for another app", ErrInvalidToken)
	case c.Subject == "" || c.IssuedAt == nil:
		return nil, fmt.Errorf("%w: incomplete", ErrInvalidToken)
	}
	return &c, nil
}

// keySet caches the public keys of a provider.
type keySet struct {
	url  string
	http *http.Client

	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	fetched time.Time
}

func (k *keySet) get(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	age := time.Since(k.fetched)
	key := k.keys[kid]
	if key != nil && age < keysTTL {
		return key, nil
	}
	if key == nil && k.keys != nil && age < keysMinAge {
		return nil, errors.New("unknown key ID")
	}
	keys, err := k.fetch(ctx)
	if err != nil {
		if key != nil { // a stale key is better than nobody signing in
			return key, nil
		}
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	k.keys, k.fetched = keys, time.Now()
	if key = keys[kid]; key == nil {
		return nil, errors.New("unknown key ID")
	}
	return key, nil
}

func (k *keySet) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := k.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the key endpoint answered %d", resp.StatusCode)
	}
	var set struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxReplyBytes)).Decode(&set); err != nil {
		return nil, err
	}
	keys := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, j := range set.Keys {
		n, errN := base64.RawURLEncoding.DecodeString(j.N)
		e, errE := base64.RawURLEncoding.DecodeString(j.E)
		exp := new(big.Int).SetBytes(e)
		if j.Kty != "RSA" || j.Kid == "" || errN != nil || errE != nil || len(n) < 256 || !exp.IsInt64() || exp.Int64() < 3 || exp.Int64() > 1<<31-1 {
			continue
		}
		keys[j.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(exp.Int64())}
	}
	if len(keys) == 0 {
		return nil, errors.New("the key endpoint returned no usable key")
	}
	return keys, nil
}
