package handlers

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/project/shared/infra/ratelimit"
	"github.com/redis/go-redis/v9"
)

// The address ceiling bounds the failures of one client address over all
// accounts, whatever succeeds in between. It is far above the per-address
// lockout because many customers can share one address (mobile carriers).
const (
	ipCeilingThreshold  = 50
	ipCeilingWindow     = 15 * time.Minute
	ipCeilingLockoutTTL = 15 * time.Minute
)

type RateLimiter struct {
	ipLimiter               *ratelimit.AuthRateLimiter
	emailLimiter            *ratelimit.AuthRateLimiter
	codeLimiter             *ratelimit.AuthRateLimiter
	generalLimiter          *ratelimit.RateLimiter
	reviewerLimiter         *ratelimit.ReviewerRateLimiter
	client                  *redis.Client
	globalCeilingThreshold  int
	globalCeilingLockoutTTL time.Duration
}

func NewRateLimiter(client *redis.Client) *RateLimiter {
	var gen *ratelimit.RateLimiter
	if client != nil {
		gen = ratelimit.NewRateLimiter(client, 30, 1*time.Minute, "auth:employees")
	}
	return &RateLimiter{
		ipLimiter:               ratelimit.NewAuthRateLimiter(client, "auth:ip"),
		emailLimiter:            ratelimit.NewAuthRateLimiter(client, "auth:email"),
		codeLimiter:             ratelimit.NewAuthRateLimiter(client, "auth:code"),
		generalLimiter:          gen,
		reviewerLimiter:         ratelimit.NewReviewerRateLimiter(client, "auth:reviewer"),
		client:                  client,
		globalCeilingThreshold:  20,
		globalCeilingLockoutTTL: 5 * time.Minute,
	}
}

// CheckAndRecord checks and records a hit against the sliding window rate limiter for general endpoint keys.
// Returns true and remaining lockout duration if limited.
func (rl *RateLimiter) CheckAndRecord(key string) (bool, time.Duration) {
	if key == "" || rl == nil || rl.generalLimiter == nil {
		return false, 0
	}
	return rl.generalLimiter.CheckAndRecord(key)
}

func (rl *RateLimiter) getLimiter(key string) *ratelimit.AuthRateLimiter {
	if strings.Contains(key, "@") {
		return rl.emailLimiter
	}
	return rl.ipLimiter
}

// IsLocked checks if a key (email or IP) is currently locked out.
// Returns true and the remaining duration if locked. For a client address it
// also reads the ceiling that RecordFailure counts.
func (rl *RateLimiter) IsLocked(key string) (bool, time.Duration) {
	if key == "" {
		return false, 0
	}
	if locked, remaining := rl.getLimiter(key).IsLocked(key); locked {
		return true, remaining
	}
	if strings.Contains(key, "@") {
		return false, 0
	}
	return rl.isCeilingLocked(key)
}

// RecordFailure records a failure for a key and returns the lockout duration if locked.
func (rl *RateLimiter) RecordFailure(key string) time.Duration {
	if key == "" {
		return 0
	}
	backoff := rl.getLimiter(key).RecordFailure(key)
	if !strings.Contains(key, "@") {
		backoff = max(backoff, rl.recordCeilingFailure(key))
	}
	return backoff
}

// Reset resets the failure record for a key upon successful auth. It leaves
// the ceiling of an address and the wrong codes of an account alone: someone
// who guesses passwords can sign in to an account of their own in between, and
// someone who guesses codes may already know the password.
func (rl *RateLimiter) Reset(key string) {
	if key == "" {
		return
	}
	rl.getLimiter(key).Reset(key)
}

// IsCodeLocked checks whether one-time codes of an account may be tried.
func (rl *RateLimiter) IsCodeLocked(email string) (bool, time.Duration) {
	return rl.codeLimiter.IsLocked(email)
}

// RecordCodeFailure counts a wrong one-time code of an account.
func (rl *RateLimiter) RecordCodeFailure(email string) time.Duration {
	return rl.codeLimiter.RecordFailure(email)
}

// ResetCode forgets the wrong codes of an account. Only a correct code may
// call it: a correct password proves nothing about the code.
func (rl *RateLimiter) ResetCode(email string) {
	rl.codeLimiter.Reset(email)
}

func ceilingKeys(key string) (count, lockout string) {
	return "ratelimit:auth:ipceiling:count:" + key, "ratelimit:auth:ipceiling:lockout:" + key
}

func (rl *RateLimiter) isCeilingLocked(key string) (bool, time.Duration) {
	if rl.client == nil {
		log.Printf("[SECURITY CRITICAL] Redis address ceiling unavailable (FAIL CLOSED)")
		return true, 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, lockoutKey := ceilingKeys(key)
	ttl, err := rl.client.TTL(ctx, lockoutKey).Result()
	if err != nil {
		log.Printf("[SECURITY CRITICAL] Redis address ceiling check error (FAIL CLOSED): %v", err)
		return true, 5 * time.Minute
	}
	return ttl > 0, max(ttl, 0)
}

// The window is fixed: it starts at the first failure and is not extended, so
// occasional mistakes behind a shared address never add up over the day.
const ceilingRecordFailureScript = `
local count = redis.call('INCR', KEYS[1])
if count == 1 then
    redis.call('EXPIRE', KEYS[1], tonumber(ARGV[2]))
end
if count >= tonumber(ARGV[1]) then
    redis.call('DEL', KEYS[1])
    redis.call('SET', KEYS[2], '1', 'EX', tonumber(ARGV[3]))
    return tonumber(ARGV[3])
end
return 0
`

func (rl *RateLimiter) recordCeilingFailure(key string) time.Duration {
	if rl.client == nil {
		return 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	countKey, lockoutKey := ceilingKeys(key)
	sec, err := rl.client.Eval(ctx, ceilingRecordFailureScript, []string{countKey, lockoutKey},
		ipCeilingThreshold, int(ipCeilingWindow.Seconds()), int(ipCeilingLockoutTTL.Seconds())).Int64()
	if err != nil {
		log.Printf("[SECURITY CRITICAL] Redis address ceiling record error (FAIL CLOSED): %v", err)
		return 5 * time.Minute
	}
	return time.Duration(sec) * time.Second
}

// takeTryScript counts a try before it is checked, so tries sent at the same
// moment cannot exceed the limit. The window starts at the first one.
const takeTryScript = `
local count = redis.call('INCR', KEYS[1])
if count == 1 then
    redis.call('EXPIRE', KEYS[1], tonumber(ARGV[1]))
end
return {count, redis.call('TTL', KEYS[1])}
`

// refundTryScript leaves a counter alone that has expired meanwhile.
const refundTryScript = `
if redis.call('EXISTS', KEYS[1]) == 1 then
    redis.call('DECR', KEYS[1])
end
return 0
`

// A tryLimit allows max wrong tries per window for each key.
type tryLimit struct {
	name   string
	max    int
	window time.Duration
}

func (l tryLimit) key(key string) string { return "ratelimit:auth:" + l.name + ":" + key }

// TakeTry counts a try for key and returns how many are left after it, or -1
// and the time to wait when it is over the limit. Without Redis every try is
// over the limit.
func (rl *RateLimiter) TakeTry(l tryLimit, key string) (int, time.Duration) {
	if rl.client == nil {
		log.Printf("[SECURITY CRITICAL] Redis try limit unavailable (FAIL CLOSED)")
		return -1, l.window
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	res, err := rl.client.Eval(ctx, takeTryScript, []string{l.key(key)}, int(l.window.Seconds())).Int64Slice()
	if err != nil || len(res) != 2 {
		log.Printf("[SECURITY CRITICAL] Redis try limit error (FAIL CLOSED): %v", err)
		return -1, l.window
	}
	if left := l.max - int(res[0]); left >= 0 {
		return left, 0
	}
	return -1, time.Duration(max(res[1], 1)) * time.Second
}

// RefundTry takes back a try that turned out right. The wrong ones before it
// stay counted: someone with a code of their own could otherwise clear them.
func (rl *RateLimiter) RefundTry(l tryLimit, key string) {
	if rl.client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := rl.client.Eval(ctx, refundTryScript, []string{l.key(key)}).Err(); err != nil {
		log.Printf("[ERROR] Failed to refund a try: %v", err)
	}
}

// IsReviewerLocked checks if a reviewer key (IP or token hash) is locked out.
func (rl *RateLimiter) IsReviewerLocked(key string) (bool, time.Duration) {
	if key == "" || rl == nil || rl.reviewerLimiter == nil {
		return false, 0
	}
	return rl.reviewerLimiter.IsLocked(key)
}

// RecordReviewerFailure records a reviewer auth failure and returns the lockout duration if locked.
func (rl *RateLimiter) RecordReviewerFailure(key string) time.Duration {
	if key == "" || rl == nil || rl.reviewerLimiter == nil {
		return 0
	}
	return rl.reviewerLimiter.RecordFailure(key)
}

// ResetReviewer clears reviewer failure history and lockout for a key. Nothing
// in the service calls it: neither a session nor a sign-in clears the counter.
// Tests use it to separate their cases.
func (rl *RateLimiter) ResetReviewer(key string) {
	if key == "" || rl == nil || rl.reviewerLimiter == nil {
		return
	}
	rl.reviewerLimiter.Reset(key)
}

// ResetReviewerGlobal clears the global reviewer failure counter and lockout.
func (rl *RateLimiter) ResetReviewerGlobal() {
	if rl == nil || rl.client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = rl.client.Del(ctx, "ratelimit:auth:reviewer:count:global", "ratelimit:auth:reviewer:lockout:global").Err()
}

// SetReviewerGlobalCeiling overrides the global ceiling threshold and lockout TTL (for tests and tuning).
func (rl *RateLimiter) SetReviewerGlobalCeiling(threshold int, lockoutTTL time.Duration) {
	if rl != nil {
		rl.globalCeilingThreshold = threshold
		rl.globalCeilingLockoutTTL = lockoutTTL
	}
}

// IsReviewerGlobalLocked checks if the reviewer global ceiling lockout is currently engaged.
func (rl *RateLimiter) IsReviewerGlobalLocked() (bool, time.Duration) {
	if rl == nil || rl.client == nil {
		return false, 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	lockoutKey := "ratelimit:auth:reviewer:lockout:global"
	ttl, err := rl.client.TTL(ctx, lockoutKey).Result()
	if err != nil {
		log.Printf("[SECURITY CRITICAL] Redis ReviewerRateLimiter IsReviewerGlobalLocked check error (FAIL CLOSED): %v", err)
		lockoutTTL := rl.globalCeilingLockoutTTL
		if lockoutTTL <= 0 {
			lockoutTTL = 5 * time.Minute
		}
		return true, lockoutTTL
	}
	if ttl > 0 {
		return true, ttl
	}
	return false, 0
}

const reviewerGlobalRecordFailureScript = `
local countKey = KEYS[1]
local lockoutKey = KEYS[2]
local threshold = tonumber(ARGV[1])
local lockoutSec = tonumber(ARGV[2])

local count = redis.call('INCR', countKey)
redis.call('EXPIRE', countKey, lockoutSec)

if count >= threshold then
    redis.call('DEL', countKey)
    redis.call('SET', lockoutKey, '1', 'EX', lockoutSec)
    return lockoutSec
end
return 0
`

// RecordReviewerGlobalFailure records a failed reviewer attempt globally and returns lockout duration if ceiling reached.
func (rl *RateLimiter) RecordReviewerGlobalFailure() time.Duration {
	if rl == nil || rl.client == nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	countKey := "ratelimit:auth:reviewer:count:global"
	lockoutKey := "ratelimit:auth:reviewer:lockout:global"
	threshold := rl.globalCeilingThreshold
	if threshold <= 0 {
		threshold = 20
	}
	lockoutTTL := rl.globalCeilingLockoutTTL
	if lockoutTTL <= 0 {
		lockoutTTL = 5 * time.Minute
	}

	res, err := rl.client.Eval(ctx, reviewerGlobalRecordFailureScript, []string{countKey, lockoutKey}, threshold, int(lockoutTTL.Seconds())).Result()
	if err != nil {
		log.Printf("[SECURITY CRITICAL] Redis ReviewerRateLimiter RecordReviewerGlobalFailure error (FAIL CLOSED): %v", err)
		return lockoutTTL
	}
	backoffSec, ok := res.(int64)
	if !ok {
		return lockoutTTL
	}
	return time.Duration(backoffSec) * time.Second
}
