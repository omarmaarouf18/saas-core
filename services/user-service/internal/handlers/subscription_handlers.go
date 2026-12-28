package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/project/shared/infra/handlerutil"
	"github.com/project/user-service/internal/models"
)

// ---------------------------------------------------------------------------
// GET/POST /users/subscription
// ---------------------------------------------------------------------------

func (u *UserService) Subscription(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		tenantID := handlerutil.BearerToken(r)
		if tenantID == "" {
			// Deprecated fallback: ?tenant_token= keeps the shipped mobile app
			// working (removal date TBD). Prefer Authorization: Bearer.
			tenantID = r.URL.Query().Get("tenant_token")
		}
		if tenantID == "" {
			tenantID = r.URL.Query().Get("tenant_id")
		}
		if tenantID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id required"})
			return
		}
		resolvedTenantID, err := resolveTokenWithRole(tenantID, "owner")
		if err != nil {
			if strings.Contains(err.Error(), "role mismatch") {
				writeRoleMismatch(w, r, err)
				return
			}
			handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
			return
		}
		tenantID = resolvedTenantID
		sub, err := u.store.GetSubscription(r.Context(), tenantID)
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "service temporarily unavailable, please try again", err)
			return
		}
		if sub == nil {
			sub = &models.Subscription{
				ID:        "sub-default-" + tenantID,
				TenantID:  tenantID,
				Tier:      models.PlanFree,
				StartedAt: time.Now().UTC(),
			}
		}
		writeJSON(w, http.StatusOK, models.NewSubscriptionResponse(sub))
	case http.MethodPost:
		var req struct {
			TenantID       string          `json:"tenant_id"`
			TenantToken    string          `json:"tenant_token"`
			Tier           models.PlanTier `json:"tier"`
			RequesterID    string          `json:"requester_id"`
			RequesterToken string          `json:"requester_token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
			return
		}
		if req.TenantToken != "" {
			req.TenantID = req.TenantToken
		}
		if req.RequesterToken != "" {
			req.RequesterID = req.RequesterToken
		}
		if req.TenantID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id is required"})
			return
		}
		if req.RequesterID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requester_id is required"})
			return
		}

		resolvedTenantID, err := resolveTokenWithRole(req.TenantID, "owner")
		if err != nil {
			if strings.Contains(err.Error(), "role mismatch") {
				writeRoleMismatch(w, r, err)
				return
			}
			handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
			return
		}
		req.TenantID = resolvedTenantID

		resolvedRequesterID, err := resolveTokenWithRole(req.RequesterID, "owner")
		if err != nil {
			if strings.Contains(err.Error(), "role mismatch") {
				writeRoleMismatch(w, r, err)
				return
			}
			handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
			return
		}
		req.RequesterID = resolvedRequesterID

		if req.RequesterID != req.TenantID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: requester_id must match tenant_id"})
			return
		}

		// Per-endpoint rate limit (30 req/min per owner), matching ADR-0016
		// tiering for state-changing endpoints; runs post-authentication and
		// is keyed on verified identity.
		if u.subscriptionLimiter != nil {
			if limited, remaining := u.subscriptionLimiter.CheckAndRecord(req.TenantID); limited {
				writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": fmt.Sprintf("too many requests; retry in %.0f seconds", remaining.Seconds())})
				return
			}
		}

		// Verify requester_id resolves to a real user via auth-service (internal call)
		authURL := fmt.Sprintf("%s/auth/user?%s", u.authServiceURL, url.Values{"id": {req.RequesterID}}.Encode())
		authReq, err := http.NewRequest("GET", authURL, nil)
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "auth service request error", err)
			return
		}
		authReq.Header.Set("X-Internal-Token", u.internalServiceToken)
		resp, err := u.authClient.Do(authReq)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error":   "service_unavailable",
				"message": "Authentication service is temporarily unavailable. Please try again later.",
			})
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusNotFound {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
			return
		}
		if resp.StatusCode != http.StatusOK {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", fmt.Errorf("unexpected auth service status: %d", resp.StatusCode))
			return
		}

		// Validate tier
		if req.Tier != models.PlanFree && req.Tier != models.PlanPaid {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tier must be 'free' or 'paid'"})
			return
		}

		if req.Tier == models.PlanPaid {
			sub := &models.Subscription{
				ID:        "sub-" + generateID(),
				TenantID:  req.TenantID,
				Tier:      models.PlanPendingPayment,
				StartedAt: time.Now().UTC(),
			}
			if err := u.store.UpsertSubscription(r.Context(), sub); err != nil {
				handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
				return
			}
			writeJSON(w, http.StatusAccepted, map[string]string{
				"status":  "pending_payment",
				"message": "Paid tier requires manual activation. Contact support to complete payment.",
			})
			return
		}

		sub := &models.Subscription{
			ID:        "sub-" + generateID(),
			TenantID:  req.TenantID,
			Tier:      models.PlanFree,
			StartedAt: time.Now().UTC(),
		}
		if err := u.store.UpsertSubscription(r.Context(), sub); err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
			return
		}
		writeJSON(w, http.StatusOK, models.NewSubscriptionResponse(sub))
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}
