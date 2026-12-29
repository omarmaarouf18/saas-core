package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/project/shared/infra/handlerutil"
	"github.com/project/user-service/internal/models"
)

func (u *UserService) performRollbackEscrow(ctx context.Context, tenantID string, amount float64) error {
	if u.rollbackEscrowHook != nil {
		return u.rollbackEscrowHook(ctx, tenantID, amount)
	}
	return u.store.RollbackEscrow(ctx, tenantID, amount)
}

// ---------------------------------------------------------------------------
// POST /users/jobs/complete — escrow release with profit split
// ---------------------------------------------------------------------------

func (u *UserService) CompleteJob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}
	var req models.CompleteJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}
	if req.JobID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "job_id is required"})
		return
	}
	if !models.ValidReportedCash(req.ActualCashAmount) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": fmt.Sprintf("actual_cash_amount must be between 0 and %d", models.MaxCashAmount),
		})
		return
	}

	// Authorization check (performed before DB lookup to prevent probing and unauthenticated DB load)
	resolvedRequester := "internal_service"
	// Empty-secret guard (QA audit Q23): an unconfigured token must never
	// authenticate internal callers even if config.Load() is bypassed.
	isInternal := u.internalServiceToken != "" &&
		subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(u.internalServiceToken)) == 1
	if !isInternal {
		requesterToken := r.Header.Get("Authorization")
		if strings.HasPrefix(requesterToken, "Bearer ") || strings.HasPrefix(requesterToken, "bearer ") {
			requesterToken = strings.TrimSpace(requesterToken[7:])
		}
		if requesterToken == "" {
			requesterToken = r.URL.Query().Get("requester_token")
		}
		if requesterToken == "" {
			requesterToken = r.URL.Query().Get("requester_id")
		}
		if requesterToken == "" {
			requesterToken = req.RequesterToken
		}
		if requesterToken == "" {
			requesterToken = req.RequesterID
		}
		if requesterToken == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "requester_id parameter or Authorization header is required"})
			return
		}
		var err error
		resolvedRequester, err = resolveTokenWithRole(requesterToken, "owner", "employee", "user", "customer")
		if err != nil {
			if strings.Contains(err.Error(), "role mismatch") {
				writeRoleMismatch(w, r, err)
				return
			}
			handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
			return
		}
		if u.completeJobLimiter != nil {
			if limited, remaining := u.completeJobLimiter.CheckAndRecord(resolvedRequester); limited {
				writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": fmt.Sprintf("too many requests; retry in %.0f seconds", remaining.Seconds())})
				return
			}
		}
	}

	ctx := r.Context()
	job := u.store.GetJob(ctx, req.JobID)
	if job == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "job not found"})
		return
	}

	if !isInternal {
		if resolvedRequester != job.OwnerID && (job.EmployeeID == "" || resolvedRequester != job.EmployeeID) {
			// #nosec G706 //nolint:gosec -- IDs are from verified JWT tokens and database, log injection not possible
			log.Printf("[TENANT SCOPE BLOCKED] User %s attempted to complete job %s owned by owner %s and employee %s", resolvedRequester, job.ID, job.OwnerID, job.EmployeeID)
			handlerutil.ShipSecurityEvent(r.Context(), "TENANT_SCOPE_BLOCKED", "user-service", resolvedRequester, job.OwnerID, fmt.Sprintf("attempted to complete job %s", job.ID), handlerutil.GetClientIP(r))
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: you are not authorized to complete this job"})
			return
		}
	}

	if job.Status == models.JobStatusCompleted {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "job already completed"})
		return
	}
	if job.Status == models.JobStatusCancelled {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "job already cancelled"})
		return
	}
	if job.Status != models.JobStatusActive {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "job must be active to be completed"})
		return
	}

	// ADR-0028: the completion actor for status_history. The requester is
	// always the owner or the assigned employee (checked above); internal
	// service-driven completions record as the system actor.
	completionActorRole := models.ActorRoleOwner
	if resolvedRequester == job.EmployeeID {
		completionActorRole = models.ActorRoleEmployee
	}
	if isInternal {
		completionActorRole = models.ActorRoleSystem
		resolvedRequester = ""
	}

	// Recalculate the amount to release.
	svc := u.store.GetServiceByID(ctx, job.ServiceID)
	if svc == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "service not found for job"})
		return
	}
	dist := job.BookedDistance
	if dist == 0 {
		if job.Destination.Latitude != 0 || job.Destination.Longitude != 0 {
			dist = haversineKm(job.Location.Latitude, job.Location.Longitude, job.Destination.Latitude, job.Destination.Longitude)
		} else if job.AssignedEmployeeLocation != nil {
			// LEGACY FALLBACK — added 2026-09-17 alongside the Destination field
			// (commit 2a3712d). Only reachable for jobs created before that commit,
			// which have no Destination recorded. Safe to delete once no job with
			// Destination == zero-value and status other than completed/cancelled
			// remains in the database — check with a one-off query before removing:
			//   db.jobs.count({ "destination.latitude": 0, "destination.longitude": 0,
			//                    status: { $nin: ["completed", "cancelled"] } })
			// Tracked for removal: see AI_CONTEXT.md backlog.
			dist = haversineKm(job.Location.Latitude, job.Location.Longitude, job.AssignedEmployeeLocation.Latitude, job.AssignedEmployeeLocation.Longitude)
		}
	}
	amount := math.Round((svc.TenantBasePrice+(dist*svc.TenantPricePerKM))*100) / 100
	if job.AgreedPrice != nil && *job.AgreedPrice > 0 {
		amount = *job.AgreedPrice
	}

	if job.PaymentMethod != "cod" && job.LockedEscrowAmount == 0 {
		log.Printf("[SECURITY WARNING] LockedEscrowAmount is 0 for non-COD job %s during CompleteJob. Payout aborted.", job.ID)
		handlerutil.ShipSecurityEvent(ctx, "ESCROW_UNRECORDED", "user-service", resolvedRequester, job.OwnerID, fmt.Sprintf("CompleteJob aborted: LockedEscrowAmount is 0 for non-COD job %s", job.ID), handlerutil.GetClientIP(r))
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "escrow_amount_unrecorded",
			"message": "This job has no recorded locked escrow amount. Payout aborted for security.",
		})
		return
	}

	// Delivery and Shipping GPS Trail Settlement Reconciliation (ADR-0007 Phase 1)
	var distanceReview *models.DistanceReview
	if svc.Category == "delivery" || svc.Category == "shipping" {
		bookedDist := dist
		var actualDist float64
		pts := make([]models.Location, 0, len(job.Waypoints)+1)
		pts = append(pts, job.Location)
		pts = append(pts, job.Waypoints...)

		for i := 0; i < len(pts)-1; i++ {
			actualDist += haversineKm(pts[i+1].Latitude, pts[i+1].Longitude, pts[i].Latitude, pts[i].Longitude)
		}

		// Under-distance review flag: if actual tracked distance < 70% of booked distance
		if bookedDist > 0 && actualDist < 0.70*bookedDist && job.PaymentMethod == "cod" {
			// COD jobs hold no platform money (ADR-0017): the mismatch never
			// blocks completion. It is recorded as an owner review flag and the
			// job completes through the COD path below with the cash recorded
			// (FIX-COD-RECON).
			log.Printf("[SECURITY WARNING] Tracked distance mismatch for COD job %s: actual %.2f km vs booked %.2f km (< 70%% threshold). Completing with distance review flag.", job.ID, actualDist, bookedDist)
			handlerutil.ShipSecurityEvent(ctx, "TRACKED_DISTANCE_MISMATCH", "user-service", resolvedRequester, job.OwnerID, fmt.Sprintf("tracked distance mismatch for job %s: actual %.2f km vs booked %.2f km", job.ID, actualDist, bookedDist), handlerutil.GetClientIP(r))
			distanceReview = &models.DistanceReview{
				ActualKm:  math.Round(actualDist*100) / 100,
				BookedKm:  math.Round(bookedDist*100) / 100,
				FlaggedAt: time.Now().UTC(),
				Source:    models.DistanceReviewSourceCompleteJob,
			}
		} else if bookedDist > 0 && actualDist < 0.70*bookedDist {
			log.Printf("[SECURITY WARNING] Tracked distance mismatch for job %s: actual %.2f km vs booked %.2f km (< 70%% threshold). Flagging for manual escrow reconciliation.", job.ID, actualDist, bookedDist)
			handlerutil.ShipSecurityEvent(ctx, "TRACKED_DISTANCE_MISMATCH", "user-service", resolvedRequester, job.OwnerID, fmt.Sprintf("tracked distance mismatch for job %s: actual %.2f km vs booked %.2f km", job.ID, actualDist, bookedDist), handlerutil.GetClientIP(r))

			note := fmt.Sprintf("tracked_distance_mismatch: actual %.2f km vs booked %.2f km", actualDist, bookedDist)
			if recErr := u.store.UpdateJobReconciliation(ctx, job.ID, models.JobStatusEscrowReconciliationRequired, note, "under_distance_mismatch", job.LockedEscrowAmount, models.JobStatusHistoryEntry{
				Status:    models.JobStatusEscrowReconciliationRequired,
				At:        time.Now().UTC(),
				ActorRole: completionActorRole,
				ActorID:   resolvedRequester,
				Reason:    "tracked distance under 70% of booked (ADR-0007); manual review required",
			}); recErr != nil {
				log.Printf("[ERROR] failed to update reconciliation status for job %s: %v", job.ID, recErr)
				handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to flag job for reconciliation", recErr)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"message":             "job flagged for escrow reconciliation review due to tracked distance mismatch",
				"job_id":              job.ID,
				"status":              string(models.JobStatusEscrowReconciliationRequired),
				"reconciliation_note": note,
				"actual_distance_km":  actualDist,
				"booked_distance_km":  bookedDist,
			})
			return
		}

		// Guaranteed floor payout calculation: max(LockedEscrowAmount, A_actual)
		aActual := math.Round((svc.TenantBasePrice+(actualDist*svc.TenantPricePerKM))*100) / 100
		if job.LockedEscrowAmount > 0 {
			amount = math.Max(job.LockedEscrowAmount, aActual)
		} else {
			amount = math.Max(amount, aActual)
		}
	}

	// Handle COD payment method (pure collection logging per ADR-0017, zero wallet balance mutation)
	if job.PaymentMethod == "cod" {
		if !req.CashCollected {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "action blocked: cash collection must be confirmed (cash_collected: true) for COD jobs",
			})
			return
		}

		// Record the cash actually collected at the door (cent-rounded).
		// Previously only a recomputed price estimate was logged — real
		// collections that differed from the estimate were silently lost.
		cashAmount := amount
		var cashReview *models.CashReview
		if req.ActualCashAmount > 0 {
			cashAmount = math.Round(req.ActualCashAmount*100) / 100
			// Compare with the price both sides saw, not with amount: that is
			// recomputed from the service's current prices and the GPS trail,
			// so it can differ although the courier collected the right cash.
			expected := job.AgreedOrderPrice()
			if expected <= 0 {
				expected = amount
			}
			expected = math.Round(expected*100) / 100
			if math.Abs(cashAmount-expected) >= 0.005 {
				cashReview = &models.CashReview{ExpectedAmount: expected, RecordedAmount: cashAmount, FlaggedAt: time.Now().UTC()}
				log.Printf("[USER] COD job %s: reported cash %.2f differs from the price %.2f. Completing with cash review flag.", job.ID, cashAmount, expected)
			}
		}

		completeReason := "COD job completed"
		if distanceReview != nil {
			completeReason = "COD job completed; under-distance review flagged (ADR-0007)"
		}
		if err := u.store.CompleteCODJob(ctx, job.ID, cashAmount, distanceReview, cashReview, models.JobStatusHistoryEntry{
			Status:    models.JobStatusCompleted,
			At:        time.Now().UTC(),
			ActorRole: completionActorRole,
			ActorID:   resolvedRequester,
			Reason:    completeReason,
		}); err != nil {
			if strings.Contains(err.Error(), "not active") {
				handlerutil.WriteSafeError(w, r, http.StatusConflict, handlerutil.ErrCodeConflict, "job already completed or not active", err)
				return
			}
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to complete COD job", err)
			return
		}

		if job.EmployeeID != "" {
			_ = u.store.ReleaseCourierLock(ctx, job.OwnerID, job.EmployeeID, job.ID)
		}

		log.Printf("[USER] COD Job %s completed: actual_cash_collected=%.2f logged", job.ID, cashAmount)
		u.notifyCustomerJobDelivered(job)
		resp := map[string]any{
			"message":              "COD job completed and collection recorded",
			"job_id":               job.ID,
			"total_amount":         cashAmount,
			"cash_amount_recorded": cashAmount,
		}
		if distanceReview != nil {
			resp["distance_review"] = distanceReview
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}

	// Release exactly the amount that was locked for THIS job at booking
	// time. Recomputing from current service pricing (above) is only used for
	// COD logging and ADR-0007 reconciliation math: if the owner repriced the
	// service mid-job, a recomputed release would strand the residual
	// (LockedEscrowAmount - amount) in escrow forever on a completed job.
	// Releasing the exact locked amount both prevents drawing down other
	// jobs' escrow (ADR-0002 wallet isolation) and eliminates stranded funds.
	amount = job.LockedEscrowAmount

	// Release the escrow to the owner (Non-COD flow). The completion
	// entry rides the same atomic update as the status flip (ADR-0028 §2.3);
	// the redundant UpdateJobStatus(completed) below is entry-free.
	if err := u.store.ReleaseEscrow(ctx, job.OwnerID, job.ID, amount, models.JobStatusHistoryEntry{
		Status:    models.JobStatusCompleted,
		At:        time.Now().UTC(),
		ActorRole: completionActorRole,
		ActorID:   resolvedRequester,
		Reason:    "job completed; escrow released",
	}); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "escrow release failed", err)
		return
	}

	if err := u.store.UpdateJobStatus(ctx, job.ID, models.JobStatusCompleted); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to complete job", err)
		return
	}

	if job.EmployeeID != "" {
		_ = u.store.ReleaseCourierLock(ctx, job.OwnerID, job.EmployeeID, job.ID)
	}

	// The response reports the amount that actually moved: the released escrow.
	log.Printf("[USER] Job %s completed: escrow released=%.2f", job.ID, amount)
	u.notifyCustomerJobDelivered(job)
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "job completed — escrow released",
		"job_id":  job.ID, "total_amount": amount,
	})
}
