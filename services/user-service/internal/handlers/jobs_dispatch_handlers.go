package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/project/shared/infra/handlerutil"
	"github.com/project/user-service/internal/models"
)

var (
	ErrNoCouriersAvailable         = errors.New("no couriers available")
	ErrEmployeeLocationUnavailable = errors.New("employee location unavailable")
)

type jobOfferActionRequest struct {
	JobID          string `json:"job_id"`
	RequesterID    string `json:"requester_id,omitempty"`
	RequesterToken string `json:"requester_token,omitempty"`
	EmployeeToken  string `json:"employee_token,omitempty"`
}

// AcceptJobOffer handles courier acceptance of an active sequential dispatch offer.
func (u *UserService) AcceptJobOffer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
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
		requesterToken = r.URL.Query().Get("employee_token")
	}

	var req jobOfferActionRequest
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
	}
	if requesterToken == "" {
		requesterToken = req.RequesterToken
	}
	if requesterToken == "" {
		requesterToken = req.EmployeeToken
	}
	if requesterToken == "" {
		requesterToken = req.RequesterID
	}
	if requesterToken == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "employee token is required"})
		return
	}

	callerID, err := resolveTokenWithRole(requesterToken, "employee")
	if err != nil {
		if strings.Contains(err.Error(), "role mismatch") {
			writeRoleMismatch(w, r, err)
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
		return
	}

	jobID := r.PathValue("id")
	if jobID == "" {
		p := strings.TrimPrefix(r.URL.Path, "/users/employee/jobs/")
		if strings.HasSuffix(p, "/accept") {
			jobID = strings.TrimSuffix(p, "/accept")
		}
	}
	if jobID == "" {
		jobID = req.JobID
	}
	if jobID == "" {
		jobID = r.URL.Query().Get("id")
	}
	if jobID == "" {
		jobID = r.URL.Query().Get("job_id")
	}
	if jobID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "job_id is required"})
		return
	}

	ctx := r.Context()
	job := u.store.GetJob(ctx, jobID)
	if job == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "job not found"})
		return
	}

	if job.Status != models.JobStatusPendingDispatch {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error":   "job_state_changed",
			"message": "job is no longer in pending_dispatch",
		})
		return
	}

	if job.CurrentOfferedEmployeeID != callerID {
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error":   "access_denied",
			"message": "this job offer is not addressed to you",
		})
		return
	}

	now := time.Now().UTC()
	// Deterministic boundary check: accept after expiry fails and cascades
	if job.OfferExpiresAt != nil && !now.Before(*job.OfferExpiresAt) {
		_ = u.advanceCascade(ctx, job, "offer expired; re-offering to next courier", models.ActorRoleSystem, "")
		writeJSON(w, http.StatusConflict, map[string]string{
			"error":   "offer_expired",
			"message": "the 60-second offer window has expired",
		})
		return
	}

	empLoc, err := u.store.GetEmployeeLocation(ctx, job.OwnerID, callerID)
	if err != nil || empLoc == nil || now.Sub(empLoc.UpdatedAt) > EmployeeLocationFreshnessWindow {
		_ = u.advanceCascade(ctx, job, "courier location stale; re-offering to next courier", models.ActorRoleSystem, "")
		writeJSON(w, http.StatusConflict, map[string]string{
			"error":   "location_stale",
			"message": "courier location is stale (> 5 minutes without a ping); offer invalidated",
		})
		return
	}

	existingJobs, err := u.store.GetJobsByEmployee(ctx, callerID)
	if err == nil {
		for _, ej := range existingJobs {
			if ej.ID != job.ID && (ej.Status == models.JobStatusActive || ej.Status == models.JobStatusAwaitingPriceResponse || ej.Status == models.JobStatusEscrowReconciliationRequired) {
				_ = u.advanceCascade(ctx, job, "courier busy with another job; re-offering", models.ActorRoleSystem, "")
				writeJSON(w, http.StatusConflict, map[string]string{
					"error":   "courier_busy",
					"message": "courier already has an active job; offer invalidated",
				})
				return
			}
		}
	}

	// F-02: Atomically acquire courier-busy lock to prevent concurrent double-accepts
	acquired, err := u.store.TryAcquireCourierLock(ctx, job.OwnerID, callerID, job.ID)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to acquire courier lock", err)
		return
	}
	if !acquired {
		_ = u.advanceCascade(ctx, job, "courier busy; re-offering", models.ActorRoleSystem, "")
		writeJSON(w, http.StatusConflict, map[string]string{
			"error":   "courier_busy",
			"message": "courier already has an active job; offer invalidated",
		})
		return
	}

	svc := u.store.GetServiceByID(ctx, job.ServiceID)
	if svc == nil {
		_ = u.store.ReleaseCourierLock(ctx, job.OwnerID, callerID, job.ID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "service not found"})
		return
	}

	tp := u.priceTrip(ctx, svc, job.Location, job.Destination)
	dist := tp.DistanceKM
	finalPrice := tp.Price
	distCopy := tp.DistanceKM
	durCopy := tp.DurationMin
	assignedLoc := models.Location{Latitude: empLoc.Latitude, Longitude: empLoc.Longitude}

	isTransport := svc.Category == "transport"
	var nextStatus models.JobStatus
	var suggestedPrice *float64
	var escrowToLock float64

	if isTransport {
		nextStatus = models.JobStatusAwaitingPriceResponse
		sp := finalPrice
		suggestedPrice = &sp
	} else {
		nextStatus = models.JobStatusActive
		if job.PaymentMethod != "cod" {
			escrowToLock = finalPrice
		}
	}

	if escrowToLock > 0 {
		if err := u.store.LockEscrow(ctx, job.OwnerID, job.ID, escrowToLock); err != nil {
			// #nosec G706 //nolint:gosec -- job.ID is system-generated UUID, log injection not possible
			log.Printf("[USER] Escrow lock failed on accept for job %s: %v", job.ID, err)
			_ = u.store.ReleaseCourierLock(ctx, job.OwnerID, callerID, job.ID)
			// F-05: Atomically cancel job and notify customer to stop cascade
			_ = u.store.CancelJobOnEscrowFailure(ctx, job.ID, "owner_escrow_lock_failed", models.JobStatusHistoryEntry{
				Status:    models.JobStatusCancelled,
				At:        now,
				ActorRole: models.ActorRoleSystem,
				Reason:    "escrow lock failed on accept; job cancelled and cascade stopped",
			})
			job.Status = models.JobStatusCancelled
			job.CancellationReason = "owner_escrow_lock_failed"
			job.CurrentOfferedEmployeeID = ""
			job.OfferExpiresAt = nil
			u.notifyCustomerEscrowLockFailed(job)

			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error":   "escrow_lock_failed",
				"message": "owner has insufficient funds to lock escrow for this booking",
			})
			return
		}
	}

	if u.acceptJobOfferBeforeCommitHook != nil {
		u.acceptJobOfferBeforeCommitHook(ctx, job.ID)
	}

	// The acceptance entry rides the same atomic claim update (ADR-0028 §2.3).
	acceptEntry := models.JobStatusHistoryEntry{
		Status:    nextStatus,
		At:        now,
		ActorRole: models.ActorRoleEmployee,
		ActorID:   callerID,
		Reason:    "offer accepted",
	}
	if isTransport {
		acceptEntry.Reason = "offer accepted; awaiting price agreement"
	} else {
		// Delivery activation carries the heading sub_status (ADR-0028 §2.9).
		acceptEntry.SubStatus = models.SubStatusHeadingToPickup
	}
	// ADR-0028 §2.10: server-side ETA snapshot for the courier -> pickup leg.
	etaToPickup := models.EstimateDurationMinutes(
		haversineKm(empLoc.Latitude, empLoc.Longitude, job.Location.Latitude, job.Location.Longitude))
	if err := u.store.AcceptJobOffer(ctx, job.ID, callerID, nextStatus, dist, tp.DistanceKM, tp.DurationMin, tp.DistanceSource, &assignedLoc, finalPrice, suggestedPrice, escrowToLock, etaToPickup, acceptEntry); err != nil {
		_ = u.store.ReleaseCourierLock(ctx, job.OwnerID, callerID, job.ID)
		if escrowToLock > 0 {
			_ = u.performRollbackEscrow(context.Background(), job.OwnerID, escrowToLock)
		}
		writeJSON(w, http.StatusConflict, map[string]string{
			"error":   "job_state_changed",
			"message": "offer is no longer valid or already claimed",
		})
		return
	}

	job.Status = nextStatus
	job.EmployeeID = callerID
	job.CurrentOfferedEmployeeID = ""
	job.OfferExpiresAt = nil
	job.BookedDistance = dist
	job.DistanceKM = &distCopy
	job.DurationMin = &durCopy
	job.DistanceSource = tp.DistanceSource
	job.TripPrice = finalPrice
	job.AssignedEmployeeLocation = &assignedLoc
	if suggestedPrice != nil {
		job.SuggestedPrice = *suggestedPrice
	}
	if escrowToLock > 0 {
		job.LockedEscrowAmount = escrowToLock
	}
	job.UpdatedAt = now

	u.saveJobRoute(ctx, job, tp)
	u.broadcastCourierAccepted(job, finalPrice, nextStatus == models.JobStatusAwaitingPriceResponse)

	writeJSON(w, http.StatusOK, map[string]any{
		"message": "job offer accepted successfully",
		"job":     job,
	})
}

// POST /users/jobs/pickup (ADR-0028 §2.9): the assigned courier confirms
// the physical pickup mid-job. Valid exactly in the active + heading_to_pickup
// window; moves sub_status to picked_up on the same CAS update that appends
// the $status-agnostic history event and notifies the customer.
func (u *UserService) PickupJob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	var req struct {
		JobID          string `json:"job_id"`
		RequesterToken string `json:"requester_token,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}
	if req.JobID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "job_id is required",
			"code":    "job_id_required",
			"message": "job_id is required",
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
		requesterToken = req.RequesterToken
	}
	if requesterToken == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error":   "requester token is required",
			"code":    "unauthorized",
			"message": "requester token is required",
		})
		return
	}

	courierID, err := resolveTokenWithRole(requesterToken, "employee")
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
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error":   "job not found",
			"code":    "job_not_found",
			"message": "job not found",
		})
		return
	}

	if job.Status != models.JobStatusActive {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error":   "job is not active",
			"code":    "job_not_active",
			"message": "job is not active",
		})
		return
	}
	if job.EmployeeID != courierID {
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error":   "access denied: only the assigned courier can confirm pickup",
			"code":    "access_denied",
			"message": "access denied: only the assigned courier can confirm pickup",
		})
		return
	}
	if job.SubStatus == models.SubStatusPickedUp {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error":   "job already picked up",
			"code":    "already_picked_up",
			"message": "job already picked up",
		})
		return
	}

	now := time.Now().UTC()
	pickupEntry := models.JobStatusHistoryEntry{
		Status:    models.JobStatusActive,
		At:        now,
		ActorRole: models.ActorRoleEmployee,
		ActorID:   courierID,
		SubStatus: models.SubStatusPickedUp,
		Reason:    "package picked up; heading to destination",
	}
	// The pickup ETA re-snapshots for the remaining pickup -> destination
	// leg (ADR-0028 §2.10).
	etaAfterPickup := models.EstimateDurationMinutes(job.BookedDistance)
	if err := u.store.PickupJob(ctx, job.ID, courierID, etaAfterPickup, pickupEntry); err != nil {
		msg := err.Error()
		switch {
		case strings.Contains(msg, "already_picked_up"):
			writeJSON(w, http.StatusConflict, map[string]string{
				"error":   "job already picked up",
				"code":    "already_picked_up",
				"message": "job already picked up",
			})
		case strings.Contains(msg, "access_denied"):
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error":   "access denied: only the assigned courier can confirm pickup",
				"code":    "access_denied",
				"message": "access denied: only the assigned courier can confirm pickup",
			})
		case strings.Contains(msg, "job_not_found"):
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error":   "job not found",
				"code":    "job_not_found",
				"message": "job not found",
			})
		case strings.Contains(msg, "job_state_changed"):
			// Lost the CAS race: the job left the heading_to_pickup window
			// between the read above and the update (BE-GAPS-FIX item 2).
			writeJSON(w, http.StatusConflict, map[string]string{
				"error":   "job state changed during pickup",
				"code":    "job_state_changed",
				"message": "job state changed during pickup",
			})
		default:
			// Anything else (a store failure) stays a generic conflict.
			handlerutil.WriteSafeError(w, r, http.StatusConflict, handlerutil.ErrCodeConflict, "job state changed during pickup", err)
		}
		return
	}

	// Fire-and-forget customer notification reusing the shared job-party
	// notification helper.
	// Customer pool roles as for every customer event: notification-service
	// puts customer connections in the "client" pool, so "user" alone was
	// never delivered (BE-GAPS-FIX item 1).
	u.notifyJobEvent(job, job.UserID, []string{"client", "user"}, JobEventPickedUp, "Courier Picked Up", "Your package was picked up and is heading to the destination.", nil)

	refreshed := u.store.GetJob(ctx, job.ID)
	if refreshed == nil {
		writeJSON(w, http.StatusOK, map[string]any{"message": "pickup recorded"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "pickup recorded",
		"job":     u.employeeJobDTO(ctx, refreshed, courierID),
	})
}

// DeclineJobOffer handles courier explicit decline of an active sequential dispatch offer.
func (u *UserService) DeclineJobOffer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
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
		requesterToken = r.URL.Query().Get("employee_token")
	}

	var req jobOfferActionRequest
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
	}
	if requesterToken == "" {
		requesterToken = req.RequesterToken
	}
	if requesterToken == "" {
		requesterToken = req.EmployeeToken
	}
	if requesterToken == "" {
		requesterToken = req.RequesterID
	}
	if requesterToken == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "employee token is required"})
		return
	}

	callerID, err := resolveTokenWithRole(requesterToken, "employee")
	if err != nil {
		if strings.Contains(err.Error(), "role mismatch") {
			writeRoleMismatch(w, r, err)
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
		return
	}

	jobID := r.PathValue("id")
	if jobID == "" {
		p := strings.TrimPrefix(r.URL.Path, "/users/employee/jobs/")
		if strings.HasSuffix(p, "/decline") {
			jobID = strings.TrimSuffix(p, "/decline")
		}
	}
	if jobID == "" {
		jobID = req.JobID
	}
	if jobID == "" {
		jobID = r.URL.Query().Get("id")
	}
	if jobID == "" {
		jobID = r.URL.Query().Get("job_id")
	}
	if jobID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "job_id is required"})
		return
	}

	ctx := r.Context()
	job := u.store.GetJob(ctx, jobID)
	if job == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "job not found"})
		return
	}

	if job.Status != models.JobStatusPendingDispatch {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error":   "job_state_changed",
			"message": "job is no longer in pending_dispatch",
		})
		return
	}

	if job.CurrentOfferedEmployeeID != callerID {
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error":   "access_denied",
			"message": "this job offer is not addressed to you",
		})
		return
	}

	if err := u.advanceCascade(ctx, job, "offer declined; re-offering to next courier", models.ActorRoleEmployee, callerID); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to advance cascade", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"message": "job offer declined, cascade advanced",
		"job_id":  job.ID,
		"status":  job.Status,
	})
}

// findNextAvailableEmployee selects the nearest active, available employee for a tenant excluding already-offered candidates.
func (u *UserService) findNextAvailableEmployee(ctx context.Context, tenantID string, customerLoc models.Location, excludedIDs []string) (*models.EmployeeLocation, error) {
	if u.store == nil {
		return nil, ErrNoCouriersAvailable
	}
	locations, err := u.store.GetFreshEmployeeLocations(ctx, tenantID, EmployeeLocationFreshnessWindow)
	if err != nil {
		return nil, fmt.Errorf("failed to query fresh employee locations: %w", err)
	}
	if len(locations) == 0 {
		return nil, ErrNoCouriersAvailable
	}

	excluded := make(map[string]bool, len(excludedIDs))
	for _, id := range excludedIDs {
		excluded[id] = true
	}

	type candidate struct {
		loc  models.EmployeeLocation
		dist float64
	}
	var candidates []candidate

	for i := range locations {
		loc := locations[i]
		if excluded[loc.EmployeeID] {
			continue
		}

		ok, err := u.verifyEmployeeAssignment(loc.EmployeeID, tenantID)
		if err != nil {
			if errors.Is(err, ErrServiceUnavailable) {
				return nil, ErrServiceUnavailable
			}
			continue
		}
		if !ok {
			continue
		}

		// Check if courier holds an ActiveJobID lock from an active/reconciliation job (B-02)
		if loc.ActiveJobID != "" {
			holdingJob := u.store.GetJob(ctx, loc.ActiveJobID)
			if holdingJob != nil && holdingJob.Status != models.JobStatusCompleted && holdingJob.Status != models.JobStatusCancelled && holdingJob.Status != models.JobStatusUnavailable {
				continue
			}
		}

		// Check if courier already has an active job, pending offer (B-01), or reconciliation lock (B-02)
		activeJobs, err := u.store.GetJobsByEmployee(ctx, loc.EmployeeID)
		if err == nil {
			busy := false
			now := time.Now().UTC()
			for _, aj := range activeJobs {
				// Accepted active jobs or negotiation holds
				if aj.Status == models.JobStatusActive || aj.Status == models.JobStatusAwaitingPriceResponse {
					busy = true
					break
				}
				// Jobs locked in escrow reconciliation (B-02)
				if aj.Status == models.JobStatusEscrowReconciliationRequired {
					busy = true
					break
				}
				// Active unexpired pending offer on another job (B-01)
				if aj.Status == models.JobStatusPendingDispatch && aj.CurrentOfferedEmployeeID == loc.EmployeeID {
					if aj.OfferExpiresAt == nil || aj.OfferExpiresAt.After(now) {
						busy = true
						break
					}
				}
			}
			if busy {
				continue
			}
		}

		dist := haversineKm(customerLoc.Latitude, customerLoc.Longitude, loc.Latitude, loc.Longitude)
		candidates = append(candidates, candidate{loc: loc, dist: dist})
	}

	if len(candidates) == 0 {
		return nil, ErrNoCouriersAvailable
	}

	// Deterministic sorting (A-01): sort primarily by distance, breaking ties deterministically by EmployeeID
	sort.Slice(candidates, func(i, j int) bool {
		if math.Abs(candidates[i].dist-candidates[j].dist) > 1e-6 {
			return candidates[i].dist < candidates[j].dist
		}
		return candidates[i].loc.EmployeeID < candidates[j].loc.EmployeeID
	})

	return &candidates[0].loc, nil
}

// advanceCascade re-offers a pending_dispatch job to the next candidate or
// exhausts into unavailable. reason/actorRole/actorID describe WHY the
// cascade advanced and are recorded as a status_history entry on whichever
// atomic update (AdvanceJobOffer or SetJobUnavailable) succeeds —
// ADR-0028 §2.3.
func (u *UserService) advanceCascade(ctx context.Context, job *models.Job, reason string, actorRole string, actorID string) error {
	if job == nil || job.Status != models.JobStatusPendingDispatch {
		return nil
	}

	oldOfferedID := job.CurrentOfferedEmployeeID
	offeredList := make([]string, len(job.OfferedEmployeeIDs))
	copy(offeredList, job.OfferedEmployeeIDs)

	found := false
	for _, id := range offeredList {
		if id == oldOfferedID {
			found = true
			break
		}
	}
	if !found && oldOfferedID != "" {
		offeredList = append(offeredList, oldOfferedID)
	}

	advanceEntry := models.JobStatusHistoryEntry{
		Status:    models.JobStatusPendingDispatch,
		At:        time.Now().UTC(),
		ActorRole: actorRole,
		ActorID:   actorID,
		Reason:    reason,
	}
	unavailableEntry := models.JobStatusHistoryEntry{
		Status:    models.JobStatusUnavailable,
		At:        time.Now().UTC(),
		ActorRole: actorRole,
		ActorID:   actorID,
		Reason:    reason,
	}

	nextCandidate, err := u.findNextAvailableEmployee(ctx, job.OwnerID, job.Location, offeredList)
	if err != nil || nextCandidate == nil {
		if err := u.store.SetJobUnavailable(ctx, job.ID, oldOfferedID, offeredList, unavailableEntry); err != nil {
			return fmt.Errorf("failed to set job unavailable: %w", err)
		}
		job.Status = models.JobStatusUnavailable
		job.CurrentOfferedEmployeeID = ""
		job.OfferExpiresAt = nil
		job.OfferedEmployeeIDs = offeredList
		job.UpdatedAt = time.Now().UTC()
		u.broadcastJobUnavailable(job)
		return nil
	}

	newExpiry := time.Now().UTC().Add(60 * time.Second)
	newOfferedList := append(offeredList, nextCandidate.EmployeeID)
	if err := u.store.AdvanceJobOffer(ctx, job.ID, oldOfferedID, nextCandidate.EmployeeID, &newExpiry, newOfferedList, advanceEntry); err != nil {
		return fmt.Errorf("failed to advance job offer: %w", err)
	}

	job.CurrentOfferedEmployeeID = nextCandidate.EmployeeID
	job.OfferExpiresAt = &newExpiry
	job.OfferedEmployeeIDs = newOfferedList
	job.UpdatedAt = time.Now().UTC()

	u.sendJobOfferNotification(job, nextCandidate.EmployeeID)
	return nil
}

func (u *UserService) checkCascadeOfferExpiry(ctx context.Context, job *models.Job) bool {
	if job == nil || job.Status != models.JobStatusPendingDispatch {
		return false
	}

	now := time.Now().UTC()
	if job.OfferExpiresAt != nil && !now.Before(*job.OfferExpiresAt) {
		_ = u.advanceCascade(ctx, job, "offer expired; re-offering to next courier", models.ActorRoleSystem, "")
		return true
	}

	if job.CurrentOfferedEmployeeID != "" {
		empLoc, err := u.store.GetEmployeeLocation(ctx, job.OwnerID, job.CurrentOfferedEmployeeID)
		if err != nil || empLoc == nil || now.Sub(empLoc.UpdatedAt) > EmployeeLocationFreshnessWindow {
			_ = u.advanceCascade(ctx, job, "courier location stale; re-offering to next courier", models.ActorRoleSystem, "")
			return true
		}
	}

	return false
}

func (u *UserService) startCascadeSweeper() {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-u.stopCascadeSweeper:
			return
		case <-ticker.C:
			u.sweepExpiredOffers()
		}
	}
}

func (u *UserService) sweepExpiredOffers() {
	if u.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	expiredJobs, err := u.store.GetExpiredDispatchJobs(ctx, time.Now().UTC())
	if err != nil {
		return
	}

	for _, job := range expiredJobs {
		_ = u.advanceCascade(ctx, job, "offer expired; re-offering to next courier", models.ActorRoleSystem, "")
	}
}
