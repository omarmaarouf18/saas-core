package jwtutil

import (
	"crypto/ed25519"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Obviously fake test keys: seeds of repeated bytes.
var (
	testSeedA = bytesOf(0x01, ed25519.SeedSize)
	testSeedB = bytesOf(0x02, ed25519.SeedSize)
)

const testHS256Secret = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func bytesOf(b byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b
	}
	return out
}

func seedItem(kid string, seed []byte) string {
	return kid + ":" + base64.StdEncoding.EncodeToString(seed)
}

func pubItem(kid string, seed []byte) string {
	pub := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	return kid + ":" + base64.StdEncoding.EncodeToString(pub)
}

// useKeys installs c for one test and restores the unconfigured state after.
func useKeys(t *testing.T, c KeyConfig) {
	t.Helper()
	if err := Configure(c); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	t.Cleanup(func() {
		keysMu.Lock()
		keys, jwtSecret = nil, nil
		keysMu.Unlock()
	})
}

func hs256Token(t *testing.T, key []byte) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		UserID: "u1", Role: "customer",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	})
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestIssuerSignsEd25519WithKid(t *testing.T) {
	useKeys(t, KeyConfig{SigningKeys: seedItem("k1", testSeedA) + "," + seedItem("k0", testSeedB)})

	tok, err := GenerateToken("u1", "customer", "t1", "u1@example.test", []string{"pwd"})
	if err != nil {
		t.Fatal(err)
	}
	parsed, _, err := jwt.NewParser().ParseUnverified(tok, &Claims{})
	if err != nil {
		t.Fatal(err)
	}
	if alg := parsed.Header["alg"]; alg != "EdDSA" {
		t.Fatalf("alg = %v, want EdDSA", alg)
	}
	if kid := parsed.Header["kid"]; kid != "k1" {
		t.Fatalf("kid = %v, want k1 (the first signing key signs)", kid)
	}
	claims, err := ValidateToken(tok)
	if err != nil {
		t.Fatalf("issuer rejects its own token: %v", err)
	}
	if claims.UserID != "u1" || claims.Role != "customer" || claims.TenantID != "t1" || claims.ID == "" {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestVerifierAcceptsIssuerTokensAndCannotMint(t *testing.T) {
	useKeys(t, KeyConfig{SigningKeys: seedItem("k1", testSeedA)})
	tok, err := GenerateToken("u1", "customer", "", "u1@example.test")
	if err != nil {
		t.Fatal(err)
	}

	useKeys(t, KeyConfig{PublicKeys: pubItem("k1", testSeedA)})
	if _, err := ValidateToken(tok); err != nil {
		t.Fatalf("verifier rejects an issuer token: %v", err)
	}
	if _, err := GenerateToken("u1", "customer", "", "u1@example.test"); err == nil {
		t.Fatal("a verifier with public keys only minted a token")
	}
}

func TestEd25519RejectsUnknownOrMissingKid(t *testing.T) {
	useKeys(t, KeyConfig{SigningKeys: seedItem("other", testSeedB)})
	foreign, err := GenerateToken("u1", "customer", "", "")
	if err != nil {
		t.Fatal(err)
	}
	noKid := jwt.NewWithClaims(jwt.SigningMethodEdDSA, Claims{UserID: "u1", RegisteredClaims: jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}})
	noKidStr, err := noKid.SignedString(ed25519.NewKeyFromSeed(testSeedA))
	if err != nil {
		t.Fatal(err)
	}

	useKeys(t, KeyConfig{PublicKeys: pubItem("k1", testSeedA)})
	if _, err := ValidateToken(foreign); err == nil {
		t.Fatal("accepted a token signed under an unknown kid")
	}
	if _, err := ValidateToken(noKidStr); err == nil {
		t.Fatal("accepted an EdDSA token without a kid")
	}
}

func TestHS256OnlyWhileExplicitlyAccepted(t *testing.T) {
	legacy := hs256Token(t, []byte(testHS256Secret))
	pub := pubItem("k1", testSeedA)

	// Keys set, flag off: HS256 refused even though the secret is known.
	useKeys(t, KeyConfig{Secret: testHS256Secret, PublicKeys: pub})
	if _, err := ValidateToken(legacy); err == nil {
		t.Fatal("HS256 accepted without JWT_ACCEPT_HS256")
	}

	// Transition: both accepted.
	useKeys(t, KeyConfig{Secret: testHS256Secret, PublicKeys: pub, AcceptHS256: true})
	if _, err := ValidateToken(legacy); err != nil {
		t.Fatalf("HS256 refused during the transition: %v", err)
	}

	// No keys at all: legacy behaviour, HS256 signs and verifies.
	useKeys(t, KeyConfig{Secret: testHS256Secret})
	tok, err := GenerateToken("u1", "customer", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if p, _, _ := jwt.NewParser().ParseUnverified(tok, &Claims{}); p.Header["alg"] != "HS256" {
		t.Fatalf("legacy mode signed with %v", p.Header["alg"])
	}
	if _, err := ValidateToken(tok); err != nil {
		t.Fatal(err)
	}
}

// An attacker who knows a public key must not get an HS256 token signed with
// it accepted (algorithm confusion), whatever the HS256 setting.
func TestPublicKeyIsNeverAnHMACSecret(t *testing.T) {
	pubBytes := ed25519.NewKeyFromSeed(testSeedA).Public().(ed25519.PublicKey)
	forged := hs256Token(t, pubBytes)
	for _, accept := range []bool{false, true} {
		useKeys(t, KeyConfig{Secret: testHS256Secret, PublicKeys: pubItem("k1", testSeedA), AcceptHS256: accept})
		if _, err := ValidateToken(forged); err == nil {
			t.Fatalf("AcceptHS256=%v: accepted an HS256 token signed with the public key", accept)
		}
	}
	b64 := base64.RawURLEncoding.EncodeToString
	none := b64([]byte(`{"alg":"none","typ":"JWT"}`)) + "." + b64([]byte(`{"user_id":"u1"}`)) + "."
	if _, err := ValidateToken(none); err == nil {
		t.Fatal("accepted alg none")
	}
}

func TestConfigureRefusesBadKeysWithoutLeakingThem(t *testing.T) {
	secretSeed := base64.StdEncoding.EncodeToString(bytesOf(0x07, 31))
	cases := map[string]KeyConfig{
		"nothing":             {},
		"short seed":          {SigningKeys: "k1:" + secretSeed},
		"bad base64":          {PublicKeys: "k1:not*base64"},
		"no kid":              {PublicKeys: base64.StdEncoding.EncodeToString(bytesOf(0x01, 32))},
		"bad kid":             {PublicKeys: "k 1:" + base64.StdEncoding.EncodeToString(bytesOf(0x01, 32))},
		"duplicate kid":       {SigningKeys: seedItem("k1", testSeedA) + "," + seedItem("k1", testSeedB)},
		"kid reused":          {SigningKeys: seedItem("k1", testSeedA), PublicKeys: pubItem("k1", testSeedB)},
		"accept, no secret":   {PublicKeys: pubItem("k1", testSeedA), AcceptHS256: true},
		"public key too long": {PublicKeys: "k1:" + base64.StdEncoding.EncodeToString(bytesOf(0x01, 64))},
	}
	for name, c := range cases {
		err := Configure(c)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if strings.Contains(err.Error(), secretSeed) {
			t.Errorf("%s: error contains key material: %v", name, err)
		}
	}
}

func TestKeyConfigFromEnv(t *testing.T) {
	t.Setenv("JWT_SIGNING_KEYS", seedItem("k1", testSeedA))
	t.Setenv("JWT_PUBLIC_KEYS", "")
	t.Setenv("JWT_ACCEPT_HS256", "true")
	if _, err := KeyConfigFromEnv(testHS256Secret, false); err == nil {
		t.Fatal("a non-issuer service accepted JWT_SIGNING_KEYS")
	}
	c, err := KeyConfigFromEnv(testHS256Secret, true)
	if err != nil {
		t.Fatal(err)
	}
	if !c.AcceptHS256 || c.SigningKeys == "" || c.Secret != testHS256Secret {
		t.Fatalf("config = %+v", c)
	}

	t.Setenv("JWT_SIGNING_KEYS", "")
	t.Setenv("JWT_PUBLIC_KEYS", "k1:%%%")
	if _, err := KeyConfigFromEnv(testHS256Secret, false); err == nil {
		t.Fatal("a malformed JWT_PUBLIC_KEYS was accepted")
	}
}
