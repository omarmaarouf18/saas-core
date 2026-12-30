package appcheck

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	testProject = "123456"
	testApp     = "1:123456:android:aaa"
)

// google serves a key set like Google's and counts how often it is read.
type google struct {
	*httptest.Server
	key   *rsa.PrivateKey
	kid   atomic.Value
	down  atomic.Bool
	reads atomic.Int32
}

func newGoogle(t *testing.T) *google {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	g := &google{key: key}
	g.kid.Store("k1")
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		g.reads.Add(1)
		if g.down.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": g.kid.Load().(string),
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(g.Close)
	return g
}

func (g *google) verifier() *Verifier {
	return New(testProject, []string{testApp}, g.URL, g.Client())
}

func goodClaims() jwt.MapClaims {
	return jwt.MapClaims{
		"iss": "https://firebaseappcheck.googleapis.com/" + testProject,
		"aud": []string{"projects/" + testProject, "projects/our-project"},
		"sub": testApp,
		"exp": time.Now().Add(time.Hour).Unix(),
	}
}

func (g *google) sign(t *testing.T, claims jwt.MapClaims, header map[string]any) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = g.kid.Load()
	for k, v := range header {
		tok.Header[k] = v
	}
	s, err := tok.SignedString(g.key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestVerify(t *testing.T) {
	g := newGoogle(t)
	v := g.verifier()
	ctx := context.Background()

	if err := v.Verify(ctx, g.sign(t, goodClaims(), nil)); err != nil {
		t.Fatalf("a token of our app: %v", err)
	}

	for name, change := range map[string]func(jwt.MapClaims){
		"another project's issuer":   func(c jwt.MapClaims) { c["iss"] = "https://firebaseappcheck.googleapis.com/999" },
		"another project's audience": func(c jwt.MapClaims) { c["aud"] = []string{"projects/999"} },
		"another app":                func(c jwt.MapClaims) { c["sub"] = "1:123456:web:zzz" },
		"no app":                     func(c jwt.MapClaims) { delete(c, "sub") },
		"expired":                    func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() },
		"no expiry":                  func(c jwt.MapClaims) { delete(c, "exp") },
	} {
		c := goodClaims()
		change(c)
		if err := v.Verify(ctx, g.sign(t, c, nil)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
	}

	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	forged := jwt.NewWithClaims(jwt.SigningMethodRS256, goodClaims())
	forged.Header["kid"] = "k1"
	forgedToken, _ := forged.SignedString(other)

	hmac := jwt.NewWithClaims(jwt.SigningMethodHS256, goodClaims())
	hmac.Header["kid"] = "k1"
	hmacToken, _ := hmac.SignedString(g.key.N.Bytes())

	none := jwt.NewWithClaims(jwt.SigningMethodNone, goodClaims())
	none.Header["kid"] = "k1"
	noneToken, _ := none.SignedString(jwt.UnsafeAllowNoneSignatureType)

	for name, token := range map[string]string{
		"signed with another key": forgedToken,
		"HS256":                   hmacToken,
		"alg none":                noneToken,
		"no kid":                  g.sign(t, goodClaims(), map[string]any{"kid": ""}),
		"another typ":             g.sign(t, goodClaims(), map[string]any{"typ": "at+jwt"}),
		"not a token":             "abc",
		"empty":                   "",
	} {
		if err := v.Verify(ctx, token); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
	}
}

func TestUnknownKeyIDsDoNotFloodGoogle(t *testing.T) {
	g := newGoogle(t)
	v := g.verifier()
	v.Warm(context.Background())
	for range 20 {
		if err := v.Verify(context.Background(), g.sign(t, goodClaims(), map[string]any{"kid": "made-up"})); !errors.Is(err, ErrInvalid) {
			t.Fatalf("got %v, want ErrInvalid", err)
		}
	}
	if n := g.reads.Load(); n != 1 {
		t.Fatalf("keys read %d times, want 1", n)
	}
}

func TestNewKeyIsPickedUp(t *testing.T) {
	g := newGoogle(t)
	v := g.verifier()
	v.Warm(context.Background())
	g.kid.Store("k2")
	v.triedAt = time.Now().Add(-2 * keysRetry)
	if err := v.Verify(context.Background(), g.sign(t, goodClaims(), nil)); err != nil {
		t.Fatalf("token signed with the new key: %v", err)
	}
}

func TestGoogleDown(t *testing.T) {
	g := newGoogle(t)
	g.down.Store(true)
	v := g.verifier()
	token := g.sign(t, goodClaims(), nil)
	if err := v.Verify(context.Background(), token); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("without any keys: got %v, want ErrUnavailable", err)
	}

	g.down.Store(false)
	v.triedAt = time.Time{}
	if err := v.Verify(context.Background(), token); err != nil {
		t.Fatalf("Google is back: %v", err)
	}

	// Later it goes down again and the keys get old: they stay in use.
	g.down.Store(true)
	v.fetchedAt = time.Now().Add(-2 * keysMaxAge)
	v.triedAt = time.Time{}
	if err := v.Verify(context.Background(), token); err != nil {
		t.Fatalf("with old keys: %v", err)
	}
}
