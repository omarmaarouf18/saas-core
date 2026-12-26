// Package handlers implements HTTP handlers for the user-service.
package handlers

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/jwtutil"
	"github.com/project/shared/infra/ratelimit"
	"github.com/project/shared/infra/resilience"
	"github.com/project/shared/infra/storage"
	"github.com/project/shared/infra/tlsutil"
	"github.com/project/user-service/internal/config"
	"github.com/project/user-service/internal/models"
	"github.com/project/user-service/internal/store"
	"github.com/redis/go-redis/v9"
	"os"
)

var ErrServiceUnavailable = errors.New("service_unavailable")

// ErrUpgradeRequired is returned when a tenant's subscription tier is insufficient for a gated feature.
var ErrUpgradeRequired = errors.New("upgrade_required")

// MinLocationUpdateInterval defines the minimum wait time between consecutive location updates per job.
const MinLocationUpdateInterval = 3 * time.Second

// MaxReasonableSpeedKmh defines the maximum plausible speed for location updates in km/h.
const MaxReasonableSpeedKmh = 150.0

const checkLocationThrottleScript = `
local inflightKey = KEYS[1]
local lastupdateKey = KEYS[2]

local minIntervalMs = tonumber(ARGV[1])
local inflightTTLSec = tonumber(ARGV[2])
local nowMs = tonumber(ARGV[3])

-- 1. Check in-flight lock
if redis.call('EXISTS', inflightKey) == 1 then
    return {1, 0}
end

-- 2. Check last update timestamp
local lastUpdateMsStr = redis.call('GET', lastupdateKey)
local lastUpdateMs = 0
if lastUpdateMsStr then
    lastUpdateMs = tonumber(lastUpdateMsStr) or 0
    if lastUpdateMs > 0 and (nowMs - lastUpdateMs) < minIntervalMs then
        return {2, lastUpdateMs}
    end
end

-- 3. Set in-flight key atomically
redis.call('SET', inflightKey, '1', 'EX', inflightTTLSec)

return {0, lastUpdateMs}
`

// UserService holds dependencies for the user-service handlers.
type UserService struct {
	store                      *store.MongoDB
	authServiceURL             string
	chatServiceURL             string
	notificationServiceURL     string
	limiter                    *handlerutil.RateLimiter
	trackLimiter               *handlerutil.RateLimiter
	proposePriceLimiter        *handlerutil.RateLimiter
	respondPriceLimiter        *handlerutil.RateLimiter
	cancelJobLimiter           *handlerutil.RateLimiter
	requestCancellationLimiter *handlerutil.RateLimiter
	respondCancellationLimiter *handlerutil.RateLimiter
	rateJobLimiter             *handlerutil.RateLimiter
	depositLimiter             *handlerutil.RateLimiter
	ticketLimiter              *handlerutil.RateLimiter
	ownerJobsLimiter           *handlerutil.RateLimiter
	customerJobsLimiter        *handlerutil.RateLimiter
	ledgerLimiter              *handlerutil.RateLimiter
	ledgerIPLimiter            *handlerutil.RateLimiter
	ratingsLimiter             *handlerutil.RateLimiter
	reconciliationLimiter      *handlerutil.RateLimiter
	completeJobLimiter         *handlerutil.RateLimiter
	resolveReconLimiter        *handlerutil.RateLimiter
	payoutLimiter              *handlerutil.RateLimiter
	subscriptionLimiter        *handlerutil.RateLimiter
	acceptOfferLimiter         *handlerutil.RateLimiter
	declineOfferLimiter        *handlerutil.RateLimiter
	availableEmployeesLimiter  *handlerutil.RateLimiter
	stopCascadeSweeper         chan struct{}
	internalServiceToken       string
	locationThrottleMu         sync.Mutex
	locationLastUpdate         map[string]time.Time
	locationInFlight           map[string]bool
	authClient                 *resilience.ResilienceClient
	chatClient                 *resilience.ResilienceClient
	notificationClient         *resilience.ResilienceClient
	httpClient                 *http.Client
	appEnv                     string
	allowTestPaymentBypass     bool
	digitalPaymentsEnabled     bool
	rdb                        *redis.Client
	storage                    storage.Storage
	geo                        *geoState
	// Test hook to block UpdateJobLocation database write for deterministic testing
	updateJobLocationBeforeWriteHook func(ctx context.Context)
	// Test hook to force RollbackEscrow to fail for deterministic testing
	rollbackEscrowHook func(ctx context.Context, tenantID string, amount float64) error
	// Test hook to simulate concurrent job status change before UpdateJobAgreedPrice
	updateJobAgreedPriceBeforeWriteHook func(ctx context.Context)
	// Test hook to simulate generic requireTier error for deterministic testing
	requireTierHook func(ctx context.Context, tenantID string, min models.PlanTier) error
	// Test hook to pause before AcceptJobOffer commit for race condition testing
	acceptJobOfferBeforeCommitHook func(ctx context.Context, jobID string)
}

func (u *UserService) clearLocationThrottleState(jobID string) {
	u.locationThrottleMu.Lock()
	delete(u.locationLastUpdate, jobID)
	delete(u.locationInFlight, jobID)
	u.locationThrottleMu.Unlock()

	if u.rdb != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = u.rdb.Del(ctx, fmt.Sprintf("loc:inflight:%s", jobID), fmt.Sprintf("loc:lastupdate:%s", jobID)).Err()
	}
}

func (u *UserService) tryReserveLocationThrottleInMemory(jobID string, now time.Time) (code int, errMessage string) {
	u.locationThrottleMu.Lock()
	defer u.locationThrottleMu.Unlock()

	if u.locationInFlight[jobID] {
		return 1, "Location update is already in progress for this job."
	}

	if lastUpdate, ex := u.locationLastUpdate[jobID]; ex {
		elapsed := now.Sub(lastUpdate)
		if elapsed < MinLocationUpdateInterval {
			return 2, fmt.Sprintf("Too many location updates. Minimum interval is %.0f seconds.", MinLocationUpdateInterval.Seconds())
		}
	}

	u.locationInFlight[jobID] = true
	return 0, ""
}

func (u *UserService) setTestLocationLastUpdate(jobID string, t time.Time) {
	u.locationThrottleMu.Lock()
	u.locationLastUpdate[jobID] = t
	u.locationThrottleMu.Unlock()

	if u.rdb != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		nowMs := t.UnixNano() / int64(time.Millisecond)
		_ = u.rdb.Set(ctx, fmt.Sprintf("loc:lastupdate:%s", jobID), fmt.Sprintf("%d", nowMs), 300*time.Second).Err()
	}
}

// NewUserService creates a new UserService handler group.
func NewUserService(s *store.MongoDB, cfg *config.Config, rdb *redis.Client, stor ...storage.Storage) *UserService {
	handlerutil.InitCloudWatch(cfg.CloudWatchLogGroup)

	chatServiceURL := cfg.ChatServiceURL
	if chatServiceURL == "" {
		chatServiceURL = "http://localhost:3001"
	}

	notificationServiceURL := cfg.NotificationServiceURL
	if notificationServiceURL == "" {
		notificationServiceURL = "http://localhost:3004"
	}

	var client *http.Client
	if cfg.TLSCertPath != "" && cfg.TLSKeyPath != "" && cfg.TLSCAPath != "" {
		var err error
		client, err = tlsutil.NewClient(cfg.TLSCertPath, cfg.TLSKeyPath, cfg.TLSCAPath)
		if err != nil {
			log.Fatalf("[USER] Failed to initialize TLS http client: %v", err)
		}
	} else {
		client = http.DefaultClient
	}

	// Limiter construction is nil-safe: with a nil Redis client (some test
	// harnesses), limiter FIELDS stay nil so per-endpoint guards skip limiting
	// instead of wrapping a nil-Redis limiter that would panic on first use.
	newHandlerLimiter := func(limit int, name string) *handlerutil.RateLimiter {
		if rdb == nil {
			return nil
		}
		return handlerutil.NewRateLimiter(ratelimit.NewRateLimiter(rdb, limit, 1*time.Minute, name))
	}

	authClient := resilience.NewClient(client, "auth-service", 2, 5*time.Second)
	chatClient := resilience.NewClient(client, "chat-service", 2, 5*time.Second)
	notificationClient := resilience.NewClient(client, "notification-service", 2, 5*time.Second)

	u := &UserService{
		store:                  s,
		authServiceURL:         cfg.AuthServiceURL,
		chatServiceURL:         chatServiceURL,
		notificationServiceURL: notificationServiceURL,
		// Per-action isolated rate limiters (ADR-0016):
		// - user:track (20/min): Customers and employees tracking or booking jobs; high interactive frequency.
		// - user:propose_price (20/min): Active price negotiation interactions during quote negotiation.
		// - user:respond_price (20/min): Acceptance/counter-proposals during price negotiations.
		// - user:cancel_job (10/min): Sensitive state transition; 10/min prevents abuse while accommodating real retries.
		// - user:rate_job (10/min): Job completion rating submissions; 10/min prevents rating spam.
		// - user:deposit (10/min): Financial deposit attempts; 10/min provides strict financial abuse protection.
		// - user:ticket (10/min): Support/complaint ticket creation budget reservation.
		limiter:                    newHandlerLimiter(20, "user:track"),
		trackLimiter:               newHandlerLimiter(20, "user:track"),
		proposePriceLimiter:        newHandlerLimiter(20, "user:propose_price"),
		respondPriceLimiter:        newHandlerLimiter(20, "user:respond_price"),
		cancelJobLimiter:           newHandlerLimiter(10, "user:cancel_job"),
		requestCancellationLimiter: newHandlerLimiter(10, "user:request_cancellation"),
		respondCancellationLimiter: newHandlerLimiter(10, "user:respond_cancellation"),
		rateJobLimiter:             newHandlerLimiter(10, "user:rate_job"),
		depositLimiter:             newHandlerLimiter(10, "user:deposit"),
		ticketLimiter:              newHandlerLimiter(10, "user:ticket"),
		ownerJobsLimiter:           newHandlerLimiter(60, "user:owner_jobs"),
		customerJobsLimiter:        newHandlerLimiter(60, "user:customer_jobs"),
		ledgerLimiter:              newHandlerLimiter(60, "user:ledger"),
		ledgerIPLimiter:            newHandlerLimiter(60, "user:ledger_ip"),
		ratingsLimiter:             newHandlerLimiter(30, "user:ratings"),
		reconciliationLimiter:      newHandlerLimiter(30, "user:reconciliation"),
		completeJobLimiter:         newHandlerLimiter(30, "user:complete_job"),
		resolveReconLimiter:        newHandlerLimiter(30, "user:reconciliation_resolve"),
		payoutLimiter:              newHandlerLimiter(30, "user:payout"),
		subscriptionLimiter:        newHandlerLimiter(30, "user:subscription"),
		acceptOfferLimiter:         newHandlerLimiter(30, "user:accept_offer"),
		declineOfferLimiter:        newHandlerLimiter(30, "user:decline_offer"),
		availableEmployeesLimiter:  newHandlerLimiter(60, "user:available_employees"),
		stopCascadeSweeper:         make(chan struct{}),
		internalServiceToken:       cfg.InternalServiceToken,
		locationLastUpdate:         make(map[string]time.Time),
		locationInFlight:           make(map[string]bool),
		rdb:                        rdb,
		authClient:                 authClient,
		chatClient:                 chatClient,
		notificationClient:         notificationClient,
		httpClient:                 client,
		appEnv:                     cfg.AppEnv,
		allowTestPaymentBypass:     cfg.AllowTestPaymentBypass,
		digitalPaymentsEnabled:     cfg.DigitalPaymentsEnabled,
		geo:                        newGeoState(cfg, rdb),
	}

	encKeyErr := config.ValidateDocumentEncryptionKey(cfg.DocumentEncryptionKey)
	switch {
	case len(stor) > 0 && stor[0] != nil:
		u.storage = stor[0]
	case encKeyErr != nil:
		// Fail closed: never store a service photo unencrypted or under a
		// throwaway key that is gone after a restart. u.storage stays nil,
		// so photo upload/read answer 503 photo_storage_unavailable.
		log.Printf("[USER] Service photo storage disabled: %v", encKeyErr)
	default:
		storageBaseDir := ""
		if cfg != nil {
			storageBaseDir = cfg.StorageBaseDir
		}
		if storageBaseDir == "" {
			tmp, err := os.MkdirTemp("", "user_photos_*")
			if err == nil {
				storageBaseDir = tmp
			} else {
				storageBaseDir = "./data/service_photos"
			}
		}
		baseURL := "/api/v1"
		if cfg != nil && cfg.StorageBaseURL != "" {
			baseURL = cfg.StorageBaseURL
		}
		secret := "default-test-secret"
		if cfg != nil && cfg.JWTSecret != "" {
			secret = cfg.JWTSecret
		}
		encKey := ""
		if cfg != nil {
			encKey = cfg.DocumentEncryptionKey
		}
		appEnv := "test"
		if cfg != nil && cfg.AppEnv != "" {
			appEnv = cfg.AppEnv
		}
		userStorage, err := storage.NewLocalStorageWithPath(storageBaseDir, baseURL, "/users/services/photo", secret, encKey, appEnv)
		if err != nil {
			log.Printf("[USER] Primary storage initialization failed (%s): %v; attempting temp dir fallback", storageBaseDir, err)
			tmp, tmpErr := os.MkdirTemp("", "user_photos_*")
			if tmpErr == nil {
				userStorage, err = storage.NewLocalStorageWithPath(tmp, baseURL, "/users/services/photo", secret, encKey, appEnv)
			}
		}
		if err == nil {
			u.storage = userStorage
		} else {
			log.Printf("[USER] Failed to initialize storage: %v", err)
		}
	}

	go u.startCascadeSweeper()
	return u
}

// SetStorage overrides the storage instance for testing.
func (u *UserService) SetStorage(stor storage.Storage) {
	u.storage = stor
}

// Close stops background workers such as the cascade sweeper.
func (u *UserService) Close() {
	if u.stopCascadeSweeper != nil {
		select {
		case <-u.stopCascadeSweeper:
		default:
			close(u.stopCascadeSweeper)
		}
	}
}

// RegisterRoutes mounts all user-service endpoints on the given ServeMux.
func (u *UserService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/users/services/photo/upload", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			u.UploadServicePhoto(w, r)
		} else {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	})
	mux.HandleFunc("/users/services/photo", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			u.GetServicePhoto(w, r)
		case http.MethodPost:
			u.UploadServicePhoto(w, r)
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	})
	mux.HandleFunc("/users/services/", func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/users/services/")
		parts := strings.Split(path, "/")
		if len(parts) >= 2 && (parts[1] == "photo" || parts[1] == "photo/upload") {
			switch r.Method {
			case http.MethodGet:
				u.GetServicePhoto(w, r)
			case http.MethodPost:
				u.UploadServicePhoto(w, r)
			default:
				writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			}
			return
		}
		if len(parts) == 1 && parts[0] != "" && parts[0] != "photo" && parts[0] != "update" {
			if r.Method == http.MethodGet {
				svc := u.store.GetServiceByID(r.Context(), parts[0])
				if svc == nil || svc.OwnerClosed {
					writeJSON(w, http.StatusNotFound, map[string]string{"error": "service not found"})
					return
				}
				if isLocalPath(svc.PhotoURL) {
					svc.PhotoURL = ""
				}
				writeJSON(w, http.StatusOK, map[string]any{
					"count":    1,
					"service":  svc,
					"services": []*models.Service{svc},
				})
				return
			}
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/users/services", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			u.ListServices(w, r)
		case http.MethodPost:
			u.CreateService(w, r)
		case http.MethodPut, http.MethodPatch:
			u.UpdateService(w, r)
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	})
	mux.HandleFunc("/users/services/update", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch:
			u.UpdateService(w, r)
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	})
	mux.HandleFunc("/users/jobs/track", u.TrackJob)
	mux.HandleFunc("/users/jobs/quote", u.QuoteJob)
	mux.HandleFunc("/users/jobs/get", u.GetJob)
	mux.HandleFunc("/users/jobs/owner", u.GetOwnerJobs)
	mux.HandleFunc("/users/jobs/mine", u.GetCustomerJobs)
	mux.HandleFunc("/users/jobs/complete", u.CompleteJob)
	mux.HandleFunc("/users/jobs/pickup", u.PickupJob)
	mux.HandleFunc("/users/jobs/cancel", u.CancelJob)
	mux.HandleFunc("/users/jobs/request-cancellation", u.RequestCancellation)
	mux.HandleFunc("/users/jobs/respond-cancellation", u.RespondCancellation)
	mux.HandleFunc("/users/jobs/propose-price", u.ProposePrice)
	mux.HandleFunc("/users/jobs/respond-price", u.RespondPrice)
	mux.HandleFunc("/users/employee/jobs/{id}/accept", u.AcceptJobOffer)
	mux.HandleFunc("/users/employee/jobs/{id}/decline", u.DeclineJobOffer)
	mux.HandleFunc("/users/employee/jobs/accept", u.AcceptJobOffer)
	mux.HandleFunc("/users/employee/jobs/decline", u.DeclineJobOffer)
	mux.HandleFunc("/users/wallet", u.GetWallet)
	mux.HandleFunc("/users/wallet/deposit", u.WalletDeposit)
	mux.HandleFunc("/users/wallet/payout/request", u.RequestPayout)
	mux.HandleFunc("/users/wallet/payout/requests", u.GetPayoutRequests)
	mux.HandleFunc("/users/ledger", u.GetLedger)
	mux.HandleFunc("/users/platform/config", u.GetPlatformConfig)
	mux.HandleFunc("/users/subscription", u.Subscription)
	mux.HandleFunc("/users/subscription/internal", u.InternalSubscriptionCheck)
	mux.HandleFunc("/users/internal/account/close", u.CloseAccount)
	mux.HandleFunc("/users/internal/account/erase", u.EraseAccount)
	mux.HandleFunc("/users/jobs/rate", u.RateJob)
	mux.HandleFunc("/users/ratings", u.GetRatings)
	mux.HandleFunc("/users/jobs/location/update", u.UpdateJobLocation)
	mux.HandleFunc("/users/employee/location", u.UpdateEmployeeLocation)
	mux.HandleFunc("/users/employees/available", u.GetAvailableEmployees)
	mux.HandleFunc("/users/jobs/reconciliation-queue", u.GetReconciliationQueue)
	mux.HandleFunc("/users/jobs/reconciliation-resolve", u.ResolveReconciliation)
	mux.HandleFunc("/users/admin/reconciliation/queue", u.AdminGetReconciliationQueue)
	mux.HandleFunc("/admin/reconciliation/queue", u.AdminGetReconciliationQueue)
	mux.HandleFunc("/users/admin/reconciliation/resolve", u.AdminResolveReconciliation)
	mux.HandleFunc("/admin/reconciliation/resolve", u.AdminResolveReconciliation)
	mux.HandleFunc("/users/admin/subscriptions", u.AdminListSubscriptions)
	mux.HandleFunc("/admin/subscriptions", u.AdminListSubscriptions)
	mux.HandleFunc("/users/admin/subscriptions/queue", u.AdminSubscriptionQueue)
	mux.HandleFunc("/admin/subscriptions/queue", u.AdminSubscriptionQueue)
	mux.HandleFunc("/users/admin/subscriptions/activate", u.AdminActivateSubscription)
	mux.HandleFunc("/admin/subscriptions/activate", u.AdminActivateSubscription)
	mux.HandleFunc("/users/admin/subscriptions/revoke", u.AdminRevokeSubscription)
	mux.HandleFunc("/admin/subscriptions/revoke", u.AdminRevokeSubscription)
	mux.HandleFunc("/users/admin/payouts", u.AdminListPayouts)
	mux.HandleFunc("/admin/payouts", u.AdminListPayouts)
	mux.HandleFunc("/users/admin/payouts/reject", u.AdminRejectPayoutRequest)
	mux.HandleFunc("/admin/payouts/reject", u.AdminRejectPayoutRequest)
	mux.HandleFunc("/users/admin/payouts/reveal-account", u.AdminRevealPayoutAccount)
	mux.HandleFunc("/admin/payouts/reveal-account", u.AdminRevealPayoutAccount)
	mux.HandleFunc("/users/admin/overview", u.AdminOverview)
	mux.HandleFunc("/admin/overview", u.AdminOverview)
	mux.HandleFunc("/users/internal/admin-audit", u.InternalListAdminAudit)
	mux.HandleFunc("/users/admin/jobs", u.AdminListJobs)
	mux.HandleFunc("/admin/jobs", u.AdminListJobs)
	mux.HandleFunc("/users/admin/jobs/{id}", u.AdminJobDetail)
	mux.HandleFunc("/admin/jobs/{id}", u.AdminJobDetail)
	mux.HandleFunc("/users/admin/jobs/{id}/reveal-phones", u.AdminRevealJobPhones)
	mux.HandleFunc("/admin/jobs/{id}/reveal-phones", u.AdminRevealJobPhones)
	mux.HandleFunc("/users/admin/jobs/cancel", u.AdminCancelJob)
	mux.HandleFunc("/admin/jobs/cancel", u.AdminCancelJob)
	mux.HandleFunc("/users/admin/jobs/{id}/cancel", u.AdminCancelJob)
	mux.HandleFunc("/admin/jobs/{id}/cancel", u.AdminCancelJob)
	mux.HandleFunc("/users/admin/jobs/complete-stuck-cod", u.AdminCompleteStuckCODJob)
	mux.HandleFunc("/admin/jobs/complete-stuck-cod", u.AdminCompleteStuckCODJob)
	mux.HandleFunc("/users/admin/jobs/{id}/complete-stuck-cod", u.AdminCompleteStuckCODJob)
	mux.HandleFunc("/admin/jobs/{id}/complete-stuck-cod", u.AdminCompleteStuckCODJob)
	mux.HandleFunc("/users/admin/services", u.AdminListServices)
	mux.HandleFunc("/admin/services", u.AdminListServices)
	mux.HandleFunc("/users/admin/services/hide", u.AdminHideService)
	mux.HandleFunc("/admin/services/hide", u.AdminHideService)
	mux.HandleFunc("/users/admin/services/{id}/hide", u.AdminHideService)
	mux.HandleFunc("/admin/services/{id}/hide", u.AdminHideService)
	mux.HandleFunc("/users/admin/services/unhide", u.AdminUnhideService)
	mux.HandleFunc("/admin/services/unhide", u.AdminUnhideService)
	mux.HandleFunc("/users/admin/services/{id}/unhide", u.AdminUnhideService)
	mux.HandleFunc("/admin/services/{id}/unhide", u.AdminUnhideService)
	mux.HandleFunc("/users/admin/services/photo/remove", u.AdminRemoveServicePhoto)
	mux.HandleFunc("/admin/services/photo/remove", u.AdminRemoveServicePhoto)
	mux.HandleFunc("/users/admin/services/{id}/photo/remove", u.AdminRemoveServicePhoto)
	mux.HandleFunc("/admin/services/{id}/photo/remove", u.AdminRemoveServicePhoto)
	mux.HandleFunc("/users/geo/autocomplete", u.GeoAutocomplete)
	mux.HandleFunc("/users/geo/place", u.GeoPlace)
	mux.HandleFunc("/users/geo/reverse", u.GeoReverse)
}

// ---------------------------------------------------------------------------
// Shared Package-Level Helpers
// ---------------------------------------------------------------------------

func resolveClaims(tokenStr string) (*jwtutil.Claims, error) {
	claims, err := jwtutil.ValidateToken(tokenStr)
	if err != nil {
		return nil, fmt.Errorf("invalid or missing token: %w", err)
	}
	return claims, nil
}

func resolveTokenWithRole(tokenStr string, allowedRoles ...string) (string, error) {
	claims, err := resolveClaims(tokenStr)
	if err != nil {
		return "", err
	}
	if len(allowedRoles) > 0 {
		matched := false
		for _, role := range allowedRoles {
			if claims.Role == role {
				matched = true
				break
			}
		}
		if !matched {
			return "", fmt.Errorf("role mismatch: claim role %q not in allowed roles %v", claims.Role, allowedRoles)
		}
	}
	return claims.UserID, nil
}

// idempotencyPendingValue marks a reserved-but-incomplete idempotency slot.
const idempotencyPendingValue = "__pending__"

// saveIdempotencyKey records the completed job ID for a per-user idempotency
// key. Idempotency bookkeeping is deliberately NOT tied to the inbound request
// context: a client disconnect between job creation and key-set previously
// cancelled the write, dropping the key and causing client retries to
// double-book funded jobs.
func (u *UserService) saveIdempotencyKey(userID, key, jobID string) {
	if key != "" && u.rdb != nil {
		redisKey := "idempotency:job:" + userID + ":" + key
		if err := u.rdb.Set(context.Background(), redisKey, jobID, 24*time.Hour).Err(); err != nil {
			// #nosec G706 //nolint:gosec -- key comes from request header/body, used for failure diagnosis
			log.Printf("[ERROR] failed to store idempotency key %s in Redis: %v", key, err)
		}
	}
}

// reserveIdempotencyKey atomically claims the per-user idempotency slot via
// SET NX, closing the concurrent-duplicate race where two requests could both
// miss the replay check and both create funded jobs. It returns:
//   - replayJobID != "" : a completed request already exists under this key —
//     serve its job as an idempotent replay.
//   - conflict == true  : another identical request holds a pending
//     reservation — reject with 409 instead of double-booking.
//
// Redis unavailability degrades to non-idempotent operation (logged), matching
// the pre-existing availability behaviour of the replay check.
func (u *UserService) reserveIdempotencyKey(userID, key string) (replayJobID string, conflict bool) {
	if key == "" || u.rdb == nil {
		return "", false
	}
	redisKey := "idempotency:job:" + userID + ":" + key

	existing, err := u.rdb.Get(context.Background(), redisKey).Result()
	if err == nil && existing != "" && existing != idempotencyPendingValue {
		return existing, false
	}

	reserved, err := u.rdb.SetNX(context.Background(), redisKey, idempotencyPendingValue, 24*time.Hour).Result()
	if err != nil {
		log.Printf("[WARN] idempotency reservation unavailable, proceeding without dedupe: %v", err)
		return "", false
	}
	if !reserved {
		val, err := u.rdb.Get(context.Background(), redisKey).Result()
		if err == nil && val != "" && val != idempotencyPendingValue {
			return val, false // lost the race but the winner already finished
		}
		return "", true // genuine concurrent in-flight duplicate
	}
	return "", false
}

// releaseIdempotencyReservation drops a pending reservation after a failure
// path that did NOT persist a job, so legitimate client retries are not
// blocked by a stale pending marker. Safe to call when no reservation exists.
func (u *UserService) releaseIdempotencyReservation(userID, key string) {
	if key == "" || u.rdb == nil {
		return
	}
	_ = u.rdb.Del(context.Background(), "idempotency:job:"+userID+":"+key).Err()
}

// ---------------------------------------------------------------------------
// Payout idempotency (mirrors the TrackJob reservation pattern; QA audit Q1)
// ---------------------------------------------------------------------------

// reservePayoutIdempotencyKey atomically claims the per-owner payout
// idempotency slot via SET NX. Returns:
//   - replayID != "": an identical logical request already completed under
//     this key — serve its stored payout request instead of double-deducting.
//   - conflict == true: another identical request holds a pending
//     reservation — reject with 409.
//
// Redis unavailability degrades to non-idempotent operation (logged),
// matching TrackJob's availability behaviour.
// errCodePaymentMethodUnavailable is the stable error code returned when a
// request needs a non-COD payment method while digital payments are off.
const errCodePaymentMethodUnavailable = "payment_method_unavailable"

// digitalPaymentsAvailable reports whether non-COD payment methods (wallet
// bookings, payouts) are accepted: DIGITAL_PAYMENTS_ENABLED=true, or the
// local/test payment bypass (which config refuses in production).
func (u *UserService) digitalPaymentsAvailable() bool {
	return u.digitalPaymentsEnabled || (u.allowTestPaymentBypass && (u.appEnv == "test" || u.appEnv == "local"))
}

// writePaymentMethodUnavailable answers 400 payment_method_unavailable.
func writePaymentMethodUnavailable(w http.ResponseWriter, message string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{
		"error":   errCodePaymentMethodUnavailable,
		"code":    errCodePaymentMethodUnavailable,
		"message": message,
	})
}

func (u *UserService) reservePayoutIdempotencyKey(tenantID, key string) (replayID string, conflict bool) {
	if key == "" || u.rdb == nil {
		return "", false
	}
	redisKey := "idempotency:payout:" + tenantID + ":" + key

	existing, err := u.rdb.Get(context.Background(), redisKey).Result()
	if err == nil && existing != "" && existing != idempotencyPendingValue {
		return existing, false
	}

	reserved, err := u.rdb.SetNX(context.Background(), redisKey, idempotencyPendingValue, 24*time.Hour).Result()
	if err != nil {
		log.Printf("[WARN] payout idempotency reservation unavailable, proceeding without dedupe: %v", err)
		return "", false
	}
	if !reserved {
		val, err := u.rdb.Get(context.Background(), redisKey).Result()
		if err == nil && val != "" && val != idempotencyPendingValue {
			return val, false // lost the race but the winner already finished
		}
		return "", true // genuine concurrent in-flight duplicate
	}
	return "", false
}

func (u *UserService) savePayoutIdempotencyKey(tenantID, key, payoutID string) {
	if key == "" || u.rdb == nil {
		return
	}
	if err := u.rdb.Set(context.Background(), "idempotency:payout:"+tenantID+":"+key, payoutID, 24*time.Hour).Err(); err != nil {
		// The key is client-controlled: CR/LF-sanitize before logging (G706).
		safeKey := strings.Map(func(r rune) rune {
			if r == '\n' || r == '\r' {
				return ' '
			}
			return r
		}, key)
		// #nosec G706 //nolint:gosec -- key is client-controlled failure-diagnostic context and is CR/LF-sanitized above; matches saveIdempotencyKey
		log.Printf("[ERROR] failed to store payout idempotency key %s: %v", safeKey, err)
	}
}

func (u *UserService) releasePayoutIdempotencyReservation(tenantID, key string) {
	if key == "" || u.rdb == nil {
		return
	}
	_ = u.rdb.Del(context.Background(), "idempotency:payout:"+tenantID+":"+key).Err()
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	handlerutil.WriteJSON(w, status, data)
}

func generateID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func parseFloat(s string, fallback float64) float64 {
	if s == "" {
		return fallback
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return fallback
	}
	return v
}

// roundMoney rounds a monetary value to cents using half-away-from-zero,
// the single sanctioned boundary treatment for client-supplied money until
// the deferred integer-minor-units migration.
func roundMoney(x float64) float64 {
	return math.Round(x*100) / 100
}

func haversineKm(lat1, lon1, lat2, lon2 float64) float64 {
	const R = 6371.0
	dLat := (lat2 - lat1) * math.Pi / 180
	dLon := (lon2 - lon1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180)*math.Cos(lat2*math.Pi/180)*
			math.Sin(dLon/2)*math.Sin(dLon/2)
	return R * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

func (u *UserService) checkKYC(ownerID string) (string, error) {
	url := fmt.Sprintf("%s/auth/user?%s", u.authServiceURL, url.Values{"id": {ownerID}}.Encode())
	// #nosec G704 //nolint:gosec -- authServiceURL is trusted internal config and ownerID is authenticated via JWT claims
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("X-Internal-Token", u.internalServiceToken)
	resp, err := u.authClient.Do(req)
	if err != nil {
		return "", ErrServiceUnavailable
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", fmt.Errorf("owner not found")
	}
	if resp.StatusCode != http.StatusOK {
		return "", ErrServiceUnavailable
	}

	var user struct {
		Role      string `json:"role"`
		KYCStatus string `json:"kyc_status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return "", err
	}

	if user.Role != "owner" {
		return "", fmt.Errorf("specified user is not an owner")
	}

	return user.KYCStatus, nil
}

// fetchUserPhone reads a user's phone number from the auth service's
// internal user endpoint (GET /auth/user?id= + X-Internal-Token — the same
// S2S shape verifyEmployeeAssignment uses). It feeds the ADR-0028 §2.11
// contact windows: CourierPhone overlays on owner/customer DTOs only while
// the job is active; any transport failure returns "" and the DTO's
// omitempty drops the field.
func (u *UserService) fetchUserPhone(ctx context.Context, userID string) string {
	if userID == "" || u.authServiceURL == "" || u.internalServiceToken == "" {
		return ""
	}
	url := fmt.Sprintf("%s/auth/user?%s", u.authServiceURL, url.Values{"id": {userID}}.Encode())
	// #nosec G704 //nolint:gosec -- authServiceURL is trusted internal config
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("X-Internal-Token", u.internalServiceToken)
	resp, err := u.authClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var user struct {
		Phone string `json:"phone"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return ""
	}
	return strings.TrimSpace(user.Phone)
}

// fetchUserName retrieves a user's display name or username via internal S2S call.
func (u *UserService) fetchUserName(ctx context.Context, userID string) string {
	if userID == "" || u.authServiceURL == "" || u.internalServiceToken == "" {
		return ""
	}
	url := fmt.Sprintf("%s/auth/user?%s", u.authServiceURL, url.Values{"id": {userID}}.Encode())
	// #nosec G704 //nolint:gosec -- authServiceURL is trusted internal config
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("X-Internal-Token", u.internalServiceToken)
	resp, err := u.authClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var user struct {
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
		Name        string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return ""
	}
	name := user.DisplayName
	if name == "" {
		name = user.Username
	}
	if name == "" {
		name = user.Name
	}
	return strings.TrimSpace(name)
}

func (u *UserService) verifyEmployeeAssignment(employeeID, ownerID string) (bool, error) {
	employeeURL := fmt.Sprintf("%s/auth/user?%s", u.authServiceURL, url.Values{"id": {employeeID}}.Encode())
	// #nosec G704 //nolint:gosec -- authServiceURL is trusted internal config
	req, err := http.NewRequest("GET", employeeURL, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("X-Internal-Token", u.internalServiceToken)
	resp, err := u.authClient.Do(req)
	if err != nil {
		return false, ErrServiceUnavailable
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return false, fmt.Errorf("employee not found")
	}
	if resp.StatusCode != http.StatusOK {
		return false, ErrServiceUnavailable
	}

	var user struct {
		Role          string `json:"role"`
		TenantID      string `json:"tenant_id"`
		IsActive      bool   `json:"is_active"`
		AccountStatus string `json:"account_status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return false, err
	}

	if user.Role != "employee" || user.TenantID != ownerID || !user.IsActive || user.AccountStatus == "suspended" {
		return false, nil
	}

	// F-04: Check that the tenant owner is also active and not suspended
	ownerURL := fmt.Sprintf("%s/auth/user?%s", u.authServiceURL, url.Values{"id": {ownerID}}.Encode())
	// #nosec G704 //nolint:gosec -- authServiceURL is trusted internal config
	ownerReq, err := http.NewRequest("GET", ownerURL, nil)
	if err != nil {
		return false, err
	}
	ownerReq.Header.Set("X-Internal-Token", u.internalServiceToken)
	ownerResp, err := u.authClient.Do(ownerReq)
	if err != nil {
		return false, ErrServiceUnavailable
	}
	defer ownerResp.Body.Close()

	if ownerResp.StatusCode != http.StatusOK {
		return false, nil
	}

	var owner struct {
		Role          string `json:"role"`
		IsActive      bool   `json:"is_active"`
		AccountStatus string `json:"account_status"`
	}
	if err := json.NewDecoder(ownerResp.Body).Decode(&owner); err != nil {
		return false, err
	}

	if !owner.IsActive || owner.AccountStatus == "suspended" {
		return false, nil
	}

	return true, nil
}

// fetchUserRole resolves a user's role via the auth-service by raw ID.
// Used by GetRatings to classify unresolved raw-ID targets (QA audit Q24):
// business reputation (owner/employee) is public-by-design for the ADR-0014
// directory, while customer rating histories stay private.
func (u *UserService) fetchUserRole(ctx context.Context, userID string) (string, error) {
	// Nil-safe like the limiter fields: hand-built harnesses without an auth
	// client fail closed instead of panicking.
	if u.authClient == nil {
		return "", ErrServiceUnavailable
	}
	url := fmt.Sprintf("%s/auth/user?%s", u.authServiceURL, url.Values{"id": {userID}}.Encode())
	// #nosec G704 //nolint:gosec -- sink marker: authServiceURL is trusted internal config and the query value is encoded with url.Values before reaching this request (QA audit Q24 target-role classification)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("X-Internal-Token", u.internalServiceToken)
	resp, err := u.authClient.Do(req)
	if err != nil {
		return "", ErrServiceUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", fmt.Errorf("user not found")
	}
	if resp.StatusCode != http.StatusOK {
		return "", ErrServiceUnavailable
	}
	var user struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return "", err
	}
	return user.Role, nil
}

// requireTier enforces that a tenant has at least the minimum subscription tier.
// Per ADR-0024 the PlanPaid check delegates to Subscription.IsClosed, so a
// paid tier with a past ExpiresAt is rejected exactly like a wrong tier.
func (u *UserService) requireTier(ctx context.Context, tenantID string, min models.PlanTier) error {
	if u.requireTierHook != nil {
		if err := u.requireTierHook(ctx, tenantID, min); err != nil {
			return err
		}
	}
	if u.store == nil {
		return nil
	}
	sub := u.store.GetSubscription(ctx, tenantID)

	if min == models.PlanPaid {
		if sub.IsClosed(time.Now().UTC()) {
			return ErrUpgradeRequired
		}
	}
	return nil
}

// enforcePaidTier verifies that the tenant has models.PlanPaid.
// If not, it ships an UPGRADE_REQUIRED security event and writes an HTTP 402 Payment Required response.
// Returns true if the tenant has PlanPaid, false if rejected (response already written).
func (u *UserService) enforcePaidTier(w http.ResponseWriter, r *http.Request, tenantID, actorID, actionName, featureDescription string) bool {
	if err := u.requireTier(r.Context(), tenantID, models.PlanPaid); err != nil {
		if errors.Is(err, ErrUpgradeRequired) {
			handlerutil.ShipSecurityEvent(r.Context(), "UPGRADE_REQUIRED", "user-service", actorID, tenantID, fmt.Sprintf("%s rejected for owner %s, paid subscription required", actionName, tenantID), handlerutil.GetClientIP(r))
			writeJSON(w, http.StatusPaymentRequired, map[string]string{
				"error":   "upgrade_required",
				"message": featureDescription + " requires a paid subscription.",
			})
			return false
		}
		// #nosec G706 //nolint:gosec -- tenantID is logged for failure diagnostics
		log.Printf("[USER] Subscription verification failed for owner %s: %v", tenantID, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":   "internal_error",
			"message": "could not verify subscription status",
		})
		return false
	}
	return true
}

// shipSecurityEventFunc mirrors handlerutil.ShipSecurityEvent. It is a
// package-level variable (not a direct call) solely so tests can capture the
// BOOKING_ATTEMPT_CLOSED_BUSINESS audit event — the real shipper is a silent
// no-op without CloudWatch credentials and therefore unobservable in tests.
// Production code must never reassign it.
var shipSecurityEventFunc = handlerutil.ShipSecurityEvent

// rejectIfTenantClosed enforces ADR-0024 on customer-initiated paths (TrackJob).
// If the tenant is closed (missing/unpaid/expired subscription per
// Subscription.IsClosed), it ships a BOOKING_ATTEMPT_CLOSED_BUSINESS audit
// event and writes an HTTP 402 with customer-safe copy that deliberately
// avoids subscription-tier language, then returns true.
// Returns false when the tenant is open (no response written).
func (u *UserService) rejectIfTenantClosed(w http.ResponseWriter, r *http.Request, tenantID, actorID string) bool {
	if err := u.requireTier(r.Context(), tenantID, models.PlanPaid); err != nil {
		if errors.Is(err, ErrUpgradeRequired) {
			// #nosec G706 //nolint:gosec -- tenantID/actorID are resolved from verified JWT/service record for audit diagnostics
			log.Printf("[USER] Booking rejected: tenant %s is closed (actor %s)", tenantID, actorID)
			shipSecurityEventFunc(r.Context(), "BOOKING_ATTEMPT_CLOSED_BUSINESS", "user-service", actorID, tenantID, "customer attempted to book a closed business (missing/unpaid/expired subscription)", handlerutil.GetClientIP(r))
			writeJSON(w, http.StatusPaymentRequired, map[string]string{
				"error":   "service_unavailable",
				"message": "This business is temporarily closed and cannot accept new bookings right now.",
			})
			return true
		}
		// #nosec G706 //nolint:gosec -- tenantID is logged for failure diagnostics
		log.Printf("[USER] Subscription verification failed for owner %s: %v", tenantID, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":   "internal_error",
			"message": "could not verify subscription status",
		})
		return true
	}
	return false
}

// rejectIfHoursClosed enforces ADR-0025 on TrackJob: when the target service
// carries a complete structured schedule that evaluates as closed right now,
// the booking is rejected with 402 outside_working_hours (distinct from
// ADR-0024's service_unavailable so clients can tell the two 402s apart).
// Unknown/incomplete schedules always evaluate as open, so legacy services
// pass through unchanged. No audit event is shipped here — unlike
// subscription closure (an anomaly worth reviewing), off-hours booking
// attempts are routine twice-daily occurrences; a plain server log suffices.
// Returns true when rejected (response written), false when open.
func (u *UserService) rejectIfHoursClosed(w http.ResponseWriter, r *http.Request, svc *models.Service, actorID string) bool {
	isOpen, reopens := models.EvaluateServiceSchedule(*svc, time.Now().UTC())
	if isOpen {
		return false
	}
	msg := "This business is out of service right now."
	if reopens != nil {
		msg += " Reopens at " + reopens.Format(time.RFC3339) + "."
	}
	// #nosec G706 //nolint:gosec -- IDs are resolved from verified JWT/service record for failure diagnostics
	log.Printf("[USER] Booking rejected: service %s is out of service (actor %s)", svc.ID, actorID)
	writeJSON(w, http.StatusPaymentRequired, map[string]string{
		"error":   "outside_working_hours",
		"message": msg,
	})
	return true
}

// rejectIfServiceHidden refuses a new booking (TrackJob) or quote (QuoteJob)
// of a service that a reviewer has hidden from the marketplace. Knowing its ID
// is not enough to book it. The answer is 404, like the public lookup of a
// hidden service, and never carries the hiding reason: that is for the owner.
// Orders booked before the hiding are not affected, because only the paths
// that start a new booking call this.
// Returns true when rejected (response written), false otherwise.
func (u *UserService) rejectIfServiceHidden(w http.ResponseWriter, svc *models.Service, actorID string) bool {
	if !svc.IsHidden {
		return false
	}
	// #nosec G706 //nolint:gosec -- IDs are resolved from verified JWT/service record for failure diagnostics
	log.Printf("[USER] Booking rejected: service %s is hidden (actor %s)", svc.ID, actorID)
	writeJSON(w, http.StatusNotFound, map[string]string{
		"error":   "service_not_offered",
		"message": "This service is not available right now. Please choose another one.",
	})
	return true
}

// InternalSubscriptionCheck allows internal services (e.g., auth-service) to verify
// whether a tenant has an active PlanPaid subscription.
func (u *UserService) InternalSubscriptionCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if u.internalServiceToken == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(u.internalServiceToken)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized: internal token required"})
		return
	}
	tenantID := r.URL.Query().Get("tenant_id")
	if tenantID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id query parameter is required"})
		return
	}
	err := u.requireTier(r.Context(), tenantID, models.PlanPaid)
	if err != nil {
		if errors.Is(err, ErrUpgradeRequired) {
			writeJSON(w, http.StatusPaymentRequired, map[string]any{
				"error":   "upgrade_required",
				"tier":    "free",
				"message": "paid subscription required",
			})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":   "internal_error",
			"message": "could not verify subscription status",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tier":    "paid",
		"is_paid": true,
	})
}
