// Package handlers implements HTTP handlers for the auth-service.
package handlers

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/project/auth-service/internal/config"
	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/otp"
	"github.com/project/auth-service/internal/restorekey"
	"github.com/project/auth-service/internal/social"
	"github.com/project/auth-service/internal/storage"
	"github.com/project/auth-service/internal/store"
	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/jwtutil"
	"github.com/project/shared/infra/passwordpolicy"
	"github.com/project/shared/infra/resilience"
	"github.com/project/shared/infra/reviewerauth"
	"github.com/project/shared/infra/tlsutil"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"golang.org/x/crypto/bcrypt"
)

var (
	phoneRegex = regexp.MustCompile(`^\+?[0-9]{7,15}$`)
	emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
)

// shipSecurityEvent is handlerutil.ShipSecurityEvent behind a variable so
// tests can assert that fail-closed paths emit their security event.
var shipSecurityEvent = handlerutil.ShipSecurityEvent

// reRevokeAfterPersist runs a second, best-effort RevokeAllUserTokens for each
// user after a revoke-first state change has been saved (SEC-07b). The first
// revocation happens before the save, so a token minted in a later second
// but before the save landed (e.g. a login racing a freeze, reset or
// suspension) would otherwise survive. The state is already saved and the
// first revocation succeeded, so a failure here is reported as a security
// event (eventType) but does not fail the request.
func reRevokeAfterPersist(ctx context.Context, eventType, actorID, tenantID, clientIP string, userIDs ...string) {
	for _, id := range userIDs {
		// RevokeAllUserTokens already logs the Redis error; the structured
		// security event is the record here (no request-derived ID in a
		// log.Printf line, gosec G706).
		if err := jwtutil.RevokeAllUserTokens(id); err != nil {
			shipSecurityEvent(ctx, eventType, "auth-service", actorID, tenantID, fmt.Sprintf("post-save session re-revocation failed for user %s; state saved, first revocation succeeded", id), clientIP)
		}
	}
}

// waitForNextSecond blocks until the wall clock is in a later whole second
// than after, so a JWT minted afterwards has iat > after.Unix() (SEC-07c).
func waitForNextSecond(ctx context.Context, after time.Time) error {
	d := time.Until(time.Unix(after.Unix()+1, 0))
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func isValidEmail(email string) bool {
	if len(email) < 3 || len(email) > 254 {
		return false
	}
	return emailRegex.MatchString(email)
}

// Auth holds runtime dependencies for the authentication handlers.
type Auth struct {
	store                *store.MongoDB
	dispatcher           otp.OTPDispatcher
	isLocal              bool // true when APP_ENV == "local"
	limiter              *RateLimiter
	gatewaySecret        string
	internalServiceToken string
	storage              storage.Storage
	userServiceClient    *resilience.ResilienceClient
	userServiceURL       string
	notificationClient   *resilience.ResilienceClient
	notificationURL      string
	chatServiceURL       string
	gatewayInternalURL   string
	// auditClient fans GET /admin/audit out to the other services' admin
	// audit endpoints; each call also gets adminAuditSourceTimeout.
	auditClient *http.Client
	// eraseClient calls the account-erase endpoints of the other services.
	eraseClient *http.Client
	// deviceTokenStore is the narrow store capability used by the internal
	// device-token endpoint. It stays nil when the Mongo store is not
	// available, so the endpoint can answer "unavailable" instead of
	// dereferencing a nil store.
	deviceTokenStore DeviceTokenUnregisterStore
	redis            *redis.Client
	// restoreKeys checks Android restore keys; an empty RPID means off.
	restoreKeys restorekey.Verifier
	// social checks Google and Apple sign-ins; an unconfigured provider is off.
	social *social.Service
}

// NewAuth creates a new Auth handler group.
//   - s:             MongoDB-backed persistent store
//   - dispatcher:    OTPDispatcher implementation (mock for local, real for prod)
//   - cfg:           central configuration loader struct
//   - rdb:           Redis client for rate limiting
//   - storage:       local storage engine for documents
//   - storage:       local storage engine for documents
func NewAuth(s *store.MongoDB, dispatcher otp.OTPDispatcher, cfg *config.Config, rdb *redis.Client, storage storage.Storage) *Auth {
	handlerutil.InitCloudWatch(cfg.CloudWatchLogGroup)
	isLocal := strings.EqualFold(cfg.AppEnv, "local")
	if isLocal {
		log.Printf("[AUTH] ⚠ Running in LOCAL mode — OTP codes will be exposed in API responses")
	}

	var client *http.Client
	if cfg.TLSCertPath != "" && cfg.TLSKeyPath != "" && cfg.TLSCAPath != "" {
		var err error
		client, err = tlsutil.NewClient(cfg.TLSCertPath, cfg.TLSKeyPath, cfg.TLSCAPath)
		if err != nil {
			log.Fatalf("[AUTH] Failed to initialize TLS http client: %v", err)
		}
	} else {
		client = http.DefaultClient
	}

	userServiceClient := resilience.NewClient(client, "user-service", 2, 5*time.Second)
	notificationClient := resilience.NewClient(client, "notification-service", 2, 5*time.Second)

	// A typed nil (*store.MongoDB)(nil) would make the interface non-nil and
	// the first store call would panic, so the narrow store capability is
	// only wired when the store exists.
	var deviceTokenStore DeviceTokenUnregisterStore
	if s != nil {
		deviceTokenStore = s
	}

	socialSignIn, err := social.New(cfg.GoogleClientIDs, cfg.AppleSignIn)
	if err != nil {
		log.Fatalf("[AUTH] Failed to initialize social sign-in: %v", err)
	}

	return &Auth{
		store:                s,
		dispatcher:           dispatcher,
		isLocal:              isLocal,
		limiter:              NewRateLimiter(rdb),
		gatewaySecret:        cfg.GatewaySecret,
		internalServiceToken: cfg.InternalServiceToken,
		storage:              storage,
		userServiceClient:    userServiceClient,
		userServiceURL:       cfg.UserServiceURL,
		notificationClient:   notificationClient,
		notificationURL:      cfg.NotificationServiceURL,
		chatServiceURL:       cfg.ChatServiceURL,
		gatewayInternalURL:   cfg.GatewayInternalURL,
		auditClient:          &http.Client{Transport: client.Transport, Timeout: adminAuditSourceTimeout},
		eraseClient:          &http.Client{Transport: client.Transport, Timeout: accountEraseCallTimeout},
		deviceTokenStore:     deviceTokenStore,
		redis:                rdb,
		restoreKeys:          restorekey.Verifier{RPID: cfg.RestoreKeyRPID, Origins: cfg.RestoreKeyOrigins},
		social:               socialSignIn,
	}
}

// RegisterRoutes mounts all auth endpoints on the given ServeMux.
// Paths include the /auth/ prefix so they align with the gateway's
// routing: /api/v1/auth/* → auth-service → /auth/*.
func (a *Auth) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/auth/signup", a.Signup)
	mux.HandleFunc("/auth/login", a.Login)
	mux.HandleFunc("/auth/resend-otp", a.ResendOTP)
	mux.HandleFunc("/auth/verify-otp", a.VerifyOTP)
	mux.HandleFunc("/auth/forgot-password", a.ForgotPassword)
	mux.HandleFunc("/auth/reset-password/verify-code", a.VerifyResetCode)
	mux.HandleFunc("/auth/reset-password", a.ResetPassword)
	mux.HandleFunc("/auth/refresh", a.Refresh)
	mux.HandleFunc("/auth/restore-key/register/options", a.RestoreKeyRegisterOptions)
	mux.HandleFunc("/auth/restore-key/register", a.RegisterRestoreKey)
	mux.HandleFunc("/auth/restore-key/login/options", a.RestoreKeyLoginOptions)
	mux.HandleFunc("/auth/restore-key/login", a.LoginWithRestoreKey)
	mux.HandleFunc("/auth/social/login", a.SocialLogin)
	mux.HandleFunc("/auth/social/complete", a.SocialComplete)
	mux.HandleFunc("/auth/employee/toggle", a.ToggleEmployee)
	mux.HandleFunc("/auth/audit-log", a.GetAuditLog)
	mux.HandleFunc("/auth/employees", a.GetEmployees)
	mux.HandleFunc("/auth/user", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			a.GetUser(w, r)
		case http.MethodPatch, http.MethodPut:
			a.UpdateProfile(w, r)
		case http.MethodDelete:
			a.DeleteAccount(w, r)
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	})
	mux.HandleFunc("/auth/user/public-profile", a.GetPublicProfile)
	mux.HandleFunc("/auth/kyb/upload", a.UploadKYB)
	mux.HandleFunc("/auth/kye/upload", a.UploadKYE)
	mux.HandleFunc("/auth/kyb-kye/pending", a.GetPendingKYBKYESubmissions)
	mux.HandleFunc("/auth/kyb-kye/review", a.ReviewKYBKYESubmissions)
	mux.HandleFunc("/auth/reviewer/user-documents", a.GetUserDocuments)
	mux.HandleFunc("/auth/kyb-kye/user-documents", a.GetUserDocuments)
	mux.HandleFunc("/auth/documents/view", a.ViewDocument)
	mux.HandleFunc("/auth/accounts", a.GetAccounts)
	mux.HandleFunc("/auth/accounts/{id}", a.GetAccountProfile)
	mux.HandleFunc("/auth/accounts/{id}/suspend", a.SuspendAccount)
	mux.HandleFunc("/auth/accounts/suspend", a.SuspendAccount)
	mux.HandleFunc("/auth/accounts/{id}/reactivate", a.ReactivateAccount)
	mux.HandleFunc("/auth/accounts/reactivate", a.ReactivateAccount)
	mux.HandleFunc("/auth/reviewer/verify", a.VerifyReviewer)
	mux.HandleFunc("/auth/device-token", a.DeviceToken)
	mux.HandleFunc("/auth/email-change/request", a.RequestEmailChange)
	mux.HandleFunc("/auth/email-change/confirm", a.ConfirmEmailChange)
	mux.HandleFunc("/auth/logout", a.Logout)
	mux.HandleFunc("/auth/internal/overview-stats", a.GetInternalOverviewStats)
	mux.HandleFunc("/auth/internal/user-by-phone", a.GetUserByPhone)
	mux.HandleFunc("/auth/internal/audience-lookup", a.AudienceLookup)
	mux.HandleFunc("/auth/internal/device-token/unregister", a.UnregisterStaleDeviceToken)
	mux.HandleFunc("/auth/admin/audit", a.AdminGetAuditLogs)
	mux.HandleFunc("/admin/audit", a.AdminGetAuditLogs)
	mux.HandleFunc("GET /admin/approvals", a.AdminListApprovals)
	mux.HandleFunc("POST /admin/approvals", a.AdminRequestApproval)
	mux.HandleFunc("POST /admin/approvals/guard", a.AdminApprovalGuard)
	mux.HandleFunc("POST /admin/approvals/{id}/approve", a.AdminApproveRequest)
	mux.HandleFunc("POST /admin/approvals/{id}/reject", a.AdminRejectRequest)
	mux.HandleFunc("POST /admin/approvals/{id}/cancel", a.AdminCancelRequest)
	mux.HandleFunc("GET /admin/staff", a.AdminListStaff)
	mux.HandleFunc("GET /admin/roles", a.AdminListRoles)
	mux.HandleFunc("POST /admin/roles", a.AdminAddRole)
	mux.HandleFunc("POST /admin/roles/{id}", a.AdminUpdateRole)
	mux.HandleFunc("POST /admin/roles/{id}/delete", a.AdminDeleteRole)
	mux.HandleFunc("GET /admin/team", a.AdminListTeam)
	mux.HandleFunc("POST /admin/team", a.AdminAddTeamMember)
	mux.HandleFunc("POST /admin/team/{id}/role", a.AdminSetTeamRole)
	mux.HandleFunc("POST /admin/team/{id}/stop", a.AdminStopTeamMember)
	mux.HandleFunc("POST /admin/team/{id}/token", a.AdminRenewTeamToken)
	mux.HandleFunc("POST /admin/team/{id}/register", a.AdminRegisterTeamApp)
	mux.HandleFunc("GET /admin/login", a.ConsoleLoginInfo)
	mux.HandleFunc("POST /admin/login/code", a.ConsoleLoginCode)
	mux.HandleFunc("POST /admin/login/token", a.ConsoleLoginToken)
	mux.HandleFunc("POST /admin/logout", a.ConsoleLogout)
}

// ---------------------------------------------------------------------------
// POST /auth/signup
// ---------------------------------------------------------------------------

// Signup handles new user registration.
//
// Accepts: { "email", "password", "role", "owner_id"? }
// Roles:   "owner", "user", "employee"
//
// For "owner" and "user" roles, a 6-digit OTP is generated, encrypted
// via AES-256-GCM, stored in MongoDB, and dispatched to the user.
// When APP_ENV=local, the plaintext OTP is appended as "dev_otp" in the response.
func (a *Auth) Signup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed, use POST",
		})
		return
	}

	var req models.SignupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	// Validate required fields.
	req.Email = strings.TrimSpace(req.Email)
	if req.Email == "" || req.Password == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "email and password are required",
		})
		return
	}

	// SEC-03: shared password policy (min 8 runes, max 72 bytes, common-
	// password blocklist) instead of the old ad-hoc 6-character minimum.
	if err := passwordpolicy.Validate(req.Password); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": err.Error(),
		})
		return
	}

	if !isValidEmail(req.Email) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid email format",
		})
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "username is required",
		})
		return
	}

	if msg := usernameProblem(req.Username); msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}

	if !models.ValidRole(req.Role) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":       "invalid role",
			"valid_roles": "owner, user, employee",
		})
		return
	}

	ctx := r.Context()

	clientIP := a.getClientIP(r)

	// KYE Enforce OwnerID binding for employees
	if req.Role == models.RoleEmployee {
		// Rate limiting check on client IP
		if locked, remaining := a.limiter.IsLocked(clientIP); locked {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error": fmt.Sprintf("too many failed attempts from this IP. Please try again in %.0f seconds.", remaining.Seconds()),
			})
			return
		}

		if req.OwnerID == "" {
			a.limiter.RecordFailure(clientIP)
			handlerutil.ShipSecurityEvent(ctx, "UNAUTHORIZED_EMPLOYEE_PROVISION_BLOCKED", "auth-service", "unauthenticated", "", fmt.Sprintf("attempted to provision employee %s: missing owner_id", req.Email), handlerutil.GetClientIP(r))
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "owner_id binding is required for employees to satisfy KYE",
			})
			return
		}

		// Require proof that the caller is the owner identified by owner_id.
		claims, err := a.authenticateUser(r)
		if err != nil {
			a.limiter.RecordFailure(clientIP)
			handlerutil.ShipSecurityEvent(ctx, "UNAUTHORIZED_EMPLOYEE_PROVISION_BLOCKED", "auth-service", "unauthenticated", req.OwnerID, fmt.Sprintf("attempted to provision employee %s: authentication failed: %s", req.Email, err.Error()), handlerutil.GetClientIP(r))
			handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeUnauthorized, "missing or invalid authorization", err)
			return
		}

		if claims.UserID != req.OwnerID {
			a.limiter.RecordFailure(clientIP)
			handlerutil.ShipSecurityEvent(ctx, "UNAUTHORIZED_EMPLOYEE_PROVISION_BLOCKED", "auth-service", claims.UserID, req.OwnerID, fmt.Sprintf("attempted to provision employee %s: token user ID %s does not match requested owner ID %s", req.Email, claims.UserID, req.OwnerID), handlerutil.GetClientIP(r))
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "access denied: caller is not the owner specified by owner_id",
			})
			return
		}

		if claims.Role != string(models.RoleOwner) {
			a.limiter.RecordFailure(clientIP)
			handlerutil.ShipSecurityEvent(ctx, "UNAUTHORIZED_EMPLOYEE_PROVISION_BLOCKED", "auth-service", claims.UserID, req.OwnerID, fmt.Sprintf("attempted to provision employee %s: token role %s is not owner", req.Email, claims.Role), handlerutil.GetClientIP(r))
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "access denied: owner role required to provision employees",
			})
			return
		}

		// Verify owner exists and has RoleOwner
		owner, err := a.store.GetByID(ctx, req.OwnerID)
		if err != nil {
			writeStoreUnavailable(w, r, err)
			return
		}
		if owner == nil {
			a.limiter.RecordFailure(clientIP)
			handlerutil.ShipSecurityEvent(ctx, "UNAUTHORIZED_EMPLOYEE_PROVISION_BLOCKED", "auth-service", claims.UserID, req.OwnerID, fmt.Sprintf("attempted to provision employee %s: specified owner %s does not exist", req.Email, req.OwnerID), handlerutil.GetClientIP(r))
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": fmt.Sprintf("specified owner_id %q does not exist", req.OwnerID),
			})
			return
		}
		if owner.Role != models.RoleOwner {
			a.limiter.RecordFailure(clientIP)
			handlerutil.ShipSecurityEvent(ctx, "UNAUTHORIZED_EMPLOYEE_PROVISION_BLOCKED", "auth-service", claims.UserID, req.OwnerID, fmt.Sprintf("attempted to provision employee %s: specified user %s has role %s, not owner", req.Email, req.OwnerID, owner.Role), handlerutil.GetClientIP(r))
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": fmt.Sprintf("user %q is not an owner tenant", req.OwnerID),
			})
			return
		}

		// Reset limiter upon successful checks/provisioning start
		a.limiter.Reset(clientIP)
	}

	// For owner/user roles, generate and dispatch OTP on signup and store as pending.
	if req.Role == models.RoleOwner || req.Role == models.RoleUser {
		// Duplicate checks against CONFIRMED existing users in DB.
		if existing := a.store.GetByEmail(ctx, req.Email); existing != nil {
			writeJSON(w, http.StatusConflict, map[string]string{
				"error": "email already registered",
			})
			return
		}

		if existing := a.store.GetByUsername(ctx, req.Username); existing != nil {
			writeJSON(w, http.StatusConflict, map[string]string{
				"error": "username already taken",
			})
			return
		}

		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to hash password", err)
			return
		}

		otpCode, err := generate6DigitOTP()
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate OTP", err)
			return
		}
		pending := &models.PendingSignup{
			Email:    req.Email,
			Username: req.Username,
			Password: string(hashedPassword),
			Role:     req.Role,
			OwnerID:  req.OwnerID,
		}

		if err := a.store.SetPendingSignup(ctx, req.Email, pending, otpCode); err != nil {
			log.Printf("[AUTH] Failed to set pending signup for %s: %v", req.Email, err)
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to set pending signup", err)
			return
		}

		if err := a.dispatcher.Dispatch(req.Email, otpCode); err != nil {
			log.Printf("[AUTH] OTP dispatch error via %s: %v", a.dispatcher.Name(), err)
		}

		if a.isLocal {
			log.Printf("[AUTH] OTP generated for signup: email=%s code=%s dispatcher=%s",
				req.Email, otpCode, a.dispatcher.Name())
		} else {
			log.Printf("[AUTH] OTP generated for signup: email=%s dispatcher=%s",
				req.Email, a.dispatcher.Name())
		}

		resp := map[string]any{
			"status":  "success",
			"message": "OTP dispatched",
		}
		if a.isLocal {
			resp["dev_otp"] = otpCode
		}

		writeJSON(w, http.StatusCreated, resp)
		return
	}

	// Employee signup — immediate creation, no OTP required.
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to hash password", err)
		return
	}

	userID, err := generateID()
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to create user ID", err)
		return
	}

	user := &models.User{
		ID:        userID,
		Email:     req.Email,
		Username:  req.Username,
		Password:  string(hashedPassword),
		Role:      req.Role,
		OwnerID:   req.OwnerID,
		TenantID:  req.OwnerID,
		IsActive:  true,
		CreatedAt: time.Now().UTC(),
	}

	if err := a.store.CreateUser(ctx, user); err != nil {
		if err.Error() == "email already registered" || err.Error() == "username already taken" {
			writeJSON(w, http.StatusConflict, map[string]string{
				"error": err.Error(),
			})
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusConflict, handlerutil.ErrCodeConflict, "signup failed", err)
		return
	}

	log.Printf("[AUTH] Employee Signup: email=%s role=%s id=%s owner_id=%s", user.Email, user.Role, user.ID, user.OwnerID)

	writeJSON(w, http.StatusCreated, map[string]any{
		"status":  "success",
		"message": "registration successful",
		"user_id": user.ID,
		"email":   user.Email,
		"role":    user.Role,
	})
}

// ---------------------------------------------------------------------------
// POST /auth/login
// ---------------------------------------------------------------------------

// Login validates credentials and determines 2FA requirements by role.
//
// Accepts: { "email", "password" }
//
// Behavior:
//   - Enforces IsActive status check for employees (frozen accounts blocked)
//   - "owner" / "user": generates a 6-digit OTP, encrypts via AES-256,
//     stores in MongoDB, dispatches via OTPDispatcher.
//     When APP_ENV=local, appends "dev_otp" to the JSON response.
//   - "employee": bypasses 2FA, returns authenticated immediately
func (a *Auth) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed, use POST",
		})
		return
	}

	var req models.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	clientIP := a.getClientIP(r)

	// Check if IP is locked out
	if locked, remaining := a.limiter.IsLocked(clientIP); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many failed attempts from this IP. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	// Check if Email is locked out
	if req.Email != "" {
		if locked, remaining := a.limiter.IsLocked(req.Email); locked {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error": fmt.Sprintf("too many failed attempts for this email. Please try again in %.0f seconds.", remaining.Seconds()),
			})
			return
		}
	}

	ctx := r.Context()
	user := a.store.GetByEmail(ctx, req.Email)
	if user == nil {
		// Timing-parity: burn a real bcrypt comparison against a dummy hash
		// so the not-found path costs the same as the wrong-password path,
		// closing the response-time enumeration side channel.
		_ = bcrypt.CompareHashAndPassword(dummyBcryptHash, []byte(req.Password))
		a.limiter.RecordFailure(clientIP)
		if req.Email != "" {
			a.limiter.RecordFailure(req.Email)
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "invalid email or password",
		})
		return
	}

	// Verify hashed password using bcrypt. An account that only signs in with
	// Google or Apple has none, and must cost the same as a wrong password.
	hash := []byte(user.Password)
	if len(hash) == 0 {
		hash = dummyBcryptHash
	}
	if err := bcrypt.CompareHashAndPassword(hash, []byte(req.Password)); err != nil || user.Password == "" {
		a.limiter.RecordFailure(clientIP)
		if req.Email != "" {
			a.limiter.RecordFailure(req.Email)
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "invalid email or password",
		})
		return
	}

	// Reset limits on success
	a.limiter.Reset(clientIP)
	a.limiter.Reset(req.Email)

	// Account Suspension & Freeze check (ADR-0022)
	if user.EffectiveAccountStatus() == models.AccountStatusSuspended || !user.IsActive {
		if user.Role == models.RoleEmployee {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "employee account is frozen/inactive. please contact your tenant owner.",
			})
		} else {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "account is suspended",
			})
		}
		return
	}

	log.Printf("[AUTH] Login: email=%s role=%s", user.Email, user.Role)

	// Role-based 2FA decision.
	switch user.Role {
	case models.RoleOwner, models.RoleUser:
		if !user.Is2FAEnabled() {
			// 2FA disabled by user preference: issue JWT token directly.
			restored, ok := a.reopenClosedAccount(w, r, user)
			if !ok {
				return
			}
			token, err := jwtutil.GenerateToken(user.ID, string(user.Role), user.TenantID, user.Email, []string{"pwd"})
			if err != nil {
				handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate token", err)
				return
			}
			response := map[string]any{
				"status":             "success",
				"message":            "authenticated",
				"user_id":            user.ID,
				"role":               user.Role,
				"username":           user.Username,
				"token":              token,
				"two_factor_enabled": user.Is2FAEnabled(),
			}
			if user.Role == models.RoleOwner {
				response["kyc_status"] = user.KYCStatus
			}
			if restored {
				response["account_restored"] = true
			}
			writeJSON(w, http.StatusOK, response)
			return
		}

		// Generate a 6-digit OTP.
		otpCode, err := generate6DigitOTP()
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate OTP", err)
			return
		}

		// Encrypt and store in MongoDB (AES-256-GCM).
		if err := a.store.SetOTP(ctx, user.Email, otpCode); err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate OTP", err)
			return
		}

		// Dispatch via the configured dispatcher (mock logs to stdout).
		if err := a.dispatcher.Dispatch(user.Email, otpCode); err != nil {
			log.Printf("[AUTH] OTP dispatch error via %s: %v", a.dispatcher.Name(), err)
		}

		if a.isLocal {
			log.Printf("[AUTH] 2FA triggered: email=%s role=%s code=%s dispatcher=%s",
				user.Email, user.Role, otpCode, a.dispatcher.Name())
		} else {
			log.Printf("[AUTH] 2FA triggered: email=%s role=%s dispatcher=%s",
				user.Email, user.Role, a.dispatcher.Name())
		}

		resp := map[string]any{
			"status":  "success",
			"message": "OTP dispatched",
		}
		// Expose OTP in response ONLY in local environment.
		if a.isLocal {
			resp["dev_otp"] = otpCode
		}

		writeJSON(w, http.StatusOK, resp)

	case models.RoleEmployee:
		// Employees bypass 2FA.
		restored, ok := a.reopenClosedAccount(w, r, user)
		if !ok {
			return
		}
		token, err := jwtutil.GenerateToken(user.ID, string(user.Role), user.TenantID, user.Email, []string{"pwd"})
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate token", err)
			return
		}
		response := map[string]any{
			"status":             "success",
			"message":            "authenticated",
			"user_id":            user.ID,
			"role":               user.Role,
			"username":           user.Username,
			"token":              token,
			"two_factor_enabled": user.Is2FAEnabled(),
		}
		if restored {
			response["account_restored"] = true
		}
		writeJSON(w, http.StatusOK, response)
	}
}

// ---------------------------------------------------------------------------
// POST /auth/verify-otp
// ---------------------------------------------------------------------------

// VerifyOTP completes the 2FA flow by validating the OTP code.
// The store decrypts the AES-256-GCM encrypted OTP from MongoDB and
// compares it against the submitted plaintext — identical to production.
//
// Accepts: { "email", "otp" }
func (a *Auth) VerifyOTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed, use POST",
		})
		return
	}

	var req models.VerifyOTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	if req.Email == "" || req.OTP == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "email and otp are required",
		})
		return
	}

	clientIP := a.getClientIP(r)

	// Check if IP is locked out
	if locked, remaining := a.limiter.IsLocked(clientIP); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many failed attempts from this IP. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	// Check if Email is locked out
	if locked, remaining := a.limiter.IsLocked(req.Email); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many failed attempts for this email. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	// Wrong codes are counted apart from wrong passwords: signing in with a
	// correct password must not buy more guesses at the code.
	if locked, remaining := a.limiter.IsCodeLocked(req.Email); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many failed attempts for this email. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	ctx := r.Context()

	// 1. Check if user already exists in DB (2FA login verification flow)
	if user := a.store.GetByEmail(ctx, req.Email); user != nil {
		if user.EffectiveAccountStatus() == models.AccountStatusSuspended || !user.IsActive {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "account is suspended",
			})
			return
		}

		if err := a.store.VerifyOTP(ctx, req.Email, req.OTP); err != nil {
			a.limiter.RecordFailure(clientIP)
			a.limiter.RecordFailure(req.Email)
			a.limiter.RecordCodeFailure(req.Email)
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "invalid or expired OTP code",
			})
			return
		}

		a.limiter.Reset(clientIP)
		a.limiter.Reset(req.Email)
		a.limiter.ResetCode(req.Email)

		log.Printf("[AUTH] 2FA Login OTP verified: email=%s role=%s", user.Email, user.Role)

		restored, ok := a.reopenClosedAccount(w, r, user)
		if !ok {
			return
		}
		token, err := jwtutil.GenerateToken(user.ID, string(user.Role), user.TenantID, user.Email, []string{"pwd", "otp"})
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate token", err)
			return
		}

		response := map[string]any{
			"status":             "success",
			"message":            "2FA verification successful — authenticated",
			"user_id":            user.ID,
			"role":               user.Role,
			"username":           user.Username,
			"otp_verified":       true,
			"token":              token,
			"two_factor_enabled": user.Is2FAEnabled(),
		}
		if user.Role == models.RoleOwner {
			response["kyc_status"] = user.KYCStatus
		}
		if restored {
			response["account_restored"] = true
		}

		writeJSON(w, http.StatusOK, response)
		return
	}

	// 2. No user record exists in DB — check pending signup (Signup OTP verification flow)
	pending, err := a.store.GetAndConsumePendingSignup(ctx, req.Email, req.OTP)
	if err != nil {
		a.limiter.RecordFailure(clientIP)
		a.limiter.RecordFailure(req.Email)
		a.limiter.RecordCodeFailure(req.Email)
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "invalid or expired OTP code",
		})
		return
	}

	// Reset limits on success
	a.limiter.Reset(clientIP)
	a.limiter.Reset(req.Email)
	a.limiter.ResetCode(req.Email)

	// Build real user record now that OTP verification succeeded
	newUserID, err := generateID()
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to create user ID", err)
		return
	}

	newUser := &models.User{
		ID:        newUserID,
		Email:     pending.Email,
		Username:  pending.Username,
		Password:  pending.Password, // already bcrypt hashed
		Role:      pending.Role,
		IsActive:  true,
		CreatedAt: time.Now().UTC(),
	}

	if pending.Role == models.RoleOwner {
		newUser.KYCStatus = models.KYCPendingApproval
		newUser.TenantID = newUser.ID
	}

	if err := a.store.CreateUser(ctx, newUser); err != nil {
		if err.Error() == "email already registered" || err.Error() == "username already taken" {
			writeJSON(w, http.StatusConflict, map[string]string{
				"error": err.Error(),
			})
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusConflict, handlerutil.ErrCodeConflict, "signup failed", err)
		return
	}

	log.Printf("[AUTH] Signup completed & user created: email=%s role=%s id=%s", newUser.Email, newUser.Role, newUser.ID)

	token, err := jwtutil.GenerateToken(newUser.ID, string(newUser.Role), newUser.TenantID, newUser.Email, []string{"pwd", "otp"})
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate token", err)
		return
	}

	response := map[string]any{
		"status":             "success",
		"message":            "2FA verification successful — authenticated",
		"user_id":            newUser.ID,
		"role":               newUser.Role,
		"username":           newUser.Username,
		"otp_verified":       true,
		"token":              token,
		"two_factor_enabled": newUser.Is2FAEnabled(),
	}

	if newUser.Role == models.RoleOwner {
		response["kyc_status"] = newUser.KYCStatus
	}

	writeJSON(w, http.StatusOK, response)
}

// ---------------------------------------------------------------------------
// POST /auth/employee/toggle
// ---------------------------------------------------------------------------

// ToggleEmployee allows owners to activate or freeze their employee accounts.
//
// Accepts: { "employee_email", "owner_email", "set_active" }
func (a *Auth) ToggleEmployee(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed, use POST",
		})
		return
	}

	var req models.ToggleEmployeeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	if req.EmployeeEmail == "" || req.OwnerEmail == "" || req.OwnerPassword == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "employee_email, owner_email, and owner_password are required",
		})
		return
	}

	clientIP := a.getClientIP(r)
	if locked, remaining := a.limiter.IsLocked(clientIP); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts, locked out for %.0f seconds", remaining.Seconds()),
		})
		return
	}
	if locked, remaining := a.limiter.IsLocked(req.OwnerEmail); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts, locked out for %.0f seconds", remaining.Seconds()),
		})
		return
	}

	ctx := r.Context()

	// Get Owner. Both failure shapes (nonexistent / non-owner account vs
	// wrong password) MUST be indistinguishable in status and body — the
	// prior distinct wordings confirmed which emails belong to real owners.
	owner := a.store.GetByEmail(ctx, req.OwnerEmail)
	if owner == nil || owner.Role != models.RoleOwner {
		_ = bcrypt.CompareHashAndPassword(dummyBcryptHash, []byte(req.OwnerPassword))
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "invalid owner credentials",
		})
		return
	}

	// Verify owner password using bcrypt
	if err := bcrypt.CompareHashAndPassword([]byte(owner.Password), []byte(req.OwnerPassword)); err != nil {
		a.limiter.RecordFailure(clientIP)
		a.limiter.RecordFailure(req.OwnerEmail)
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "invalid owner credentials",
		})
		return
	}

	// Verify owner is approved KYC
	if owner.KYCStatus != models.KYCApproved {
		log.Printf("[KYC BLOCKED] Owner %s (ID: %s) attempted to toggle employee %s, but KYC status is %q", owner.Email, owner.ID, req.EmployeeEmail, owner.KYCStatus)
		handlerutil.ShipSecurityEvent(r.Context(), "KYC_BLOCKED", "auth-service", owner.ID, owner.ID, fmt.Sprintf("attempted to toggle employee %s, KYC status is %s", req.EmployeeEmail, owner.KYCStatus), handlerutil.GetClientIP(r))
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "action blocked: owner KYC approval is pending",
		})
		return
	}

	// Verify owner has an active Paid tier subscription
	if a.userServiceURL != "" && a.userServiceClient != nil {
		tierURL := fmt.Sprintf("%s/users/subscription/internal?%s", a.userServiceURL, url.Values{"tenant_id": {owner.ID}}.Encode())
		tierReq, err := http.NewRequestWithContext(ctx, http.MethodGet, tierURL, nil)
		if err == nil {
			tierReq.Header.Set("X-Internal-Token", a.internalServiceToken)
			tierResp, err := a.userServiceClient.Do(tierReq)
			if err == nil {
				defer tierResp.Body.Close()
				if tierResp.StatusCode == http.StatusPaymentRequired {
					handlerutil.ShipSecurityEvent(ctx, "UPGRADE_REQUIRED", "auth-service", owner.ID, owner.ID, fmt.Sprintf("staff management toggle rejected for owner %s, paid subscription required", owner.ID), clientIP)
					writeJSON(w, http.StatusPaymentRequired, map[string]string{
						"error":   "upgrade_required",
						"message": "Staff management requires a paid subscription.",
					})
					return
				}
			}
		}
	}

	// Get Employee to resolve ID. Nonexistent and foreign-tenant employees
	// return the SAME status and body here: the previous 404-vs-400 split
	// distinguished "no such account" from "not yours".
	emp := a.store.GetByEmail(ctx, req.EmployeeEmail)
	if emp == nil {
		log.Printf("[AUTH ERROR] ToggleEmployee failed: employee %q not found", req.EmployeeEmail)
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "employee not found or not authorized for this owner",
		})
		return
	}

	// SEC-07: freezing an employee must revoke their sessions. Order chosen:
	// revoke FIRST, then persist the inactive state. If revocation fails the
	// toggle fails and the account stays active (consistent, fail closed);
	// there is never a window where the account is frozen but its tokens are
	// still accepted. The reverse order (persist, roll back on revoke
	// failure) can itself fail mid-rollback and leave the account
	// inactive-but-unrevoked, which is the exact state this guards against.
	//
	// Ownership is re-checked here BEFORE revoking so that a toggle aimed at
	// another owner's employee cannot revoke that employee's sessions before
	// ToggleEmployeeActive rejects the request. The store still re-validates
	// atomically when persisting.
	if !req.SetActive {
		if emp.Role != models.RoleEmployee || emp.OwnerID != owner.ID {
			log.Printf("[AUTH ERROR] ToggleEmployee refused for employee %q: not owned by %s", req.EmployeeEmail, owner.ID)
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "employee not found or not authorized for this owner",
			})
			return
		}
		if err := a.revokeUserAccess(ctx, emp.ID); err != nil {
			log.Printf("[AUTH ERROR] ToggleEmployee failed to revoke sessions for employee %s: %v", emp.ID, err)
			handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "failed to freeze employee account, please retry", err)
			return
		}
	}

	// Toggle Active Status
	err := a.store.ToggleEmployeeActive(ctx, req.EmployeeEmail, owner.ID, req.SetActive)
	if err != nil {
		// A revocation above may already have landed (freeze path): the
		// account stays active in that case, which is fail-closed — sessions
		// revoked, account not frozen.
		log.Printf("[AUTH ERROR] ToggleEmployeeActive failed: %v", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "employee not found or not authorized for this owner",
		})
		return
	}

	if !req.SetActive {
		reRevokeAfterPersist(ctx, "EMPLOYEE_FREEZE_REREVOKE_FAILED", owner.ID, owner.ID, clientIP, emp.ID)
	}

	statusStr := "frozen"
	if req.SetActive {
		statusStr = "activated"
	}

	// Reset limits on success
	a.limiter.Reset(clientIP)
	a.limiter.Reset(req.OwnerEmail)

	log.Printf("[AUTH] Owner %s toggled employee %s to %s", owner.Email, req.EmployeeEmail, statusStr)

	writeJSON(w, http.StatusOK, map[string]any{
		"message":        fmt.Sprintf("employee account successfully %s", statusStr),
		"employee_email": req.EmployeeEmail,
		"is_active":      req.SetActive,
	})
}

// documentOnFile is what the user is told about an uploaded document: that it
// is there and whether it is a PDF. The apps read the field as a file name, so
// it keeps the shape of one.
func documentOnFile(key string) string {
	if strings.HasSuffix(strings.ToLower(key), ".pdf") {
		return "uploaded.pdf"
	}
	return "uploaded.jpg"
}

// GET /auth/user?id=<user_id>
func (a *Auth) GetUser(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed, use GET",
		})
		return
	}

	id := handlerutil.BearerToken(r)
	if id == "" {
		// Deprecated fallback: ?user_token= keeps the shipped mobile app
		// working (removal date TBD). Prefer Authorization: Bearer.
		id = r.URL.Query().Get("user_token")
	}
	if id == "" {
		id = r.URL.Query().Get("user_id")
	}
	if id == "" {
		id = r.URL.Query().Get("id")
	}
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "id parameter is required",
		})
		return
	}

	ctx := r.Context()
	var lookupID string

	// A6: GET /auth/user serves two audiences. Internal services
	// (notification push fan-out) need device_tokens + tenant_id and
	// authenticate via X-Internal-Token; end-user callers (Flutter profile)
	// must not receive other-device tokens or tenant echoes — strip them.
	// The weft chat service has no internal token: it is recognised by its
	// verified mTLS certificate instead (CHAT-WEFT).
	isInternal := (a.internalServiceToken != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(a.internalServiceToken)) == 1) ||
		tlsutil.PeerIs(r, tlsutil.CallerChatService)
	if isInternal {
		lookupID = id
	} else {
		claims, err := jwtutil.ValidateToken(id)
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
			return
		}
		lookupID = claims.UserID
	}

	user, err := a.store.GetByID(ctx, lookupID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if user == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": "user not found",
		})
		return
	}

	deviceTokens := user.DeviceTokens
	if deviceTokens == nil {
		deviceTokens = []models.DeviceToken{}
	}

	resp := map[string]any{
		"id":                 user.ID,
		"email":              user.Email,
		"role":               user.Role,
		"username":           user.Username,
		"phone":              user.Phone,
		"frequent_addresses": user.FrequentAddresses,
		"saved_addresses":    user.SavedAddresses,
		"tenant_id":          user.TenantID,
		"kyc_status":         user.KYCStatus,
		"is_active":          user.IsActive,
		"account_status":     user.EffectiveAccountStatus(),
		"device_tokens":      deviceTokens,
		"two_factor_enabled": user.Is2FAEnabled(),
	}
	if !isInternal {
		// A6: end-user callers (Flutter profile) must not receive
		// other-device tokens or tenant echoes. Internal services
		// (notification push fan-out reads device_tokens; user-service
		// KYC checks read tenant_id) authenticate via X-Internal-Token
		// and keep the full map. Keys stay statically present so the
		// tests/contracts AST guards keep passing.
		delete(resp, "device_tokens")
		delete(resp, "tenant_id")
		resp["sign_in_methods"] = user.WithSignInMethods().SignInMethods
		// The verification page needs to know which documents are uploaded
		// (#16). The storage key itself stays on the server.
		for field, key := range map[string]string{
			"id_front_doc":       user.IDFrontDoc,
			"id_back_doc":        user.IDBackDoc,
			"selfie_doc":         user.SelfieDoc,
			"business_proof_doc": user.BusinessProofDoc,
		} {
			if key != "" {
				resp[field] = documentOnFile(key)
			}
		}
	}
	if user.Role == models.RoleEmployee {
		resp["kye_status"] = user.KYEStatus
	}
	if user.RejectionReason != "" {
		resp["rejection_reason"] = user.RejectionReason
	}
	if user.SuspensionReason != "" {
		resp["suspension_reason"] = user.SuspensionReason
	}
	writeJSON(w, http.StatusOK, resp)
}

// ---------------------------------------------------------------------------
// PATCH /auth/user — Self-service profile update for authenticated user
// ---------------------------------------------------------------------------

func (a *Auth) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch && r.Method != http.MethodPut {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed, use PATCH or PUT"})
		return
	}

	claims, err := a.authenticateUser(r)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeUnauthorized, "missing or invalid authorization", err)
		return
	}

	userID := claims.UserID
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid user token: missing user ID"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	// #nosec G120 //nolint:gosec -- body is bounded by http.MaxBytesReader, preventing memory exhaustion
	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed to read request body"})
		return
	}
	if len(bodyBytes) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body cannot be empty"})
		return
	}

	var raw map[string]any
	if err := json.Unmarshal(bodyBytes, &raw); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	// IDOR Protection: If request body explicitly specifies user_id, id, or user_token that differs from JWT claims, reject with 403 Forbidden.
	if reqUserID, ok := raw["user_id"].(string); ok && reqUserID != "" && reqUserID != userID {
		log.Printf("[SECURITY WARNING] User %s attempted IDOR profile update on user %s", userID, reqUserID) // #nosec G706 -- user IDs are authenticated claims vs request string
		handlerutil.ShipSecurityEvent(r.Context(), "IDOR_PROFILE_UPDATE_ATTEMPT", "auth-service", userID, reqUserID, fmt.Sprintf("user %s attempted profile update on user %s", userID, reqUserID), handlerutil.GetClientIP(r))
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: cannot update another user's profile"})
		return
	}
	if reqID, ok := raw["id"].(string); ok && reqID != "" && reqID != userID {
		log.Printf("[SECURITY WARNING] User %s attempted IDOR profile update on user %s", userID, reqID) // #nosec G706 -- user IDs are authenticated claims vs request string
		handlerutil.ShipSecurityEvent(r.Context(), "IDOR_PROFILE_UPDATE_ATTEMPT", "auth-service", userID, reqID, fmt.Sprintf("user %s attempted profile update on user %s", userID, reqID), handlerutil.GetClientIP(r))
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: cannot update another user's profile"})
		return
	}
	if reqUserToken, ok := raw["user_token"].(string); ok && reqUserToken != "" {
		tokenClaims, err := jwtutil.ValidateToken(reqUserToken)
		if err != nil || tokenClaims.UserID != userID {
			log.Printf("[SECURITY WARNING] User %s attempted IDOR profile update via mismatched user_token", userID) // #nosec G706 -- user IDs are authenticated claims
			handlerutil.ShipSecurityEvent(r.Context(), "IDOR_PROFILE_UPDATE_ATTEMPT", "auth-service", userID, reqUserToken, "user attempted profile update via mismatched user_token", handlerutil.GetClientIP(r))
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: cannot update another user's profile"})
			return
		}
	}

	ctx := r.Context()
	user, err := a.store.GetByID(ctx, userID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if user == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}

	updateFields := bson.M{}

	// 1. Username
	if val, exists := raw["username"]; exists {
		str, ok := val.(string)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "username must be a string"})
			return
		}
		str = strings.TrimSpace(str)
		if str == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "username cannot be empty"})
			return
		}
		runeCount := len([]rune(str))
		if runeCount < 3 || runeCount > 30 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "username must be between 3 and 30 characters",
			})
			return
		}
		for _, r := range str {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == ' ' || (r >= 0x0600 && r <= 0x06FF)) {
				writeJSON(w, http.StatusBadRequest, map[string]string{
					"error": "username contains invalid characters",
				})
				return
			}
		}
		if str != user.Username {
			existing := a.store.GetByUsername(ctx, str)
			if existing != nil && existing.ID != user.ID {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "username is already taken"})
				return
			}
			updateFields["username"] = str
		}
	}

	// 2. Phone
	if val, exists := raw["phone"]; exists {
		str, ok := val.(string)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "phone must be a string"})
			return
		}
		str = strings.TrimSpace(str)
		if str == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "phone number cannot be empty"})
			return
		}
		if !phoneRegex.MatchString(str) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid phone number format"})
			return
		}
		updateFields["phone"] = str
	}

	// 3. Frequent Addresses
	if val, exists := raw["frequent_addresses"]; exists {
		arr, ok := val.([]any)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "frequent_addresses must be an array of strings"})
			return
		}
		if len(arr) > 10 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "frequent_addresses cannot exceed 10 entries"})
			return
		}
		addresses := make([]string, 0, len(arr))
		for _, item := range arr {
			addrStr, ok := item.(string)
			if !ok {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "frequent_addresses entries must be strings"})
				return
			}
			addrStr = strings.TrimSpace(addrStr)
			if addrStr != "" {
				if len([]rune(addrStr)) > 200 {
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": "frequent_addresses entry cannot exceed 200 characters"})
					return
				}
				addresses = append(addresses, addrStr)
			}
		}
		updateFields["frequent_addresses"] = addresses
	}

	// 3b. Saved Addresses with coordinates (ADR-0028 §2.8)
	if val, exists := raw["saved_addresses"]; exists {
		rawArr, ok := val.([]any)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "saved_addresses must be an array of objects"})
			return
		}
		if len(rawArr) > 10 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "saved_addresses cannot exceed 10 entries"})
			return
		}
		bytesArr, err := json.Marshal(rawArr)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid saved_addresses format"})
			return
		}
		var parsed []models.SavedAddress
		if err := json.Unmarshal(bytesArr, &parsed); err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid saved_addresses structure", err)
			return
		}

		derivedFrequent := make([]string, 0, len(parsed))
		for i := range parsed {
			addr := &parsed[i]
			addr.Address = models.SanitizeAddressText(addr.Address)
			if addr.Address == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "address is required for saved address"})
				return
			}
			if len([]rune(addr.Address)) > models.MaxAddressLength {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "address cannot exceed 250 characters"})
				return
			}
			addr.Building = models.SanitizeAddressText(addr.Building)
			if len([]rune(addr.Building)) > models.MaxBuildingLength {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "building cannot exceed 50 characters"})
				return
			}
			addr.Floor = models.SanitizeAddressText(addr.Floor)
			if len([]rune(addr.Floor)) > models.MaxFloorLength {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "floor cannot exceed 20 characters"})
				return
			}
			addr.Apartment = models.SanitizeAddressText(addr.Apartment)
			if len([]rune(addr.Apartment)) > models.MaxApartmentLength {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "apartment cannot exceed 20 characters"})
				return
			}
			addr.Label = strings.TrimSpace(addr.Label)
			if addr.Label == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "label is required for saved address"})
				return
			}
			if len([]rune(addr.Label)) > 100 {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "label cannot exceed 100 characters"})
				return
			}
			addr.AddressNote = strings.TrimSpace(addr.AddressNote)
			if len([]rune(addr.AddressNote)) > 500 {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "address_note cannot exceed 500 characters"})
				return
			}
			if addr.Latitude < -90 || addr.Latitude > 90 || addr.Longitude < -180 || addr.Longitude > 180 {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid coordinates: latitude must be between -90 and 90, longitude between -180 and 180"})
				return
			}
			if addr.ID == "" {
				addr.ID = fmt.Sprintf("addr_%d_%d", time.Now().UnixNano(), i)
			}
			derivedFrequent = append(derivedFrequent, addr.Address)
		}

		updateFields["saved_addresses"] = parsed
		// Keep frequent_addresses as the derived string list for old apps (ADR-0028 §2.8)
		updateFields["frequent_addresses"] = derivedFrequent
	}

	// 4. Two-Factor Authentication (2FA) Preference Toggle
	if val, exists := raw["two_factor_enabled"]; exists {
		b, ok := val.(bool)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "two_factor_enabled must be a boolean"})
			return
		}
		if !b {
			clientIP := handlerutil.GetClientIP(r)
			if locked, remaining := a.limiter.IsLocked(clientIP); locked {
				writeJSON(w, http.StatusTooManyRequests, map[string]string{
					"error": fmt.Sprintf("too many failed attempts from this IP. Please try again in %.0f seconds.", remaining.Seconds()),
				})
				return
			}
			if user.Email != "" {
				if locked, remaining := a.limiter.IsLocked(user.Email); locked {
					writeJSON(w, http.StatusTooManyRequests, map[string]string{
						"error": fmt.Sprintf("too many failed attempts for this account. Please try again in %.0f seconds.", remaining.Seconds()),
					})
					return
				}
			}

			proof, ok := socialProofFrom(raw["social"])
			if !ok {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid social confirmation"})
				return
			}
			if proof != nil {
				if !a.confirmWithSocial(w, r, user, *proof, clientIP) {
					return
				}
			} else {
				// Disabling 2FA weakens account security and requires password re-verification.
				pwdVal, hasPwd := raw["password"]
				pwdStr, isStr := pwdVal.(string)
				if !hasPwd || !isStr || strings.TrimSpace(pwdStr) == "" {
					writeJSON(w, http.StatusBadRequest, map[string]string{
						"error": "current password is required to disable two-factor authentication",
					})
					return
				}
				if user.Password == "" {
					// Timing-parity: burn a real bcrypt comparison against a dummy hash
					// so accounts without passwords do not reveal account state or bypass timing.
					_ = bcrypt.CompareHashAndPassword(dummyBcryptHash, []byte(pwdStr))
					a.limiter.RecordFailure(clientIP)
					if user.Email != "" {
						a.limiter.RecordFailure(user.Email)
					}
					writeJSON(w, http.StatusUnauthorized, map[string]string{
						"error": "invalid password",
					})
					return
				}
				if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(pwdStr)); err != nil {
					a.limiter.RecordFailure(clientIP)
					if user.Email != "" {
						a.limiter.RecordFailure(user.Email)
					}
					writeJSON(w, http.StatusUnauthorized, map[string]string{
						"error": "invalid password",
					})
					return
				}
			}

			// Reset limits on success
			a.limiter.Reset(clientIP)
			if user.Email != "" {
				a.limiter.Reset(user.Email)
			}
		}
		updateFields["two_factor_enabled"] = b
	}

	if len(updateFields) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"message": "no profile fields updated", "user": user.WithSignInMethods()})
		return
	}

	if err := a.store.UpdateUser(ctx, userID, bson.M{"$set": updateFields}); err != nil {
		log.Printf("[AUTH] Failed to update user profile for user %s: %v", userID, err)
		if mongo.IsDuplicateKeyError(err) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "username is already taken"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update user profile"})
		return
	}

	updatedUser, err := a.store.GetByID(ctx, userID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if updatedUser == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	log.Printf("[AUTH] User profile updated: id=%s username=%s", updatedUser.ID, updatedUser.Username) // #nosec G706 -- updatedUser.ID and Username are loaded from DB record
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "profile updated successfully",
		"user":    updatedUser.WithSignInMethods(),
	})
}

// ---------------------------------------------------------------------------
// GET /auth/audit-log?tenant_id=<tenant_id>&limit=<n>&cursor=<next_cursor>
// ---------------------------------------------------------------------------

const (
	auditLogDefaultLimit = 50
	auditLogMaxLimit     = 200
	// auditLogUnpagedLimit caps a request with neither limit nor cursor.
	// Installed apps send neither and cannot ask for a second page, so they
	// get a much larger one.
	auditLogUnpagedLimit = 1000
)

// auditLogLimit reads the page size of a GET /auth/audit-log request.
func auditLogLimit(q url.Values) int {
	raw := q.Get("limit")
	if raw == "" && q.Get("cursor") == "" {
		return auditLogUnpagedLimit
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return auditLogDefaultLimit
	}
	return min(n, auditLogMaxLimit)
}

// GetAuditLog returns one page of a tenant's action server audit log, newest
// first. has_more tells whether older entries exist; next_cursor fetches them.
func (a *Auth) GetAuditLog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed, use GET",
		})
		return
	}

	tenantID := r.URL.Query().Get("tenant_id")
	if tenantID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "tenant_id parameter is required",
		})
		return
	}

	requesterParam := handlerutil.BearerToken(r)
	if requesterParam == "" {
		// Deprecated fallback: ?requester_token= keeps the shipped mobile
		// app working (removal date TBD). Prefer Authorization: Bearer.
		requesterParam = r.URL.Query().Get("requester_token")
	}
	if requesterParam == "" {
		requesterParam = r.URL.Query().Get("requester_id")
	}
	if requesterParam == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "requester_id parameter is required",
		})
		return
	}

	claims, err := jwtutil.ValidateToken(requesterParam)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
		return
	}
	resolvedRequesterID := claims.UserID

	if resolvedRequesterID != tenantID {
		// #nosec G706 //nolint:gosec -- user and tenant IDs are validated and extracted from cryptographically verified JWT claims, log injection is not possible
		log.Printf("[TENANT SCOPE BLOCKED] User %s attempted to access audit log for tenant %s", resolvedRequesterID, tenantID)
		handlerutil.ShipSecurityEvent(r.Context(), "TENANT_SCOPE_BLOCKED", "auth-service", resolvedRequesterID, tenantID, "attempted to access audit log", handlerutil.GetClientIP(r))
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "access denied: you are not authorized to view this tenant's audit log",
		})
		return
	}

	ctx := r.Context()
	q := r.URL.Query()
	entries, nextCursor, err := a.store.GetAuditLog(ctx, tenantID, auditLogLimit(q), q.Get("cursor"))
	if errors.Is(err, store.ErrInvalidAuditCursor) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid cursor"})
		return
	}
	if err != nil {
		log.Printf("[AUTH] Failed to load audit log: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load audit log"})
		return
	}

	// A1: project to the client-safe DTO — the owner UI must never
	// receive employee device IPs (no client_ip key in the response).
	resp := make([]models.AuditEntryResponse, 0, len(entries))
	for _, e := range entries {
		resp = append(resp, e.ToResponse())
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"count":       len(resp),
		"entries":     resp,
		"has_more":    nextCursor != "",
		"next_cursor": nextCursor,
	})
}

// ---------------------------------------------------------------------------
// POST /auth/refresh
// ---------------------------------------------------------------------------

// Refresh accepts a POST request with an expired or active JWT token and reissues a new one.
func (a *Auth) Refresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed, use POST"})
		return
	}

	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	if req.Token == "" {
		// Fallback to Authorization header
		authHeader := r.Header.Get("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			req.Token = strings.TrimPrefix(authHeader, "Bearer ")
		}
	}

	if req.Token == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "token is required"})
		return
	}

	// Validate token, allowing expired token to be parsed for refresh purposes
	claims, err := jwtutil.ValidateToken(req.Token)
	if err != nil && !errors.Is(err, jwtutil.ErrExpiredToken) {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
		return
	}

	if claims.ExpiresAt != nil && time.Since(claims.ExpiresAt.Time) > 7*24*time.Hour {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "token expired too long ago to refresh"})
		return
	}

	ctx := r.Context()
	user, err := a.store.GetByID(ctx, claims.UserID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if user == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "user associated with token not found"})
		return
	}

	if !user.IsActive {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "user account is frozen/inactive"})
		return
	}
	if user.DeleteAfter != nil {
		// Only a new sign-in reopens an account that is waiting for deletion.
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "please sign in again"})
		return
	}

	amr := claims.AMR
	if len(amr) == 0 {
		amr = []string{"pwd"}
	}
	newToken, err := jwtutil.GenerateToken(user.ID, string(user.Role), user.TenantID, user.Email, amr)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to generate fresh token"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status": "success",
		"token":  newToken,
	})
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// dummyBcryptHash is a valid bcrypt digest of an unknown random string,
// compared against on every user-not-found authentication path so response
// timing is independent of account existence (cost 10).
var dummyBcryptHash = []byte("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy")

// writeStoreUnavailable answers a request whose database read failed. The
// record may well exist, so the client must retry instead of treating it as
// missing.
func writeStoreUnavailable(w http.ResponseWriter, r *http.Request, err error) {
	handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "service temporarily unavailable, please try again", err)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	handlerutil.WriteJSON(w, status, data)
}

// cryptoRandRead is the entropy source used by generateID and
// generate6DigitOTP. It is a package-level var so tests can inject a failing
// reader; production code must not reassign it.
var cryptoRandRead = rand.Read

// generateID creates a short random hex ID (16 chars).
func generateID() (string, error) {
	b := make([]byte, 8)
	if _, err := cryptoRandRead(b); err != nil {
		return "", fmt.Errorf("generateID: failed to read random bytes: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// generate6DigitOTP returns a cryptographically random 6-digit numeric OTP.
func generate6DigitOTP() (string, error) {
	b := make([]byte, 4)
	if _, err := cryptoRandRead(b); err != nil {
		return "", fmt.Errorf("generate6DigitOTP: failed to read random bytes: %w", err)
	}
	// Convert 4 random bytes to a number in [0, 999999].
	num := (uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])) % 1000000
	return fmt.Sprintf("%06d", num), nil
}

// getClientIP extracts the user's real IP from the request headers or RemoteAddr.
// Trust Chain Hop 2 (api-gateway -> auth-service):
// auth-service trusts X-Forwarded-For ONLY if the request contains a valid X-Gateway-Secret
// header injected exclusively by api-gateway. When valid, auth-service parses the first IP
// in the X-Forwarded-For chain (the original client IP preserved by api-gateway).
// If X-Gateway-Secret is missing/invalid, auth-service falls back to r.RemoteAddr.
func (a *Auth) getClientIP(r *http.Request) string {
	var ip string
	// Constant-time comparison: the gateway secret gates XFF trust for
	// security-relevant audit attribution. Empty-secret precondition prevents
	// matching unconfigured secrets.
	if a.gatewaySecret != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Gateway-Secret")), []byte(a.gatewaySecret)) == 1 {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			ip = strings.TrimSpace(parts[0])
		} else if rip := r.Header.Get("X-Real-IP"); rip != "" {
			ip = rip
		}
	}

	if ip == "" {
		ip = r.RemoteAddr
	}

	if strings.Contains(ip, "]") {
		if idx := strings.LastIndex(ip, ":"); idx != -1 {
			ip = ip[:idx]
		}
		ip = strings.Trim(ip, "[]")
	} else {
		if count := strings.Count(ip, ":"); count == 1 {
			if idx := strings.LastIndex(ip, ":"); idx != -1 {
				ip = ip[:idx]
			}
		}
	}
	return ip
}

func (a *Auth) authenticateUser(r *http.Request) (*jwtutil.Claims, error) {
	authHeader := r.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return nil, fmt.Errorf("missing or invalid authorization header, Bearer token required")
	}
	tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
	return jwtutil.ValidateToken(tokenStr)
}

// POST /auth/kyb/upload?type=id_front|id_back|selfie|business_proof
func (a *Auth) UploadKYB(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	claims, err := a.authenticateUser(r)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeUnauthorized, "missing or invalid authorization", err)
		return
	}

	ctx := r.Context()
	user, err := a.store.GetByID(ctx, claims.UserID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if user == nil || user.Role != models.RoleOwner {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: owner role required"})
		return
	}

	docType := r.URL.Query().Get("type")
	if docType != "id_front" && docType != "id_back" && docType != "selfie" && docType != "business_proof" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid doc type"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	// #nosec G120 //nolint:gosec -- body is bounded by http.MaxBytesReader, preventing memory exhaustion
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file too large (max 10MB) or invalid multipart"})
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file parameter is required"})
		return
	}
	defer file.Close()

	buf := make([]byte, 512)
	n, _ := file.Read(buf)
	contentType := http.DetectContentType(buf[:n])
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}

	ext := ""
	switch contentType {
	case "image/jpeg":
		ext = "jpg"
	case "image/png":
		ext = "png"
	case "application/pdf":
		if docType == "business_proof" {
			ext = "pdf"
		}
	}

	if ext == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported file format"})
		return
	}

	key := fmt.Sprintf("kyb/%s/%s.%s", user.ID, docType, ext)
	if err := a.storage.Upload(ctx, key, file, contentType); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}

	update := bson.M{}
	switch docType {
	case "id_front":
		update["$set"] = bson.M{"id_front_doc": key}
	case "id_back":
		update["$set"] = bson.M{"id_back_doc": key}
	case "selfie":
		update["$set"] = bson.M{"selfie_doc": key}
	case "business_proof":
		update["$set"] = bson.M{"business_proof_doc": key}
	}

	if err := a.store.UpdateUser(ctx, user.ID, update); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}

	updated, err := a.store.GetByID(ctx, user.ID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if updated != nil && updated.IDFrontDoc != "" && updated.IDBackDoc != "" && updated.SelfieDoc != "" && updated.BusinessProofDoc != "" {
		if err := a.store.UpdateUser(ctx, user.ID, bson.M{"$set": bson.M{"kyc_status": models.KYCPendingApproval, "reviewer_id": "", "rejection_reason": ""}}); err != nil {
			log.Printf("[KYB] failed to update status to pending: %v", err)
		}
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "uploaded", "key": key})
}

// POST /auth/kye/upload?type=id_front|id_back|selfie
func (a *Auth) UploadKYE(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	claims, err := a.authenticateUser(r)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeUnauthorized, "missing or invalid authorization", err)
		return
	}

	ctx := r.Context()
	user, err := a.store.GetByID(ctx, claims.UserID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if user == nil || user.Role != models.RoleEmployee {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: employee role required"})
		return
	}

	docType := r.URL.Query().Get("type")
	if docType != "id_front" && docType != "id_back" && docType != "selfie" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid doc type"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	// #nosec G120 //nolint:gosec -- body is bounded by http.MaxBytesReader, preventing memory exhaustion
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file too large (max 10MB) or invalid multipart"})
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file parameter is required"})
		return
	}
	defer file.Close()

	buf := make([]byte, 512)
	n, _ := file.Read(buf)
	contentType := http.DetectContentType(buf[:n])
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}

	ext := ""
	switch contentType {
	case "image/jpeg":
		ext = "jpg"
	case "image/png":
		ext = "png"
	}

	if ext == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported file format"})
		return
	}

	key := fmt.Sprintf("kye/%s/%s.%s", user.ID, docType, ext)
	if err := a.storage.Upload(ctx, key, file, contentType); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}

	update := bson.M{}
	switch docType {
	case "id_front":
		update["$set"] = bson.M{"id_front_doc": key}
	case "id_back":
		update["$set"] = bson.M{"id_back_doc": key}
	case "selfie":
		update["$set"] = bson.M{"selfie_doc": key}
	}

	if err := a.store.UpdateUser(ctx, user.ID, update); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}

	updated, err := a.store.GetByID(ctx, user.ID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if updated != nil && updated.IDFrontDoc != "" && updated.IDBackDoc != "" && updated.SelfieDoc != "" {
		if err := a.store.UpdateUser(ctx, user.ID, bson.M{"$set": bson.M{"kye_status": models.KYCPendingApproval, "reviewer_id": "", "rejection_reason": ""}}); err != nil {
			log.Printf("[KYE] failed to update status to pending: %v", err)
		}
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "uploaded", "key": key})
}

// GET /auth/kyb-kye/pending
func (a *Auth) GetPendingKYBKYESubmissions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use GET"})
		return
	}

	reviewer, ok := a.requireReviewer(w, r, reviewerauth.DocumentsView)
	if !ok {
		return
	}

	ctx := r.Context()
	users, err := a.store.GetPendingKYBKYE(ctx)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}

	type Submission struct {
		UserID           string           `json:"user_id"`
		Email            string           `json:"email"`
		Username         string           `json:"username"`
		Role             models.Role      `json:"role"`
		KYCStatus        models.KYCStatus `json:"kyc_status,omitempty"`
		KYEStatus        models.KYCStatus `json:"kye_status,omitempty"`
		IDFrontURL       string           `json:"id_front_url,omitempty"`
		IDBackURL        string           `json:"id_back_url,omitempty"`
		SelfieURL        string           `json:"selfie_url,omitempty"`
		BusinessProofURL string           `json:"business_proof_url,omitempty"`
		DocumentErrors   []string         `json:"document_errors,omitempty"`
	}

	results := make([]Submission, 0, len(users))
	for _, u := range users {
		sub := Submission{
			UserID:    u.ID,
			Email:     u.Email,
			Username:  u.Username,
			Role:      u.Role,
			KYCStatus: u.KYCStatus,
			KYEStatus: u.KYEStatus,
		}

		if u.IDFrontDoc != "" {
			url, err := a.storage.GetSignedURL(ctx, u.IDFrontDoc, 15*time.Minute)
			if err != nil {
				log.Printf("[AUTH] Failed to generate signed URL for id_front doc (user %s): %v", u.ID, err)
				sub.DocumentErrors = append(sub.DocumentErrors, "Failed to load id_front")
			} else {
				sub.IDFrontURL = url
				handlerutil.ShipSecurityEvent(ctx, "DOCUMENT_VIEWED", "auth-service", reviewer.ID, u.ID, fmt.Sprintf("generated signed url for IDFrontDoc key: %s", u.IDFrontDoc), handlerutil.GetClientIP(r))
			}
		}
		if u.IDBackDoc != "" {
			url, err := a.storage.GetSignedURL(ctx, u.IDBackDoc, 15*time.Minute)
			if err != nil {
				log.Printf("[AUTH] Failed to generate signed URL for id_back doc (user %s): %v", u.ID, err)
				sub.DocumentErrors = append(sub.DocumentErrors, "Failed to load id_back")
			} else {
				sub.IDBackURL = url
				handlerutil.ShipSecurityEvent(ctx, "DOCUMENT_VIEWED", "auth-service", reviewer.ID, u.ID, fmt.Sprintf("generated signed url for IDBackDoc key: %s", u.IDBackDoc), handlerutil.GetClientIP(r))
			}
		}
		if u.SelfieDoc != "" {
			url, err := a.storage.GetSignedURL(ctx, u.SelfieDoc, 15*time.Minute)
			if err != nil {
				log.Printf("[AUTH] Failed to generate signed URL for selfie doc (user %s): %v", u.ID, err)
				sub.DocumentErrors = append(sub.DocumentErrors, "Failed to load selfie")
			} else {
				sub.SelfieURL = url
				handlerutil.ShipSecurityEvent(ctx, "DOCUMENT_VIEWED", "auth-service", reviewer.ID, u.ID, fmt.Sprintf("generated signed url for SelfieDoc key: %s", u.SelfieDoc), handlerutil.GetClientIP(r))
			}
		}
		if u.BusinessProofDoc != "" {
			url, err := a.storage.GetSignedURL(ctx, u.BusinessProofDoc, 15*time.Minute)
			if err != nil {
				log.Printf("[AUTH] Failed to generate signed URL for business_proof doc (user %s): %v", u.ID, err)
				sub.DocumentErrors = append(sub.DocumentErrors, "Failed to load business_proof")
			} else {
				sub.BusinessProofURL = url
				handlerutil.ShipSecurityEvent(ctx, "DOCUMENT_VIEWED", "auth-service", reviewer.ID, u.ID, fmt.Sprintf("generated signed url for BusinessProofDoc key: %s", u.BusinessProofDoc), handlerutil.GetClientIP(r))
			}
		}

		results = append(results, sub)
	}

	handlerutil.ShipSecurityEvent(ctx, "KYC_PENDING_LISTED", "auth-service", reviewer.ID, "", "retrieved list of pending KYB/KYE applications", handlerutil.GetClientIP(r))

	writeJSON(w, http.StatusOK, results)
}

// POST /auth/kyb-kye/review
func (a *Auth) ReviewKYBKYESubmissions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	reviewer, ok := a.requireReviewer(w, r, reviewerauth.DocumentsDecide)
	if !ok {
		return
	}

	var req struct {
		UserID string `json:"user_id"`
		Action string `json:"action"` // "approve" or "reject"
		Reason string `json:"reason,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}

	if req.UserID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user_id is required"})
		return
	}

	if req.Action != "approve" && req.Action != "reject" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "action must be approve or reject"})
		return
	}

	// ADR-0021: a rejection must always carry an explanation. Enforced at the
	// API layer (defense in depth) so the rule holds regardless of which
	// client calls this endpoint.
	if req.Action == "reject" && strings.TrimSpace(req.Reason) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reason is required for rejection"})
		return
	}

	// Bound the reason length, mirroring the RateJob comment limit.
	if len(req.Reason) > 1000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reason exceeds maximum length of 1000 characters"})
		return
	}

	ctx := r.Context()
	targetUser, err := a.store.GetByID(ctx, req.UserID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if targetUser == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}

	isOwner := targetUser.Role == models.RoleOwner
	isEmployee := targetUser.Role == models.RoleEmployee

	if isOwner {
		if targetUser.KYCStatus != models.KYCPendingApproval {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "no pending KYB application for this owner"})
			return
		}
	} else if isEmployee {
		if targetUser.KYEStatus != models.KYCPendingApproval {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "no pending KYE application for this employee"})
			return
		}
	} else {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "specified user role cannot undergo KYB/KYE review"})
		return
	}

	var finalStatus models.KYCStatus
	if req.Action == "approve" {
		finalStatus = models.KYCApproved
	} else {
		finalStatus = models.KYCRejected
	}

	update := bson.M{
		"$set": bson.M{
			"reviewer_id":      reviewer.ID,
			"reviewed_at":      time.Now().UTC(),
			"rejection_reason": req.Reason,
		},
	}

	var statusField string
	if isOwner {
		statusField = "kyc_status"
		update["$set"].(bson.M)["kyc_status"] = finalStatus
	} else {
		statusField = "kye_status"
		update["$set"].(bson.M)["kye_status"] = finalStatus
	}

	updated, err := a.store.UpdateUserConditional(ctx, targetUser.ID, statusField, models.KYCPendingApproval, update)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	if !updated {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "submission status has already changed or been reviewed"})
		return
	}

	if err := a.store.AppendAudit(ctx, models.AuditEntry{
		EmployeeID: reviewer.ID,
		TenantID:   targetUser.ID,
		Action:     "KYC_REVIEWED",
		Timestamp:  time.Now().UTC(),
	}); err != nil {
		log.Printf("[AUTH] Failed to record KYC review in audit log: %v", err)
	}

	handlerutil.ShipSecurityEvent(ctx, "KYC_REVIEWED", "auth-service", reviewer.ID, req.UserID, fmt.Sprintf("action: %s, reason: %s", req.Action, req.Reason), handlerutil.GetClientIP(r))
	a.recordAdminAudit(r, reviewer.ID, auditKYCReview, "user", req.UserID, req.Reason, "decision="+req.Action)

	// ADR-0021: fire-and-forget user notification. Deliberately decoupled from
	// the review transaction — a dispatch failure must never fail the
	// already-persisted review (see dispatchReviewOutcomeNotification).
	a.dispatchReviewOutcomeNotification(targetUser, finalStatus, req.Reason)

	writeJSON(w, http.StatusOK, map[string]string{"status": "reviewed", "action": req.Action})
}

// dispatchReviewOutcomeNotification informs the reviewed user of an approve or
// reject decision via notification-service's internal send endpoint
// (POST /notifications/send). It runs asynchronously: if the dispatch fails,
// the failure is logged distinctly under [KYC-NOTIFY] and swallowed — the
// review itself remains recorded and auditable, and the existing KYC status
// screens remain the source of truth. No inline retry in this iteration
// (deferred per ADR-0021).
func (a *Auth) dispatchReviewOutcomeNotification(targetUser *models.User, finalStatus models.KYCStatus, reason string) {
	if a.notificationURL == "" || a.notificationClient == nil {
		log.Printf("[KYC-NOTIFY] notification-service not configured; skipping outcome notification for user %s", targetUser.ID)
		return
	}

	kind := "KYE"
	if targetUser.Role == models.RoleOwner {
		kind = "KYB"
	}

	var notifType, title, body string
	var params map[string]string // PUSH-L10N: notification-service AR/EN push templates
	switch finalStatus {
	case models.KYCApproved:
		notifType = "kyc_approved"
		title = "Verification approved"
		body = fmt.Sprintf("Your %s verification has been approved.", kind)
	case models.KYCRejected:
		notifType = "kyc_rejected"
		title = "Verification rejected"
		body = fmt.Sprintf("Your %s verification was rejected. Reason: %s", kind, reason)
		params = map[string]string{"reason": reason}
	default:
		return
	}

	payload := map[string]any{
		"type":      notifType,
		"tenant_id": targetUser.TenantID,
		"user_id":   targetUser.ID,
		"title":     title,
		"body":      body,
	}
	if params != nil {
		payload["params"] = params
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		log.Printf("[KYC-NOTIFY] Failed to marshal outcome notification for user %s: %v", targetUser.ID, err)
		return
	}

	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[KYC-NOTIFY] Recovered from panic dispatching outcome notification for user %s: %v", targetUser.ID, rec)
			}
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		sendURL := strings.TrimSuffix(a.notificationURL, "/") + "/notifications/send"
		// #nosec G704 //nolint:gosec -- sendURL is constructed from internal service config (NOTIFICATION_SERVICE_URL)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, sendURL, bytes.NewReader(bodyBytes))
		if err != nil {
			log.Printf("[KYC-NOTIFY] Failed to build outcome notification request for user %s: %v", targetUser.ID, err)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-Token", a.internalServiceToken)

		resp, err := a.notificationClient.Do(req)
		if err != nil {
			log.Printf("[KYC-NOTIFY] FAILED to dispatch %s notification for user %s: %v (review remains recorded; status screens are source of truth)", notifType, targetUser.ID, err)
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			// #nosec G706 //nolint:gosec -- status code only; no user-controlled data interpolated
			log.Printf("[KYC-NOTIFY] notification-service returned status %d for %s notification targeting user %s", resp.StatusCode, notifType, targetUser.ID)
			return
		}
	}()
}

// GET /auth/reviewer/user-documents?user_id=...&reason=...
// POST /auth/reviewer/user-documents (JSON body: {"user_id":"...","reason":"..."})
func (a *Auth) GetUserDocuments(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use GET or POST"})
		return
	}

	reviewer, ok := a.requireReviewer(w, r, reviewerauth.DocumentsView)
	if !ok {
		return
	}

	var reqBody struct {
		UserID string `json:"user_id"`
		Email  string `json:"email"`
		Reason string `json:"reason"`
	}
	if r.Method == http.MethodPost && r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil && !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
			return
		}
	}

	userID := strings.TrimSpace(reqBody.UserID)
	if userID == "" {
		userID = strings.TrimSpace(r.URL.Query().Get("user_id"))
	}
	email := strings.TrimSpace(reqBody.Email)
	if email == "" {
		email = strings.TrimSpace(r.URL.Query().Get("email"))
	}
	if userID == "" && email == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user_id or email is required"})
		return
	}

	reason := strings.TrimSpace(reqBody.Reason)
	if reason == "" {
		reason = strings.TrimSpace(r.URL.Query().Get("reason"))
	}
	if reason == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reason is required for out-of-band document access"})
		return
	}
	if len(reason) > 1000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reason exceeds maximum length of 1000 characters"})
		return
	}

	ctx := r.Context()
	var u *models.User
	if userID != "" {
		var err error
		u, err = a.store.GetByID(ctx, userID)
		if err != nil {
			writeStoreUnavailable(w, r, err)
			return
		}
	} else {
		u = a.store.GetByEmail(ctx, email)
	}

	if u == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}

	type UserDocumentsResponse struct {
		UserID           string           `json:"user_id"`
		Email            string           `json:"email"`
		Username         string           `json:"username"`
		Role             models.Role      `json:"role"`
		KYCStatus        models.KYCStatus `json:"kyc_status,omitempty"`
		KYEStatus        models.KYCStatus `json:"kye_status,omitempty"`
		IDFrontURL       string           `json:"id_front_url,omitempty"`
		IDBackURL        string           `json:"id_back_url,omitempty"`
		SelfieURL        string           `json:"selfie_url,omitempty"`
		BusinessProofURL string           `json:"business_proof_url,omitempty"`
		DocumentErrors   []string         `json:"document_errors,omitempty"`
	}

	resp := UserDocumentsResponse{
		UserID:    u.ID,
		Email:     u.Email,
		Username:  u.Username,
		Role:      u.Role,
		KYCStatus: u.KYCStatus,
		KYEStatus: u.KYEStatus,
	}

	clientIP := handlerutil.GetClientIP(r)

	if u.IDFrontDoc != "" {
		url, err := a.storage.GetSignedURL(ctx, u.IDFrontDoc, 15*time.Minute)
		if err != nil {
			// #nosec G706 //nolint:gosec -- u.ID is loaded from DB record
			log.Printf("[AUTH] Failed to generate signed URL for id_front doc (user %s): %v", u.ID, err)
			resp.DocumentErrors = append(resp.DocumentErrors, "Failed to load id_front")
		} else {
			resp.IDFrontURL = url
			handlerutil.ShipSecurityEvent(ctx, "DOCUMENT_VIEWED", "auth-service", reviewer.ID, u.ID, fmt.Sprintf("out-of-band doc access (IDFrontDoc) key: %s reason: %s", u.IDFrontDoc, reason), clientIP)
		}
	}

	if u.IDBackDoc != "" {
		url, err := a.storage.GetSignedURL(ctx, u.IDBackDoc, 15*time.Minute)
		if err != nil {
			// #nosec G706 //nolint:gosec -- u.ID is loaded from DB record
			log.Printf("[AUTH] Failed to generate signed URL for id_back doc (user %s): %v", u.ID, err)
			resp.DocumentErrors = append(resp.DocumentErrors, "Failed to load id_back")
		} else {
			resp.IDBackURL = url
			handlerutil.ShipSecurityEvent(ctx, "DOCUMENT_VIEWED", "auth-service", reviewer.ID, u.ID, fmt.Sprintf("out-of-band doc access (IDBackDoc) key: %s reason: %s", u.IDBackDoc, reason), clientIP)
		}
	}

	if u.SelfieDoc != "" {
		url, err := a.storage.GetSignedURL(ctx, u.SelfieDoc, 15*time.Minute)
		if err != nil {
			// #nosec G706 //nolint:gosec -- u.ID is loaded from DB record
			log.Printf("[AUTH] Failed to generate signed URL for selfie doc (user %s): %v", u.ID, err)
			resp.DocumentErrors = append(resp.DocumentErrors, "Failed to load selfie")
		} else {
			resp.SelfieURL = url
			handlerutil.ShipSecurityEvent(ctx, "DOCUMENT_VIEWED", "auth-service", reviewer.ID, u.ID, fmt.Sprintf("out-of-band doc access (SelfieDoc) key: %s reason: %s", u.SelfieDoc, reason), clientIP)
		}
	}

	if u.BusinessProofDoc != "" {
		url, err := a.storage.GetSignedURL(ctx, u.BusinessProofDoc, 15*time.Minute)
		if err != nil {
			// #nosec G706 //nolint:gosec -- u.ID is loaded from DB record
			log.Printf("[AUTH] Failed to generate signed URL for business_proof doc (user %s): %v", u.ID, err)
			resp.DocumentErrors = append(resp.DocumentErrors, "Failed to load business_proof")
		} else {
			resp.BusinessProofURL = url
			handlerutil.ShipSecurityEvent(ctx, "DOCUMENT_VIEWED", "auth-service", reviewer.ID, u.ID, fmt.Sprintf("out-of-band doc access (BusinessProofDoc) key: %s reason: %s", u.BusinessProofDoc, reason), clientIP)
		}
	}

	handlerutil.ShipSecurityEvent(ctx, "USER_DOCUMENTS_RETRIEVED", "auth-service", reviewer.ID, u.ID, fmt.Sprintf("retrieved documents for user %s reason: %s", u.ID, reason), clientIP)
	a.recordAdminAudit(r, reviewer.ID, auditUserDocumentsView, "user", u.ID, reason, "")

	writeJSON(w, http.StatusOK, resp)
}

// GET /auth/documents/view?token=xxx
func (a *Auth) ViewDocument(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use GET"})
		return
	}

	reviewer, ok := a.requireReviewer(w, r, reviewerauth.DocumentsView)
	if !ok {
		return
	}

	tokenStr := r.URL.Query().Get("token")
	if tokenStr == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "token is required"})
		return
	}

	key, err := a.storage.ValidateSignedURLToken(tokenStr)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "invalid or expired token"})
		return
	}

	handlerutil.ShipSecurityEvent(r.Context(), "DOCUMENT_VIEWED", "auth-service", reviewer.ID, "", fmt.Sprintf("accessed document key: %s", key), handlerutil.GetClientIP(r))
	a.recordAdminAudit(r, reviewer.ID, auditDocumentView, "document", key, "", "")

	file, err := a.storage.OpenFile(key)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "document not found"})
		return
	}
	defer file.Close()

	ext := filepath.Ext(key)
	contentType := "application/octet-stream"
	switch ext {
	case ".jpg", ".jpeg":
		contentType = "image/jpeg"
	case ".png":
		contentType = "image/png"
	case ".pdf":
		contentType = "application/pdf"
	}

	w.Header().Set("Content-Type", contentType)
	if _, err := io.Copy(w, file); err != nil {
		// #nosec G706 //nolint:gosec -- key is validated and extracted from cryptographically signed JWT token, log injection is not possible
		log.Printf("[VIEW] failed to stream document %s: %v", key, err)
	}
}

// GET /auth/accounts
func (a *Auth) GetAccounts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use GET"})
		return
	}

	reviewer, ok := a.requireReviewer(w, r, reviewerauth.AccountsView)
	if !ok {
		return
	}

	search := r.URL.Query().Get("search")
	role := r.URL.Query().Get("role")
	status := r.URL.Query().Get("status")

	page64, limit64 := handlerutil.ParsePaginationParamsClamped(r, 20, 100)
	page, limit := int(page64), int(limit64)

	ctx := r.Context()
	var (
		users []*models.User
		total int
		err   error
	)
	if ids := splitIDs(r.URL.Query().Get("ids")); len(ids) > 0 {
		// The console puts names on the ids in its tables with this.
		users, err = a.store.GetUsersByIDs(ctx, ids)
		page, limit, total = 1, maxAccountIDs, len(users)
	} else {
		users, total, err = a.store.ListAccounts(ctx, search, role, status, page, limit)
	}
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}

	items := make([]models.AccountDirectoryItem, 0, len(users))
	for _, u := range users {
		items = append(items, accountItem(u))
	}

	handlerutil.ShipSecurityEvent(ctx, "ACCOUNTS_LISTED", "auth-service", reviewer.ID, "", fmt.Sprintf("listed accounts search=%q role=%q status=%q page=%d limit=%d total=%d", search, role, status, page, limit, total), handlerutil.GetClientIP(r))

	writeJSON(w, http.StatusOK, models.AccountDirectoryResponse{
		Accounts: items,
		Total:    total,
		Page:     page,
		Limit:    limit,
	})
}

// POST /auth/accounts/suspend or POST /auth/accounts/{id}/suspend
func (a *Auth) SuspendAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	reviewer, ok := a.requireReviewer(w, r, reviewerauth.AccountsStop)
	if !ok {
		return
	}

	// Extract target user ID from PathValue, URL path prefix, or JSON body
	targetUserID := r.PathValue("id")
	if targetUserID == "" && strings.HasPrefix(r.URL.Path, "/auth/accounts/") {
		trimmed := strings.TrimPrefix(r.URL.Path, "/auth/accounts/")
		if idx := strings.Index(trimmed, "/suspend"); idx > 0 {
			targetUserID = trimmed[:idx]
		}
	}

	var req models.SuspendAccountRequest
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
	}
	if targetUserID == "" {
		targetUserID = req.UserID
	}

	if targetUserID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user_id is required"})
		return
	}

	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reason is required for suspension"})
		return
	}
	if len(reason) > 1000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reason exceeds maximum length of 1000 characters"})
		return
	}

	ctx := r.Context()
	targetUser, err := a.store.GetByID(ctx, targetUserID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if targetUser == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}

	// SEC-07b: invalidate active JWT tokens in Redis across all services
	// BEFORE persisting the suspension, same order as SEC-07's freeze. If
	// any revocation fails the suspension is aborted with 503 and nothing is
	// persisted, so there is never a suspended-but-unrevoked account. The
	// admin retries; until then ValidateToken already fails closed for every
	// token while Redis is unreachable.
	//
	// F-04: when suspending an owner, the cascade covers all tenant
	// employees. A failure on ANY of them aborts the whole suspension
	// (owner included): a partially revoked tenant is not reported as
	// suspended. Revocations that already landed stay in place, which only
	// logs those users out (fail closed).
	//
	// The employee lookup fails closed too: a store error aborts the
	// suspension instead of being read as "no employees", which would leave
	// every employee session alive under a suspended owner.
	revokeIDs := []string{targetUserID}
	if targetUser.Role == "owner" {
		employees, err := a.store.GetEmployeesByOwner(ctx, targetUserID)
		if err != nil {
			shipSecurityEvent(ctx, "ACCOUNT_SUSPEND_REVOKE_FAILED", "auth-service", reviewer.ID, targetUserID, "suspension aborted: employee lookup for session revocation failed, account not suspended", handlerutil.GetClientIP(r))
			handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "account suspension temporarily unavailable, please retry", err)
			return
		}
		for _, emp := range employees {
			if emp != nil && emp.ID != "" {
				revokeIDs = append(revokeIDs, emp.ID)
			}
		}
	}
	for _, id := range revokeIDs {
		if err := a.revokeUserAccess(ctx, id); err != nil {
			shipSecurityEvent(ctx, "ACCOUNT_SUSPEND_REVOKE_FAILED", "auth-service", reviewer.ID, targetUserID, fmt.Sprintf("suspension aborted: session revocation failed for user %s, account not suspended", id), handlerutil.GetClientIP(r))
			handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "account suspension temporarily unavailable, please retry", err)
			return
		}
	}

	// Atomic CAS update: only suspend if not already suspended
	suspended, err := a.store.SuspendUser(ctx, targetUserID, reason, reviewer.ID)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	if !suspended {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "account is already suspended"})
		return
	}

	reRevokeAfterPersist(ctx, "ACCOUNT_SUSPEND_REREVOKE_FAILED", reviewer.ID, targetUserID, handlerutil.GetClientIP(r), revokeIDs...)

	// Append audit log
	if err := a.store.AppendAudit(ctx, models.AuditEntry{
		EmployeeID: reviewer.ID,
		TenantID:   targetUser.ID,
		Action:     "ACCOUNT_SUSPENDED",
		Timestamp:  time.Now().UTC(),
	}); err != nil {
		log.Printf("[AUTH] Failed to record account suspension in audit log: %v", err)
	}

	handlerutil.ShipSecurityEvent(ctx, "ACCOUNT_SUSPENDED", "auth-service", reviewer.ID, targetUserID, fmt.Sprintf("reason: %s", reason), handlerutil.GetClientIP(r))
	a.recordAdminAudit(r, reviewer.ID, auditAccountSuspend, "user", targetUserID, reason, "")

	// Dispatch notification fire-and-forget
	a.dispatchAccountStatusNotification(targetUser, models.AccountStatusSuspended, reason)

	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "suspended",
		"user_id":        targetUserID,
		"account_status": models.AccountStatusSuspended,
	})
}

// POST /auth/accounts/reactivate or POST /auth/accounts/{id}/reactivate
func (a *Auth) ReactivateAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	reviewer, ok := a.requireReviewer(w, r, reviewerauth.AccountsStop)
	if !ok {
		return
	}

	// Extract target user ID from PathValue, URL path prefix, or JSON body
	targetUserID := r.PathValue("id")
	if targetUserID == "" && strings.HasPrefix(r.URL.Path, "/auth/accounts/") {
		trimmed := strings.TrimPrefix(r.URL.Path, "/auth/accounts/")
		if idx := strings.Index(trimmed, "/reactivate"); idx > 0 {
			targetUserID = trimmed[:idx]
		}
	}

	var req models.ReactivateAccountRequest
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
	}
	if targetUserID == "" {
		targetUserID = req.UserID
	}

	if targetUserID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user_id is required"})
		return
	}

	reason := strings.TrimSpace(req.Reason)
	if len(reason) > 1000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reason exceeds maximum length of 1000 characters"})
		return
	}

	ctx := r.Context()
	targetUser, err := a.store.GetByID(ctx, targetUserID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if targetUser == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}

	// Atomic CAS update: only reactivate if currently suspended
	reactivated, err := a.store.ReactivateUser(ctx, targetUserID, reason, reviewer.ID)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	if !reactivated {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "account is already active"})
		return
	}

	// Append audit log
	if err := a.store.AppendAudit(ctx, models.AuditEntry{
		EmployeeID: reviewer.ID,
		TenantID:   targetUser.ID,
		Action:     "ACCOUNT_REACTIVATED",
		Timestamp:  time.Now().UTC(),
	}); err != nil {
		log.Printf("[AUTH] Failed to record account reactivation in audit log: %v", err)
	}

	handlerutil.ShipSecurityEvent(ctx, "ACCOUNT_REACTIVATED", "auth-service", reviewer.ID, targetUserID, fmt.Sprintf("reason: %s", reason), handlerutil.GetClientIP(r))
	a.recordAdminAudit(r, reviewer.ID, auditAccountReactivate, "user", targetUserID, reason, "")

	// Dispatch notification fire-and-forget
	a.dispatchAccountStatusNotification(targetUser, models.AccountStatusActive, reason)

	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "reactivated",
		"user_id":        targetUserID,
		"account_status": models.AccountStatusActive,
	})
}

// dispatchAccountStatusNotification informs the affected user of account suspension or reactivation
// via notification-service's internal send endpoint (POST /notifications/send).
func (a *Auth) dispatchAccountStatusNotification(targetUser *models.User, newStatus models.AccountStatus, reason string) {
	if a.notificationURL == "" || a.notificationClient == nil {
		log.Printf("[ACCOUNT-NOTIFY] notification-service not configured; skipping account status notification for user %s", targetUser.ID)
		return
	}

	var notifType, title, body string
	var params map[string]string // PUSH-L10N: notification-service AR/EN push templates
	switch newStatus {
	case models.AccountStatusSuspended:
		notifType = "account_suspended"
		title = "Account suspended"
		body = fmt.Sprintf("Your account has been suspended. Reason: %s", reason)
		params = map[string]string{"reason": reason}
	case models.AccountStatusActive:
		notifType = "account_reactivated"
		title = "Account reactivated"
		body = "Your account has been reactivated and access has been restored."
	default:
		return
	}

	payload := map[string]any{
		"type":      notifType,
		"tenant_id": targetUser.TenantID,
		"user_id":   targetUser.ID,
		"title":     title,
		"body":      body,
	}
	if params != nil {
		payload["params"] = params
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		// #nosec G706 //nolint:gosec -- log format string does not interpolate unsanitized user inputs
		log.Printf("[ACCOUNT-NOTIFY] Failed to marshal account status notification for user %s: %v", targetUser.ID, err)
		return
	}

	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				// #nosec G706 //nolint:gosec -- log format string does not interpolate unsanitized user inputs
				log.Printf("[ACCOUNT-NOTIFY] Recovered from panic dispatching account status notification for user %s: %v", targetUser.ID, rec)
			}
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		sendURL := strings.TrimSuffix(a.notificationURL, "/") + "/notifications/send"
		// #nosec G704 //nolint:gosec -- sendURL is constructed from internal service config (NOTIFICATION_SERVICE_URL)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, sendURL, bytes.NewReader(bodyBytes))
		if err != nil {
			// #nosec G706 //nolint:gosec -- log format string does not interpolate unsanitized user inputs
			log.Printf("[ACCOUNT-NOTIFY] Failed to build account status notification request for user %s: %v", targetUser.ID, err)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-Token", a.internalServiceToken)

		resp, err := a.notificationClient.Do(req)
		if err != nil {
			// #nosec G706 //nolint:gosec -- log format string does not interpolate unsanitized user inputs
			log.Printf("[ACCOUNT-NOTIFY] FAILED to dispatch %s notification for user %s: %v", notifType, targetUser.ID, err)
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			// #nosec G706 //nolint:gosec -- status code only; no user-controlled data interpolated
			log.Printf("[ACCOUNT-NOTIFY] notification-service returned status %d for %s notification targeting user %s", resp.StatusCode, notifType, targetUser.ID)
			return
		}
	}()
}

func hashTokenPrefix(token string) string {
	sum := sha256.Sum256([]byte(token))
	hexStr := hex.EncodeToString(sum[:])
	if len(hexStr) > 16 {
		return hexStr[:16]
	}
	return hexStr
}

// ConsoleClientIPHeader carries the reviewer's browser IP from the
// kyc-reviewer-console (or the gateway's reviewer version handler) to
// auth-service, for the per-IP reviewer rate limit.
const ConsoleClientIPHeader = reviewerauth.ConsoleClientIPHeader

// getReviewerClientIP returns the key for the per-IP reviewer rate limit.
// X-Forwarded-For and X-Real-IP are never trusted here: every hop can append
// to them, and a caller that rotated them got a fresh per-IP budget on each
// attempt. Only the dedicated X-Console-Client-IP header is trusted, and only
// on a request that presents the valid X-Internal-Token (the console, or the
// gateway's reviewer version handler, which both sit on saas-net) and whose
// value parses as an IP. Everything else keys on RemoteAddr.
//
// A verified mTLS certificate named in certCallers is trusted the same way.
func (a *Auth) getReviewerClientIP(r *http.Request, certCallers ...string) string {
	if reviewerauth.HasInternalToken(r, a.internalServiceToken) || tlsutil.PeerIs(r, certCallers...) {
		if ip := cleanIP(strings.TrimSpace(r.Header.Get(ConsoleClientIPHeader))); ip != "" && net.ParseIP(ip) != nil {
			return ip
		}
	}
	return cleanIP(r.RemoteAddr)
}

func cleanIP(ip string) string {
	if strings.Contains(ip, "]") {
		if idx := strings.LastIndex(ip, ":"); idx != -1 {
			ip = ip[:idx]
		}
		ip = strings.Trim(ip, "[]")
	} else if count := strings.Count(ip, ":"); count == 1 {
		if idx := strings.LastIndex(ip, ":"); idx != -1 {
			ip = ip[:idx]
		}
	}
	return ip
}

// ReviewerRateLimitError indicates that the reviewer login attempt was rejected due to rate limiting.
type ReviewerRateLimitError struct {
	Remaining time.Duration
}

func (e *ReviewerRateLimitError) Error() string {
	return fmt.Sprintf("too many failed reviewer login attempts. Please try again in %.0f seconds.", e.Remaining.Seconds())
}

func writeReviewerAuthError(w http.ResponseWriter, err error) {
	var rle *ReviewerRateLimitError
	if errors.As(err, &rle) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": rle.Error(),
		})
		return
	}
	body := map[string]string{"error": "unauthorized"}
	switch {
	case errors.Is(err, errReviewerExpired):
		body["code"], body["message"] = "reviewer_token_expired", "this token has expired, ask an admin for a new one"
	case errors.Is(err, errReviewerStopped):
		body["code"], body["message"] = "reviewer_stopped", "this account has been stopped"
	case errors.Is(err, errReviewerUnregistered):
		body["code"], body["message"] = "app_not_registered", "an admin has to register your authenticator app first"
	case errors.Is(err, errReviewerCodeRequired):
		body["code"], body["message"] = "code_required", "sign in with the code of your authenticator app first"
	case errors.Is(err, errSessionEnded):
		body["code"], body["message"] = "session_ended", "this session is over, sign in again"
	}
	writeJSON(w, http.StatusUnauthorized, body)
}

// A reviewer who presents their own token but may no longer use it.
var (
	errReviewerExpired = errors.New("reviewer token expired")
	errReviewerStopped = errors.New("reviewer stopped")
	// errReviewerUnregistered: the app of a new token is not registered yet.
	errReviewerUnregistered = errors.New("reviewer app not registered")
	// errReviewerCodeRequired: the token alone, of someone with an app.
	errReviewerCodeRequired = errors.New("reviewer code required")
	errSessionEnded         = errors.New("console session ended")
)

// authenticateReviewer verifies the reviewer's credentials.
// It checks both the X-Internal-Token and the X-Reviewer-Token headers.
// Defaulting to requiring both as the safer option (internal network context + reviewer token).
// Enforces rate limiting keyed by token hash prefix + forwarded client IP (trusted via internal token), with a global ceiling.
func (a *Auth) authenticateReviewer(r *http.Request) (*models.Reviewer, error) {
	return a.authenticateReviewerFrom(r)
}

// requireReviewer authenticates the reviewer and checks that they may do what
// p covers (ADR-0033). When it returns false it has already answered the
// request.
func (a *Auth) requireReviewer(w http.ResponseWriter, r *http.Request, p reviewerauth.Permission) (*models.Reviewer, bool) {
	reviewer, err := a.authenticateReviewer(r)
	if err != nil {
		writeReviewerAuthError(w, err)
		return nil, false
	}
	return reviewer, reviewerauth.Allow(w, r, "auth-service", reviewer.Identity(), p)
}

// authenticateReviewerFrom is authenticateReviewer where, besides the
// X-Internal-Token, a verified mTLS certificate named in certCallers counts
// as the internal network context. Only GET /auth/reviewer/verify and
// GET /admin/staff pass a name (the weft chat service, which holds no internal
// token), so the reviewer write endpoints still require the token.
//
// Such a caller relays tokens from public routes, where anyone can send
// made-up ones. Its failures are therefore counted per end client, apart from
// the console's keys, and never toward the global ceiling: otherwise a few
// strangers could lock every reviewer out of the whole platform.
func (a *Auth) authenticateReviewerFrom(r *http.Request, certCallers ...string) (*models.Reviewer, error) {
	// FLAGGED: Operationally, KYB/KYE reviews could be performed by internal staff via an internal network
	// or remote staff over HTTPS. As it is unclear whether remote access is required without the internal token,
	// we default to the safer option of requiring BOTH the X-Internal-Token (internal network context)
	// and the reviewer token (X-Reviewer-Token).

	// 1. Verify X-Internal-Token header
	relayed := tlsutil.PeerIs(r, certCallers...)
	if !relayed && !reviewerauth.HasInternalToken(r, a.internalServiceToken) {
		return nil, errors.New("unauthorized internal token")
	}

	// 2. Check global failed-attempt ceiling
	if locked, remaining := a.limiter.IsReviewerGlobalLocked(); locked {
		return nil, &ReviewerRateLimitError{Remaining: remaining}
	}

	// 3. Extract the forwarded client IP (trusted because step 1 passed)
	clientIP := a.getReviewerClientIP(r, certCallers...)
	if relayed {
		clientIP = "chat:" + clientIP
	}
	// recordFailure counts a refused attempt against keys and returns the
	// longest lockout it caused, 0 when none.
	recordFailure := func(keys ...string) time.Duration {
		var longest time.Duration
		for _, key := range keys {
			longest = max(longest, a.limiter.RecordReviewerFailure(key))
		}
		if !relayed {
			longest = max(longest, a.limiter.RecordReviewerGlobalFailure())
		}
		return longest
	}

	// Check if client IP is currently locked out
	if locked, remaining := a.limiter.IsReviewerLocked(clientIP); locked {
		return nil, &ReviewerRateLimitError{Remaining: remaining}
	}

	// 4. Verify X-Reviewer-Token header
	reviewerToken := r.Header.Get("X-Reviewer-Token")
	if reviewerToken == "" {
		if remaining := recordFailure(clientIP); remaining > 0 {
			return nil, &ReviewerRateLimitError{Remaining: remaining}
		}
		return nil, errors.New("missing reviewer token")
	}

	tokenPrefixKey := "tok_prefix:" + hashTokenPrefix(reviewerToken)
	// Check if attempted token hash prefix is currently locked out
	if locked, remaining := a.limiter.IsReviewerLocked(tokenPrefixKey); locked {
		return nil, &ReviewerRateLimitError{Remaining: remaining}
	}

	ctx := r.Context()
	if strings.HasPrefix(reviewerToken, consoleSessionPrefix) {
		rev, err := a.reviewerBySession(ctx, reviewerToken)
		if errors.Is(err, errSessionEnded) && relayed {
			recordFailure(clientIP)
		}
		return rev, err
	}
	rev, err := a.store.GetReviewerByToken(ctx, reviewerToken)
	if err != nil {
		if remaining := recordFailure(clientIP, tokenPrefixKey); remaining > 0 {
			return nil, &ReviewerRateLimitError{Remaining: remaining}
		}
		return nil, errors.New("invalid reviewer token")
	}

	// Constant-time confirmation against the single candidate row. The stored
	// credential is a SHA-256 digest for all reviewers onboarded since the
	// at-rest hashing migration, so the presented RAW token must be hashed
	// before comparison; legacy plaintext rows compare directly.
	if !store.MatchesStoredReviewerCredential(rev.Token, reviewerToken) {
		if remaining := recordFailure(clientIP, tokenPrefixKey); remaining > 0 {
			return nil, &ReviewerRateLimitError{Remaining: remaining}
		}
		return nil, errors.New("invalid reviewer token")
	}

	// A stopped or expired token is its holder's own, not a guess, so it does
	// not count toward the lockout that other reviewers share.
	now := time.Now().UTC()
	if err := reviewerAccess(rev, now); err != nil {
		return nil, err
	}
	// Only a token from before sign-in codes works by itself.
	if rev.AppSecret != "" {
		return nil, errReviewerCodeRequired
	}
	if rev.TokenIssuedAt == nil {
		if err := a.store.StartReviewerTokenClock(ctx, rev.ID, now); err != nil {
			log.Printf("[AUTH] reviewer %s: %s", strconv.Quote(rev.ID), strconv.Quote(err.Error()))
		} else {
			rev.TokenIssuedAt = &now
		}
	}

	if err := a.store.LoadReviewerRole(ctx, rev); err != nil {
		return nil, err
	}

	// Reset failure counter on successful authentication
	a.limiter.ResetReviewer(clientIP)
	a.limiter.ResetReviewer(tokenPrefixKey)

	return rev, nil
}

// VerifyReviewer verifies a reviewer's token and returns reviewer identity.
// GET /auth/reviewer/verify
func (a *Auth) VerifyReviewer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use GET"})
		return
	}

	reviewer, err := a.authenticateReviewerFrom(r, tlsutil.CallerChatService)
	if err != nil {
		writeReviewerAuthError(w, err)
		return
	}

	id := reviewer.Identity()
	writeJSON(w, http.StatusOK, map[string]any{
		"id":        id.ID,
		"name":      id.Name,
		"role":      string(id.Role),
		"role_name": reviewer.RoleName(),
		// What they can do, for every level: the console and the weft chat
		// service go by it.
		"permissions": id.Granted(),
		// The console warns its user before the token runs out.
		"token_expires_at": reviewer.TokenExpiresAt(),
	})
}

// Logout ends the session of the token.
//
// POST /auth/logout
// Accepts, optionally: { "restore_credential_id": "..." }, the restore key of
// this device, which is deleted too. When that fails nothing is revoked, so
// the app can call again.
func (a *Auth) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	authHeader := r.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing or invalid authorization header, Bearer token required"})
		return
	}
	tokenStr := strings.TrimPrefix(authHeader, "Bearer ")

	r.Body = http.MaxBytesReader(w, r.Body, maxRestoreKeyBodyBytes)
	var req struct {
		RestoreCredentialID string `json:"restore_credential_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}
	if req.RestoreCredentialID != "" {
		// An expired token may still log out, as in RevokeToken.
		claims, err := jwtutil.ValidateToken(tokenStr)
		if err != nil && !errors.Is(err, jwtutil.ErrExpiredToken) {
			handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeUnauthorized, "logout failed", err)
			return
		}
		if err := a.store.DeleteRestoreKey(r.Context(), claims.UserID, req.RestoreCredentialID); err != nil {
			writeRestoreUnavailable(w, r, err)
			return
		}
	}

	err := jwtutil.RevokeToken(tokenStr)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeUnauthorized, "logout failed", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "successfully logged out"})
}

// ResendOTPRequest represents the payload for resending an OTP.
type ResendOTPRequest struct {
	Email string `json:"email"`
}

// ResendOTP handles resending a fresh OTP for unconfirmed accounts.
func (a *Auth) ResendOTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed, use POST",
		})
		return
	}

	var req ResendOTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	if req.Email == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "email is required",
		})
		return
	}

	clientIP := a.getClientIP(r)

	// Check if IP is locked out
	if locked, remaining := a.limiter.IsLocked(clientIP); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts from this IP. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	// Check if Email is locked out
	if locked, remaining := a.limiter.IsLocked(req.Email); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts for this email. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	ctx := r.Context()

	// Generic success response to avoid identity leakage
	genericResponse := map[string]any{
		"status":  "success",
		"message": "OTP dispatched",
	}

	user := a.store.GetByEmail(ctx, req.Email)
	if user != nil {
		// If user has an active, unverified 2FA login challenge, generate and dispatch a new OTP.
		if user.OTPCode != "" && !user.OTPVerified && user.EffectiveAccountStatus() != models.AccountStatusSuspended && user.IsActive {
			otpCode, err := generate6DigitOTP()
			if err != nil {
				handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate OTP", err)
				return
			}
			if err := a.store.SetOTP(ctx, user.Email, otpCode); err != nil {
				handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to set OTP", err)
				return
			}
			if err := a.dispatcher.Dispatch(user.Email, otpCode); err != nil {
				log.Printf("[AUTH] OTP resend dispatch error via %s: %v", a.dispatcher.Name(), err)
			}
			if a.isLocal {
				log.Printf("[AUTH] OTP generated for 2FA login resend: email=%s code=%s dispatcher=%s",
					user.Email, otpCode, a.dispatcher.Name())
				genericResponse["dev_otp"] = otpCode
			} else {
				log.Printf("[AUTH] OTP generated for 2FA login resend: email=%s dispatcher=%s",
					user.Email, a.dispatcher.Name())
			}
			a.limiter.RecordFailure(clientIP)
			a.limiter.RecordFailure(req.Email)
			writeJSON(w, http.StatusOK, genericResponse)
			return
		}

		// Existing user without pending login challenge: record limiter failure and return generic response
		a.limiter.RecordFailure(clientIP)
		a.limiter.RecordFailure(req.Email)
		writeJSON(w, http.StatusOK, genericResponse)
		return
	}

	// Check if a pending signup exists for this email
	pending := a.store.GetPendingSignup(ctx, req.Email)
	if pending == nil {
		a.limiter.RecordFailure(clientIP)
		a.limiter.RecordFailure(req.Email)
		writeJSON(w, http.StatusOK, genericResponse)
		return
	}

	// Pending signup found: generate a fresh 6-digit OTP code and overwrite the pending signup.
	otpCode, err := generate6DigitOTP()
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate OTP", err)
		return
	}
	if err := a.store.SetPendingSignup(ctx, req.Email, pending, otpCode); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to set OTP", err)
		return
	}

	// Dispatch via the configured dispatcher (mock logs to stdout).
	if err := a.dispatcher.Dispatch(req.Email, otpCode); err != nil {
		log.Printf("[AUTH] OTP resend dispatch error via %s: %v", a.dispatcher.Name(), err)
	}

	if a.isLocal {
		log.Printf("[AUTH] OTP generated for resend: email=%s code=%s dispatcher=%s",
			req.Email, otpCode, a.dispatcher.Name())
		genericResponse["dev_otp"] = otpCode
	} else {
		log.Printf("[AUTH] OTP generated for resend: email=%s dispatcher=%s",
			req.Email, a.dispatcher.Name())
	}

	// Record request in rate limiter
	a.limiter.RecordFailure(clientIP)
	a.limiter.RecordFailure(req.Email)

	writeJSON(w, http.StatusOK, genericResponse)
}

// ---------------------------------------------------------------------------
// POST /auth/forgot-password
// ---------------------------------------------------------------------------

// ForgotPassword dispatches a 6-digit password reset OTP to the specified email if registered.
// Regardless of whether the email exists or OTP generation fails, it returns an identical 200 OK
// response to prevent identity enumeration.
func (a *Auth) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed, use POST",
		})
		return
	}

	var req models.ForgotPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	if req.Email == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "email is required",
		})
		return
	}

	clientIP := a.getClientIP(r)

	// Rate limiting check on client IP
	if locked, remaining := a.limiter.IsLocked(clientIP); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts from this IP. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	// Rate limiting check on Email
	if locked, remaining := a.limiter.IsLocked(req.Email); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts for this email. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	ctx := r.Context()
	user := a.store.GetByEmail(ctx, req.Email)

	// Base response payload identical for all cases to prevent account enumeration.
	resp := map[string]any{
		"status":  "success",
		"message": "If an account exists for this email, a reset code has been sent.",
	}

	if user == nil {
		a.limiter.RecordFailure(clientIP)
		a.limiter.RecordFailure(req.Email)
		writeJSON(w, http.StatusOK, resp)
		return
	}

	// User exists: generate OTP, encrypt & store in MongoDB, and dispatch.
	otpCode, err := generate6DigitOTP()
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate OTP", err)
		return
	}

	if err := a.store.SetOTP(ctx, user.Email, otpCode); err != nil {
		log.Printf("[AUTH] Failed to set password reset OTP for %s: %v", user.Email, err)
		writeJSON(w, http.StatusOK, resp)
		return
	}

	if err := a.dispatcher.Dispatch(user.Email, otpCode); err != nil {
		log.Printf("[AUTH] Password reset OTP dispatch error for %s via %s: %v", user.Email, a.dispatcher.Name(), err)
	}

	if a.isLocal {
		log.Printf("[AUTH] Password reset OTP generated: email=%s code=%s dispatcher=%s",
			user.Email, otpCode, a.dispatcher.Name())
		resp["dev_otp"] = otpCode
	} else {
		log.Printf("[AUTH] Password reset OTP generated: email=%s dispatcher=%s",
			user.Email, a.dispatcher.Name())
	}

	writeJSON(w, http.StatusOK, resp)
}

// ---------------------------------------------------------------------------
// POST /auth/reset-password/verify-code (ADR-0026 phase 1)
// ---------------------------------------------------------------------------

// VerifyResetCode validates a password-reset OTP code WITHOUT changing the
// password or issuing any session/token. On success it mints a single-use,
// short-lived phase-2 reset token (returned raw exactly once, in this
// response) and stores only its hash — the store atomically consumes the
// code and writes the token fields in one write. The new password is set
// later via POST /auth/reset-password, which requires that token. This must
// NOT be confused with a.VerifyOTP (auth.go VerifyOTP), which serves the
// login/signup 2FA flow and issues JWTs — a reset code must never become
// an authentication grant.
//
// Accepts: { "email", "otp" }
func (a *Auth) VerifyResetCode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed, use POST",
		})
		return
	}

	var req models.VerifyResetCodeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	if req.Email == "" || req.OTP == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "email and otp are required",
		})
		return
	}

	clientIP := a.getClientIP(r)

	// Rate limiting check on client IP — BEFORE any OTP comparison.
	if locked, remaining := a.limiter.IsLocked(clientIP); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts from this IP. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	// Rate limiting check on Email — BEFORE any OTP comparison.
	if locked, remaining := a.limiter.IsLocked(req.Email); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts for this email. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	// Wrong codes are counted apart from wrong passwords: signing in with a
	// correct password must not buy more guesses at the code.
	if locked, remaining := a.limiter.IsCodeLocked(req.Email); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts for this email. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	ctx := r.Context()

	// Validate OTP against MongoDB and mint the phase-2 token atomically
	// (code consumed + token hash/expiry written in one update). Every
	// failure cause — unknown email, wrong code, expired code, no code
	// pending — returns an error here and maps to the SAME generic response
	// below (no oracle).
	rawToken, err := a.store.VerifyOTPAndIssueResetToken(ctx, req.Email, req.OTP)
	if err != nil {
		a.limiter.RecordFailure(clientIP)
		a.limiter.RecordFailure(req.Email)
		a.limiter.RecordCodeFailure(req.Email)
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "invalid or expired OTP code",
		})
		return
	}

	// Reset limiter on successful code verification
	a.limiter.Reset(clientIP)
	a.limiter.Reset(req.Email)
	a.limiter.ResetCode(req.Email)

	log.Printf("[AUTH] Password reset code verified for email=%s", req.Email)

	// The raw token is returned EXACTLY once, here — never logged, never
	// persisted. No session, no user object.
	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "success",
		"message":     "reset code verified",
		"reset_token": rawToken,
	})
}

// ---------------------------------------------------------------------------
// POST /auth/reset-password (ADR-0026 phase 2)
// ---------------------------------------------------------------------------

// ResetPassword sets a new password for the holder of a live phase-1 reset
// token (POST /auth/reset-password/verify-code). It accepts NO raw OTP
// code, and the email alone is NOT sufficient: the caller must present the
// single-use token, proving it is the same party that supplied the correct
// OTP. The token's own short expiry (from verification time) is the only
// deadline — otp_expires_at no longer gates this endpoint. On success the
// token (and the OTP fields) are cleared so the token cannot be reused for
// a second reset.
func (a *Auth) ResetPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed, use POST",
		})
		return
	}

	var req models.ResetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	if req.Email == "" || req.NewPassword == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "email and new_password are required",
		})
		return
	}

	clientIP := a.getClientIP(r)

	// Rate limiting check on client IP
	if locked, remaining := a.limiter.IsLocked(clientIP); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts from this IP. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	// Rate limiting check on Email
	if locked, remaining := a.limiter.IsLocked(req.Email); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts for this email. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	ctx := r.Context()

	// Phase-2 gate (ADR-0026 as amended): possession of a live reset token.
	// An empty/missing token is NOT a distinct 400 path — it falls through
	// to the same generic 401 as a wrong or expired one, so the endpoint
	// never distinguishes "no token" from "bad token". All failure causes —
	// unknown email, no token issued, wrong token, expired token — record
	// rate-limit failures and return the SAME generic error (no oracle).
	user, err := a.store.VerifyResetToken(ctx, req.Email, req.ResetToken)
	if err != nil {
		a.limiter.RecordFailure(clientIP)
		a.limiter.RecordFailure(req.Email)
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "invalid or expired reset verification",
		})
		return
	}

	// Reset limiter on successful verification check
	a.limiter.Reset(clientIP)
	a.limiter.Reset(req.Email)

	// SEC-03: enforce the shared password policy after token verification
	// (so invalid-token probes keep returning the same generic 401 and no
	// policy oracle is exposed before possession is proven) and before
	// hashing. A rejected attempt does NOT consume the single-use token:
	// the holder can retry with a compliant password.
	if err := passwordpolicy.Validate(req.NewPassword); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": err.Error(),
		})
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to hash password", err)
		return
	}

	// SEC-07b: revoke every existing session BEFORE the new password is
	// persisted. If revocation fails the reset fails closed: the password is
	// NOT changed and the reset token is NOT consumed, so the holder can
	// retry once Redis is back. The reverse order (persist, roll back on
	// revoke failure) can itself fail mid-rollback and leave a new password
	// with the old sessions still alive, which is what this guards against.
	// If revocation succeeds but the update below fails, the user is merely
	// logged out with the old password intact (fail closed).
	if err := a.revokeUserAccess(ctx, user.ID); err != nil {
		shipSecurityEvent(ctx, "PASSWORD_RESET_REVOKE_FAILED", "auth-service", user.ID, user.TenantID, "password reset aborted: session revocation failed, password unchanged", clientIP)
		handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "password reset temporarily unavailable, please retry", err)
		return
	}

	// Update password and clear the token + OTP fields so neither the token
	// nor the code can be reused for a second reset (single-use).
	update := bson.M{
		"$set": bson.M{
			"password":               string(hashedPassword),
			"otp_code":               "",
			"otp_verified":           false,
			"otp_expires_at":         time.Time{},
			"reset_token_hash":       "",
			"reset_token_expires_at": time.Time{},
		},
	}

	if err := a.store.UpdateUser(ctx, user.ID, update); err != nil {
		log.Printf("[AUTH] Failed to update user password for user %s: %v", user.ID, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to update password",
		})
		return
	}

	reRevokeAfterPersist(ctx, "PASSWORD_RESET_REREVOKE_FAILED", user.ID, user.TenantID, clientIP, user.ID)

	log.Printf("[AUTH] Password reset successfully for email=%s user_id=%s", user.Email, user.ID)

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "success",
		"message": "password reset successfully",
	})
}

// GET /auth/user/public-profile?id=<target_id>&requester_id=<token>
// GetPublicProfile returns only non-sensitive, public profile fields (ID and username).
// Note: This endpoint is consciously designed to allow any authenticated user to lookup
// another user's username by ID (acting as a public display name), while strictly
// excluding sensitive user attributes (kyc_status, role, tenant_id, email) to prevent
// information disclosure.
func (a *Auth) GetPublicProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed, use GET",
		})
		return
	}

	targetID := r.URL.Query().Get("id")
	if targetID == "" {
		targetID = r.URL.Query().Get("user_id")
	}
	if targetID == "" {
		targetID = r.URL.Query().Get("user_token")
	}
	if targetID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "id parameter is required",
		})
		return
	}

	// If targetID is a JWT token alias, resolve to UserID
	if claims, err := jwtutil.ValidateToken(targetID); err == nil && claims.UserID != "" {
		targetID = claims.UserID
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
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "requester_id parameter or Authorization header is required",
		})
		return
	}

	// Validate requester token signature
	_, err := jwtutil.ValidateToken(requesterToken)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
		return
	}

	ctx := r.Context()
	user, err := a.store.GetByID(ctx, targetID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if user == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": "user not found",
		})
		return
	}

	// Return ONLY public, non-sensitive profile information
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"id":       user.ID,
		"username": user.Username,
	})
}

// EmployeeResponse represents an employee item returned by GetEmployees.
type EmployeeResponse struct {
	ID        string           `json:"id"`
	Username  string           `json:"username"`
	Email     string           `json:"email"`
	IsActive  bool             `json:"is_active"`
	KYEStatus models.KYCStatus `json:"kye_status,omitempty"`
	CreatedAt time.Time        `json:"created_at"`
}

// GetEmployees returns all employees registered under the caller's tenant owner account.
//
// GET /auth/employees
func (a *Auth) GetEmployees(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use GET"})
		return
	}

	tokenStr := ""
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		tokenStr = strings.TrimPrefix(authHeader, "Bearer ")
	} else {
		tokenStr = r.URL.Query().Get("owner_token")
	}
	if tokenStr == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authorization token required"})
		return
	}

	claims, err := jwtutil.ValidateToken(tokenStr)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeUnauthorized, "missing or invalid authorization", err)
		return
	}

	ctx := r.Context()
	owner, err := a.store.GetByID(ctx, claims.UserID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if owner == nil || owner.Role != models.RoleOwner {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: owner role required"})
		return
	}

	if limited, remaining := a.limiter.CheckAndRecord(owner.ID); limited {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many requests for this account. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	// Fail closed: a lookup error is an error response, not an empty list
	// (an owner shown "no employees" could not freeze anyone).
	employees, err := a.store.GetEmployeesByOwner(ctx, owner.ID)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to load employees", err)
		return
	}

	res := make([]EmployeeResponse, 0, len(employees))
	for _, emp := range employees {
		if emp == nil {
			continue
		}
		res = append(res, EmployeeResponse{
			ID:        emp.ID,
			Username:  emp.Username,
			Email:     emp.Email,
			IsActive:  emp.IsActive,
			KYEStatus: emp.KYEStatus,
			CreatedAt: emp.CreatedAt,
		})
	}

	writeJSON(w, http.StatusOK, res)
}

// ---------------------------------------------------------------------------
// POST /auth/device-token & DELETE /auth/device-token
// ---------------------------------------------------------------------------

// DeviceToken handles registration, update, and removal of client device tokens.
//
// Accepts:
// POST: { "token": "...", "platform": "android|ios|web", "action": "register|unregister"?, "locale": "ar|en"? }
//
// locale (PUSH-L10N) is the app language on that device, stored per token
// (one user can have an Arabic phone and an English tablet). Absent means a
// legacy app: the token keeps no locale and pushes keep the English text.
// DELETE: { "token": "..." } or ?token=...
func (a *Auth) DeviceToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "use POST or DELETE",
		})
		return
	}

	claims, err := a.authenticateUser(r)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeUnauthorized, "missing or invalid authorization", err)
		return
	}

	ctx := r.Context()

	if r.Method == http.MethodDelete {
		var req models.DeviceTokenRequest
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&req)
		}
		if req.Token == "" {
			req.Token = r.URL.Query().Get("token")
		}

		if err := a.store.RemoveDeviceToken(ctx, claims.UserID, req.Token); err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to unregister device token", err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"message": "device token unregistered successfully",
		})
		return
	}

	// POST method
	var req models.DeviceTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid request body",
		})
		return
	}

	// Platform whitelist: only known client platforms may be recorded.
	// (Empty keeps the store's legacy "android" default.)
	switch req.Platform {
	case "", "android", "ios", "web":
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid platform: must be one of android, ios, web",
		})
		return
	}

	if req.Action == "unregister" || req.Token == "" {
		if err := a.store.RemoveDeviceToken(ctx, claims.UserID, req.Token); err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to unregister device token", err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"message": "device token unregistered successfully",
		})
		return
	}

	locale, ok := models.NormalizeDeviceLocale(req.Locale)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid locale: must be one of ar, en",
		})
		return
	}

	// Upsert token
	if err := a.store.UpsertDeviceToken(ctx, claims.UserID, req.Token, req.Platform, locale); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to register device token", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "device token registered successfully",
	})
}

// ---------------------------------------------------------------------------
// POST /auth/email-change/request
// ---------------------------------------------------------------------------

// RequestEmailChange accepts a new email address, validates its format and availability,
// and sends an OTP verification code to the new email address.
func (a *Auth) RequestEmailChange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed, use POST",
		})
		return
	}

	claims, err := a.authenticateUser(r)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeUnauthorized, "missing or invalid authorization", err)
		return
	}

	ctx := r.Context()
	user, err := a.store.GetByID(ctx, claims.UserID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if user == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "user not found",
		})
		return
	}

	var req models.EmailChangeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	newEmail := strings.ToLower(strings.TrimSpace(req.NewEmail))
	if newEmail == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "new_email is required",
		})
		return
	}

	if !isValidEmail(newEmail) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid email format",
		})
		return
	}

	if strings.EqualFold(user.Email, newEmail) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "new_email must be different from current email",
		})
		return
	}

	clientIP := a.getClientIP(r)

	// Rate limiting checks
	if locked, remaining := a.limiter.IsLocked(clientIP); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts from this IP. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	if locked, remaining := a.limiter.IsLocked(user.ID); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts for this user. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	// The address is how an account is recovered, so a session alone (a stolen
	// token) must not be enough to move it: the password is asked again, as
	// for switching two-factor sign-in off. Checked before the lookup below,
	// which tells whether an address is registered.
	if req.Password == "" && req.Social == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "current password is required to change the email address",
		})
		return
	}
	if req.Social != nil {
		if !a.confirmWithSocial(w, r, user, *req.Social, clientIP) {
			return
		}
	} else {
		hash := []byte(user.Password)
		if len(hash) == 0 {
			hash = dummyBcryptHash // same cost as a real check; refused below
		}
		if err := bcrypt.CompareHashAndPassword(hash, []byte(req.Password)); err != nil || user.Password == "" {
			a.limiter.RecordFailure(clientIP)
			a.limiter.RecordFailure(user.ID)
			shipSecurityEvent(ctx, "EMAIL_CHANGE_WRONG_PASSWORD", "auth-service", user.ID, user.TenantID, "email change refused: wrong password", clientIP)
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "invalid password",
			})
			return
		}
	}

	// Check if new_email is already registered to another account
	existing := a.store.GetByEmail(ctx, newEmail)
	if existing != nil && existing.ID != user.ID {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": "email is already registered to another account",
		})
		return
	}

	otpCode, err := generate6DigitOTP()
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate OTP", err)
		return
	}

	pending := &models.PendingEmailChange{
		UserID:   user.ID,
		OldEmail: user.Email,
		NewEmail: newEmail,
	}

	if err := a.store.SetPendingEmailChange(ctx, user.ID, pending, otpCode); err != nil {
		log.Printf("[AUTH] Failed to store pending email change for %s: %v", user.ID, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to initiate email change request",
		})
		return
	}

	if err := a.dispatcher.Dispatch(newEmail, otpCode); err != nil {
		log.Printf("[AUTH] Email change OTP dispatch error for %s via %s: %v", newEmail, a.dispatcher.Name(), err)
	}

	// Tell the current address while its owner can still stop the change.
	a.notifyEmailChange(ctx, user, newEmail, otp.EmailChangeRequested, clientIP)

	resp := map[string]any{
		"status":  "success",
		"message": "Verification OTP sent to new email address.",
	}

	if a.isLocal {
		log.Printf("[AUTH] Email change OTP generated: new_email=%s code=%s dispatcher=%s",
			newEmail, otpCode, a.dispatcher.Name())
		resp["dev_otp"] = otpCode
	} else {
		log.Printf("[AUTH] Email change OTP generated: new_email=%s dispatcher=%s",
			newEmail, a.dispatcher.Name())
	}

	writeJSON(w, http.StatusOK, resp)
}

// ---------------------------------------------------------------------------
// POST /auth/email-change/confirm
// ---------------------------------------------------------------------------

// ConfirmEmailChange verifies the OTP sent to the new email address, updates the user's
// email address in MongoDB, deletes the pending change record, and returns an updated user
// object and fresh JWT token. Every session that existed before the change is revoked
// (SEC-07c); only the returned token is valid afterwards.
func (a *Auth) ConfirmEmailChange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed, use POST",
		})
		return
	}

	claims, err := a.authenticateUser(r)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeUnauthorized, "missing or invalid authorization", err)
		return
	}

	ctx := r.Context()
	user, err := a.store.GetByID(ctx, claims.UserID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if user == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "user not found",
		})
		return
	}

	var req models.EmailChangeConfirmRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	if strings.TrimSpace(req.OTP) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "otp is required",
		})
		return
	}

	clientIP := a.getClientIP(r)

	// Rate limiting checks
	if locked, remaining := a.limiter.IsLocked(clientIP); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts from this IP. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	if locked, remaining := a.limiter.IsLocked(user.ID); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many attempts for this user. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}

	pending, err := a.store.GetAndConsumePendingEmailChange(ctx, user.ID, req.OTP)
	if err != nil {
		a.limiter.RecordFailure(clientIP)
		a.limiter.RecordFailure(user.ID)
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "invalid or expired OTP code",
		})
		return
	}

	// Re-verify that new_email has not been registered in the interim
	existing := a.store.GetByEmail(ctx, pending.NewEmail)
	if existing != nil && existing.ID != user.ID {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": "email is already registered to another account",
		})
		return
	}

	a.limiter.Reset(clientIP)
	a.limiter.Reset(user.ID)

	// SEC-07c: an email change is an account-recovery action (e.g. the owner
	// taking an account back), so every existing session is revoked BEFORE
	// the new email is persisted, same pattern as SEC-07b. If revocation
	// fails the change fails closed: the email is NOT changed and the pending
	// change (already consumed above) is put back best effort, so the holder
	// can retry the same code once Redis is back.
	if err := a.revokeUserAccess(ctx, user.ID); err != nil {
		detail := "email change aborted: session revocation failed, email unchanged"
		if restoreErr := a.store.SetPendingEmailChange(ctx, user.ID, pending, req.OTP); restoreErr != nil {
			detail += "; pending change could not be restored, user must request a new code"
		}
		shipSecurityEvent(ctx, "EMAIL_CHANGE_REVOKE_FAILED", "auth-service", user.ID, user.TenantID, detail, clientIP)
		handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "email change temporarily unavailable, please retry", err)
		return
	}

	if err := a.store.UpdateEmail(ctx, user.ID, pending.NewEmail); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to update email address", err)
		return
	}

	reRevokeAfterPersist(ctx, "EMAIL_CHANGE_REREVOKE_FAILED", user.ID, user.TenantID, clientIP, user.ID)
	a.notifyEmailChange(ctx, user, pending.NewEmail, otp.EmailChangeDone, clientIP)

	// The fresh token below must outlive the revocations above. ValidateToken
	// rejects iat <= the stored revocation second (SEC-07 `<=` rule), and
	// both revocations stamped a second no later than now, so mint the token
	// only once the wall clock has moved past that second. This costs at
	// most one second of latency on an infrequent action; minting with an
	// explicit later iat would need a jwtutil change (shared/infra).
	if err := waitForNextSecond(ctx, time.Now()); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "email updated, please sign in again", err)
		return
	}

	updatedUser, err := a.store.GetByID(ctx, user.ID)
	if err != nil || updatedUser == nil {
		handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "email updated, please sign in again", err)
		return
	}
	amr := claims.AMR
	if len(amr) == 0 {
		amr = []string{"pwd", "otp"}
	} else {
		hasOtp := false
		for _, m := range amr {
			if m == "otp" {
				hasOtp = true
				break
			}
		}
		if !hasOtp {
			amr = append(amr, "otp")
		}
	}
	token, err := jwtutil.GenerateToken(updatedUser.ID, string(updatedUser.Role), updatedUser.TenantID, updatedUser.Email, amr)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate updated token", err)
		return
	}

	log.Printf("[AUTH] Email successfully changed for user_id=%s from=%s to=%s", user.ID, pending.OldEmail, pending.NewEmail)

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "success",
		"message": "Email updated successfully",
		"token":   token,
		"user":    updatedUser.WithSignInMethods(),
	})
}

// notifyEmailChange tells the address user had before the change that it is
// about to change or has changed. The change goes on when the notice cannot be
// sent (the mail provider being down must not lock an address in place), but
// the failure is a security event.
func (a *Auth) notifyEmailChange(ctx context.Context, user *models.User, newEmail string, stage otp.EmailChangeStage, clientIP string) {
	n, ok := a.dispatcher.(otp.EmailChangeNotifier)
	if !ok {
		return
	}
	if err := n.NotifyEmailChange(user.Email, newEmail, stage); err != nil {
		log.Printf("[AUTH] Email change notice for user_id=%s via %s failed: %v", user.ID, a.dispatcher.Name(), err)
		shipSecurityEvent(ctx, "EMAIL_CHANGE_NOTICE_FAILED", "auth-service", user.ID, user.TenantID, "the previous address was not told about the email change", clientIP)
	}
}

// GetInternalOverviewStats returns overview statistics for admin console aggregation.
// GET /auth/internal/overview-stats
func (a *Auth) GetInternalOverviewStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	internalToken := r.Header.Get("X-Internal-Token")
	if a.internalServiceToken == "" || subtle.ConstantTimeCompare([]byte(internalToken), []byte(a.internalServiceToken)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized internal token"})
		return
	}

	pendingKYC, newToday, new7d, suspended, err := a.store.GetOverviewStats(r.Context())
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to get overview stats", err)
		return
	}

	stats, err := a.store.AccountTrends(r.Context(), time.Now().UTC())
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to get overview stats", err)
		return
	}
	stats["pending_kyb_kye"] = pendingKYC
	stats["new_accounts_today"] = newToday
	stats["new_accounts_7d"] = new7d
	stats["suspended_accounts"] = suspended
	writeJSON(w, http.StatusOK, stats)
}

// GetUserByPhone looks up a user by phone number for internal service calls.
// GET /auth/internal/user-by-phone?phone=...
func (a *Auth) GetUserByPhone(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	internalToken := r.Header.Get("X-Internal-Token")
	if a.internalServiceToken == "" || subtle.ConstantTimeCompare([]byte(internalToken), []byte(a.internalServiceToken)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized internal token"})
		return
	}

	phone := strings.TrimSpace(r.URL.Query().Get("phone"))
	if phone == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing phone parameter"})
		return
	}

	user, err := a.store.GetUserByPhone(r.Context(), phone)
	if err == nil && user == nil && !strings.HasPrefix(phone, "+") {
		user, err = a.store.GetUserByPhone(r.Context(), "+"+phone)
	}
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to query user by phone", err)
		return
	}
	if user == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":       user.ID,
		"username": user.Username,
		"email":    user.Email,
		"phone":    user.Phone,
		"role":     user.Role,
	})
}

// AudienceLookupRequest holds filters for internal audience resolution.
type AudienceLookupRequest struct {
	Kind     string `json:"kind"` // "user", "role", "tenant", "everyone"
	UserID   string `json:"user_id,omitempty"`
	Email    string `json:"email,omitempty"`
	Phone    string `json:"phone,omitempty"`
	Role     string `json:"role,omitempty"` // "customers", "owners", "couriers"
	TenantID string `json:"tenant_id,omitempty"`
	Page     int    `json:"page"`
	Limit    int    `json:"limit"`
}

// AudienceLookup resolves active user IDs matching audience criteria for admin notification broadcasts.
// POST /auth/internal/audience-lookup
func (a *Auth) AudienceLookup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	internalToken := r.Header.Get("X-Internal-Token")
	if a.internalServiceToken == "" || subtle.ConstantTimeCompare([]byte(internalToken), []byte(a.internalServiceToken)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized internal token"})
		return
	}

	var req AudienceLookupRequest
	if r.Method == http.MethodPost && r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
			return
		}
	}
	if req.Kind == "" {
		req.Kind = r.URL.Query().Get("kind")
	}
	if req.UserID == "" {
		req.UserID = r.URL.Query().Get("user_id")
	}
	if req.Email == "" {
		req.Email = r.URL.Query().Get("email")
	}
	if req.Phone == "" {
		req.Phone = r.URL.Query().Get("phone")
	}
	if req.Role == "" {
		req.Role = r.URL.Query().Get("role")
	}
	if req.TenantID == "" {
		req.TenantID = r.URL.Query().Get("tenant_id")
	}
	if req.Page <= 0 {
		if pStr := r.URL.Query().Get("page"); pStr != "" {
			if p, err := strconv.Atoi(pStr); err == nil && p > 0 {
				req.Page = p
			}
		}
	}
	if req.Limit <= 0 {
		if lStr := r.URL.Query().Get("limit"); lStr != "" {
			if l, err := strconv.Atoi(lStr); err == nil && l > 0 {
				req.Limit = l
			}
		}
	}

	if req.Kind == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "kind is required (user, role, tenant, everyone)"})
		return
	}

	userIDs, total, err := a.store.AudienceLookup(r.Context(), req.Kind, req.UserID, req.Email, req.Phone, req.Role, req.TenantID, req.Page, req.Limit)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to query audience", err)
		return
	}

	if userIDs == nil {
		userIDs = []string{}
	}

	page := req.Page
	if page < 1 {
		page = 1
	}
	limit := req.Limit
	if limit < 1 {
		limit = 500
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"user_ids": userIDs,
		"total":    total,
		"page":     page,
		"limit":    limit,
	})
}
