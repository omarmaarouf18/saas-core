// Package appcheck checks Firebase App Check tokens. Google issues one only to
// an app that Play Integrity (Android) or Apple's DeviceCheck (iOS) says is
// ours: signed with a certificate registered in our Firebase project. The app
// cannot vouch for itself, so a header it could copy is not enough (issue #28).
//
// The rules are in docs/runbooks/APP-CHECK.md.
package appcheck

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// JWKSURL is where Google publishes the keys the tokens are signed with.
	JWKSURL = "https://firebaseappcheck.googleapis.com/v1/jwks"

	issuerPrefix = "https://firebaseappcheck.googleapis.com/"

	// keysMaxAge is Google's advice for how long to cache the keys.
	keysMaxAge = 6 * time.Hour
	// Tokens can name any key, so an unknown one may not cause a fetch each time.
	keysRetry      = time.Minute
	keysRetryEmpty = 5 * time.Second

	fetchTimeout = 5 * time.Second
	clockLeeway  = 30 * time.Second
)

var (
	// ErrInvalid means the token does not prove that the app is ours.
	ErrInvalid = errors.New("app check token is not valid")
	// ErrUnavailable means Google's keys could not be read, so nothing can be checked.
	ErrUnavailable = errors.New("app check keys are not available")
)

// Verifier checks tokens against one Firebase project.
type Verifier struct {
	appIDs  []string
	jwksURL string
	client  *http.Client
	parser  *jwt.Parser

	mu        sync.RWMutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time

	// fetchMu lets one fetch run at a time; it guards triedAt.
	fetchMu sync.Mutex
	triedAt time.Time
}

// New returns a Verifier for the apps with the given Firebase app IDs, in the
// project with the given number.
func New(projectNumber string, appIDs []string, jwksURL string, client *http.Client) *Verifier {
	return &Verifier{
		appIDs:  appIDs,
		jwksURL: jwksURL,
		client:  client,
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{"RS256"}),
			jwt.WithIssuer(issuerPrefix+projectNumber),
			jwt.WithAudience("projects/"+projectNumber),
			jwt.WithExpirationRequired(),
			jwt.WithLeeway(clockLeeway),
		),
	}
}

// Verify returns nil for a token of one of our apps, ErrUnavailable when the
// keys cannot be read, and ErrInvalid otherwise.
func (v *Verifier) Verify(ctx context.Context, token string) error {
	var claims jwt.RegisteredClaims
	_, err := v.parser.ParseWithClaims(token, &claims, func(t *jwt.Token) (any, error) {
		if typ, _ := t.Header["typ"].(string); typ != "JWT" {
			return nil, errors.New("typ is not JWT")
		}
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, errors.New("no kid")
		}
		return v.key(ctx, kid)
	})
	if errors.Is(err, ErrUnavailable) {
		return ErrUnavailable
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if !slices.Contains(v.appIDs, claims.Subject) {
		return fmt.Errorf("%w: another app of the project", ErrInvalid)
	}
	return nil
}

// Warm reads the keys ahead of the first request.
func (v *Verifier) Warm(ctx context.Context) {
	v.refresh(ctx, "")
}

func (v *Verifier) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	key, fresh, _ := v.cached(kid)
	if key != nil {
		if !fresh {
			// The key still works: nobody waits for the new set. If Google does
			// not answer, the old one stays in use.
			go v.refresh(context.WithoutCancel(ctx), kid)
		}
		return key, nil
	}
	v.refresh(context.WithoutCancel(ctx), kid)
	key, _, loaded := v.cached(kid)
	if key != nil {
		return key, nil
	}
	if !loaded {
		return nil, ErrUnavailable
	}
	return nil, errors.New("unknown kid")
}

// cached returns the key, whether the set is fresh, and whether there is a set.
func (v *Verifier) cached(kid string) (key *rsa.PublicKey, fresh, loaded bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.keys[kid], time.Since(v.fetchedAt) < keysMaxAge, len(v.keys) > 0
}

// refresh reads the keys again, unless that was just tried or another caller
// already got a fresh set with kid in it.
func (v *Verifier) refresh(ctx context.Context, kid string) {
	v.fetchMu.Lock()
	defer v.fetchMu.Unlock()
	key, fresh, loaded := v.cached(kid)
	if key != nil && fresh {
		return
	}
	wait := keysRetry
	if !loaded {
		wait = keysRetryEmpty
	}
	if time.Since(v.triedAt) < wait {
		return
	}
	keys, err := v.fetch(ctx)
	v.triedAt = time.Now()
	if err != nil {
		log.Printf("[APP-CHECK] could not read Google's keys: %v", err)
		return
	}
	v.mu.Lock()
	v.keys, v.fetchedAt = keys, time.Now()
	v.mu.Unlock()
}

func (v *Verifier) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var set struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&set); err != nil {
		return nil, err
	}
	keys := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		if k.Kty != "RSA" || k.Kid == "" {
			continue
		}
		n, errN := base64.RawURLEncoding.DecodeString(k.N)
		e, errE := base64.RawURLEncoding.DecodeString(k.E)
		if errN != nil || errE != nil || len(n) < 256 || len(e) == 0 || len(e) > 3 {
			return nil, fmt.Errorf("key %q is malformed", k.Kid)
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	if len(keys) == 0 {
		return nil, errors.New("no RSA keys in the answer")
	}
	return keys, nil
}
