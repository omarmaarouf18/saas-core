package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/project/shared/infra/handlerutil"
	"github.com/project/user-service/internal/models"
)

func (u *UserService) checkLazyPriceProposalExpiry(ctx context.Context, job *models.Job) bool {
	if job == nil {
		return false
	}
	if job.Status == models.JobStatusCancelled && job.CancellationReason == "price_proposal_expired" {
		return true
	}
	if job.Status != models.JobStatusAwaitingPriceResponse {
		return false
	}
	if job.PriceProposalExpiresAt != nil && time.Now().UTC().After(*job.PriceProposalExpiresAt) {
		job.Status = models.JobStatusCancelled
		job.CancellationReason = "price_proposal_expired"
		job.UpdatedAt = time.Now().UTC()
		if err := u.store.UpdateJobCancellation(ctx, job.ID, models.JobStatusCancelled, "price_proposal_expired", models.JobStatusHistoryEntry{
			Status:    models.JobStatusCancelled,
			At:        time.Now().UTC(),
			ActorRole: models.ActorRoleSystem,
			Reason:    "price proposal expired",
		}); err != nil {
			// #nosec G706 //nolint:gosec -- job.ID is system-generated UUID, log injection not possible
			log.Printf("[ERROR] Failed to persist lazy price proposal cancellation for job %s: %v", job.ID, err)
		}
		return true
	}
	return false
}

// ---------------------------------------------------------------------------
// POST /users/jobs/propose-price
// ---------------------------------------------------------------------------

type proposePriceRequest struct {
	JobID          string  `json:"job_id"`
	ProposedPrice  float64 `json:"proposed_price"`
	RequesterID    string  `json:"requester_id,omitempty"`
	RequesterToken string  `json:"requester_token,omitempty"`
}

func (u *UserService) ProposePrice(w http.ResponseWriter, r *http.Request) {
	ip := handlerutil.GetIP(r)
	if limited, remaining := u.proposePriceLimiter.CheckAndRecord(ip); limited {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many requests, locked out for %.0f seconds", remaining.Seconds()),
		})
		return
	}

	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	var req proposePriceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}
	if req.JobID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "job_id is required"})
		return
	}

	requesterToken := r.Header.Get("Authorization")
	if strings.HasPrefix(requesterToken, "Bearer ") {
		requesterToken = strings.TrimPrefix(requesterToken, "Bearer ")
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
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requester token is required"})
		return
	}

	// Dynamic in-job price negotiation is strictly between customer and employee (Part B #5).
	resolvedRequester, err := resolveTokenWithRole(requesterToken, "employee", "user", "customer")
	if err != nil {
		if strings.Contains(err.Error(), "role mismatch") {
			writeRoleMismatch(w, r, err)
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
		return
	}

	ctx := r.Context()
	job := u.store.GetJob(ctx, req.JobID)
	if job == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "job not found"})
		return
	}

	if resolvedRequester != job.UserID && (job.EmployeeID == "" || resolvedRequester != job.EmployeeID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: only the assigned customer or employee can propose a price"})
		return
	}

	svc := u.store.GetServiceByID(ctx, job.ServiceID)
	if svc == nil || svc.Category != "transport" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "invalid_category",
			"message": "price negotiation is only supported for transport category jobs",
		})
		return
	}

	if u.checkLazyPriceProposalExpiry(ctx, job) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "proposal_expired",
			"message": "price proposal window has expired",
		})
		return
	}

	if job.Status != models.JobStatusAwaitingPriceResponse {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "invalid_job_status",
			"message": "job is not awaiting a price proposal",
		})
		return
	}

	// Early-exit check for non-racing callers. Note: The authoritative correctness guarantee
	// against concurrent double-proposals is enforced atomically by store.UpdateJobPriceProposal below,
	// whose CAS filter {_id, status, proposed_price: nil} ensures only one concurrent write succeeds.
	if job.ProposedPrice != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "proposal_already_submitted",
			"message": "a price proposal has already been submitted for this job",
		})
		return
	}

	proposerRole := "customer"
	if resolvedRequester == job.EmployeeID {
		proposerRole = "employee"
	}

	if !models.ValidPriceProposal(job.SuggestedPrice, req.ProposedPrice) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "invalid_proposed_price",
			"message": "proposed price must be between 50% and 150% of the suggested price",
		})
		return
	}

	req.ProposedPrice = roundMoney(req.ProposedPrice)
	if !models.ValidPriceProposal(job.SuggestedPrice, req.ProposedPrice) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "invalid_proposed_price",
			"message": "proposed price must be between 50% and 150% of the suggested price",
		})
		return
	}

	now := time.Now().UTC()
	exp := now.Add(5 * time.Minute)
	job.ProposedPrice = &req.ProposedPrice
	job.ProposedBy = proposerRole
	job.PriceProposalExpiresAt = &exp
	job.UpdatedAt = now

	if err := u.store.UpdateJobPriceProposal(ctx, job.ID, &req.ProposedPrice, proposerRole, &exp, models.JobStatusHistoryEntry{
		Status:    models.JobStatusAwaitingPriceResponse,
		At:        now,
		ActorRole: proposerRole,
		ActorID:   resolvedRequester,
		Reason:    fmt.Sprintf("price proposed: %.2f", req.ProposedPrice),
	}); err != nil {
		if strings.Contains(err.Error(), "job_state_changed") {
			writeJSON(w, http.StatusConflict, map[string]string{
				"error":   "job_state_changed",
				"message": "job status has changed or a price proposal has already been submitted",
			})
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to persist price proposal", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"message": "price proposal submitted successfully",
		"job":     job,
	})
}

// ---------------------------------------------------------------------------
// POST /users/jobs/respond-price
// ---------------------------------------------------------------------------

// DESIGN NOTE: Accept with no prior proposal (employee accepting SuggestedPrice directly).
// If the customer creates a transport job without an initial price proposal, the baseline P_system stands
// as the implied offer. Allowing the employee to call respond-price directly with decision: "accept" sets
// AgreedPrice = SuggestedPrice and activates the job. Forcing a propose-price call first with the exact
// same P_system would add an unnecessary round-trip for standard, un-negotiated rides.

type respondPriceRequest struct {
	JobID          string `json:"job_id"`
	Decision       string `json:"decision"` // "accept" or "decline"
	RequesterID    string `json:"requester_id,omitempty"`
	RequesterToken string `json:"requester_token,omitempty"`
}

func (u *UserService) RespondPrice(w http.ResponseWriter, r *http.Request) {
	ip := handlerutil.GetIP(r)
	if limited, remaining := u.respondPriceLimiter.CheckAndRecord(ip); limited {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many requests, locked out for %.0f seconds", remaining.Seconds()),
		})
		return
	}

	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	var req respondPriceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}
	if req.JobID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "job_id is required"})
		return
	}

	decision := strings.ToLower(strings.TrimSpace(req.Decision))
	if decision != "accept" && decision != "decline" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "invalid_decision",
			"message": "decision must be 'accept' or 'decline'",
		})
		return
	}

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
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "requester token is required"})
		return
	}

	// Dynamic in-job price negotiation is strictly between customer and employee (Part B #5).
	resolvedRequester, err := resolveTokenWithRole(requesterToken, "employee", "user", "customer")
	if err != nil {
		if strings.Contains(err.Error(), "role mismatch") {
			writeRoleMismatch(w, r, err)
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
		return
	}

	ctx := r.Context()
	job := u.store.GetJob(ctx, req.JobID)
	if job == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "job not found"})
		return
	}

	if resolvedRequester != job.UserID && (job.EmployeeID == "" || resolvedRequester != job.EmployeeID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: only the assigned customer or employee can respond to a price proposal"})
		return
	}

	svc := u.store.GetServiceByID(ctx, job.ServiceID)
	if svc == nil || svc.Category != "transport" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "invalid_category",
			"message": "price negotiation is only supported for transport category jobs",
		})
		return
	}

	if u.checkLazyPriceProposalExpiry(ctx, job) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "proposal_expired",
			"message": "price proposal window has expired",
		})
		return
	}

	// ADR-0028: the responding side (customer vs employee) becomes the
	// status_history actor for accept/decline transitions.
	responderRole := models.ActorRoleCustomer
	responderID := resolvedRequester
	if resolvedRequester == job.EmployeeID {
		responderRole = models.ActorRoleEmployee
	}

	if job.Status != models.JobStatusAwaitingPriceResponse {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "invalid_job_status",
			"message": "job is not awaiting a price proposal response",
		})
		return
	}

	if job.ProposedPrice != nil {
		isCustomer := resolvedRequester == job.UserID
		isEmployee := resolvedRequester == job.EmployeeID
		if (job.ProposedBy == "customer" && isCustomer) || (job.ProposedBy == "employee" && isEmployee) {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error":   "cannot_respond_to_own_proposal",
				"message": "you cannot accept or decline your own price proposal",
			})
			return
		}
	} else {
		if resolvedRequester == job.UserID {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error":   "cannot_respond_to_own_proposal",
				"message": "no active proposal from driver to respond to",
			})
			return
		}
	}

	now := time.Now().UTC()
	if decision == "accept" {
		activePrice := job.SuggestedPrice
		if job.ProposedPrice != nil {
			activePrice = *job.ProposedPrice
		}
		activePrice = roundMoney(activePrice)
		// Jobs stored before bookings checked the proposal can carry any
		// amount; none of them may be agreed.
		if !models.ValidAmount(activePrice) || (job.ProposedPrice != nil && activePrice == 0) {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error":   "invalid_proposed_price",
				"message": "the proposed price is not a valid amount; decline it",
			})
			return
		}

		// Lock escrow for non-COD negotiable transport jobs
		if job.PaymentMethod != "cod" {
			if err := u.store.LockEscrow(ctx, job.OwnerID, job.ID, activePrice); err != nil {
				log.Printf("[USER] Escrow lock failed for negotiable transport job %s: %v", job.ID, err)
				writeJSON(w, http.StatusBadRequest, map[string]any{
					"error":   "escrow_lock_failed",
					"message": "price proposal acceptance failed — insufficient wallet funds for escrow lock",
					// Generic client-facing warning: raw store error would disclose
					// the owner's exact wallet balance cross-tenant; details are logged.
					"warning":       "escrow lock failed — owner must deposit funds before accepting this price",
					"job":           job,
					"escrow_amount": activePrice,
				})
				return
			}

			// Persist the locked escrow amount on the job record
			if err := u.store.UpdateJobLockedEscrow(ctx, job.ID, activePrice); err != nil {
				log.Printf("[ERROR] failed to persist locked escrow amount for job %s: %v. Rolling back escrow lock.", job.ID, err)
				rollbackErr := u.performRollbackEscrow(context.Background(), job.OwnerID, activePrice)
				if rollbackErr != nil {
					log.Printf("[CRITICAL ERROR] initial escrow rollback attempt failed for owner %s (job %s): %v. Retrying rollback once...", job.OwnerID, job.ID, rollbackErr)
					rollbackErr = u.performRollbackEscrow(context.Background(), job.OwnerID, activePrice)
				}

				if rollbackErr != nil {
					log.Printf("[CRITICAL ERROR] failed to rollback escrow lock for owner %s (job %s): %v. Marking job for reconciliation instead of completing.", job.OwnerID, job.ID, rollbackErr)
					note := fmt.Sprintf("Locked escrow amount: %.2f. Escrow lock rollback failed: %v", activePrice, rollbackErr)
					if recErr := u.store.UpdateJobReconciliation(context.Background(), job.ID, models.JobStatusEscrowReconciliationRequired, note, rollbackErr.Error(), activePrice, models.JobStatusHistoryEntry{
						Status:    models.JobStatusEscrowReconciliationRequired,
						At:        time.Now().UTC(),
						ActorRole: models.ActorRoleSystem,
						Reason:    "escrow rollback persistence failed during price agreement; flagged for reconciliation",
					}); recErr != nil {
						log.Printf("[CRITICAL ERROR] failed to set reconciliation status on job %s: %v", job.ID, recErr)
					}
					writeJSON(w, http.StatusInternalServerError, map[string]string{
						"error": "failed to persist locked escrow and escrow rollback failed; job preserved for reconciliation",
					})
					return
				}

				writeJSON(w, http.StatusInternalServerError, map[string]string{
					"error": "failed to persist locked escrow, escrow lock rolled back",
				})
				return
			}
			job.LockedEscrowAmount = activePrice
		}

		job.AgreedPrice = &activePrice
		job.Status = models.JobStatusActive
		job.UpdatedAt = now

		if u.updateJobAgreedPriceBeforeWriteHook != nil {
			u.updateJobAgreedPriceBeforeWriteHook(ctx)
		}

		if err := u.store.UpdateJobAgreedPrice(ctx, job.ID, &activePrice, models.JobStatusActive, models.JobStatusHistoryEntry{
			Status:    models.JobStatusActive,
			At:        now,
			ActorRole: responderRole,
			ActorID:   responderID,
			SubStatus: models.SubStatusHeadingToPickup,
			Reason:    "price agreed",
		}); err != nil {
			if strings.Contains(err.Error(), "job_state_changed") {
				if job.PaymentMethod != "cod" {
					log.Printf("[USER] Job state changed concurrently for job %s during RespondPrice accept. Rolling back escrow lock.", job.ID)
					rollbackErr := u.performRollbackEscrow(context.Background(), job.OwnerID, activePrice)
					if rollbackErr != nil {
						log.Printf("[CRITICAL ERROR] initial escrow rollback attempt failed on job_state_changed for owner %s (job %s): %v. Retrying rollback once...", job.OwnerID, job.ID, rollbackErr)
						rollbackErr = u.performRollbackEscrow(context.Background(), job.OwnerID, activePrice)
					}
					if rollbackErr != nil {
						log.Printf("[CRITICAL ERROR] failed to rollback escrow lock on job_state_changed for owner %s (job %s): %v. Marking job for reconciliation.", job.OwnerID, job.ID, rollbackErr)
						note := fmt.Sprintf("Job state changed concurrently during RespondPrice accept. Locked escrow amount: %.2f. Escrow lock rollback failed: %v", activePrice, rollbackErr)
						if recErr := u.store.UpdateJobReconciliation(context.Background(), job.ID, models.JobStatusEscrowReconciliationRequired, note, rollbackErr.Error(), activePrice, models.JobStatusHistoryEntry{
							Status:    models.JobStatusEscrowReconciliationRequired,
							At:        time.Now().UTC(),
							ActorRole: models.ActorRoleSystem,
							Reason:    "escrow rollback persistence failed during price agreement; flagged for reconciliation",
						}); recErr != nil {
							log.Printf("[CRITICAL ERROR] failed to set reconciliation status on job %s: %v", job.ID, recErr)
						}
					}
				}
				writeJSON(w, http.StatusConflict, map[string]string{
					"error":   "job_state_changed",
					"message": "job status is no longer awaiting price response",
				})
				return
			}
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to accept price proposal", err)
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"message": "price proposal accepted — job is now active",
			"job":     job,
		})
		return
	}

	job.Status = models.JobStatusCancelled
	job.CancellationReason = "price_disagreement"
	job.UpdatedAt = now

	if err := u.store.UpdateJobCancellation(ctx, job.ID, models.JobStatusCancelled, "price_disagreement", models.JobStatusHistoryEntry{
		Status:    models.JobStatusCancelled,
		At:        now,
		ActorRole: responderRole,
		ActorID:   responderID,
		Reason:    "price declined",
	}); err != nil {
		if strings.Contains(err.Error(), "job_state_changed") {
			writeJSON(w, http.StatusConflict, map[string]string{
				"error":   "job_state_changed",
				"message": "job status is no longer awaiting price response",
			})
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to decline price proposal", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"message": "price proposal declined — job cancelled",
		"job":     job,
	})
}
