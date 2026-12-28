package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/reviewerauth"
	"github.com/project/user-service/internal/models"
	"github.com/project/user-service/internal/store"
)

// AdminListPayouts lists payout requests across all tenants with optional status filter and pagination.
// The account details are masked. Managers and admins only.
// GET /users/admin/payouts & GET /admin/payouts
func (u *UserService) AdminListPayouts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	reviewer, ok := u.requireReviewer(w, r, reviewerauth.MoneyView)
	if !ok {
		return
	}

	status := strings.TrimSpace(r.URL.Query().Get("status"))

	page := int64(1)
	if pStr := r.URL.Query().Get("page"); pStr != "" {
		if p, err := strconv.ParseInt(pStr, 10, 64); err == nil && p > 0 {
			page = p
		}
	}

	limit := int64(20)
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if l, err := strconv.ParseInt(lStr, 10, 64); err == nil && l > 0 && l <= 100 {
			limit = l
		}
	}

	ctx := r.Context()
	payouts, total, err := u.store.AdminListPayoutRequests(ctx, status, page, limit)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}

	// The full account is only in AdminRevealPayoutAccount, for every level.
	for i := range payouts {
		payouts[i].AccountDetails = maskAccountDetails(payouts[i].AccountDetails)
	}

	handlerutil.ShipSecurityEvent(ctx, "ADMIN_PAYOUTS_LISTED", "user-service", reviewer.ID, "", fmt.Sprintf("listed %d payouts status=%q page=%d limit=%d total=%d", len(payouts), status, page, limit, total), handlerutil.GetClientIP(r))

	writeJSON(w, http.StatusOK, models.AdminPayoutListResponse{
		Payouts: payouts,
		Total:   int(total),
		Page:    int(page),
		Limit:   int(limit),
	})
}

// AdminRejectPayoutRequest rejects a requested payout with mandatory reason, restores wallet balance, and writes refund ledger entry.
// POST /users/admin/payouts/reject & POST /admin/payouts/reject
func (u *UserService) AdminRejectPayoutRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	reviewer, ok := u.requireReviewer(w, r, reviewerauth.PayoutsDecide)
	if !ok {
		return
	}

	var req models.AdminRejectPayoutRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	payoutID := strings.TrimSpace(req.PayoutID)
	if payoutID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "payout_id is required"})
		return
	}

	reason := strings.TrimSpace(req.Reason)
	if len(reason) < 1 || len(reason) > 1000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reason is required (1-1000 characters)"})
		return
	}

	ctx := r.Context()
	err := u.store.RejectPayoutRequest(ctx, payoutID, reason)
	if err != nil {
		if strings.Contains(err.Error(), "not in requested state") {
			handlerutil.WriteSafeError(w, r, http.StatusConflict, handlerutil.ErrCodeConflict, "payout request not found or not in requested state", err)
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to reject payout", err)
		return
	}

	handlerutil.ShipSecurityEvent(ctx, "ADMIN_PAYOUT_REJECTED", "user-service", reviewer.ID, "", fmt.Sprintf("rejected payout %s: %s", payoutID, reason), handlerutil.GetClientIP(r))
	u.recordAdminAudit(r, reviewer.ID, auditPayoutReject, "payout", payoutID, reason, "")

	writeJSON(w, http.StatusOK, map[string]any{
		"message":   "payout request rejected",
		"payout_id": payoutID,
	})
}

// AdminRevealPayoutAccount returns the unmasked account details of one payout
// request. Admins only, with a mandatory reason, and audited before the
// details leave the service.
// POST /users/admin/payouts/reveal-account & POST /admin/payouts/reveal-account
func (u *UserService) AdminRevealPayoutAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	reviewer, ok := u.requireReviewer(w, r, reviewerauth.PayoutsReveal)
	if !ok {
		return
	}

	var req models.AdminRejectPayoutRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	payoutID := strings.TrimSpace(req.PayoutID)
	if payoutID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "payout_id is required"})
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if n := len([]rune(reason)); n < 1 || n > 1000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reason is required (1-1000 characters)"})
		return
	}

	ctx := r.Context()
	payout, err := u.store.GetPayoutRequest(ctx, payoutID)
	if err != nil {
		if errors.Is(err, store.ErrPayoutNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "payout request not found"})
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to read payout request", err)
		return
	}

	handlerutil.ShipSecurityEvent(ctx, "ADMIN_PAYOUT_ACCOUNT_REVEALED", "user-service", reviewer.ID, payout.TenantID, fmt.Sprintf("revealed the account details of payout %s: %s", payoutID, reason), handlerutil.GetClientIP(r))
	u.recordAdminAudit(r, reviewer.ID, auditPayoutAccountReveal, "payout", payoutID, reason, "tenant="+payout.TenantID)

	writeJSON(w, http.StatusOK, map[string]any{
		"payout_id":       payout.ID,
		"payout_method":   payout.PayoutMethod,
		"account_details": payout.AccountDetails,
	})
}
