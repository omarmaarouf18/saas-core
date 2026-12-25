package handlers

import (
	"context"
	"crypto/subtle"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/tlsutil"
	"github.com/project/user-service/internal/models"
)

// v2PhoneLookup memoizes per-request S2S phone reads for the ADR-0028
// §2.11 contact fields of list rows.
func (u *UserService) v2PhoneLookup(ctx context.Context, cache map[string]string, employeeID string) string {
	if employeeID == "" {
		return ""
	}
	if p, ok := cache[employeeID]; ok {
		return p
	}
	p := u.fetchUserPhone(ctx, employeeID)
	cache[employeeID] = p
	return p
}

// v2CustomerNameLookup memoizes per-request S2S customer name reads for legacy jobs
// in owner job views.
func (u *UserService) v2CustomerNameLookup(ctx context.Context, cache map[string]string, userID string) string {
	if userID == "" {
		return ""
	}
	if name, ok := cache[userID]; ok {
		return name
	}
	name := u.fetchUserName(ctx, userID)
	cache[userID] = name
	return name
}

// v2OwnerDTOWithCourierPhone / v2CustomerDTOWithCourierPhone implement the
// ADR-0028 §2.11 contact window for the job-detail endpoints: CourierPhone
// (the assigned courier's phone via S2S) appears on owner/customer dtos
// only while the job is active; the DTO's omitempty drops it otherwise.
func v2OwnerDTOWithCourierPhone(u *UserService, ctx context.Context, j *models.Job) models.OwnerJobResponse {
	dto := models.NewOwnerJobResponse(j)
	if dto.CustomerName == "" && j.UserID != "" {
		dto.CustomerName = u.fetchUserName(ctx, j.UserID)
	}
	if j.Status == models.JobStatusActive && j.EmployeeID != "" {
		dto.CourierPhone = u.fetchUserPhone(ctx, j.EmployeeID)
	}
	return dto
}

func v2CustomerDTOWithCourierPhone(u *UserService, ctx context.Context, j *models.Job) models.CustomerJobResponse {
	dto := models.NewCustomerJobResponse(j)
	if j.Status == models.JobStatusActive && j.EmployeeID != "" {
		dto.CourierPhone = u.fetchUserPhone(ctx, j.EmployeeID)
	}
	return dto
}

// employeeJobDTO is NewEmployeeJobResponse plus the ADR-0028 §4.1 contact
// fallback: a booking without a recipient ("I am the recipient") names the
// customer instead. The customer's name and phone are added only for the
// assigned courier while the job is active, the same window as
// recipient.phone; an offered courier and finished jobs never get them.
func (u *UserService) employeeJobDTO(ctx context.Context, j *models.Job, courierID string) models.EmployeeJobResponse {
	dto := models.NewEmployeeJobResponse(j, courierID)
	if j == nil || j.Status != models.JobStatusActive || courierID == "" || j.EmployeeID != courierID {
		return dto
	}
	contact := models.JobRecipient{}
	if dto.Recipient != nil {
		contact = *dto.Recipient
	}
	// A named recipient without a phone stays as booked: the customer's
	// number under someone else's name would mislead the courier.
	if contact.Name != "" || contact.Phone != "" {
		return dto
	}
	contact.Name = j.CustomerName
	if contact.Name == "" {
		contact.Name = u.fetchUserName(ctx, j.UserID)
	}
	contact.Phone = u.fetchUserPhone(ctx, j.UserID)
	if contact != (models.JobRecipient{}) {
		dto.Recipient = &contact
	}
	return dto
}

// ---------------------------------------------------------------------------
// GET /users/jobs/get?id=xxx
// ---------------------------------------------------------------------------

func (u *UserService) GetJob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	// The job ID comes ONLY from `id`. The legacy `user_token` alias must NOT
	// participate in job-ID resolution: clients (e.g. Flutter map hydration)
	// send `?id=<jobID>&user_token=<JWT>`, and preferring user_token looked up
	// the JWT string as a job ID, breaking hydration with 404s.
	id := r.URL.Query().Get("id")
	if id == "" {
		requesterToken := handlerutil.BearerToken(r)
		if requesterToken == "" {
			// Deprecated fallback: ?requester_token= keeps the shipped mobile
			// app working (removal date TBD). Prefer Authorization: Bearer.
			requesterToken = r.URL.Query().Get("requester_token")
		}
		if requesterToken == "" {
			requesterToken = r.URL.Query().Get("requester_id")
		}
		if requesterToken == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id or requester_id parameter is required"})
			return
		}
		resolvedRequester, err := resolveTokenWithRole(requesterToken, "employee")
		if err != nil {
			if strings.Contains(err.Error(), "role mismatch") {
				writeRoleMismatch(w, r, err)
				return
			}
			handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
			return
		}
		// Check if a client-supplied employee_id query param exists, and validate it matches resolvedRequester
		clientEmployeeID := r.URL.Query().Get("employee_id")
		if clientEmployeeID != "" && clientEmployeeID != resolvedRequester {
			// #nosec G706 //nolint:gosec -- employee ID is sanitized, resolvedRequester is from verified JWT claims, log injection not possible
			log.Printf("[IDOR DETECTED] Requester %s tried to query jobs for employee %s", resolvedRequester, strings.ReplaceAll(strings.ReplaceAll(clientEmployeeID, "\n", " "), "\r", " "))
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: you are not authorized to view jobs for this employee"})
			return
		}
		jobs, err := u.store.GetJobsByEmployee(r.Context(), resolvedRequester)
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
			return
		}
		filtered := make([]models.EmployeeJobResponse, 0, len(jobs))
		for _, j := range jobs {
			if j.Status == models.JobStatusPendingDispatch {
				if u.checkCascadeOfferExpiry(r.Context(), j) {
					refreshed := u.store.GetJob(r.Context(), j.ID)
					if refreshed != nil && refreshed.Status == models.JobStatusPendingDispatch && refreshed.CurrentOfferedEmployeeID == resolvedRequester {
						filtered = append(filtered, u.employeeJobDTO(r.Context(), refreshed, resolvedRequester))
					}
					continue
				}
			}
			filtered = append(filtered, u.employeeJobDTO(r.Context(), j, resolvedRequester))
		}
		writeJSON(w, http.StatusOK, filtered)
		return
	}
	// 1. Internal trusted token check (empty-secret guard, QA audit Q23)
	// The weft chat service holds no internal token; its verified mTLS
	// certificate stands in for it on this route (CHAT-WEFT).
	isInternal := (u.internalServiceToken != "" &&
		subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(u.internalServiceToken)) == 1) ||
		tlsutil.PeerIs(r, tlsutil.CallerChatService)

	var (
		resolvedRequester string
		requesterRole     string
	)
	if !isInternal {
		// External client check: require requester authorization BEFORE querying DB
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
			requesterToken = r.URL.Query().Get("user_token")
		}
		if requesterToken == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "requester_id parameter or Authorization header is required"})
			return
		}
		claims, err := resolveClaims(requesterToken)
		if err != nil {
			if strings.Contains(err.Error(), "role mismatch") {
				writeRoleMismatch(w, r, err)
				return
			}
			handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
			return
		}
		if claims.Role != "owner" && claims.Role != "employee" && claims.Role != "user" && claims.Role != "customer" {
			writeRoleMismatch(w, r, fmt.Errorf("role mismatch: claim role %q not in allowed roles [owner employee user customer]", claims.Role))
			return
		}
		resolvedRequester = claims.UserID
		requesterRole = claims.Role
	}

	ctx := r.Context()
	job := u.store.GetJob(ctx, id)
	if job == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "job not found"})
		return
	}

	u.checkLazyPriceProposalExpiry(ctx, job)
	if u.checkCascadeOfferExpiry(ctx, job) {
		job = u.store.GetJob(ctx, id)
	}
	if u.checkLazyCancellationRequestExpiry(ctx, job) {
		job = u.store.GetJob(ctx, id)
	}

	if isInternal {
		writeJSON(w, http.StatusOK, job)
		return
	}

	isOfferedCourier := job.Status == models.JobStatusPendingDispatch && job.CurrentOfferedEmployeeID != "" && resolvedRequester == job.CurrentOfferedEmployeeID
	isAuthorized := resolvedRequester == job.OwnerID || resolvedRequester == job.UserID || (job.EmployeeID != "" && resolvedRequester == job.EmployeeID) || isOfferedCourier

	if !isAuthorized {
		// #nosec G706 //nolint:gosec -- IDs are from verified JWT tokens and database, log injection not possible
		log.Printf("[TENANT SCOPE BLOCKED] User %s attempted to access job %s owned by owner %s, employee %s, user %s", resolvedRequester, job.ID, job.OwnerID, job.EmployeeID, job.UserID)
		handlerutil.ShipSecurityEvent(r.Context(), "TENANT_SCOPE_BLOCKED", "user-service", resolvedRequester, job.OwnerID, fmt.Sprintf("attempted to access job %s", job.ID), handlerutil.GetClientIP(r))
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: you are not authorized to view this job"})
		return
	}

	if requesterRole == "owner" && resolvedRequester == job.OwnerID {
		writeJSON(w, http.StatusOK, v2OwnerDTOWithCourierPhone(u, ctx, job))
		return
	}
	if (requesterRole == "user" || requesterRole == "customer") && resolvedRequester == job.UserID {
		dto := v2CustomerDTOWithCourierPhone(u, ctx, job)
		dto.RoutePoints = u.jobRoutePoints(ctx, job)
		writeJSON(w, http.StatusOK, dto)
		return
	}
	if requesterRole == "employee" && ((job.EmployeeID != "" && resolvedRequester == job.EmployeeID) || isOfferedCourier) {
		dto := u.employeeJobDTO(ctx, job, resolvedRequester)
		dto.RoutePoints = u.jobRoutePoints(ctx, job)
		writeJSON(w, http.StatusOK, dto)
		return
	}

	// Fallback to relationship matching if token role did not strictly disambiguate
	if resolvedRequester == job.OwnerID {
		writeJSON(w, http.StatusOK, v2OwnerDTOWithCourierPhone(u, ctx, job))
		return
	}
	if resolvedRequester == job.UserID {
		writeJSON(w, http.StatusOK, v2CustomerDTOWithCourierPhone(u, ctx, job))
		return
	}
	if (job.EmployeeID != "" && resolvedRequester == job.EmployeeID) || isOfferedCourier {
		writeJSON(w, http.StatusOK, u.employeeJobDTO(ctx, job, resolvedRequester))
		return
	}
}

// ---------------------------------------------------------------------------
// GET /users/jobs/owner
// ---------------------------------------------------------------------------

func (u *UserService) GetOwnerJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	requesterToken := r.Header.Get("Authorization")
	if strings.HasPrefix(requesterToken, "Bearer ") {
		requesterToken = strings.TrimPrefix(requesterToken, "Bearer ")
	}
	if requesterToken == "" {
		requesterToken = r.URL.Query().Get("owner_token")
	}
	if requesterToken == "" {
		requesterToken = r.URL.Query().Get("requester_token")
	}
	if requesterToken == "" {
		requesterToken = r.URL.Query().Get("requester_id")
	}
	if requesterToken == "" {
		requesterToken = r.URL.Query().Get("owner_id")
	}
	if requesterToken == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "owner token required"})
		return
	}

	claims, err := resolveClaims(requesterToken)
	if err != nil {
		if strings.Contains(err.Error(), "role mismatch") {
			writeRoleMismatch(w, r, err)
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
		return
	}
	resolvedOwnerID := claims.UserID

	// Enforce IDOR matching if client explicitly provided an owner_id parameter
	clientOwnerID := r.URL.Query().Get("owner_id")
	if clientOwnerID != "" && clientOwnerID != resolvedOwnerID {
		// #nosec G706 //nolint:gosec -- IDs are sanitized from claims/query, log injection not possible
		log.Printf("[IDOR DETECTED] Requester %s tried to query owner jobs for %s", resolvedOwnerID, strings.ReplaceAll(strings.ReplaceAll(clientOwnerID, "\n", " "), "\r", " "))
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: you are not authorized to view jobs for this owner"})
		return
	}

	// Verify owner role
	if claims.Role != "owner" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: owner role required"})
		return
	}

	// Identity-based rate limiting (60 req/min)
	rateKey := "jobs_owner:" + resolvedOwnerID
	if limited, remaining := u.ownerJobsLimiter.CheckAndRecord(rateKey); limited {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many requests, locked out for %.0f seconds", remaining.Seconds()),
		})
		return
	}

	jobs, err := u.store.GetJobsByOwner(r.Context(), resolvedOwnerID)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}

	activeOnly := r.URL.Query().Get("active_only") == "true" || r.URL.Query().Get("filter") == "active"
	resps := make([]models.OwnerJobResponse, 0, len(jobs))
	now := time.Now()
	phoneCache := map[string]string{}
	nameCache := map[string]string{}
	for _, j := range jobs {
		if activeOnly {
			isActiveStatus := j.Status == models.JobStatusActive
			isRecentlyUpdated := !j.UpdatedAt.IsZero() && now.Sub(j.UpdatedAt) <= 15*time.Minute
			if !isActiveStatus && !isRecentlyUpdated {
				continue
			}
		}
		dto := models.NewOwnerJobResponse(j)
		if dto.CustomerName == "" && j.UserID != "" {
			dto.CustomerName = u.v2CustomerNameLookup(r.Context(), nameCache, j.UserID)
		}
		if j.Status == models.JobStatusActive && j.EmployeeID != "" {
			dto.CourierPhone = u.v2PhoneLookup(r.Context(), phoneCache, j.EmployeeID)
		}
		resps = append(resps, dto)
	}
	writeJSON(w, http.StatusOK, resps)
}

// ---------------------------------------------------------------------------
// GET /users/jobs/mine
// ---------------------------------------------------------------------------

func (u *UserService) GetCustomerJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	requesterToken := r.Header.Get("Authorization")
	if strings.HasPrefix(requesterToken, "Bearer ") {
		requesterToken = strings.TrimPrefix(requesterToken, "Bearer ")
	}
	if requesterToken == "" {
		requesterToken = r.URL.Query().Get("customer_token")
	}
	if requesterToken == "" {
		requesterToken = r.URL.Query().Get("user_token")
	}
	if requesterToken == "" {
		requesterToken = r.URL.Query().Get("requester_token")
	}
	if requesterToken == "" {
		requesterToken = r.URL.Query().Get("requester_id")
	}
	if requesterToken == "" {
		requesterToken = r.URL.Query().Get("user_id")
	}
	if requesterToken == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "user token required"})
		return
	}

	claims, err := resolveClaims(requesterToken)
	if err != nil {
		if strings.Contains(err.Error(), "role mismatch") {
			writeRoleMismatch(w, r, err)
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
		return
	}
	resolvedCustomerID := claims.UserID

	// Enforce IDOR matching if client explicitly provided a user_id parameter
	clientUserID := r.URL.Query().Get("user_id")
	if clientUserID != "" && clientUserID != resolvedCustomerID {
		// #nosec G706 //nolint:gosec -- IDs are sanitized from claims/query, log injection not possible
		log.Printf("[IDOR DETECTED] Requester %s tried to query customer jobs for %s", resolvedCustomerID, strings.ReplaceAll(strings.ReplaceAll(clientUserID, "\n", " "), "\r", " "))
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: you are not authorized to view jobs for this user"})
		return
	}

	// Verify customer role. JWTs are issued with either "user" or "customer"
	// for customer identities depending on flow; accept both aliases.
	if claims.Role != "user" && claims.Role != "customer" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: customer role required"})
		return
	}

	// Identity-based rate limiting (60 req/min)
	rateKey := "jobs_customer:" + resolvedCustomerID
	if limited, remaining := u.customerJobsLimiter.CheckAndRecord(rateKey); limited {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many requests, locked out for %.0f seconds", remaining.Seconds()),
		})
		return
	}

	jobs, err := u.store.GetJobsByCustomer(r.Context(), resolvedCustomerID)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}

	resps := make([]models.CustomerJobResponse, 0, len(jobs))
	phoneCache := map[string]string{}
	for _, j := range jobs {
		dto := models.NewCustomerJobResponse(j)
		if j.Status == models.JobStatusActive && j.EmployeeID != "" {
			dto.CourierPhone = u.v2PhoneLookup(r.Context(), phoneCache, j.EmployeeID)
		}
		resps = append(resps, dto)
	}
	writeJSON(w, http.StatusOK, resps)
}
