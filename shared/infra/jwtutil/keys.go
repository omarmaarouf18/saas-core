package jwtutil

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/golang-jwt/jwt/v5"
)

// Ed25519 tokens (CHAT-WEFT). The weft chat port verifies EdDSA tokens only,
// so the auth-service signs with Ed25519 and every service verifies with the
// public keys. The key formats are weft's, so one set of variables serves
// both stacks:
//
//	JWT_SIGNING_KEYS  "kid:base64(32-byte seed),..."  auth-service only; the first signs
//	JWT_PUBLIC_KEYS   "kid:base64(32-byte public key),..."  every verifier
//	JWT_ACCEPT_HS256  "true" keeps verifying HS256 tokens (JWT_SECRET) next to
//	                  EdDSA during the switch; anything else refuses them
//
// With neither key variable set nothing changes: tokens are HS256 with
// JWT_SECRET, as before. Once a key is set, HS256 is refused unless
// JWT_ACCEPT_HS256=true, so forgetting the flag fails closed (old tokens stop
// working and their holders sign in again) rather than open.

// KeyConfig selects how tokens are signed and verified.
type KeyConfig struct {
	// Secret is JWT_SECRET, the legacy HS256 key.
	Secret string
	// SigningKeys is JWT_SIGNING_KEYS. Only the token issuer may hold it.
	SigningKeys string
	// PublicKeys is JWT_PUBLIC_KEYS.
	PublicKeys string
	// AcceptHS256 keeps HS256 verification on when Ed25519 keys are set.
	AcceptHS256 bool
}

// KeyConfigFromEnv reads JWT_SIGNING_KEYS, JWT_PUBLIC_KEYS and
// JWT_ACCEPT_HS256 next to the given JWT secret. issuer is true only for the
// auth-service: any other service with JWT_SIGNING_KEYS set is refused, since
// a verifier holding a private key could mint tokens.
func KeyConfigFromEnv(secret string, issuer bool) (KeyConfig, error) {
	c := KeyConfig{
		Secret:      secret,
		SigningKeys: strings.TrimSpace(os.Getenv("JWT_SIGNING_KEYS")),
		PublicKeys:  strings.TrimSpace(os.Getenv("JWT_PUBLIC_KEYS")),
		AcceptHS256: strings.EqualFold(strings.TrimSpace(os.Getenv("JWT_ACCEPT_HS256")), "true"),
	}
	if c.SigningKeys != "" && !issuer {
		return KeyConfig{}, errors.New("config: JWT_SIGNING_KEYS is for the auth-service only; verifiers take JWT_PUBLIC_KEYS")
	}
	if _, err := parseKeys(c); err != nil {
		return KeyConfig{}, err
	}
	return c, nil
}

type keyState struct {
	secret     []byte
	signKID    string
	signKey    ed25519.PrivateKey
	public     map[string]ed25519.PublicKey
	hs256      bool
	ed25519Set bool
}

var (
	keysMu sync.RWMutex
	keys   *keyState
)

// Configure installs a key configuration for the process. It returns an error
// (never containing key material) when a key cannot be parsed or when no
// usable key is configured at all.
func Configure(c KeyConfig) error {
	st, err := parseKeys(c)
	if err != nil {
		return err
	}
	keysMu.Lock()
	keys = st
	jwtSecret = st.secret
	keysMu.Unlock()
	return nil
}

func parseKeys(c KeyConfig) (*keyState, error) {
	st := &keyState{public: map[string]ed25519.PublicKey{}}
	if c.Secret != "" {
		st.secret = []byte(c.Secret)
	}
	for i, item := range splitKeyItems(c.SigningKeys) {
		kid, raw, err := parseKeyItem("JWT_SIGNING_KEYS", item)
		if err != nil {
			return nil, err
		}
		if len(raw) != ed25519.SeedSize {
			return nil, fmt.Errorf("config: JWT_SIGNING_KEYS: key %s must be a %d-byte seed", kid, ed25519.SeedSize)
		}
		if _, dup := st.public[kid]; dup {
			return nil, fmt.Errorf("config: JWT_SIGNING_KEYS: key id %s appears twice", kid)
		}
		priv := ed25519.NewKeyFromSeed(raw)
		st.public[kid] = priv.Public().(ed25519.PublicKey)
		if i == 0 {
			st.signKID, st.signKey = kid, priv
		}
	}
	for _, item := range splitKeyItems(c.PublicKeys) {
		kid, raw, err := parseKeyItem("JWT_PUBLIC_KEYS", item)
		if err != nil {
			return nil, err
		}
		if len(raw) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("config: JWT_PUBLIC_KEYS: key %s must be a %d-byte Ed25519 public key", kid, ed25519.PublicKeySize)
		}
		if have, dup := st.public[kid]; dup && !have.Equal(ed25519.PublicKey(raw)) {
			return nil, fmt.Errorf("config: JWT_PUBLIC_KEYS: key id %s is already used by a different key", kid)
		}
		st.public[kid] = ed25519.PublicKey(raw)
	}
	st.ed25519Set = len(st.public) > 0
	// Legacy (no Ed25519 key): HS256 only, exactly as before. With keys,
	// HS256 is verified only when explicitly accepted.
	st.hs256 = st.secret != nil && (!st.ed25519Set || c.AcceptHS256)
	if !st.ed25519Set && st.secret == nil {
		return nil, errors.New("config: set JWT_PUBLIC_KEYS (or JWT_SIGNING_KEYS on the auth-service), or JWT_SECRET")
	}
	if c.AcceptHS256 && st.secret == nil {
		return nil, errors.New("config: JWT_ACCEPT_HS256=true needs JWT_SECRET")
	}
	return st, nil
}

func splitKeyItems(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseKeyItem(name, item string) (string, []byte, error) {
	kid, enc, ok := strings.Cut(item, ":")
	if !ok || kid == "" || len(kid) > 64 {
		return "", nil, fmt.Errorf("config: %s: items look like kid:base64", name)
	}
	for _, c := range kid {
		if !(c == '-' || c == '_' || c == '.' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return "", nil, fmt.Errorf("config: %s: key ids may contain only letters, digits and - _ .", name)
		}
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", nil, fmt.Errorf("config: %s: key %s is not valid base64", name, kid)
	}
	return kid, raw, nil
}

// currentKeys returns the configured keys. Before Configure or Init it falls
// back to the legacy JWT_SECRET environment variable (HS256 only), which is
// what the package did before Ed25519 support.
func currentKeys() *keyState {
	keysMu.RLock()
	st := keys
	keysMu.RUnlock()
	if st != nil {
		return st
	}
	return &keyState{secret: getSecret(), hs256: true, public: map[string]ed25519.PublicKey{}}
}

// signer picks how GenerateToken signs: Ed25519 with a kid header
// when this process holds a signing key, HS256 only in legacy mode. A
// verifier that has Ed25519 public keys but no signing key cannot mint.
func (st *keyState) signer() (jwt.SigningMethod, any, string, error) {
	switch {
	case st.signKey != nil:
		return jwt.SigningMethodEdDSA, st.signKey, st.signKID, nil
	case !st.ed25519Set && st.secret != nil:
		return jwt.SigningMethodHS256, st.secret, "", nil
	default:
		return nil, nil, "", errors.New("jwtutil: this service holds no signing key")
	}
}

// methods lists the algorithms ValidateToken accepts, pinned so a token
// cannot pick its own (no "none", no HS256 signed with a public key).
func (st *keyState) methods() []string {
	var m []string
	if st.ed25519Set {
		m = append(m, jwt.SigningMethodEdDSA.Alg())
	}
	if st.hs256 {
		m = append(m, jwt.SigningMethodHS256.Alg())
	}
	return m
}

// verifyKey returns the key for a token's algorithm and kid. EdDSA tokens
// must name a known kid; HS256 tokens use the secret.
func (st *keyState) verifyKey(t *jwt.Token) (any, error) {
	switch t.Method.(type) {
	case *jwt.SigningMethodEd25519:
		kid, _ := t.Header["kid"].(string)
		if k, ok := st.public[kid]; ok && kid != "" {
			return k, nil
		}
		return nil, errors.New("unknown key id")
	case *jwt.SigningMethodHMAC:
		if st.hs256 {
			return st.secret, nil
		}
	}
	return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
}
