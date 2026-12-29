package jwtutil

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token has expired")
)

type Claims struct {
	UserID   string   `json:"user_id"`
	Role     string   `json:"role"`
	TenantID string   `json:"tenant_id"`
	Email    string   `json:"email"`
	AMR      []string `json:"amr,omitempty"`
	jwt.RegisteredClaims
}

var jwtSecret []byte
var redisClient *redis.Client

type redisHealthTracker struct {
	mu                  sync.Mutex
	lastSuccessTime     time.Time
	consecutiveFailures int
	maxBlipFailures     int
	maxBlipWindow       time.Duration
	retryTimeout        time.Duration
}

var healthTracker = &redisHealthTracker{
	maxBlipFailures: 3,
	maxBlipWindow:   5 * time.Second,
	retryTimeout:    500 * time.Millisecond,
}

func (t *redisHealthTracker) recordSuccess() {
	t.mu.Lock()
	t.lastSuccessTime = time.Now()
	t.consecutiveFailures = 0
	t.mu.Unlock()
}

func (t *redisHealthTracker) recordFailure() {
	t.mu.Lock()
	t.consecutiveFailures++
	t.mu.Unlock()
}

func (t *redisHealthTracker) canRetryBlip() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.consecutiveFailures < t.maxBlipFailures {
		if t.lastSuccessTime.IsZero() || time.Since(t.lastSuccessTime) <= t.maxBlipWindow {
			return true
		}
	}
	return false
}

// ResetHealthTracker resets health tracking metrics (used in tests).
func ResetHealthTracker() {
	healthTracker.mu.Lock()
	healthTracker.lastSuccessTime = time.Time{}
	healthTracker.consecutiveFailures = 0
	healthTracker.mu.Unlock()
}

// GetHealthTrackerStats returns the current health metrics (used in tests).
func GetHealthTrackerStats() (time.Time, int) {
	healthTracker.mu.Lock()
	defer healthTracker.mu.Unlock()
	return healthTracker.lastSuccessTime, healthTracker.consecutiveFailures
}

func Init(secret string) {
	if secret == "" {
		panic("JWT_SECRET is required and must not be empty")
	}
	keysMu.Lock()
	jwtSecret = []byte(secret)
	keys = &keyState{secret: jwtSecret, hs256: true, public: map[string]ed25519.PublicKey{}}
	keysMu.Unlock()
}

func SetRedisClient(client *redis.Client) {
	redisClient = client
	generationSeen.Store(false)
}

func getSecret() []byte {
	if len(jwtSecret) == 0 {
		secret := os.Getenv("JWT_SECRET")
		if secret == "" {
			panic("JWT_SECRET environment variable is required and must not be empty")
		}
		return []byte(secret)
	}
	return jwtSecret
}

// GenerateUUID generates an RFC 4122 compliant UUID v4.
func GenerateUUID() (string, error) {
	uuid := make([]byte, 16)
	_, err := rand.Read(uuid)
	if err != nil {
		return "", err
	}
	// Set version to 4
	uuid[6] = (uuid[6] & 0x0f) | 0x40
	// Set variant to RFC 4122
	uuid[8] = (uuid[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:]), nil
}

func GenerateToken(userID string, role string, tenantID string, email string, amr ...[]string) (string, error) {
	uuidStr, err := GenerateUUID()
	if err != nil {
		return "", fmt.Errorf("jwtutil: failed to generate token uuid: %w", err)
	}

	var amrVal []string
	if len(amr) > 0 {
		amrVal = amr[0]
	}

	claims := Claims{
		UserID:   userID,
		Role:     role,
		TenantID: tenantID,
		Email:    email,
		AMR:      amrVal,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
			ID:        uuidStr,
		},
	}
	return SignClaims(claims)
}

// SignClaims signs claims as they are, with the key GenerateToken uses
// (Ed25519 with a kid header, or HS256 in legacy mode). Tests use it to build
// tokens GenerateToken never makes, such as already-expired ones.
func SignClaims(claims Claims) (string, error) {
	method, key, kid, err := currentKeys().signer()
	if err != nil {
		return "", err
	}
	token := jwt.NewWithClaims(method, claims)
	if kid != "" {
		token.Header["kid"] = kid
	}
	return token.SignedString(key)
}

// GenerateTokenWithAMR generates a token with the specified authentication method references.
func GenerateTokenWithAMR(userID string, role string, tenantID string, email string, amr []string) (string, error) {
	return GenerateToken(userID, role, tenantID, email, amr)
}

func ValidateToken(tokenStr string) (*Claims, error) {
	st := currentKeys()
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, st.verifyKey, jwt.WithValidMethods(st.methods()))

	var isExpired bool
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			isExpired = true
		} else {
			return nil, err
		}
	}

	claims, ok := token.Claims.(*Claims)
	if !ok {
		return nil, ErrInvalidToken
	}

	// Redis-backed denylist check.
	// We explicitly fail-closed if Redis is unreachable to maintain security integrity.
	if redisClient != nil && claims.RegisteredClaims.ID != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		isDenylisted, err := redisClient.Exists(ctx, "jwt:denylist:"+claims.RegisteredClaims.ID).Result()
		cancel()

		if err != nil {
			healthTracker.recordFailure()
			if healthTracker.canRetryBlip() {
				retryCtx, retryCancel := context.WithTimeout(context.Background(), healthTracker.retryTimeout)
				retryDenylisted, retryErr := redisClient.Exists(retryCtx, "jwt:denylist:"+claims.RegisteredClaims.ID).Result()
				retryCancel()

				if retryErr == nil {
					healthTracker.recordSuccess()
					log.Printf("[REDIS] Transient connectivity blip absorbed, denylist check succeeded on retry for jti: %s", claims.RegisteredClaims.ID)
					isDenylisted = retryDenylisted
					err = nil
				} else {
					healthTracker.recordFailure()
					log.Printf("[SECURITY CRITICAL] Redis error checking JWT denylist (FAIL CLOSED after retry): %v. Rejecting token jti: %s", retryErr, claims.RegisteredClaims.ID)
					return nil, fmt.Errorf("jwtutil: security check failed (denylist unreachable): %w", retryErr)
				}
			} else {
				log.Printf("[SECURITY CRITICAL] Redis error checking JWT denylist (FAIL CLOSED): %v. Rejecting token jti: %s", err, claims.RegisteredClaims.ID)
				return nil, fmt.Errorf("jwtutil: security check failed (denylist unreachable): %w", err)
			}
		} else {
			healthTracker.recordSuccess()
		}

		if isDenylisted > 0 {
			return nil, errors.New("jwtutil: token has been revoked")
		}
	}

	// Redis-backed per-user token invalidation check (tokens issued at or
	// before the stored timestamp), and in the same request the marker that
	// tells whether Redis still has the list of revoked tokens at all
	// (generation.go). We explicitly fail-closed if Redis is unreachable to
	// maintain security integrity.
	if redisClient != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		marks, err := readMarks(ctx, claims.UserID)
		cancel()

		if err != nil {
			healthTracker.recordFailure()
			if healthTracker.canRetryBlip() {
				retryCtx, retryCancel := context.WithTimeout(context.Background(), healthTracker.retryTimeout)
				retryMarks, retryErr := readMarks(retryCtx, claims.UserID)
				retryCancel()

				if retryErr == nil {
					healthTracker.recordSuccess()
					log.Printf("[REDIS] Transient connectivity blip absorbed, user invalidation check succeeded on retry for user_id: %s", claims.UserID)
					marks = retryMarks
				} else {
					healthTracker.recordFailure()
					log.Printf("[SECURITY CRITICAL] Redis error checking user token invalidation (FAIL CLOSED after retry): %v. Rejecting user_id: %s", retryErr, claims.UserID)
					return nil, fmt.Errorf("jwtutil: security check failed (user invalidation lookup unreachable): %w", retryErr)
				}
			} else {
				log.Printf("[SECURITY CRITICAL] Redis error checking user token invalidation (FAIL CLOSED): %v. Rejecting user_id: %s", err, claims.UserID)
				return nil, fmt.Errorf("jwtutil: security check failed (user invalidation lookup unreachable): %w", err)
			}
		} else {
			healthTracker.recordSuccess()
		}

		genCtx, genCancel := context.WithTimeout(context.Background(), 2*time.Second)
		floor, err := currentGeneration(genCtx, marks.generation, marks.hasGeneration)
		genCancel()
		if err != nil {
			log.Printf("[SECURITY CRITICAL] Redis error starting a new revocation generation (FAIL CLOSED): %v. Rejecting user_id: %s", err, claims.UserID)
			return nil, fmt.Errorf("jwtutil: security check failed (revocation generation): %w", err)
		}
		if floor > 0 && (claims.IssuedAt == nil || claims.IssuedAt.Time.Unix() <= floor) {
			return nil, errStoreReset
		}

		if marks.invalidatedBefore != "" {
			ts, parseErr := strconv.ParseInt(marks.invalidatedBefore, 10, 64)
			if parseErr != nil {
				log.Printf("[SECURITY CRITICAL] Redis error parsing user token invalidation timestamp (FAIL CLOSED): %v. Rejecting user_id: %s", parseErr, claims.UserID)
				return nil, fmt.Errorf("jwtutil: security check failed (invalid timestamp format): %w", parseErr)
			}
			// SEC-07: reject tokens whose iat is in the SAME second as the
			// revocation timestamp, not just strictly older ones. JWT iat has
			// second resolution, so with `<` a token minted in the same
			// second as RevokeAllUserTokens survived, defeating the revoke.
			// Fail-closed trade-off of `<=`: a token minted later in the same
			// second (e.g. a fresh login within that second) is also
			// rejected; the holder can simply authenticate again, while the
			// surviving-token hole is closed. This was preferred over moving
			// the stored value to milliseconds because iat's second
			// resolution gives `<=` the identical decision boundary, and
			// switching units would reinterpret any live seconds-based
			// invalidation key as a 1970-era timestamp, silently un-revoking
			// users across a deploy.
			if claims.IssuedAt == nil || claims.IssuedAt.Time.Unix() <= ts {
				return nil, errors.New("jwtutil: token has been revoked")
			}
		}
	}

	if isExpired {
		return claims, ErrExpiredToken
	}

	if !token.Valid {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

// revocationMarks is what Redis says about the tokens of one user.
type revocationMarks struct {
	generation        string
	hasGeneration     bool
	invalidatedBefore string // empty: never revoked
}

func readMarks(ctx context.Context, userID string) (revocationMarks, error) {
	keys := []string{generationKey}
	if userID != "" {
		keys = append(keys, "jwt:invalidated_before:"+userID)
	}
	vals, err := redisClient.MGet(ctx, keys...).Result()
	if err != nil {
		return revocationMarks{}, err
	}
	var m revocationMarks
	m.generation, m.hasGeneration = vals[0].(string)
	if len(vals) > 1 {
		m.invalidatedBefore, _ = vals[1].(string)
	}
	return m, nil
}

// RevokeAllUserTokens invalidates all tokens issued for a specific user at or
// prior to the current timestamp (whole-second precision; see the iat
// comparison in ValidateToken for the fail-closed same-second semantics).
// It sets a Redis key jwt:invalidated_before:<user_id> to the current Unix timestamp.
func RevokeAllUserTokens(userID string) error {
	if userID == "" {
		return errors.New("jwtutil: missing user_id")
	}
	if redisClient == nil {
		return errors.New("jwtutil: redis client not initialized")
	}

	now := time.Now()
	timestamp := now.Unix()

	// TTL: 24h token expiry + 7-day refresh window (matches RevokeToken TTL pattern)
	ttl := 24*time.Hour + 7*24*time.Hour

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	key := "jwt:invalidated_before:" + userID
	err := redisClient.Set(ctx, key, strconv.FormatInt(timestamp, 10), ttl).Err()
	if err != nil {
		log.Printf("[SECURITY CRITICAL] Redis error storing user token invalidation timestamp (FAIL CLOSED): %v. User ID: %s", err, userID)
		return fmt.Errorf("jwtutil: revoke all user tokens failed: %w", err)
	}

	// Publish account revocation / suspension event to account:events channel (F-03)
	if pubErr := publishDisconnect(ctx, userID); pubErr != nil {
		log.Printf("[SECURITY WARNING] Redis pubsub error publishing revocation event for %s: %v", userID, pubErr)
	}

	return nil
}

// DisconnectUser closes the open chat sockets of an ID without revoking any
// token. It is for console reviewers, whose tokens are not JWTs:
// RevokeAllUserTokens would also cut every socket they open in the next days.
func DisconnectUser(userID string) error {
	if userID == "" {
		return errors.New("jwtutil: missing user_id")
	}
	if redisClient == nil {
		return errors.New("jwtutil: redis client not initialized")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return publishDisconnect(ctx, userID)
}

// publishDisconnect tells every chat instance to close the ID's sockets.
func publishDisconnect(ctx context.Context, userID string) error {
	return redisClient.Publish(ctx, "account:events", fmt.Sprintf(`{"action":"ACCOUNT_SUSPENDED","user_id":%q}`, userID)).Err()
}

// IsUserRevoked checks if a user's tokens have been invalidated in Redis (F-03).
func IsUserRevoked(userID string) bool {
	if redisClient == nil || userID == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()
	val, err := redisClient.Get(ctx, "jwt:invalidated_before:"+userID).Result()
	return err == nil && val != ""
}

// RevokeToken denylists a token's jti in Redis.
// Expired tokens are held in the denylist until the end of their 7-day refresh window.
func RevokeToken(tokenStr string) error {
	claims, err := ValidateToken(tokenStr)
	// We allow revoking expired tokens so they cannot be refreshed
	if err != nil && !errors.Is(err, ErrExpiredToken) {
		return err
	}
	if claims == nil || claims.RegisteredClaims.ID == "" {
		return errors.New("jwtutil: invalid token or missing jti")
	}
	if redisClient == nil {
		return errors.New("jwtutil: redis client not initialized")
	}

	var ttl time.Duration
	if claims.ExpiresAt != nil {
		// Hold until token expiry + 7 days refresh window to prevent refresh reuse
		ttl = time.Until(claims.ExpiresAt.Time.Add(7 * 24 * time.Hour))
	}

	if ttl <= 0 {
		return nil // Already past the refresh window
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err = redisClient.Set(ctx, "jwt:denylist:"+claims.RegisteredClaims.ID, "1", ttl).Err()
	if err != nil {
		log.Printf("[SECURITY CRITICAL] Redis error storing revoked JWT (FAIL CLOSED): %v. Token jti: %s", err, claims.RegisteredClaims.ID)
		return fmt.Errorf("jwtutil: revoke failed: %w", err)
	}
	return nil
}

// GenerateSecureToken generates a cryptographically secure 32-byte hex token.
func GenerateSecureToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
