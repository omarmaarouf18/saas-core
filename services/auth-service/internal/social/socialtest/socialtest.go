// Package socialtest is a stand-in for Google and Apple in tests.
package socialtest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/project/auth-service/internal/social"
)

// What the fake providers issue tokens for.
const (
	GoogleClientID = "web.apps.googleusercontent.com"
	AppleBundleID  = "app.waddify"
	KeyID          = "provider-key-1"
)

// Provider signs ID tokens and answers the key and Apple token endpoints.
type Provider struct {
	Key    *rsa.PrivateKey
	Apple  social.AppleConfig
	Server *httptest.Server

	t        testing.TB
	appleKey *ecdsa.PrivateKey

	mu sync.Mutex
	// KeyFetches counts the calls to the key endpoints.
	KeyFetches int
	// Status, when set, is the answer to every call.
	Status int
	// CodeSubject is the Apple user that authorization codes belong to.
	CodeSubject string
	// Revoked holds the refresh tokens that were revoked.
	Revoked []string
}

// New starts the providers.
func New(t testing.TB) *Provider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(ec)
	if err != nil {
		t.Fatal(err)
	}
	p := &Provider{
		t: t, Key: key, appleKey: ec,
		Apple: social.AppleConfig{
			BundleID: AppleBundleID, TeamID: "TEAM123456", KeyID: "APPLEKEY01",
			PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/auth/keys", p.keys)
	mux.HandleFunc("/auth/token", p.token)
	mux.HandleFunc("/auth/revoke", p.revoke)
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.Status != 0 {
			w.WriteHeader(p.Status)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(p.Server.Close)
	return p
}

// Service returns a service with both providers on.
func (p *Provider) Service() *social.Service {
	p.t.Helper()
	s, err := social.NewAt(p.Server.URL+"/auth/keys", p.Server.URL, []string{GoogleClientID}, &p.Apple)
	if err != nil {
		p.t.Fatal(err)
	}
	return s
}

// SetStatus makes every call answer with the status; 0 is normal again.
func (p *Provider) SetStatus(status int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Status = status
}

// Token signs an ID token of the provider with the default claims, changed by
// extra; a nil value removes a claim.
func (p *Provider) Token(provider, subject, email string, extra map[string]any) string {
	p.t.Helper()
	now := time.Now()
	c := jwt.MapClaims{
		"iss": "https://accounts.google.com", "aud": GoogleClientID, "sub": subject,
		"email": email, "email_verified": true,
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "jti": rand.Text(),
	}
	if provider == social.Apple {
		c["iss"], c["aud"], c["email_verified"] = "https://appleid.apple.com", AppleBundleID, "true"
	}
	maps.Copy(c, extra)
	for k, v := range c {
		if v == nil {
			delete(c, k)
		}
	}
	t := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	t.Header["kid"] = KeyID
	raw, err := t.SignedString(p.Key)
	if err != nil {
		p.t.Fatal(err)
	}
	return raw
}

func (p *Provider) keys(w http.ResponseWriter, _ *http.Request) {
	p.KeyFetches++
	b64 := base64.RawURLEncoding.EncodeToString
	_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "alg": "RS256", "use": "sig", "kid": KeyID,
		"n": b64(p.Key.N.Bytes()), "e": b64(big.NewInt(int64(p.Key.E)).Bytes()),
	}}})
}

// authorized checks the client secret the way Apple documents it.
func (p *Provider) authorized(w http.ResponseWriter, r *http.Request) bool {
	var c jwt.RegisteredClaims
	t, err := jwt.ParseWithClaims(r.FormValue("client_secret"), &c, func(*jwt.Token) (any, error) { return &p.appleKey.PublicKey, nil },
		jwt.WithValidMethods([]string{"ES256"}), jwt.WithIssuer(p.Apple.TeamID), jwt.WithSubject(p.Apple.BundleID),
		jwt.WithAudience("https://appleid.apple.com"), jwt.WithExpirationRequired())
	if err != nil || t.Header["kid"] != p.Apple.KeyID || r.FormValue("client_id") != p.Apple.BundleID {
		refuse(w, "invalid_client")
		return false
	}
	return true
}

func refuse(w http.ResponseWriter, code string) {
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	if !p.authorized(w, r) {
		return
	}
	if r.FormValue("grant_type") != "authorization_code" || r.FormValue("code") != "good-code" {
		refuse(w, "invalid_grant")
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{
		"refresh_token": "refresh-" + p.CodeSubject,
		"id_token":      p.Token(social.Apple, p.CodeSubject, "", nil),
	})
}

func (p *Provider) revoke(w http.ResponseWriter, r *http.Request) {
	if p.authorized(w, r) {
		p.Revoked = append(p.Revoked, r.FormValue("token"))
	}
}
