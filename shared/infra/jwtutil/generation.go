package jwtutil

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

// generationKey says since when Redis has a complete list of revoked tokens.
// Its value is a Unix second: a token issued at or before it is refused. The
// weft chat service reads and writes the same key with the same meaning. It
// has no TTL.
const generationKey = "jwt:store_generation"

// firstGeneration refuses nothing. It is written on the first deployment that
// knows the key, when no data was lost and nobody has to sign in again.
const firstGeneration = 1

// generationSeen is set once this process has read a marker from the current
// Redis client. From then on a missing marker means that Redis lost its data,
// and with it the list of revoked tokens.
var generationSeen atomic.Bool

var errStoreReset = errors.New("jwtutil: token has been revoked: the revocation list was lost after it was issued")

// InitGeneration makes sure that the marker exists. The auth service calls it
// at startup. knownBefore says that an earlier start already saw a marker (the
// auth service remembers it in MongoDB): then a missing one means that Redis
// lost its data, and every token issued until now is refused. Otherwise this is
// the first deployment with the marker, and every token stays valid.
func InitGeneration(ctx context.Context, knownBefore bool) error {
	if redisClient == nil {
		return errors.New("jwtutil: redis client not initialized")
	}
	raw, err := redisClient.Get(ctx, generationKey).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return fmt.Errorf("jwtutil: read the revocation store generation: %w", err)
	}
	if err == nil {
		_, err = currentGeneration(ctx, raw, true)
		return err
	}
	if knownBefore {
		_, err = newGeneration(ctx, false)
		return err
	}
	if err := redisClient.SetNX(ctx, generationKey, firstGeneration, 0).Err(); err != nil {
		return fmt.Errorf("jwtutil: write the revocation store generation: %w", err)
	}
	generationSeen.Store(true)
	log.Printf("[SECURITY] revocation store marker %s created for the first time, existing sessions stay valid", generationKey)
	return nil
}

// currentGeneration returns the second at or before which tokens are refused,
// given what Redis holds under generationKey. Zero refuses nothing: this process
// has never seen a marker, so it cannot tell a data loss from a deployment on
// which the auth service has not created it yet.
func currentGeneration(ctx context.Context, raw string, found bool) (int64, error) {
	if !found {
		if !generationSeen.Load() {
			return 0, nil
		}
		return newGeneration(ctx, false)
	}
	floor, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || floor < 0 {
		return newGeneration(ctx, true)
	}
	generationSeen.Store(true)
	return floor, nil
}

// newGeneration refuses every token issued until now, because revocations may
// have been lost. A token from the current second is refused too: it cannot be
// told apart from one issued before the loss, and its holder can sign in again.
func newGeneration(ctx context.Context, overwrite bool) (int64, error) {
	floor := time.Now().Unix()
	log.Printf("[SECURITY CRITICAL] revocation store marker %s is missing or unreadable: Redis lost its data. Every token issued until now is refused, users must sign in again", generationKey)
	if overwrite {
		if err := redisClient.Set(ctx, generationKey, floor, 0).Err(); err != nil {
			return 0, fmt.Errorf("jwtutil: write the revocation store generation: %w", err)
		}
		generationSeen.Store(true)
		return floor, nil
	}
	written, err := redisClient.SetNX(ctx, generationKey, floor, 0).Result()
	if err != nil {
		return 0, fmt.Errorf("jwtutil: write the revocation store generation: %w", err)
	}
	if !written { // another process was first: its marker counts
		if floor, err = redisClient.Get(ctx, generationKey).Int64(); err != nil {
			return 0, fmt.Errorf("jwtutil: read the revocation store generation: %w", err)
		}
	}
	generationSeen.Store(true)
	return floor, nil
}
