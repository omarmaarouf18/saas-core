package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/social"
	"github.com/project/auth-service/internal/store"
	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/jwtutil"
	"github.com/redis/go-redis/v9"
)

// Sign in with Google and Apple (issue #12). The app a new account is made in
// decides its role (ADR-0030): see socialSignupRole.
//
// POST /auth/social/login checks the provider's ID token. A linked account
// signs in at once, and so does an existing account whose address the provider
// itself runs (it is linked on the way). Otherwise the app gets a ticket and
// finishes with POST /auth/social/complete: a new user sends a name and a
// phone number, an existing account the code mailed to it. The sign-in replaces
// the password and the 2FA code.

const (
	socialTicketTTL    = 15 * time.Minute
	socialTicketPrefix = "auth:social:ticket:"
	socialTriesPrefix  = "auth:social:tries:"
	socialUsedPrefix   = "auth:social:used:"
	// maxSocialTicketTries bounds the names and phone numbers one ticket may
	// probe for being taken.
	maxSocialTicketTries = 10
	// maxSocialTokenAge: an ID token must come from a sign-in made just now.
	maxSocialTokenAge  = 10 * time.Minute
	maxSocialBodyBytes = 16 << 10
	// appleRevokeGrace is how long a failing Apple may hold up an erase that
	// is due. After it the personal data goes anyway.
	appleRevokeGrace = 72 * time.Hour

	errCodeSocialDisabled      = "social_disabled"
	errCodeSocialTokenInvalid  = "social_token_invalid"
	errCodeSocialEmailMissing  = "social_email_missing"
	errCodeSocialNoAccount     = "social_no_account"
	errCodeSocialTicketInvalid = "social_ticket_invalid"
	errCodeSocialNotLinked     = "social_not_linked"
	errCodeUsernameTaken       = "username_taken"
	errCodeUsernameInvalid     = "username_invalid"
	errCodePhoneTaken          = "phone_taken"
	errCodePhoneInvalid        = "phone_invalid"
)

// socialTicket is a checked sign-in that waits for its second step.
type socialTicket struct {
	Key      string `json:"key"`
	Provider string `json:"provider"`
	Email    string `json:"email"`
	// Role of the account to make, fixed by the first step.
	Role models.Role `json:"role,omitempty"`
	// UserID is the existing account to link, or empty for a new one.
	UserID string `json:"user_id,omitempty"`
	// RefreshToken is Apple's, encrypted.
	RefreshToken string `json:"refresh_token,omitempty"`
}

func (t socialTicket) identity() models.SocialIdentity {
	return models.SocialIdentity{Key: t.Key, Provider: t.Provider, LinkedAt: time.Now().UTC(), RefreshToken: t.RefreshToken}
}

// socialSignupRole is the role a new account gets, from the app that sends the
// request (X-App-Client). It is empty for the staff app: owners add their
// staff (ADR-0001). The header is the app's claim, so it must never lead to
// more than POST /auth/signup gives to anyone: a customer, or an owner whose
// business still has to be approved. It plays no part for an existing account.
func socialSignupRole(r *http.Request) (role models.Role, known bool) {
	switch r.Header.Get("X-App-Client") {
	case "", "customer":
		return models.RoleUser, true
	case "console":
		return models.RoleOwner, true
	case "employees":
		return "", true
	}
	return "", false
}

func writeSocialUnavailable(w http.ResponseWriter, r *http.Request, err error) {
	handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "temporarily unavailable, please retry", err)
}

func readSocialBody(w http.ResponseWriter, r *http.Request, into any) bool {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed, use POST"})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSocialBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return false
	}
	return true
}

// socialAddressOpen answers 429 and reports false while the address is locked.
func (a *Auth) socialAddressOpen(w http.ResponseWriter, clientIP string) bool {
	if locked, remaining := a.limiter.IsLocked(clientIP); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many failed attempts from this IP. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return false
	}
	return true
}

func hashKey(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// verifySocial checks an ID token and uses it up. On failure it has answered.
func (a *Auth) verifySocial(w http.ResponseWriter, r *http.Request, provider, idToken string) (social.Identity, bool) {
	if a.redis == nil || !a.social.Enabled(provider) {
		handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, errCodeSocialDisabled, "this sign-in method is not available", nil)
		return social.Identity{}, false
	}
	refuse := func(err error) (social.Identity, bool) {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, errCodeSocialTokenInvalid, "the sign-in could not be checked, please try again", err)
		return social.Identity{}, false
	}
	id, err := a.social.Verify(r.Context(), provider, idToken)
	if errors.Is(err, social.ErrUnavailable) {
		writeSocialUnavailable(w, r, err)
		return social.Identity{}, false
	}
	if err != nil {
		return refuse(err)
	}
	if time.Since(id.IssuedAt) > maxSocialTokenAge {
		return refuse(errors.New("the ID token is too old"))
	}
	// Past maxSocialTokenAge (plus the skew Verify allows) the check above
	// refuses the token, so the mark need not live longer.
	fresh, err := a.redis.SetNX(r.Context(), socialUsedPrefix+hashKey(idToken), 1, 2*maxSocialTokenAge).Result()
	if err != nil {
		writeSocialUnavailable(w, r, err)
		return social.Identity{}, false
	}
	if !fresh {
		return refuse(errors.New("the ID token was already used"))
	}
	return id, true
}

// SocialLogin signs in with a Google or Apple ID token. An existing account
// signs in with the role it has, from any app, as with a password; the app
// then names the right one (ADR-0030).
//
// POST /auth/social/login
// Accepts: { "provider", "id_token", "authorization_code" (Apple), "name"? }
//
// Answers 200 with the body of POST /auth/login without 2FA, or 200 with
// "status" set to:
//   - "signup_required": { "ticket", "email", "private_email", "suggested_username" }
//   - "code_required":   { "ticket", "email" }, and a code was mailed
func (a *Auth) SocialLogin(w http.ResponseWriter, r *http.Request) {
	var req models.SocialLoginRequest
	if !readSocialBody(w, r, &req) {
		return
	}
	role, ok := socialSignupRole(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown X-App-Client"})
		return
	}
	clientIP := a.getClientIP(r)
	if !a.socialAddressOpen(w, clientIP) {
		return
	}
	id, ok := a.verifySocial(w, r, req.Provider, req.IDToken)
	if !ok {
		return
	}

	ctx := r.Context()
	user, err := a.store.GetBySocialIdentity(ctx, id.Key())
	if err != nil {
		writeSocialUnavailable(w, r, err)
		return
	}
	if user != nil {
		a.finishSocialLogin(w, r, user, id.Provider)
		return
	}

	// First time. A new link needs an address the provider has checked.
	if id.Email == "" || !id.EmailVerified || !isValidEmail(id.Email) {
		handlerutil.WriteSafeError(w, r, http.StatusForbidden, errCodeSocialEmailMissing, "this account has no verified email address, please sign up with an email address", nil)
		return
	}
	user, err = a.store.FindByEmailFold(ctx, id.Email)
	if err != nil {
		writeSocialUnavailable(w, r, err)
		return
	}
	if user != nil && !a.socialAccountAllowed(w, r, user) {
		return
	}
	if user == nil && role == "" {
		handlerutil.WriteSafeError(w, r, http.StatusForbidden, errCodeSocialNoAccount, "no staff account uses this email address, ask your company to add you", nil)
		return
	}

	ticket := socialTicket{Key: id.Key(), Provider: id.Provider, Email: id.Email, Role: role}
	if id.Provider == social.Apple {
		// Now, because the code works once and for five minutes. Without the
		// refresh token the account could not be erased the way Apple asks.
		refresh, err := a.social.ExchangeAppleCode(ctx, req.AuthorizationCode, id.Subject)
		if errors.Is(err, social.ErrUnavailable) {
			writeSocialUnavailable(w, r, err)
			return
		}
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, errCodeSocialTokenInvalid, "the sign-in could not be checked, please try again", err)
			return
		}
		if ticket.RefreshToken, err = a.store.Seal(refresh); err != nil {
			writeSocialUnavailable(w, r, err)
			return
		}
	}

	switch {
	case user != nil && id.EmailOwned:
		a.linkAndFinish(w, r, user, ticket)
	case user != nil:
		ticket.UserID = user.ID
		a.sendSocialCode(w, r, user, ticket)
	default:
		name := req.Name
		if id.Name != "" {
			name = id.Name
		}
		raw, err := a.storeSocialTicket(ctx, ticket)
		if err != nil {
			writeSocialUnavailable(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":             "signup_required",
			"ticket":             raw,
			"email":              id.Email,
			"private_email":      id.PrivateEmail,
			"suggested_username": a.suggestUsername(ctx, name, id),
		})
	}
}

// SocialComplete is the second step after "signup_required" or "code_required".
//
// POST /auth/social/complete
// Accepts: { "ticket", "username", "phone" } or { "ticket", "otp" }
func (a *Auth) SocialComplete(w http.ResponseWriter, r *http.Request) {
	var req models.SocialCompleteRequest
	if !readSocialBody(w, r, &req) {
		return
	}
	clientIP := a.getClientIP(r)
	if !a.socialAddressOpen(w, clientIP) {
		return
	}
	if a.redis == nil {
		handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, errCodeSocialDisabled, "this sign-in method is not available", nil)
		return
	}
	ctx := r.Context()
	ticket, err := a.loadSocialTicket(ctx, req.Ticket)
	if err != nil {
		writeSocialUnavailable(w, r, err)
		return
	}
	if ticket == nil {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, errCodeSocialTicketInvalid, "the sign-in took too long, please start again", nil)
		return
	}
	if ticket.UserID != "" {
		a.completeSocialLink(w, r, *ticket, req, clientIP)
		return
	}
	a.completeSocialSignup(w, r, *ticket, req)
}

func (a *Auth) completeSocialSignup(w http.ResponseWriter, r *http.Request, ticket socialTicket, req models.SocialCompleteRequest) {
	username, phone := strings.TrimSpace(req.Username), strings.TrimSpace(req.Phone)
	if msg := usernameProblem(username); msg != "" {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, errCodeUsernameInvalid, msg, nil)
		return
	}
	if !phoneRegex.MatchString(phone) {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, errCodePhoneInvalid, "invalid phone number format", nil)
		return
	}
	userID, err := generateID()
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to create user ID", err)
		return
	}
	user := &models.User{
		ID:               userID,
		Email:            ticket.Email,
		Username:         username,
		Phone:            phone,
		Role:             models.RoleUser,
		IsActive:         true,
		CreatedAt:        time.Now().UTC(),
		SocialIdentities: []models.SocialIdentity{ticket.identity()},
	}
	if ticket.Role == models.RoleOwner {
		// As after POST /auth/signup.
		user.Role = models.RoleOwner
		user.KYCStatus = models.KYCPendingApproval
		user.TenantID = user.ID
	}
	switch err := a.store.CreateSocialUser(r.Context(), user); {
	case errors.Is(err, store.ErrUsernameTaken):
		handlerutil.WriteSafeError(w, r, http.StatusConflict, errCodeUsernameTaken, "username already taken", nil)
		return
	case errors.Is(err, store.ErrPhoneTaken):
		handlerutil.WriteSafeError(w, r, http.StatusConflict, errCodePhoneTaken, "phone number already registered", nil)
		return
	case errors.Is(err, store.ErrEmailTaken), errors.Is(err, store.ErrIdentityTaken):
		// Registered since the first step: signing in again finds the account.
		a.dropSocialTicket(r.Context(), req.Ticket)
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, errCodeSocialTicketInvalid, "please sign in again", err)
		return
	case err != nil:
		writeSocialUnavailable(w, r, err)
		return
	}
	a.dropSocialTicket(r.Context(), req.Ticket)
	shipSecurityEvent(r.Context(), "SOCIAL_SIGNUP", "auth-service", user.ID, user.TenantID, "signed up as "+string(user.Role)+" with "+ticket.Provider, a.getClientIP(r))
	a.finishSocialLogin(w, r, user, ticket.Provider)
}

func (a *Auth) completeSocialLink(w http.ResponseWriter, r *http.Request, ticket socialTicket, req models.SocialCompleteRequest, clientIP string) {
	ctx := r.Context()
	user, err := a.store.GetByID(ctx, ticket.UserID)
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if user == nil || !strings.EqualFold(user.Email, ticket.Email) {
		a.dropSocialTicket(ctx, req.Ticket)
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, errCodeSocialTicketInvalid, "please sign in again", nil)
		return
	}
	if !a.socialAccountAllowed(w, r, user) {
		return
	}
	if locked, remaining := a.limiter.IsCodeLocked(user.Email); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many failed attempts for this email. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}
	if req.OTP == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "otp is required"})
		return
	}
	if err := a.store.VerifyOTP(ctx, user.Email, req.OTP); err != nil {
		a.limiter.RecordFailure(clientIP)
		a.limiter.RecordCodeFailure(user.Email)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid or expired OTP code"})
		return
	}
	a.limiter.Reset(clientIP)
	a.limiter.ResetCode(user.Email)
	a.dropSocialTicket(ctx, req.Ticket)
	a.linkAndFinish(w, r, user, ticket)
}

// linkAndFinish links the identity to the account and signs the user in.
func (a *Auth) linkAndFinish(w http.ResponseWriter, r *http.Request, user *models.User, ticket socialTicket) {
	identity := ticket.identity()
	if err := a.store.LinkSocialIdentity(r.Context(), user.ID, identity); errors.Is(err, store.ErrIdentityTaken) {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, errCodeSocialTicketInvalid, "please sign in again", err)
		return
	} else if err != nil {
		writeSocialUnavailable(w, r, err)
		return
	}
	user.SocialIdentities = append(user.SocialIdentities, identity)
	shipSecurityEvent(r.Context(), "SOCIAL_LINKED", "auth-service", user.ID, user.TenantID, "linked "+ticket.Provider, a.getClientIP(r))
	a.finishSocialLogin(w, r, user, ticket.Provider)
}

// sendSocialCode mails a code to an existing account. The provider only
// checked this address once in the past, so its account alone does not prove
// that the mailbox still belongs to the same person.
func (a *Auth) sendSocialCode(w http.ResponseWriter, r *http.Request, user *models.User, ticket socialTicket) {
	ctx := r.Context()
	if locked, remaining := a.limiter.IsCodeLocked(user.Email); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many failed attempts for this email. Please try again in %.0f seconds.", remaining.Seconds()),
		})
		return
	}
	code, err := generate6DigitOTP()
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate OTP", err)
		return
	}
	if err := a.store.SetOTP(ctx, user.Email, code); err != nil {
		writeSocialUnavailable(w, r, err)
		return
	}
	raw, err := a.storeSocialTicket(ctx, ticket)
	if err != nil {
		writeSocialUnavailable(w, r, err)
		return
	}
	if err := a.dispatcher.Dispatch(user.Email, code); err != nil {
		log.Printf("[AUTH] OTP dispatch error via %s: %v", a.dispatcher.Name(), err)
	}
	resp := map[string]any{"status": "code_required", "ticket": raw, "email": user.Email}
	if a.isLocal {
		resp["dev_otp"] = code
	}
	writeJSON(w, http.StatusOK, resp)
}

// socialAccountAllowed refuses, with an answer, the accounts that may not sign
// in this way.
func (a *Auth) socialAccountAllowed(w http.ResponseWriter, r *http.Request, user *models.User) bool {
	if !models.ValidRole(user.Role) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "this account cannot sign in this way"})
		return false
	}
	if user.EffectiveAccountStatus() == models.AccountStatusSuspended || !user.IsActive {
		msg := "account is suspended"
		if user.Role == models.RoleEmployee {
			msg = "employee account is frozen/inactive. please contact your tenant owner."
		}
		writeJSON(w, http.StatusForbidden, map[string]string{"error": msg})
		return false
	}
	return true
}

// finishSocialLogin hands out the session.
func (a *Auth) finishSocialLogin(w http.ResponseWriter, r *http.Request, user *models.User, provider string) {
	if !a.socialAccountAllowed(w, r, user) {
		return
	}
	restored, ok := a.reopenClosedAccount(w, r, user)
	if !ok {
		return
	}
	token, err := jwtutil.GenerateToken(user.ID, string(user.Role), user.TenantID, user.Email, []string{provider})
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate token", err)
		return
	}
	log.Printf("[AUTH] Social login: provider=%s user_id=%s", provider, user.ID) // #nosec G706 -- provider is one of two constants, the ID comes from the store
	response := map[string]any{
		"status":             "success",
		"message":            "authenticated",
		"user_id":            user.ID,
		"email":              user.Email,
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
}

// confirmWithSocial accepts a fresh Google or Apple sign-in of a linked
// identity in place of the current password. On failure it has answered.
func (a *Auth) confirmWithSocial(w http.ResponseWriter, r *http.Request, user *models.User, proof models.SocialProof, clientIP string) bool {
	id, ok := a.verifySocial(w, r, proof.Provider, proof.IDToken)
	if !ok {
		return false
	}
	if user.SocialIdentity(id.Key()) == nil {
		a.limiter.RecordFailure(clientIP)
		a.limiter.RecordFailure(user.ID)
		shipSecurityEvent(r.Context(), "SOCIAL_CONFIRM_MISMATCH", "auth-service", user.ID, user.TenantID, "confirmation refused: another "+id.Provider+" account", clientIP)
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, errCodeSocialNotLinked, "this is not the account you sign in with", nil)
		return false
	}
	return true
}

// socialProofFrom reads the proof out of a decoded JSON value; nil when absent.
func socialProofFrom(v any) (*models.SocialProof, bool) {
	if v == nil {
		return nil, true
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}
	provider, okP := m["provider"].(string)
	idToken, okT := m["id_token"].(string)
	return &models.SocialProof{Provider: provider, IDToken: idToken}, okP && okT
}

// storeSocialTicket keeps the ticket under the hash of the returned secret.
func (a *Auth) storeSocialTicket(ctx context.Context, t socialTicket) (string, error) {
	b := make([]byte, 32)
	if _, err := cryptoRandRead(b); err != nil {
		return "", fmt.Errorf("social ticket: %w", err)
	}
	raw := base64.RawURLEncoding.EncodeToString(b)
	body, err := json.Marshal(t) // #nosec G117 -- RefreshToken is already encrypted (store.Seal), and Redis keeps the ticket for 15 minutes
	if err != nil {
		return "", fmt.Errorf("social ticket: %w", err)
	}
	if err := a.redis.Set(ctx, socialTicketPrefix+hashKey(raw), body, socialTicketTTL).Err(); err != nil {
		return "", fmt.Errorf("social ticket: %w", err)
	}
	return raw, nil
}

// loadSocialTicket returns the ticket, or nil when it is unknown, expired or
// used too often.
func (a *Auth) loadSocialTicket(ctx context.Context, raw string) (*socialTicket, error) {
	key := hashKey(raw)
	body, err := a.redis.Get(ctx, socialTicketPrefix+key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("social ticket: %w", err)
	}
	pipe := a.redis.TxPipeline()
	tries := pipe.Incr(ctx, socialTriesPrefix+key)
	pipe.Expire(ctx, socialTriesPrefix+key, socialTicketTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("social ticket: %w", err)
	}
	if tries.Val() > maxSocialTicketTries {
		return nil, nil
	}
	var t socialTicket
	if err := json.Unmarshal(body, &t); err != nil {
		return nil, fmt.Errorf("social ticket: %w", err)
	}
	return &t, nil
}

// dropSocialTicket is best effort: the ticket also expires, and the unique
// indexes stop it from making a second account.
func (a *Auth) dropSocialTicket(ctx context.Context, raw string) {
	key := hashKey(raw)
	if err := a.redis.Del(context.WithoutCancel(ctx), socialTicketPrefix+key, socialTriesPrefix+key).Err(); err != nil {
		log.Printf("[AUTH] social ticket not dropped: %v", err)
	}
}

func usernameRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == ' ' || (r >= 0x0600 && r <= 0x06FF)
}

// usernameProblem says why a trimmed name is not acceptable, or "". Latin and
// Arabic letters, digits, underscore and space only, to reduce injection risk.
func usernameProblem(name string) string {
	if n := len([]rune(name)); n < 3 || n > 30 {
		return "username must be between 3 and 30 characters"
	}
	for _, r := range name {
		if !usernameRune(r) {
			return "username contains invalid characters"
		}
	}
	return ""
}

// suggestUsername proposes a free, valid name made from the provider's name or
// the address, or "" when there is nothing to go by.
func (a *Auth) suggestUsername(ctx context.Context, name string, id social.Identity) string {
	clean := func(s string) string {
		s = strings.Map(func(r rune) rune {
			if usernameRune(r) {
				return r
			}
			return ' '
		}, s)
		runes := []rune(strings.Join(strings.Fields(s), " "))
		// Leaves room for the number below.
		return strings.TrimSpace(string(runes[:min(len(runes), 25)]))
	}
	base := clean(name)
	if usernameProblem(base) != "" && !id.PrivateEmail {
		local, _, _ := strings.Cut(id.Email, "@")
		base = clean(local)
	}
	if usernameProblem(base) != "" {
		return ""
	}
	candidate := base
	for range 5 {
		if a.store.GetByUsername(ctx, candidate) == nil {
			return candidate
		}
		n, err := rand.Int(rand.Reader, big.NewInt(9000))
		if err != nil {
			return ""
		}
		candidate = fmt.Sprintf("%s %d", base, 1000+n.Int64())
	}
	return ""
}

// revokeApple ends the Apple side of the accounts being erased. Apple being
// down stops the erase, which is repeated every hour, but not for longer than
// appleRevokeGrace: a refusal or a lost key must not keep personal data here.
func (a *Auth) revokeApple(ctx context.Context, accounts []*models.User, now time.Time) error {
	for _, acc := range accounts {
		for _, identity := range acc.SocialIdentities {
			if identity.RefreshToken == "" {
				continue
			}
			token, err := a.store.Open(identity.RefreshToken)
			if err == nil {
				err = a.social.RevokeApple(ctx, token)
			}
			if err == nil {
				continue
			}
			if errors.Is(err, social.ErrUnavailable) && (acc.DeleteAfter == nil || now.Before(acc.DeleteAfter.Add(appleRevokeGrace))) {
				return err
			}
			log.Printf("[ERROR] Apple token of user %s not revoked: %v", acc.ID, err)
			shipSecurityEvent(ctx, "APPLE_REVOKE_FAILED", "auth-service", acc.ID, acc.TenantID, "the Apple token was not revoked before the erase", "")
		}
	}
	return nil
}
