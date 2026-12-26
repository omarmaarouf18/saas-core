package handlers

import (
	"bytes"
	"cmp"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/project/shared/infra/handlerutil"
	"github.com/project/user-service/internal/models"
)

const EmployeeLocationFreshnessWindow = 5 * time.Minute

// ---------------------------------------------------------------------------
// POST /users/jobs/location/update
// ---------------------------------------------------------------------------

func (u *UserService) UpdateJobLocation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	var req struct {
		JobID          string  `json:"job_id"`
		RequesterID    string  `json:"requester_id"`
		RequesterToken string  `json:"requester_token"`
		Latitude       float64 `json:"latitude"`
		Longitude      float64 `json:"longitude"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	if req.RequesterToken != "" {
		req.RequesterID = req.RequesterToken
	}

	if req.JobID == "" || req.RequesterID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "job_id and requester_id are required"})
		return
	}

	// Authentication MUST precede the throttle reservation: reserving the
	// per-job Redis slot before verifying the caller let any unauthenticated
	// party holding a job ID continuously claim the reservation window,
	// starving the assigned employee's legitimate updates with 429s.
	resolvedRequester, err := resolveTokenWithRole(req.RequesterID, "employee", "owner")
	if err != nil {
		if strings.Contains(err.Error(), "role mismatch") {
			writeRoleMismatch(w, r, err)
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
		return
	}

	// --- ATOMIC THROTTLE RESERVATION (ENTRY GUARD) ---
	now := time.Now()
	nowMs := now.UnixNano() / int64(time.Millisecond)

	clearInFlight := func() {
		if u.rdb != nil {
			bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = u.rdb.Del(bgCtx, fmt.Sprintf("loc:inflight:%s", req.JobID)).Err()
			cancel()
		} else {
			u.locationThrottleMu.Lock()
			delete(u.locationInFlight, req.JobID)
			u.locationThrottleMu.Unlock()
		}
	}

	var lastTime time.Time
	var exists bool

	if u.rdb != nil {
		inflightKey := fmt.Sprintf("loc:inflight:%s", req.JobID)
		lastupdateKey := fmt.Sprintf("loc:lastupdate:%s", req.JobID)

		evalCtx, cancelEval := context.WithTimeout(r.Context(), 2*time.Second)
		res, err := u.rdb.Eval(evalCtx, checkLocationThrottleScript, []string{inflightKey, lastupdateKey}, MinLocationUpdateInterval.Milliseconds(), 15, nowMs).Result()
		cancelEval()
		if err != nil {
			log.Printf("[SECURITY CRITICAL] Redis error in UpdateJobLocation throttle check (FAIL CLOSED): %v for job %s", err, req.JobID)
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error":   "internal_error",
				"message": "failed to process location update throttle check",
			})
			return
		}

		resSlice, ok := res.([]interface{})
		if !ok || len(resSlice) < 2 {
			log.Printf("[SECURITY CRITICAL] Unexpected response format from location throttle script: %v for job %s", res, req.JobID)
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error":   "internal_error",
				"message": "failed to process location update throttle check",
			})
			return
		}

		code := resSlice[0].(int64)
		lastUpdateMs := resSlice[1].(int64)

		if code == 1 {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error":   "too_many_requests",
				"message": "Location update is already in progress for this job.",
			})
			return
		}
		if code == 2 {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error":   "too_many_requests",
				"message": fmt.Sprintf("Too many location updates. Minimum interval is %.0f seconds.", MinLocationUpdateInterval.Seconds()),
			})
			return
		}

		if lastUpdateMs > 0 {
			exists = true
			lastTime = time.Unix(0, lastUpdateMs*int64(time.Millisecond))
		}
	} else {
		// Fallback to in-memory maps when Redis client is nil
		code, errMsg := u.tryReserveLocationThrottleInMemory(req.JobID, now)
		if code != 0 {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error":   "too_many_requests",
				"message": errMsg,
			})
			return
		}

		u.locationThrottleMu.Lock()
		lastUpdate, ex := u.locationLastUpdate[req.JobID]
		exists = ex
		if ex {
			lastTime = lastUpdate
		}
		u.locationThrottleMu.Unlock()
	}

	if !isValidCoordinate(req.Latitude, req.Longitude) {
		clearInFlight()
		log.Printf("[SECURITY WARNING] Invalid coordinates detected for job %s: lat=%.6f, lon=%.6f", req.JobID, req.Latitude, req.Longitude)
		ctx := r.Context()
		var ownerID string
		if job := u.store.GetJob(ctx, req.JobID); job != nil {
			ownerID = job.OwnerID
		}
		handlerutil.ShipSecurityEvent(ctx, "INVALID_COORDINATES_DETECTED", "user-service", resolvedRequester, ownerID, fmt.Sprintf("location update rejected for job %s: coordinates out of range (lat=%.6f, lon=%.6f)", req.JobID, req.Latitude, req.Longitude), handlerutil.GetClientIP(r))
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "invalid_coordinates",
			"message": "Latitude must be between -90 and 90, and Longitude must be between -180 and 180",
		})
		return
	}

	ctx := r.Context()
	job := u.store.GetJob(ctx, req.JobID)
	if job == nil {
		clearInFlight()
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "job not found"})
		return
	}

	if job.EmployeeID == "" || resolvedRequester != job.EmployeeID {
		clearInFlight()
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: only the assigned employee can push location updates"})
		return
	}

	if job.Status != models.JobStatusActive {
		clearInFlight()
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "action blocked: job is not active"})
		return
	}

	// Membership tier gating
	if err := u.requireTier(ctx, job.OwnerID, models.PlanPaid); err != nil {
		clearInFlight()
		if errors.Is(err, ErrUpgradeRequired) {
			handlerutil.ShipSecurityEvent(ctx, "UPGRADE_REQUIRED", "user-service", resolvedRequester, job.OwnerID, fmt.Sprintf("location update rejected for job %s, paid subscription required", job.ID), handlerutil.GetClientIP(r))
			writeJSON(w, http.StatusPaymentRequired, map[string]string{
				"error":   "upgrade_required",
				"message": "Live location tracking requires a paid subscription.",
			})
			return
		}
		log.Printf("[USER] Subscription verification failed for owner %s: %v", job.OwnerID, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":   "internal_error",
			"message": "could not verify subscription status",
		})
		return
	}

	// Shared rejection helper for implausible speed check failures
	rejectImplausibleSpeed := func(speed float64, checkType string) {
		clearInFlight()

		log.Printf("[SECURITY WARNING] Implausible %s speed detected for job %s: %.2f km/h", checkType, job.ID, speed)
		handlerutil.ShipSecurityEvent(ctx, "IMPLAUSIBLE_SPEED_DETECTED", "user-service", resolvedRequester, job.OwnerID, fmt.Sprintf("location update rejected for job %s: %s speed %.2f km/h exceeds limit", job.ID, checkType, speed), handlerutil.GetClientIP(r))
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "implausible_speed",
			"message": "Location update rejected: implausible speed detected.",
		})
	}

	// 1. Per-step speed/plausibility check
	prevLat := job.Location.Latitude
	prevLon := job.Location.Longitude
	if job.CurrentLocation != nil {
		prevLat = job.CurrentLocation.Latitude
		prevLon = job.CurrentLocation.Longitude
	}

	dist := haversineKm(req.Latitude, req.Longitude, prevLat, prevLon)
	if !exists {
		lastTime = job.CreatedAt
	}
	timeDiff := now.Sub(lastTime)
	hours := timeDiff.Hours()
	if hours > 0 && dist > 0.001 {
		speed := dist / hours
		if speed > MaxReasonableSpeedKmh {
			rejectImplausibleSpeed(speed, "step")
			return
		}
	}

	// 2. Cumulative route speed check (sum of Haversine distances across all waypoints)
	var cumDist float64
	pts := make([]models.Location, 0, len(job.Waypoints)+2)
	pts = append(pts, job.Location)
	pts = append(pts, job.Waypoints...)
	pts = append(pts, models.Location{Latitude: req.Latitude, Longitude: req.Longitude})

	for i := 0; i < len(pts)-1; i++ {
		cumDist += haversineKm(pts[i+1].Latitude, pts[i+1].Longitude, pts[i].Latitude, pts[i].Longitude)
	}

	totalTimeDiff := now.Sub(job.CreatedAt)
	totalHours := totalTimeDiff.Hours()
	if totalHours > 0 && cumDist > 0.001 {
		cumSpeed := cumDist / totalHours
		if cumSpeed > MaxReasonableSpeedKmh {
			rejectImplausibleSpeed(cumSpeed, "cumulative")
			return
		}
	}

	// Call the test hook if configured
	if u.updateJobLocationBeforeWriteHook != nil {
		u.updateJobLocationBeforeWriteHook(ctx)
	}

	// Update in the store
	if err := u.store.UpdateJobLocation(ctx, req.JobID, req.Latitude, req.Longitude); err != nil {
		clearInFlight()

		log.Printf("[USER] Failed to update location for job %s: %v", req.JobID, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":   "internal_error",
			"message": "failed to update location",
		})
		return
	}

	_ = u.store.UpsertEmployeeLocation(ctx, &models.EmployeeLocation{
		TenantID:   job.OwnerID,
		EmployeeID: job.EmployeeID,
		Latitude:   req.Latitude,
		Longitude:  req.Longitude,
		UpdatedAt:  now,
	})

	// Commit the real timestamp and release the reservation
	if u.rdb != nil {
		bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		pipe := u.rdb.Pipeline()
		pipe.Del(bgCtx, fmt.Sprintf("loc:inflight:%s", job.ID))
		pipe.Set(bgCtx, fmt.Sprintf("loc:lastupdate:%s", job.ID), fmt.Sprintf("%d", nowMs), 300*time.Second)
		_, _ = pipe.Exec(bgCtx)
		cancel()
	} else {
		u.locationThrottleMu.Lock()
		u.locationLastUpdate[job.ID] = time.Now()
		delete(u.locationInFlight, job.ID)
		u.locationThrottleMu.Unlock()
	}

	// Call chat-service to broadcast to BOTH job and fleet channels
	go func() {
		channels := []string{"job:" + job.ID}
		if job.OwnerID != "" {
			channels = append(channels, "fleet:"+job.OwnerID)
		}

		broadcastURL := fmt.Sprintf("%s/chat/internal/broadcast-location", u.chatServiceURL)
		for _, ch := range channels {
			payload := map[string]any{
				"channel":     ch,
				"latitude":    req.Latitude,
				"longitude":   req.Longitude,
				"employee_id": job.EmployeeID,
			}
			bodyBytes, err := json.Marshal(payload)
			if err != nil {
				log.Printf("[USER] Location broadcast error (marshal) for channel %s: %v", ch, err)
				continue
			}

			// #nosec G704 //nolint:gosec -- broadcastURL is constructed from internal service config
			broadcastReq, err := http.NewRequest("POST", broadcastURL, bytes.NewReader(bodyBytes))
			if err != nil {
				log.Printf("[USER] Location broadcast error (request build) for channel %s: %v", ch, err)
				continue
			}
			broadcastReq.Header.Set("Content-Type", "application/json")
			broadcastReq.Header.Set("X-Internal-Token", u.internalServiceToken)

			resp, err := u.chatClient.Do(broadcastReq)
			if err != nil {
				log.Printf("[USER] Location broadcast error (call chat-service) for channel %s: %v", ch, err)
				continue
			}
			_ = resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				log.Printf("[USER] Location broadcast failed for channel %s with status %d", ch, resp.StatusCode)
			}
		}
	}()

	writeJSON(w, http.StatusOK, map[string]string{"status": "success", "message": "location updated"})
}

// ---------------------------------------------------------------------------
// POST /users/employee/location — Employee standalone availability location ping
// ---------------------------------------------------------------------------

func (u *UserService) UpdateEmployeeLocation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	var req models.EmployeeLocationPingRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	tokenStr := req.RequesterToken
	if tokenStr == "" {
		tokenStr = req.RequesterID
	}
	if tokenStr == "" {
		authHeader := r.Header.Get("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			tokenStr = strings.TrimPrefix(authHeader, "Bearer ")
		}
	}
	if tokenStr == "" {
		tokenStr = r.Header.Get("X-Requester-Token")
	}

	if tokenStr == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing employee token"})
		return
	}

	claims, err := resolveClaims(tokenStr)
	if err != nil {
		if strings.Contains(err.Error(), "role mismatch") {
			writeRoleMismatch(w, r, err)
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
		return
	}

	if claims.Role != "employee" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "only employees can report availability location"})
		return
	}

	employeeID := claims.UserID
	tenantID := claims.TenantID
	if tenantID == "" {
		tenantID = employeeID
	}

	// F-04: Verify employee assignment and ensure the tenant owner is active and not suspended
	validAssignment, err := u.verifyEmployeeAssignment(employeeID, tenantID)
	if err != nil {
		if errors.Is(err, ErrServiceUnavailable) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error":   "service_unavailable",
				"message": "Authentication service is temporarily unavailable. Please try again later.",
			})
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusForbidden, handlerutil.ErrCodeUnauthorized, "employee verification failed", err)
		return
	}
	if !validAssignment {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "employee is not assigned to an active tenant or tenant is suspended"})
		return
	}

	if !isValidCoordinate(req.Latitude, req.Longitude) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "invalid_coordinates",
			"message": "Latitude must be between -90 and 90, and Longitude must be between -180 and 180",
		})
		return
	}

	now := time.Now().UTC()
	nowMs := now.UnixNano() / int64(time.Millisecond)

	clearInFlight := func() {
		if u.rdb != nil {
			bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = u.rdb.Del(bgCtx, fmt.Sprintf("loc:inflight:emp:%s", employeeID)).Err()
			cancel()
		} else {
			u.locationThrottleMu.Lock()
			delete(u.locationInFlight, "emp:"+employeeID)
			u.locationThrottleMu.Unlock()
		}
	}

	var lastTime time.Time
	var exists bool

	if u.rdb != nil {
		inflightKey := fmt.Sprintf("loc:inflight:emp:%s", employeeID)
		lastupdateKey := fmt.Sprintf("loc:lastupdate:emp:%s", employeeID)

		evalCtx, cancelEval := context.WithTimeout(r.Context(), 2*time.Second)
		res, err := u.rdb.Eval(evalCtx, checkLocationThrottleScript, []string{inflightKey, lastupdateKey}, MinLocationUpdateInterval.Milliseconds(), 15, nowMs).Result()
		cancelEval()
		if err != nil {
			log.Printf("[SECURITY CRITICAL] Redis error in UpdateEmployeeLocation throttle check: %v for emp %s", err, employeeID)
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error":   "internal_error",
				"message": "failed to process location update throttle check",
			})
			return
		}

		resSlice, ok := res.([]interface{})
		if !ok || len(resSlice) < 2 {
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error":   "internal_error",
				"message": "failed to process location update throttle check",
			})
			return
		}

		code := resSlice[0].(int64)
		lastUpdateMs := resSlice[1].(int64)

		if code == 1 {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error":   "too_many_requests",
				"message": "Location update is already in progress.",
			})
			return
		}
		if code == 2 {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error":   "too_many_requests",
				"message": fmt.Sprintf("Too many location updates. Minimum interval is %.0f seconds.", MinLocationUpdateInterval.Seconds()),
			})
			return
		}
		if lastUpdateMs > 0 {
			exists = true
			lastTime = time.Unix(0, lastUpdateMs*int64(time.Millisecond))
		}
	} else {
		u.locationThrottleMu.Lock()
		if u.locationInFlight["emp:"+employeeID] {
			u.locationThrottleMu.Unlock()
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error":   "too_many_requests",
				"message": "Location update is already in progress.",
			})
			return
		}
		if lastUpdate, ex := u.locationLastUpdate["emp:"+employeeID]; ex {
			if now.Sub(lastUpdate) < MinLocationUpdateInterval {
				u.locationThrottleMu.Unlock()
				writeJSON(w, http.StatusTooManyRequests, map[string]string{
					"error":   "too_many_requests",
					"message": fmt.Sprintf("Too many location updates. Minimum interval is %.0f seconds.", MinLocationUpdateInterval.Seconds()),
				})
				return
			}
			exists = true
			lastTime = lastUpdate
		}
		u.locationInFlight["emp:"+employeeID] = true
		u.locationThrottleMu.Unlock()
	}

	// Speed plausibility check against previous known location
	prevLoc, err := u.store.GetEmployeeLocation(r.Context(), tenantID, employeeID)
	if err != nil {
		clearInFlight()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to query prior location"})
		return
	}

	if prevLoc != nil {
		dist := haversineKm(req.Latitude, req.Longitude, prevLoc.Latitude, prevLoc.Longitude)
		checkTime := prevLoc.UpdatedAt
		if exists && lastTime.After(checkTime) {
			checkTime = lastTime
		}
		timeDiff := now.Sub(checkTime)
		hours := timeDiff.Hours()
		if hours > 0 && dist > 0.001 {
			speed := dist / hours
			if speed > MaxReasonableSpeedKmh {
				clearInFlight()
				log.Printf("[SECURITY WARNING] Implausible employee speed detected for %s: %.2f km/h", employeeID, speed)
				writeJSON(w, http.StatusBadRequest, map[string]string{
					"error":   "implausible_speed",
					"message": "Location update rejected: implausible speed detected.",
				})
				return
			}
		}
	}

	locRecord := &models.EmployeeLocation{
		TenantID:   tenantID,
		EmployeeID: employeeID,
		Latitude:   req.Latitude,
		Longitude:  req.Longitude,
		UpdatedAt:  now,
	}

	if err := u.store.UpsertEmployeeLocation(r.Context(), locRecord); err != nil {
		clearInFlight()
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to persist location", err)
		return
	}

	if u.rdb != nil {
		bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		pipe := u.rdb.Pipeline()
		pipe.Del(bgCtx, fmt.Sprintf("loc:inflight:emp:%s", employeeID))
		pipe.Set(bgCtx, fmt.Sprintf("loc:lastupdate:emp:%s", employeeID), fmt.Sprintf("%d", nowMs), 300*time.Second)
		_, _ = pipe.Exec(bgCtx)
		cancel()
	} else {
		u.locationThrottleMu.Lock()
		u.locationLastUpdate["emp:"+employeeID] = now
		delete(u.locationInFlight, "emp:"+employeeID)
		u.locationThrottleMu.Unlock()
	}

	// Call chat-service to broadcast to fleet channel so owners see available employees in real-time
	go func() {
		channel := "fleet:" + tenantID
		broadcastURL := fmt.Sprintf("%s/chat/internal/broadcast-location", u.chatServiceURL)
		payload := map[string]any{
			"channel":     channel,
			"latitude":    req.Latitude,
			"longitude":   req.Longitude,
			"employee_id": employeeID,
		}
		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			log.Printf("[USER] Employee location broadcast error (marshal) for channel %s: %v", channel, err)
			return
		}

		// #nosec G704 //nolint:gosec -- broadcastURL is constructed from internal service config
		broadcastReq, err := http.NewRequest("POST", broadcastURL, bytes.NewReader(bodyBytes))
		if err != nil {
			log.Printf("[USER] Employee location broadcast error (request build) for channel %s: %v", channel, err)
			return
		}
		broadcastReq.Header.Set("Content-Type", "application/json")
		broadcastReq.Header.Set("X-Internal-Token", u.internalServiceToken)

		resp, err := u.chatClient.Do(broadcastReq)
		if err != nil {
			log.Printf("[USER] Employee location broadcast error (call chat-service) for channel %s: %v", channel, err)
			return
		}
		_ = resp.Body.Close()
	}()

	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "success",
		"message":   "employee location updated",
		"latitude":  req.Latitude,
		"longitude": req.Longitude,
	})
}

// GetAvailableEmployees returns active, available employees reporting within EmployeeLocationFreshnessWindow.
// GET /users/employees/available
func (u *UserService) GetAvailableEmployees(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use GET"})
		return
	}

	clientIP := handlerutil.GetClientIP(r)
	if u.availableEmployeesLimiter != nil {
		if limited, remaining := u.availableEmployeesLimiter.CheckAndRecord(clientIP); limited {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error": fmt.Sprintf("too many requests. Please try again in %.0f seconds.", remaining.Seconds()),
			})
			return
		}
	}

	isInternal := u.internalServiceToken != "" &&
		subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(u.internalServiceToken)) == 1

	var targetTenantID string
	// A customer may name any tenant, so a customer only learns roughly where
	// couriers are, never which courier.
	coarse := false

	if isInternal {
		targetTenantID = r.URL.Query().Get("tenant_id")
		if targetTenantID == "" {
			targetTenantID = r.URL.Query().Get("owner_id")
		}
		if targetTenantID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id is required"})
			return
		}
	} else {
		tokenStr := ""
		authHeader := r.Header.Get("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			tokenStr = strings.TrimPrefix(authHeader, "Bearer ")
		} else if strings.HasPrefix(authHeader, "bearer ") {
			tokenStr = strings.TrimPrefix(authHeader, "bearer ")
		}
		if tokenStr == "" {
			tokenStr = r.URL.Query().Get("owner_token")
		}
		if tokenStr == "" {
			tokenStr = r.URL.Query().Get("requester_token")
		}
		if tokenStr == "" {
			tokenStr = r.URL.Query().Get("token")
		}
		if tokenStr == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authorization token required"})
			return
		}

		claims, err := resolveClaims(tokenStr)
		if err != nil {
			if strings.Contains(err.Error(), "role mismatch") {
				writeRoleMismatch(w, r, err)
				return
			}
			handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
			return
		}

		switch claims.Role {
		case "owner":
			ownerTenantID := claims.TenantID
			if ownerTenantID == "" {
				ownerTenantID = claims.UserID
			}
			clientTenantID := r.URL.Query().Get("tenant_id")
			if clientTenantID == "" {
				clientTenantID = r.URL.Query().Get("owner_id")
			}
			if clientTenantID != "" && clientTenantID != ownerTenantID {
				// #nosec G706 //nolint:gosec -- IDs are sanitized from claims/query, log injection not possible
				log.Printf("[IDOR DETECTED] Owner %s attempted to view available employees for tenant %s", ownerTenantID, strings.ReplaceAll(strings.ReplaceAll(clientTenantID, "\n", " "), "\r", " "))
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: you are not authorized to view employees for this tenant"})
				return
			}
			targetTenantID = ownerTenantID

		case "employee":
			empTenantID := claims.TenantID
			if empTenantID == "" {
				empTenantID = claims.UserID
			}
			targetTenantID = empTenantID

		case "user", "customer":
			clientTenantID := r.URL.Query().Get("tenant_id")
			if clientTenantID == "" {
				clientTenantID = r.URL.Query().Get("owner_id")
			}
			if clientTenantID == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id is required"})
				return
			}
			targetTenantID = clientTenantID
			coarse = true

		default:
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: invalid role"})
			return
		}
	}

	ctx := r.Context()
	locations, err := u.store.GetFreshEmployeeLocations(ctx, targetTenantID, EmployeeLocationFreshnessWindow)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to query employee locations", err)
		return
	}
	if locations == nil {
		locations = []models.EmployeeLocation{}
	}
	if coarse {
		locations = coarseLocations(locations)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"count":     len(locations),
		"tenant_id": targetTenantID,
		"employees": locations,
	})
}

// coarseLocations is what a customer sees of a tenant's available couriers:
// the same list shape without courier and job ids, positions rounded to 0.01
// degree (about 1 km) and times to the minute. The result is ordered by
// position, so the order does not tell couriers apart between two calls.
func coarseLocations(in []models.EmployeeLocation) []models.EmployeeLocation {
	round := func(deg float64) float64 { return math.Round(deg*100) / 100 }
	out := make([]models.EmployeeLocation, len(in))
	for i, l := range in {
		out[i] = models.EmployeeLocation{
			TenantID: l.TenantID, Latitude: round(l.Latitude), Longitude: round(l.Longitude),
			UpdatedAt: l.UpdatedAt.Truncate(time.Minute),
		}
	}
	slices.SortFunc(out, func(a, b models.EmployeeLocation) int {
		return cmp.Or(cmp.Compare(a.Latitude, b.Latitude), cmp.Compare(a.Longitude, b.Longitude), a.UpdatedAt.Compare(b.UpdatedAt))
	})
	return out
}
