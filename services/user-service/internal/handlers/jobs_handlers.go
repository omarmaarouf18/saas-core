package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/project/shared/infra/handlerutil"
	"github.com/project/user-service/internal/models"
)

// ---------------------------------------------------------------------------
// ADR-0028 v2 booking inputs: recipient, package details, address text
// ---------------------------------------------------------------------------

// validateV2BookingFields normalizes and validates the v2 and ADDR-REQUIRED
// booking inputs (ADR-0028 §2.1/§2.2/§2.7, ADDR-REQUIRED). It mutates the
// request in place — trimming, sanitizing, and dropping empty objects — and
// returns ("" "") on success, or a stable error code + client-safe message for a 400.
// When versionAtLeast210 is true (X-App-Version ≥ 2.1.0), address is required on
// both location and destination (min 5 runes). Max caps for building, floor,
// apartment, and address apply across all versions.
func validateV2BookingFields(req *models.CreateJobRequest, versionAtLeast210 ...bool) (string, string) {
	isV210 := len(versionAtLeast210) > 0 && versionAtLeast210[0]

	// Structured address text on both locations: trimmed, control
	// characters stripped, capped at 250 runes (ADR-0028 §2.2). The caller
	// guarantees req.Destination is non-nil (destination is required).
	req.Location.Address = models.SanitizeAddressText(req.Location.Address)
	req.Location.Building = models.SanitizeAddressText(req.Location.Building)
	req.Location.Floor = models.SanitizeAddressText(req.Location.Floor)
	req.Location.Apartment = models.SanitizeAddressText(req.Location.Apartment)

	req.Destination.Address = models.SanitizeAddressText(req.Destination.Address)
	req.Destination.Building = models.SanitizeAddressText(req.Destination.Building)
	req.Destination.Floor = models.SanitizeAddressText(req.Destination.Floor)
	req.Destination.Apartment = models.SanitizeAddressText(req.Destination.Apartment)

	// Always (any version): enforce max caps for building / floor / apartment.
	if len([]rune(req.Location.Building)) > models.MaxBuildingLength {
		return "building_too_long", "location.building must be at most " +
			fmt.Sprintf("%d", models.MaxBuildingLength) + " characters"
	}
	if len([]rune(req.Destination.Building)) > models.MaxBuildingLength {
		return "building_too_long", "destination.building must be at most " +
			fmt.Sprintf("%d", models.MaxBuildingLength) + " characters"
	}

	if len([]rune(req.Location.Floor)) > models.MaxFloorLength {
		return "floor_too_long", "location.floor must be at most " +
			fmt.Sprintf("%d", models.MaxFloorLength) + " characters"
	}
	if len([]rune(req.Destination.Floor)) > models.MaxFloorLength {
		return "floor_too_long", "destination.floor must be at most " +
			fmt.Sprintf("%d", models.MaxFloorLength) + " characters"
	}

	if len([]rune(req.Location.Apartment)) > models.MaxApartmentLength {
		return "apartment_too_long", "location.apartment must be at most " +
			fmt.Sprintf("%d", models.MaxApartmentLength) + " characters"
	}
	if len([]rune(req.Destination.Apartment)) > models.MaxApartmentLength {
		return "apartment_too_long", "destination.apartment must be at most " +
			fmt.Sprintf("%d", models.MaxApartmentLength) + " characters"
	}

	// Always (any version): enforce max caps for address.
	if len([]rune(req.Location.Address)) > models.MaxAddressLength {
		return "address_too_long", "location.address must be at most " +
			fmt.Sprintf("%d", models.MaxAddressLength) + " characters"
	}
	if len([]rune(req.Destination.Address)) > models.MaxAddressLength {
		return "address_too_long", "destination.address must be at most " +
			fmt.Sprintf("%d", models.MaxAddressLength) + " characters"
	}

	// Only for ≥ 2.1.0: if location.address or destination.address is empty after sanitizing,
	// return 400 address_required and name the field. If under 5 runes, return 400 address_too_short.
	if isV210 {
		if req.Location.Address == "" {
			return "address_required", "location.address is required"
		}
		if len([]rune(req.Location.Address)) < models.MinAddressLength {
			return "address_too_short", "location.address must be at least " +
				fmt.Sprintf("%d", models.MinAddressLength) + " characters"
		}
		if req.Destination.Address == "" {
			return "address_required", "destination.address is required"
		}
		if len([]rune(req.Destination.Address)) < models.MinAddressLength {
			return "address_too_short", "destination.address must be at least " +
				fmt.Sprintf("%d", models.MinAddressLength) + " characters"
		}
	}

	if req.Recipient != nil {
		r := req.Recipient
		r.Name = strings.TrimSpace(r.Name)
		r.Phone = strings.TrimSpace(r.Phone)
		r.Notes = strings.TrimSpace(r.Notes)
		if len([]rune(r.Name)) > models.MaxRecipientNameLength {
			return "recipient_name_too_long", fmt.Sprintf("recipient name must be at most %d characters", models.MaxRecipientNameLength)
		}
		if r.Phone != "" && !models.ValidRecipientPhone(r.Phone) {
			return "recipient_phone_invalid", "recipient phone must be an Egyptian mobile or E.164 number"
		}
		if len([]rune(r.Notes)) > models.MaxRecipientNotesLen {
			return "recipient_notes_too_long", fmt.Sprintf("recipient notes must be at most %d characters", models.MaxRecipientNotesLen)
		}
		// Whitespace-only recipient payloads normalize to absent.
		if r.Name == "" && r.Phone == "" && r.Notes == "" {
			req.Recipient = nil
		}
	}

	if req.PackageDetails != nil {
		p := req.PackageDetails
		p.Size = strings.ToLower(strings.TrimSpace(p.Size))
		p.Notes = strings.TrimSpace(p.Notes)
		if !models.ValidPackageSize(p.Size) {
			return "package_size_invalid", "package size, when provided, must be small, medium, or large"
		}
		if len([]rune(p.Notes)) > models.MaxPackageNotesLen {
			return "package_notes_too_long", fmt.Sprintf("package notes must be at most %d characters", models.MaxPackageNotesLen)
		}
		if p.Size == "" && p.Notes == "" {
			req.PackageDetails = nil
		}
	}

	return "", ""
}

// v2InitialStatusHistory builds the first, server-generated status_history
// entry recorded at booking creation (ADR-0028 §2.3): the job's initial
// status, the customer actor, and a plain creation reason. Never accepted
// from client input.
func v2InitialStatusHistory(status models.JobStatus, at time.Time) []models.JobStatusHistoryEntry {
	return []models.JobStatusHistoryEntry{{
		Status:    status,
		At:        at,
		ActorRole: models.ActorRoleCustomer,
		Reason:    "job created",
	}}
}

// ---------------------------------------------------------------------------
// POST /users/jobs/track — with escrow locking
// ---------------------------------------------------------------------------

func (u *UserService) TrackJob(w http.ResponseWriter, r *http.Request) {
	ip := handlerutil.GetIP(r)
	if limited, remaining := u.trackLimiter.CheckAndRecord(ip); limited {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many requests, locked out for %.0f seconds", remaining.Seconds()),
		})
		return
	}

	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}
	var req models.CreateJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}
	if req.OwnerToken != "" {
		req.OwnerID = req.OwnerToken
	}
	if req.EmployeeToken != "" {
		req.EmployeeID = req.EmployeeToken
	}
	if req.UserToken != "" {
		req.UserID = req.UserToken
	}
	if req.ServiceID == "" || req.UserID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "service_id and user_id are required"})
		return
	}

	if !isValidCoordinate(req.Location.Latitude, req.Location.Longitude) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "invalid_coordinates",
			"message": "Latitude must be between -90 and 90, and Longitude must be between -180 and 180",
		})
		return
	}

	if req.Destination == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "invalid_coordinates",
			"message": "destination is required",
		})
		return
	}

	if !isValidCoordinate(req.Destination.Latitude, req.Destination.Longitude) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "invalid_coordinates",
			"message": "Destination Latitude must be between -90 and 90, and Longitude must be between -180 and 180",
		})
		return
	}

	// Option C: optional landmark notes ride on the locations. Free text,
	// never validated as an address — only trimmed and length-capped.
	// Checked here (before any employee/KYC/escrow work) so an over-long
	// note fails fast with a field-specific error, not a booking failure.
	req.Location.AddressNote = strings.TrimSpace(req.Location.AddressNote)
	req.Destination.AddressNote = strings.TrimSpace(req.Destination.AddressNote)
	if len([]rune(req.Location.AddressNote)) > models.MaxAddressNoteLength ||
		len([]rune(req.Destination.AddressNote)) > models.MaxAddressNoteLength {
		msg := fmt.Sprintf("address note must be at most %d characters", models.MaxAddressNoteLength)
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   msg,
			"code":    "address_note_too_long",
			"message": msg,
		})
		return
	}

	// ADR-0028 and ADDR-REQUIRED: structured address text, recipient, and package details.
	// For app version ≥ 2.1.0, address is required on pickup and destination (min 5 runes).
	// A present-but-invalid value fails fast with a stable field-specific error before any
	// employee/KYC/escrow work, exactly like the address-note gate above.
	if code, msg := validateV2BookingFields(&req, isAtLeastAppVersion210(r)); code != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   msg,
			"code":    code,
			"message": msg,
		})
		return
	}

	// 1. Resolve owner token if provided
	var resolvedOwnerID string
	var hasOwnerToken bool
	if req.OwnerID != "" {
		var err error
		resolvedOwnerID, err = resolveTokenWithRole(req.OwnerID, "owner")
		if err != nil {
			if strings.Contains(err.Error(), "role mismatch") {
				writeRoleMismatch(w, r, err)
				return
			}
			handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
			return
		}
		hasOwnerToken = true
	}

	// 2. Verify customer user token
	resolvedUserID, err := resolveTokenWithRole(req.UserID, "user", "customer")
	if err != nil {
		if strings.Contains(err.Error(), "role mismatch") {
			writeRoleMismatch(w, r, err)
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
		return
	}
	req.UserID = resolvedUserID

	// ADR-0024: reject bookings against a closed tenant before any
	// employee/KYC/escrow work begins (owner-token path: tenant from JWT).
	if hasOwnerToken {
		if u.rejectIfTenantClosed(w, r, resolvedOwnerID, resolvedUserID) {
			return
		}
	}

	// Idempotency replay check. Deliberately runs only AFTER the caller's
	// identity has been resolved from a signed JWT, and keys are namespaced
	// per user ("idempotency:job:<userID>:<key>") so a known or guessed
	// idempotency key can never disclose another user's job record.
	idempotencyKey := r.Header.Get("Idempotency-Key")
	if idempotencyKey == "" {
		idempotencyKey = r.Header.Get("X-Idempotency-Key")
	}
	if idempotencyKey == "" {
		idempotencyKey = req.IdempotencyKey
	}

	// Atomic reservation closes the concurrent-duplicate race: two requests
	// sharing a key can no longer both miss the replay check and both create
	// funded jobs. The loser replays (200) or receives an explicit in-progress
	// conflict (409).
	replayJobID, conflict := u.reserveIdempotencyKey(resolvedUserID, idempotencyKey)
	if replayJobID != "" {
		existingJob := u.store.GetJob(r.Context(), replayJobID)
		if existingJob != nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"message":         "job tracking record already created (idempotent response)",
				"job":             existingJob,
				"idempotency_key": idempotencyKey,
			})
			return
		}
	}
	if conflict {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error":   "duplicate_request_in_progress",
			"message": "An identical request is still being processed; retry shortly.",
		})
		return
	}

	// From here on, this request holds a pending reservation (when Redis and
	// a key are present). One deferred guard releases it unless a job was
	// actually persisted, so every validation-failure exit below frees the
	// slot for legitimate retries without per-exit bookkeeping.
	jobRecorded := false
	defer func() {
		if idempotencyKey != "" && u.rdb != nil && !jobRecorded {
			u.releaseIdempotencyReservation(resolvedUserID, idempotencyKey)
		}
	}()

	ctx := r.Context()
	var svc *models.Service

	// 3. Securely look up the service from database if owner token was not provided
	if !hasOwnerToken {
		svc = u.store.GetServiceByID(ctx, req.ServiceID)
		if svc == nil || svc.OwnerClosed {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "service not found"})
			return
		}
		if u.rejectIfServiceHidden(w, svc, req.UserID) {
			return
		}
		resolvedOwnerID = svc.TenantID
	}
	req.OwnerID = resolvedOwnerID

	// ADR-0024: same closed-tenant gate for the service-lookup path
	// (tenant derived from the service record instead of an owner token).
	if !hasOwnerToken {
		if u.rejectIfTenantClosed(w, r, resolvedOwnerID, req.UserID) {
			return
		}
	}

	// ADR-0025: hours gate for the service-lookup path (svc already loaded).
	// Runs before employee verification, payment validation, KYC, dispatch,
	// and escrow work — mirroring the ADR-0024 gate above.
	if !hasOwnerToken {
		if u.rejectIfHoursClosed(w, r, svc, req.UserID) {
			return
		}
	}

	// 4. Verify assigned employee is active, has employee role, and belongs to this owner's tenant
	if req.EmployeeID != "" {
		resolvedEmployeeID, err := resolveTokenWithRole(req.EmployeeID, "employee")
		if err != nil {
			if strings.Contains(err.Error(), "role mismatch") {
				writeRoleMismatch(w, r, err)
				return
			}
			handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
			return
		}
		req.EmployeeID = resolvedEmployeeID

		// Verify assigned employee is active, has employee role, and belongs to this owner's tenant
		ok, err := u.verifyEmployeeAssignment(req.EmployeeID, resolvedOwnerID)
		if err != nil {
			if errors.Is(err, ErrServiceUnavailable) {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "auth service unavailable"})
				return
			}
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "employee not found or status lookup failed"})
			return
		}
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "employee is not active, not an employee, or does not belong to this owner's tenant"})
			return
		}
	}

	req.PaymentMethod = strings.ToLower(strings.TrimSpace(req.PaymentMethod))
	if req.PaymentMethod == "" {
		req.PaymentMethod = "cod"
	}
	// PAY-COD-ONLY: with digital payments off, anything but COD is refused
	// before any job is created (no "unfunded" wallet job).
	if req.PaymentMethod != "cod" && !u.digitalPaymentsAvailable() {
		writePaymentMethodUnavailable(w, "only cash on delivery (cod) is available")
		return
	}
	if req.PaymentMethod != "cod" && req.PaymentMethod != "wallet" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid payment_method: must be 'cod' or 'wallet'",
		})
		return
	}

	// 5. Verify owner exists and has approved KYC
	owner, err := u.fetchOwnerAccount(ctx, req.OwnerID)
	if err != nil {
		log.Printf("[KYC BLOCKED/ERROR] Failed KYC check for owner %s: %v", req.OwnerID, err)
		if errors.Is(err, ErrServiceUnavailable) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error":   "service_unavailable",
				"message": "Authentication service is temporarily unavailable. Please try again later.",
			})
			return
		}
		handlerutil.ShipSecurityEvent(ctx, "KYC_BLOCKED_ERROR", "user-service", req.OwnerID, req.OwnerID, fmt.Sprintf("failed KYC check: %v", err), handlerutil.GetClientIP(r))
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "action blocked: unable to verify owner KYC status",
		})
		return
	}
	// Not the customer's business why: the same answer as for a hidden service.
	if owner.Suspended {
		log.Printf("[USER] Booking rejected: owner %s is suspended (actor %s)", req.OwnerID, req.UserID)
		writeServiceNotOffered(w)
		return
	}
	kycStatus := owner.KYCStatus
	if kycStatus != "approved" {
		log.Printf("[KYC BLOCKED] Owner %s attempted to track job, but KYC status is %q", req.OwnerID, kycStatus)
		handlerutil.ShipSecurityEvent(ctx, "KYC_BLOCKED", "user-service", req.OwnerID, req.OwnerID, fmt.Sprintf("attempted to track job, KYC status is %s", kycStatus), handlerutil.GetClientIP(r))
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "action blocked: owner KYC approval is pending",
		})
		return
	}

	// 6. Look up service if not already loaded (when owner token was provided)
	if svc == nil {
		svc = u.store.GetServiceByID(ctx, req.ServiceID)
		if svc == nil || svc.OwnerClosed {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "service not found"})
			return
		}
	}

	// 7. Security cross-check: the verified owner must own the service being booked
	if hasOwnerToken && resolvedOwnerID != svc.TenantID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "action blocked: owner ID does not match service tenant"})
		return
	}

	// The lookup path checked this in step 3.
	if hasOwnerToken && u.rejectIfServiceHidden(w, svc, req.UserID) {
		return
	}

	// ADR-0025: hours gate for the owner-token path. svc is only guaranteed
	// loaded here (step 6 above), i.e. after the KYC check — unavoidable
	// without reordering the lookup flow, and still before all dispatch and
	// escrow work. The lookup path above runs strictly earlier.
	if hasOwnerToken {
		if u.rejectIfHoursClosed(w, r, svc, req.UserID) {
			return
		}
	}

	// 8. Auto-dispatch sequential cascade or verify assigned employee location
	if req.EmployeeID == "" {
		// Sequential cascade: find the nearest available candidate courier
		candidate, err := u.findNextAvailableEmployee(ctx, resolvedOwnerID, req.Location, nil)
		if err != nil && !errors.Is(err, ErrNoCouriersAvailable) {
			if errors.Is(err, ErrServiceUnavailable) {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "auth service unavailable"})
				return
			}
			log.Printf("[USER] Error querying couriers for owner %s: %v", resolvedOwnerID, err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to dispatch courier"})
			return
		}

		now := time.Now().UTC()
		var initialStatus models.JobStatus
		var currentOfferedID string
		var offerExpiresAt *time.Time
		var offeredIDs []string

		if candidate == nil || errors.Is(err, ErrNoCouriersAvailable) {
			initialStatus = models.JobStatusUnavailable
		} else {
			initialStatus = models.JobStatusPendingDispatch
			currentOfferedID = candidate.EmployeeID
			exp := now.Add(60 * time.Second)
			offerExpiresAt = &exp
			offeredIDs = []string{candidate.EmployeeID}
		}

		// The bounds are the ones of the direct path and of propose-price. The
		// courier is not known yet, but the fare depends on the trip only, so
		// it can be checked here, before a courier is offered the job. Only
		// transport jobs negotiate; elsewhere the field is ignored.
		var proposedPrice *float64
		var proposedBy string
		negotiates := req.ProposedPrice != nil && svc.Category == "transport"
		// The offered courier sees the fare and the trip before answering.
		// BookedDistance, SuggestedPrice and escrow still wait for acceptance.
		var tp TripPrice
		if negotiates || initialStatus == models.JobStatusPendingDispatch {
			tp = u.priceTrip(ctx, svc, req.Location, *req.Destination)
		}
		if negotiates {
			pp := roundMoney(*req.ProposedPrice)
			if !models.ValidPriceProposal(tp.Price, pp) {
				writeJSON(w, http.StatusBadRequest, map[string]string{
					"error":   "invalid_proposed_price",
					"message": "proposed_price must be between 50% and 150% of the suggested price",
				})
				return
			}
			proposedPrice = &pp
			proposedBy = "customer"
		}

		customerName := u.fetchUserName(ctx, req.UserID)
		job := &models.Job{
			ID:                       generateID(),
			OwnerID:                  req.OwnerID,
			EmployeeID:               "",
			UserID:                   req.UserID,
			CustomerName:             customerName,
			ServiceID:                req.ServiceID,
			Status:                   initialStatus,
			Location:                 req.Location,
			Destination:              *req.Destination,
			PaymentMethod:            req.PaymentMethod,
			BookedDistance:           0,
			AssignedEmployeeLocation: nil,
			ProposedPrice:            proposedPrice,
			ProposedBy:               proposedBy,
			CurrentOfferedEmployeeID: currentOfferedID,
			OfferExpiresAt:           offerExpiresAt,
			OfferedEmployeeIDs:       offeredIDs,
			Recipient:                req.Recipient,
			PackageDetails:           req.PackageDetails,
			StatusHistory:            v2InitialStatusHistory(initialStatus, now),
			CreatedAt:                now,
			UpdatedAt:                now,
		}

		if tp.DistanceSource != "" {
			job.TripPrice = tp.Price
			job.DistanceKM = &tp.DistanceKM
			job.DurationMin = &tp.DurationMin
			job.DistanceSource = tp.DistanceSource
		}

		if err := u.store.CreateJob(ctx, job); err != nil {
			if strings.Contains(err.Error(), "already exists") {
				handlerutil.WriteSafeError(w, r, http.StatusConflict, handlerutil.ErrCodeConflict, "job already exists", err)
				return
			}
			handlerutil.WriteSafeError(w, r, http.StatusConflict, handlerutil.ErrCodeConflict, "job could not be created", err)
			return
		}

		jobRecorded = true
		u.saveJobRoute(ctx, job, tp)
		u.saveIdempotencyKey(resolvedUserID, idempotencyKey, job.ID)
		u.notifyOwnerJobBooked(job)

		if initialStatus == models.JobStatusPendingDispatch {
			u.sendJobOfferNotification(job, currentOfferedID)
			writeJSON(w, http.StatusCreated, map[string]any{
				"message": "job tracking record created, cascade dispatch in progress",
				"job":     job,
			})
			return
		}

		// Unavailable status response (exhausted cascade / zero couriers)
		u.broadcastJobUnavailable(job)
		writeJSON(w, http.StatusCreated, map[string]any{
			"message": "all couriers are currently busy",
			"job":     job,
		})
		return
	}

	// Direct assignment path: verify pre-assigned employee location
	var empLoc *models.EmployeeLocation
	if u.store != nil {
		empLoc, err = u.store.GetEmployeeLocation(ctx, resolvedOwnerID, req.EmployeeID)
		if err != nil {
			log.Printf("[USER] Failed to query employee location for %s: %v", req.EmployeeID, err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to query employee location"})
			return
		}
	}
	if empLoc == nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
			"error":   "employee_location_unavailable",
			"message": "The assigned employee has no recent location ping.",
		})
		return
	}

	// Calculate ride cost: base_price + (distance × price_per_km) based on trip road distance (pickup to destination).
	tp := u.priceTrip(ctx, svc, req.Location, *req.Destination)
	dist := tp.DistanceKM
	escrowAmount := tp.Price
	distCopy := tp.DistanceKM
	durCopy := tp.DurationMin

	isTransport := svc.Category == "transport"
	now := time.Now().UTC()

	var suggestedPrice float64
	var proposedPrice *float64
	var proposedBy string
	var expiresAt *time.Time

	initialStatus := models.JobStatusPending

	if isTransport {
		suggestedPrice = escrowAmount
		initialStatus = models.JobStatusAwaitingPriceResponse

		if req.ProposedPrice != nil {
			pp := roundMoney(*req.ProposedPrice)
			req.ProposedPrice = &pp
			if !models.ValidPriceProposal(suggestedPrice, pp) {
				writeJSON(w, http.StatusBadRequest, map[string]string{
					"error":   "invalid_proposed_price",
					"message": "proposed_price must be between 50% and 150% of the suggested price",
				})
				return
			}
			proposedPrice = req.ProposedPrice
			proposedBy = "customer"
			exp := now.Add(5 * time.Minute)
			expiresAt = &exp
		}
	}

	assignedLoc := models.Location{
		Latitude:  empLoc.Latitude,
		Longitude: empLoc.Longitude,
	}
	customerName := u.fetchUserName(ctx, req.UserID)
	job := &models.Job{
		ID: generateID(), OwnerID: req.OwnerID, EmployeeID: req.EmployeeID,
		UserID:                   req.UserID,
		CustomerName:             customerName,
		ServiceID:                req.ServiceID,
		Status:                   initialStatus,
		Location:                 req.Location,
		Destination:              *req.Destination,
		PaymentMethod:            req.PaymentMethod,
		BookedDistance:           dist,
		DistanceKM:               &distCopy,
		DurationMin:              &durCopy,
		DistanceSource:           tp.DistanceSource,
		TripPrice:                tp.Price,
		AssignedEmployeeLocation: &assignedLoc,
		Recipient:                req.Recipient,
		PackageDetails:           req.PackageDetails,
		StatusHistory:            v2InitialStatusHistory(initialStatus, now),
		CreatedAt:                now,
		UpdatedAt:                now,
	}

	if isTransport {
		job.SuggestedPrice = suggestedPrice
		job.ProposedPrice = proposedPrice
		job.ProposedBy = proposedBy
		job.PriceProposalExpiresAt = expiresAt
	}

	if err := u.store.CreateJob(ctx, job); err != nil {
		if strings.Contains(err.Error(), "already exists") {
			handlerutil.WriteSafeError(w, r, http.StatusConflict, handlerutil.ErrCodeConflict, "job already exists", err)
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusConflict, handlerutil.ErrCodeConflict, "job could not be created", err)
		return
	}

	u.saveJobRoute(ctx, job, tp)
	u.broadcastJobAlert(job, svc)
	u.notifyOwnerJobBooked(job)

	// For transport category jobs, skip escrow locking entirely during TrackJob regardless of payment method.
	if isTransport {
		log.Printf("[USER] Transport Job %s created awaiting price proposal response (suggested=%.2f)", job.ID, suggestedPrice)
		jobRecorded = true
		u.saveIdempotencyKey(resolvedUserID, idempotencyKey, job.ID)
		writeJSON(w, http.StatusCreated, map[string]any{
			"message": "job tracking record created",
			"job":     job,
		})
		return
	}

	// Lock escrow only for non-COD (or skip for COD jobs)
	if req.PaymentMethod == "cod" {
		log.Printf("[USER] Job %s created (COD payment method)", job.ID)
		// Progress to active. The activation entry rides the same atomic
		// update (ADR-0028 §2.3): the pre-assigned courier is the actor and
		// heads to the pickup point immediately (§2.9 sub_status).
		if err := u.store.UpdateJobStatus(ctx, job.ID, models.JobStatusActive, models.JobStatusHistoryEntry{
			Status:    models.JobStatusActive,
			At:        time.Now().UTC(),
			ActorRole: models.ActorRoleEmployee,
			ActorID:   req.EmployeeID,
			SubStatus: models.SubStatusHeadingToPickup,
			Reason:    "direct assignment activated (cod)",
		}); err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to activate job", err)
			return
		}
		job.Status = models.JobStatusActive
		job.UpdatedAt = time.Now().UTC()

		jobRecorded = true
		u.saveIdempotencyKey(resolvedUserID, idempotencyKey, job.ID)

		writeJSON(w, http.StatusCreated, map[string]any{
			"message":        "job tracking record created",
			"lifecycle_note": "COD, all up to date",
			"job":            job,
		})
		return
	}

	// Lock escrow for this job (e-wallet/bank card flow)
	if err := u.store.LockEscrow(ctx, req.OwnerID, job.ID, escrowAmount); err != nil {
		log.Printf("[USER] Escrow lock failed for job %s: %v", job.ID, err)
		// Job created but unfunded — still report it.
		jobRecorded = true
		u.saveIdempotencyKey(resolvedUserID, idempotencyKey, job.ID)
		writeJSON(w, http.StatusCreated, map[string]any{
			"message": "job created but escrow lock failed — deposit funds first",
			// Generic client-facing warning: the raw store error discloses the
			// owner's exact withdrawable balance to other tenants; details stay
			// in the server log line above.
			"warning": "escrow lock failed — owner must deposit funds before this booking can be funded", "job": job, "escrow_amount": escrowAmount,
		})
		return
	}

	log.Printf("[USER] Job %s created with escrow %.2f locked", job.ID, escrowAmount)

	// Persist the locked escrow amount on the job record
	if err := u.store.UpdateJobLockedEscrow(ctx, job.ID, escrowAmount); err != nil {
		log.Printf("[ERROR] failed to persist locked escrow amount for job %s: %v. Rolling back escrow lock.", job.ID, err)
		// Use context.Background() for rollback/cleanup to ensure it executes even if the request context was cancelled/timed out
		rollbackErr := u.performRollbackEscrow(context.Background(), req.OwnerID, escrowAmount)
		if rollbackErr != nil {
			log.Printf("[CRITICAL ERROR] initial escrow rollback attempt failed for owner %s (job %s): %v. Retrying rollback once...", req.OwnerID, job.ID, rollbackErr)
			// Single retry attempt (Req #3)
			rollbackErr = u.performRollbackEscrow(context.Background(), req.OwnerID, escrowAmount)
		}

		if rollbackErr != nil {
			log.Printf("[CRITICAL ERROR] failed to rollback escrow lock for owner %s (job %s): %v. Marking job for reconciliation instead of deleting.", req.OwnerID, job.ID, rollbackErr)
			note := fmt.Sprintf("Locked escrow amount: %.2f. Escrow lock rollback failed: %v", escrowAmount, rollbackErr)
			if recErr := u.store.UpdateJobReconciliation(context.Background(), job.ID, models.JobStatusEscrowReconciliationRequired, note, rollbackErr.Error(), escrowAmount, models.JobStatusHistoryEntry{
				Status:    models.JobStatusEscrowReconciliationRequired,
				At:        time.Now().UTC(),
				ActorRole: models.ActorRoleSystem,
				Reason:    "escrow persist failed during booking; funds preserved for reconciliation",
			}); recErr != nil {
				log.Printf("[CRITICAL ERROR] failed to set reconciliation status on job %s: %v", job.ID, recErr)
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error": "failed to persist locked escrow and escrow rollback failed; job preserved for reconciliation",
			})
			return
		}

		if deleteErr := u.store.DeleteJob(context.Background(), job.ID); deleteErr != nil {
			log.Printf("[ERROR] failed to delete job %s after failure: %v", job.ID, deleteErr)
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to persist locked escrow, escrow lock rolled back",
		})
		return
	}
	job.LockedEscrowAmount = escrowAmount

	// Progress to active. The activation entry rides the same atomic
	// update (ADR-0028 §2.3); the accepted courier heads to the pickup
	// point immediately (§2.9 sub_status).
	if err := u.store.UpdateJobStatus(ctx, job.ID, models.JobStatusActive, models.JobStatusHistoryEntry{
		Status:    models.JobStatusActive,
		At:        time.Now().UTC(),
		ActorRole: models.ActorRoleEmployee,
		ActorID:   req.EmployeeID,
		SubStatus: models.SubStatusHeadingToPickup,
		Reason:    "direct assignment activated (escrow locked)",
	}); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to activate job", err)
		return
	}
	job.Status = models.JobStatusActive
	job.UpdatedAt = time.Now().UTC()

	jobRecorded = true
	u.saveIdempotencyKey(resolvedUserID, idempotencyKey, job.ID)

	writeJSON(w, http.StatusCreated, map[string]any{
		"message": "job tracking record created", "lifecycle_note": "escrow locked, all up to date",
		"job": job, "escrow_locked": escrowAmount,
	})
}
