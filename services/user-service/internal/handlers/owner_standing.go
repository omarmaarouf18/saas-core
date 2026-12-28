package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/project/user-service/internal/models"
)

const (
	// ownerStandingTTL is how long the marketplace list may keep showing the
	// services of an owner who has just been suspended (or keep them out after
	// a reactivation). Booking never uses the cached answer.
	ownerStandingTTL = time.Minute
	// ownerStandingBudget bounds all the owner lookups of one list request.
	ownerStandingBudget = 2 * time.Second
	// ownerStandingWorkers is how many owners of one list are looked up at the
	// same time. It stays below the 5 failures in a row that open the circuit
	// breaker, which bookings share.
	ownerStandingWorkers = 4
)

// ownerAccount is what auth-service says about the owner of a tenant.
type ownerAccount struct {
	KYCStatus string
	Suspended bool
}

// ownerStandingCache remembers which owners are suspended. Its zero value is
// ready to use.
type ownerStandingCache struct {
	mu      sync.Mutex
	entries map[string]ownerStandingEntry
}

type ownerStandingEntry struct {
	suspended bool
	expires   time.Time
}

func (c *ownerStandingCache) get(tenantID string, now time.Time) (suspended, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, found := c.entries[tenantID]
	return e.suspended, found && now.Before(e.expires)
}

func (c *ownerStandingCache) put(tenantID string, suspended bool, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]ownerStandingEntry)
	}
	c.entries[tenantID] = ownerStandingEntry{suspended: suspended, expires: now.Add(ownerStandingTTL)}
}

var errOwnerNotFound = errors.New("owner not found")

// fetchOwnerAccount reads the KYC status and standing of an owner from
// auth-service. It returns ErrServiceUnavailable when auth-service cannot answer.
func (u *UserService) fetchOwnerAccount(ctx context.Context, ownerID string) (ownerAccount, error) {
	if u.authClient == nil {
		return ownerAccount{}, ErrServiceUnavailable
	}
	target := fmt.Sprintf("%s/auth/user?%s", u.authServiceURL, url.Values{"id": {ownerID}}.Encode())
	// #nosec G704 //nolint:gosec -- authServiceURL is trusted internal config and ownerID comes from JWT claims or a stored service
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return ownerAccount{}, err
	}
	req.Header.Set("X-Internal-Token", u.internalServiceToken)
	resp, err := u.authClient.Do(req)
	if err != nil {
		return ownerAccount{}, ErrServiceUnavailable
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ownerAccount{}, errOwnerNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return ownerAccount{}, ErrServiceUnavailable
	}

	var user struct {
		Role          string `json:"role"`
		KYCStatus     string `json:"kyc_status"`
		AccountStatus string `json:"account_status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return ownerAccount{}, err
	}
	if user.Role != "owner" {
		return ownerAccount{}, fmt.Errorf("specified user is not an owner")
	}
	// account_status already covers an inactive account (EffectiveAccountStatus).
	return ownerAccount{KYCStatus: user.KYCStatus, Suspended: user.AccountStatus == "suspended"}, nil
}

// suspendedOwners returns which of the tenants have a suspended owner, from the
// cache where it can. An owner whose standing is not known counts as not
// suspended: the marketplace stays up without auth-service, and TrackJob asks
// again before it takes a booking.
func (u *UserService) suspendedOwners(ctx context.Context, tenantIDs []string) map[string]bool {
	ctx, cancel := context.WithTimeout(ctx, ownerStandingBudget)
	defer cancel()
	suspended := make(map[string]bool)
	var unknown []string
	for _, id := range tenantIDs {
		if _, done := suspended[id]; done {
			continue
		}
		isSuspended, ok := u.ownerStanding.get(id, time.Now())
		suspended[id] = isSuspended
		if !ok {
			unknown = append(unknown, id)
		}
	}
	// The first owner goes alone: when auth-service is down, that one lookup
	// finds out and the rest are never sent.
	if len(unknown) == 0 || !u.lookUpStanding(ctx, unknown[0]) {
		return suspended
	}
	var (
		wg          sync.WaitGroup
		next        atomic.Int64 // unknown[0] is done, so Add(1) starts at 1
		unreachable atomic.Bool
	)
	for range min(ownerStandingWorkers, len(unknown)-1) {
		wg.Go(func() {
			for !unreachable.Load() {
				i := int(next.Add(1))
				if i >= len(unknown) {
					return
				}
				if !u.lookUpStanding(ctx, unknown[i]) {
					unreachable.Store(true)
				}
			}
		})
	}
	wg.Wait()
	for _, id := range unknown {
		suspended[id], _ = u.ownerStanding.get(id, time.Now())
	}
	return suspended
}

// lookUpStanding asks auth-service for the standing of an owner and caches it.
// It reports false when auth-service cannot answer.
func (u *UserService) lookUpStanding(ctx context.Context, tenantID string) bool {
	acc, err := u.fetchOwnerAccount(ctx, tenantID)
	if errors.Is(err, ErrServiceUnavailable) {
		log.Printf("[USER] Owner standing unknown, auth-service unavailable: listing services as they are")
		return false
	}
	u.ownerStanding.put(tenantID, err == nil && acc.Suspended, time.Now())
	return true
}

func (u *UserService) ownerSuspended(ctx context.Context, tenantID string) bool {
	return u.suspendedOwners(ctx, []string{tenantID})[tenantID]
}

// withoutSuspendedOwners drops the services whose owner is suspended. Like the
// closed-tenant filter (ADR-0024) it runs after the query, so a page may come
// back short.
func (u *UserService) withoutSuspendedOwners(ctx context.Context, services []models.ServiceWithPrice) []models.ServiceWithPrice {
	if len(services) == 0 {
		return services
	}
	tenantIDs := make([]string, len(services))
	for i := range services {
		tenantIDs[i] = services[i].TenantID
	}
	suspended := u.suspendedOwners(ctx, tenantIDs)
	kept := make([]models.ServiceWithPrice, 0, len(services))
	for _, svc := range services {
		if !suspended[svc.TenantID] {
			kept = append(kept, svc)
		}
	}
	return kept
}

// writeSingleService answers a lookup of one service by ID. A service that is
// off the market (hidden by a reviewer, or its owner is suspended) is 404 for
// everyone but its owner and internal callers.
func (u *UserService) writeSingleService(w http.ResponseWriter, r *http.Request, id string) {
	svc := u.store.GetServiceByID(r.Context(), id)
	if svc == nil || svc.OwnerClosed {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "service not found"})
		return
	}
	if (svc.IsHidden || u.ownerSuspended(r.Context(), svc.TenantID)) && !u.mayReadOffMarketService(r, svc) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "service not found"})
		return
	}
	if isLocalPath(svc.PhotoURL) {
		svc.PhotoURL = ""
	}
	if svc.IsHidden {
		svc.HiddenNotice = "hidden by support: " + svc.HiddenReason
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count":    1,
		"service":  svc,
		"services": []*models.Service{svc},
	})
}

// mayReadOffMarketService accepts the owner's signed token or the internal
// token. A bare owner ID proves nothing: every listed service carries it.
func (u *UserService) mayReadOffMarketService(r *http.Request, svc *models.Service) bool {
	if u.internalServiceToken != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(u.internalServiceToken)) == 1 {
		return true
	}
	q := r.URL.Query()
	token := resolveOwnerAuthToken(r, q.Get("owner_token"), q.Get("owner_id"))
	if token == "" {
		return false
	}
	ownerID, err := resolveTokenWithRole(token, "owner")
	return err == nil && ownerID == svc.TenantID
}
