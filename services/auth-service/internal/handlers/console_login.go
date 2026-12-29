package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/project/auth-service/internal/enroll"
	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/store"
	"github.com/project/auth-service/internal/totp"
	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/jwtutil"
	"github.com/project/shared/infra/reviewerauth"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Console sign-in (issue #125) has two layers, each with a limit of its own.
//
//  1. POST /admin/login/code: the code of the authenticator app, or a backup
//     code. Nobody says who they are; the code tells. It gives a ticket.
//  2. POST /admin/login/token: the ticket and the token of the same person.
//     It gives a session, which the console then sends as X-Reviewer-Token.
//
// Both need the internal token, so only the console reaches them.

const (
	// consoleSessionPrefix tells a session from a reviewer token.
	consoleSessionPrefix = "cs_"

	loginTicketTTL    = 5 * time.Minute
	loginTicketTries  = 5
	consoleSessionTTL = 12 * time.Hour

	// consoleDeviceHeader names a browser that has signed in before. The
	// console sends it only after checking its own signature on it.
	consoleDeviceHeader = "X-Console-Device"
)

var (
	// deviceLimit is for one browser that has signed in before, or for one
	// address otherwise.
	deviceLimit = tryLimit{name: "console:device", max: 5, window: 15 * time.Minute}
	// strangerLimit is for all browsers together that never signed in. It
	// bounds guessing from many addresses. The staff's own browsers are not
	// under it, so a stranger who uses it up locks nobody out who has signed
	// in before, and a backup code works from a new browser.
	strangerLimit = tryLimit{name: "console:strangers", max: 20, window: time.Hour}
	registerLimit = tryLimit{name: "console:register", max: 5, window: 15 * time.Minute}
)

// loginKey is what deviceLimit counts by, and whether the browser is known.
func (a *Auth) loginKey(r *http.Request) (key string, known bool) {
	if device := r.Header.Get(consoleDeviceHeader); device != "" && len(device) <= 64 {
		return "known:" + device, true
	}
	ip := a.getReviewerClientIP(r)
	// One IPv6 customer has a whole /64 to choose addresses from.
	if addr, err := netip.ParseAddr(ip); err == nil && addr.Is6() && !addr.Is4In6() {
		if prefix, err := addr.WithZone("").Prefix(64); err == nil {
			ip = prefix.String()
		}
	}
	return "ip:" + ip, false
}

func writeLoginLocked(w http.ResponseWriter, wait time.Duration) {
	seconds := int(wait.Round(time.Second).Seconds())
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	writeJSON(w, http.StatusTooManyRequests, map[string]any{
		"error": "too many wrong tries", "code": "locked", "retry_after": seconds,
	})
}

func writeWrongLogin(w http.ResponseWriter, code string, left int) {
	writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "wrong code or token", "code": code, "attempts_left": left})
}

func (a *Auth) requireConsole(w http.ResponseWriter, r *http.Request) bool {
	if !reviewerauth.HasInternalToken(r, a.internalServiceToken) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	return true
}

func internalError(w http.ResponseWriter, r *http.Request, err error) {
	handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
}

// recordWrongLogin logs one wrong step. The host check counts these lines and
// alerts the owner, so their start must not change.
func recordWrongLogin(r *http.Request, what, key string) {
	log.Printf("[CONSOLE-LOGIN] wrong %s from %s", what, strconv.Quote(key))
	handlerutil.ShipSecurityEvent(r.Context(), "CONSOLE_LOGIN_FAILED", "auth-service", "", "", "wrong "+what, handlerutil.GetClientIP(r))
}

// tokenOnlyAllowed reports whether anyone still has a token from before
// sign-in codes. Once nobody has, a token alone is refused without a look.
func (a *Auth) tokenOnlyAllowed(ctx context.Context) (bool, error) {
	reviewers, err := a.store.ListReviewers(ctx)
	if err != nil {
		return false, err
	}
	now := time.Now().UTC()
	for i := range reviewers {
		if reviewers[i].AppSecret == "" && reviewers[i].Access(now) == models.ReviewerActive {
			return true, nil
		}
	}
	return false, nil
}

// ConsoleLoginInfo handles GET /admin/login: whether the sign-in page offers
// to use the token alone.
func (a *Auth) ConsoleLoginInfo(w http.ResponseWriter, r *http.Request) {
	if !a.requireConsole(w, r) {
		return
	}
	allowed, err := a.tokenOnlyAllowed(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"token_only": allowed})
}

// ConsoleLoginCode handles POST /admin/login/code {code}.
func (a *Auth) ConsoleLoginCode(w http.ResponseWriter, r *http.Request) {
	if !a.requireConsole(w, r) {
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&req); err != nil {
		writeTeamError(w, http.StatusBadRequest, "invalid_body", "invalid JSON body")
		return
	}
	backup, isBackup := enroll.ParseBackupCode(req.Code)

	key, known := a.loginKey(r)
	left, wait := a.limiter.TakeTry(deviceLimit, key)
	if left < 0 {
		writeLoginLocked(w, wait)
		return
	}
	limitStrangers := !known && !isBackup
	if limitStrangers {
		if left, wait := a.limiter.TakeTry(strangerLimit, "all"); left < 0 {
			a.limiter.RefundTry(deviceLimit, key) // it was not checked
			writeLoginLocked(w, wait)
			return
		}
	}

	var ids []string
	var err error
	if isBackup {
		ids, err = a.useBackupCode(r, backup)
	} else {
		ids, err = a.useAppCode(r.Context(), enroll.Digits(req.Code), time.Now().UTC())
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if len(ids) == 0 {
		recordWrongLogin(r, "code", key)
		writeWrongLogin(w, "wrong_code", left)
		return
	}
	a.limiter.RefundTry(deviceLimit, key)
	if limitStrangers {
		a.limiter.RefundTry(strangerLimit, "all")
	}

	ticket, err := jwtutil.GenerateSecureToken()
	if err == nil {
		err = a.store.AddLoginTicket(r.Context(), ticket, ids, time.Now().UTC().Add(loginTicketTTL))
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ticket": ticket, "expires_in": int(loginTicketTTL.Seconds())})
}

// useAppCode uses up a code of the authenticator apps and returns whose it is.
func (a *Auth) useAppCode(ctx context.Context, code string, now time.Time) ([]string, error) {
	reviewers, err := a.store.ListReviewers(ctx)
	if err != nil {
		return nil, err
	}
	var ids []string
	for i := range reviewers {
		rev := &reviewers[i]
		// Someone whose token expired gets to the next step, which says so.
		if rev.AppRegisteredAt == nil || rev.StoppedAt != nil {
			continue
		}
		secret, err := a.store.AppSecret(rev)
		if err != nil {
			// One damaged record must not keep everyone else out.
			log.Printf("[AUTH] console sign-in: %s", strconv.Quote(err.Error()))
			continue
		}
		step, ok, err := totp.Check(secret, code, now)
		if err != nil {
			log.Printf("[AUTH] console sign-in of %s: %s", strconv.Quote(rev.ID), strconv.Quote(err.Error()))
			continue
		}
		if !ok {
			continue
		}
		fresh, err := a.store.UseAppCode(ctx, rev, step)
		if err != nil {
			return nil, err
		}
		if fresh {
			ids = append(ids, rev.ID)
		}
	}
	return ids, nil
}

func (a *Auth) useBackupCode(r *http.Request, code string) ([]string, error) {
	rev, err := a.store.UseBackupCode(r.Context(), code)
	if err != nil || rev == nil {
		return nil, err
	}
	handlerutil.ShipSecurityEvent(r.Context(), "CONSOLE_BACKUP_CODE_USED", "auth-service", rev.ID, "", "", handlerutil.GetClientIP(r))
	return []string{rev.ID}, nil
}

// ConsoleLoginToken handles POST /admin/login/token {ticket} with the token in
// X-Reviewer-Token. Without a ticket it takes only a token from before sign-in
// codes.
func (a *Auth) ConsoleLoginToken(w http.ResponseWriter, r *http.Request) {
	if !a.requireConsole(w, r) {
		return
	}
	var req struct {
		Ticket string `json:"ticket"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&req); err != nil {
		writeTeamError(w, http.StatusBadRequest, "invalid_body", "invalid JSON body")
		return
	}
	var rev *models.Reviewer
	var ok bool
	if req.Ticket == "" {
		rev, ok = a.loginWithTokenOnly(w, r)
	} else {
		rev, ok = a.loginWithTicket(w, r, req.Ticket)
	}
	if !ok {
		return
	}

	session, err := jwtutil.GenerateSecureToken()
	if err != nil {
		internalError(w, r, err)
		return
	}
	session = consoleSessionPrefix + session
	now := time.Now().UTC()
	if err := a.store.OpenSession(r.Context(), session, rev, now, now.Add(consoleSessionTTL)); err != nil {
		internalError(w, r, err)
		return
	}
	handlerutil.ShipSecurityEvent(r.Context(), "CONSOLE_SIGNED_IN", "auth-service", rev.ID, "", "app="+appState(rev), handlerutil.GetClientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"token": session, "expires_in": int(consoleSessionTTL.Seconds())})
}

func (a *Auth) loginWithTokenOnly(w http.ResponseWriter, r *http.Request) (*models.Reviewer, bool) {
	allowed, err := a.tokenOnlyAllowed(r.Context())
	if err != nil {
		internalError(w, r, err)
		return nil, false
	}
	if !allowed || strings.HasPrefix(r.Header.Get("X-Reviewer-Token"), consoleSessionPrefix) {
		writeReviewerAuthError(w, errReviewerCodeRequired)
		return nil, false
	}
	rev, err := a.authenticateReviewer(r)
	if err != nil {
		var locked *ReviewerRateLimitError
		if errors.As(err, &locked) {
			writeLoginLocked(w, locked.Remaining)
			return nil, false
		}
		if errors.Is(err, errReviewerCodeRequired) || errors.Is(err, errReviewerUnregistered) || errors.Is(err, errReviewerStopped) || errors.Is(err, errReviewerExpired) {
			writeReviewerAuthError(w, err)
			return nil, false
		}
		recordWrongLogin(r, "token", a.getReviewerClientIP(r))
		writeWrongLogin(w, "wrong_token", 0)
		return nil, false
	}
	return rev, true
}

func (a *Auth) loginWithTicket(w http.ResponseWriter, r *http.Request, ticket string) (*models.Reviewer, bool) {
	ctx, now := r.Context(), time.Now().UTC()
	ids, tries, err := a.store.TryLoginTicket(ctx, ticket, loginTicketTries, now)
	if err != nil {
		internalError(w, r, err)
		return nil, false
	}
	if len(ids) == 0 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "enter a new code", "code": "code_expired"})
		return nil, false
	}
	rev, err := a.reviewerWithToken(ctx, ids, r.Header.Get("X-Reviewer-Token"))
	if err != nil {
		internalError(w, r, err)
		return nil, false
	}
	if rev == nil {
		// The same answer for a made-up token and for someone else's: a thief
		// must not learn that a token works.
		recordWrongLogin(r, "token", strings.Join(ids, ","))
		if tries >= loginTicketTries {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "enter a new code", "code": "code_used_up"})
			return nil, false
		}
		writeWrongLogin(w, "wrong_token", loginTicketTries-tries)
		return nil, false
	}
	if err := reviewerAccess(rev, now); err != nil {
		writeReviewerAuthError(w, err)
		return nil, false
	}
	// Deleting decides between two requests with the same ticket.
	mine, err := a.store.DeleteLogin(ctx, ticket)
	if err != nil {
		internalError(w, r, err)
		return nil, false
	}
	if !mine {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "enter a new code", "code": "code_expired"})
		return nil, false
	}
	return rev, true
}

// reviewerWithToken returns the one of ids whose token it is, or nil.
func (a *Auth) reviewerWithToken(ctx context.Context, ids []string, token string) (*models.Reviewer, error) {
	for _, id := range ids {
		rev, err := a.store.GetReviewerByID(ctx, id)
		if errors.Is(err, mongo.ErrNoDocuments) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if token != "" && store.MatchesStoredReviewerCredential(rev.Token, token) {
			return rev, nil
		}
	}
	return nil, nil
}

// ConsoleLogout handles POST /admin/logout: it ends the session in
// X-Reviewer-Token.
func (a *Auth) ConsoleLogout(w http.ResponseWriter, r *http.Request) {
	if !a.requireConsole(w, r) {
		return
	}
	if session := r.Header.Get("X-Reviewer-Token"); strings.HasPrefix(session, consoleSessionPrefix) {
		if _, err := a.store.DeleteLogin(r.Context(), session); err != nil {
			internalError(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "signed_out"})
}

// reviewerAccess is nil when the reviewer may use the console at now.
func reviewerAccess(rev *models.Reviewer, now time.Time) error {
	switch rev.Access(now) {
	case models.ReviewerStopped:
		return errReviewerStopped
	case models.ReviewerExpired:
		return errReviewerExpired
	case models.ReviewerUnregistered:
		return errReviewerUnregistered
	}
	return nil
}

// reviewerBySession returns whose console session it is.
func (a *Auth) reviewerBySession(ctx context.Context, session string) (*models.Reviewer, error) {
	now := time.Now().UTC()
	rev, err := a.store.GetReviewerBySession(ctx, session, now)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, errSessionEnded
	}
	if err != nil {
		return nil, err
	}
	if err := reviewerAccess(rev, now); err != nil {
		return nil, err
	}
	if err := a.store.LoadReviewerRole(ctx, rev); err != nil {
		return nil, err
	}
	return rev, nil
}
