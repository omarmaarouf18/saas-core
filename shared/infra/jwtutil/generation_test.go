package jwtutil

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
)

func generationRedis(t *testing.T) *miniredis.Miniredis {
	t.Helper()
	Init("super-secret-key-that-is-at-least-thirty-two-bytes-long")
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	SetRedisClient(rdb)
	ResetHealthTracker()
	t.Cleanup(func() {
		SetRedisClient(nil)
		_ = rdb.Close()
	})
	return mr
}

func tokenIssuedAt(t *testing.T, userID string, iat time.Time) string {
	t.Helper()
	id, err := GenerateUUID()
	if err != nil {
		t.Fatal(err)
	}
	s, err := SignClaims(Claims{UserID: userID, RegisteredClaims: jwt.RegisteredClaims{
		ID: id, IssuedAt: jwt.NewNumericDate(iat), ExpiresAt: jwt.NewNumericDate(iat.Add(24 * time.Hour)),
	}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestLostRevocationsStayRevoked: Redis loses its data while the service runs.
// A token that was revoked must not come back to life, neither to call the API
// nor, once expired, to be refreshed (Refresh accepts ErrExpiredToken).
func TestLostRevocationsStayRevoked(t *testing.T) {
	mr := generationRedis(t)
	if err := InitGeneration(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	active := tokenIssuedAt(t, "u1", time.Now().Add(-time.Hour))
	expired := tokenIssuedAt(t, "u1", time.Now().Add(-48*time.Hour))
	if _, err := ValidateToken(active); err != nil {
		t.Fatalf("before the revocation: %v", err)
	}
	if err := RevokeAllUserTokens("u1"); err != nil {
		t.Fatal(err)
	}

	mr.FlushAll()
	for name, tok := range map[string]string{"active": active, "expired": expired} {
		if _, err := ValidateToken(tok); !errors.Is(err, errStoreReset) {
			t.Errorf("%s revoked token after the loss: err = %v, want errStoreReset", name, err)
		}
	}
	// A new sign-in works.
	if _, err := ValidateToken(tokenIssuedAt(t, "u1", time.Now().Add(2*time.Second))); err != nil {
		t.Fatalf("token issued after the loss: %v", err)
	}
}

// TestFirstDeploymentSignsNobodyOut: no marker was ever there. Neither the auth
// service that creates it nor a service that starts before it refuses a token.
func TestFirstDeploymentSignsNobodyOut(t *testing.T) {
	mr := generationRedis(t)
	tok := tokenIssuedAt(t, "u1", time.Now().Add(-time.Hour))
	if _, err := ValidateToken(tok); err != nil {
		t.Fatalf("service that started before the marker: %v", err)
	}
	if mr.Exists(generationKey) {
		t.Fatal("a service that never saw the marker wrote it")
	}
	if err := InitGeneration(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if got, _ := mr.Get(generationKey); got != "1" {
		t.Fatalf("marker = %q, want 1", got)
	}
	if mr.TTL(generationKey) != 0 {
		t.Fatal("the marker must not expire")
	}
	if _, err := ValidateToken(tok); err != nil {
		t.Fatalf("after the first deployment: %v", err)
	}
}

// TestExistingMarkerCounts: the weft chat service shares the key. Its marker is
// kept, and it refuses the tokens issued at or before it.
func TestExistingMarkerCounts(t *testing.T) {
	mr := generationRedis(t)
	floor := time.Now().Add(-time.Hour).Unix()
	if err := mr.Set(generationKey, strconv.FormatInt(floor, 10)); err != nil {
		t.Fatal(err)
	}
	if err := InitGeneration(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if got, _ := mr.Get(generationKey); got != strconv.FormatInt(floor, 10) {
		t.Fatalf("marker changed to %q", got)
	}
	if _, err := ValidateToken(tokenIssuedAt(t, "u1", time.Unix(floor, 0))); !errors.Is(err, errStoreReset) {
		t.Errorf("token of the marker's second: %v, want errStoreReset", err)
	}
	if _, err := ValidateToken(tokenIssuedAt(t, "u1", time.Unix(floor+1, 0))); err != nil {
		t.Errorf("token issued after the marker: %v", err)
	}
}

func TestUnreadableMarkerIsALoss(t *testing.T) {
	mr := generationRedis(t)
	if err := mr.Set(generationKey, "garbage"); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateToken(tokenIssuedAt(t, "u1", time.Now().Add(-time.Hour))); !errors.Is(err, errStoreReset) {
		t.Fatalf("err = %v, want errStoreReset", err)
	}
	if got, _ := mr.Get(generationKey); got == "garbage" {
		t.Fatal("the marker was not repaired")
	}
}
