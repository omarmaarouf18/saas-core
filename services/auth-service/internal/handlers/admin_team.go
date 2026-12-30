package handlers

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/project/auth-service/internal/enroll"
	"github.com/project/auth-service/internal/models"
	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/jwtutil"
	"github.com/project/shared/infra/reviewerauth"
	"github.com/project/shared/infra/tlsutil"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// reviewerIDPattern is the form of a new console staff ID. It appears in the
// audit log and in URLs.
var reviewerIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{2,39}$`)

// TeamMember is one console staff member as the team page shows them. It
// never carries the token.
type TeamMember struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Role           string     `json:"role"`
	CustomRoleID   string     `json:"custom_role_id,omitempty"`
	RoleName       string     `json:"role_name,omitempty"` // of the custom role
	Access         string     `json:"access"`
	CreatedAt      *time.Time `json:"created_at,omitempty"`
	CreatedBy      string     `json:"created_by,omitempty"`
	TokenIssuedAt  *time.Time `json:"token_issued_at,omitempty"`
	TokenExpiresAt *time.Time `json:"token_expires_at,omitempty"`
	StoppedAt      *time.Time `json:"stopped_at,omitempty"`
	StoppedBy      string     `json:"stopped_by,omitempty"`
	// App says whether they have an authenticator app: "none" is a member
	// without an app, who cannot sign in until their token is renewed,
	// "waiting" a QR code whose app is not registered yet, "registered" ready.
	App          string     `json:"app"`
	LastSignInAt *time.Time `json:"last_sign_in_at,omitempty"`
}

func teamMember(rev *models.Reviewer, now time.Time) TeamMember {
	return TeamMember{
		ID: rev.ID, Name: rev.Name, Role: string(rev.Role.Normalize()), CustomRoleID: rev.CustomRoleID, RoleName: rev.RoleName(), Access: rev.Access(now),
		CreatedAt: rev.CreatedAt, CreatedBy: rev.CreatedBy,
		TokenIssuedAt: rev.TokenIssuedAt, TokenExpiresAt: rev.TokenExpiresAt(),
		StoppedAt: rev.StoppedAt, StoppedBy: rev.StoppedBy,
		App: appState(rev), LastSignInAt: rev.LastSignInAt,
	}
}

func appState(rev *models.Reviewer) string {
	switch {
	case rev.AppSecret == "":
		return "none"
	case rev.AppRegisteredAt == nil:
		return "waiting"
	}
	return "registered"
}

// teamRequest is the body of every team mutation.
type teamRequest struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
	// CustomRoleID is the role to give when Role is "custom".
	CustomRoleID string `json:"custom_role_id"`
	Reason       string `json:"reason"`
	// Code is what the member's authenticator app shows, to register it.
	Code string `json:"code"`
}

// AdminListTeam handles GET /admin/team: every console staff member.
func (a *Auth) AdminListTeam(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireReviewer(w, r, reviewerauth.TeamManage); !ok {
		return
	}
	reviewers, err := a.store.ListReviewersWithRoles(r.Context())
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	now := time.Now().UTC()
	team := make([]TeamMember, 0, len(reviewers))
	for i := range reviewers {
		team = append(team, teamMember(&reviewers[i], now))
	}
	writeJSON(w, http.StatusOK, map[string]any{"team": team, "total": len(team)})
}

// AdminListStaff handles GET /admin/staff: the staff who can sign in now and
// answer tickets, for whoever hands a ticket to a colleague. The chat service
// calls it with the caller's own token to check who a ticket is moved to.
func (a *Auth) AdminListStaff(w http.ResponseWriter, r *http.Request) {
	reviewer, err := a.authenticateReviewerFrom(r, tlsutil.CallerChatService)
	if err != nil {
		writeReviewerAuthError(w, err)
		return
	}
	if !reviewerauth.Allow(w, r, "auth-service", reviewer.Identity(), reviewerauth.TicketsManage) {
		return
	}
	reviewers, err := a.store.ListReviewersWithRoles(r.Context())
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	now := time.Now().UTC()
	staff := make([]reviewerauth.Identity, 0, len(reviewers))
	for i := range reviewers {
		if rev := &reviewers[i]; rev.Access(now) == models.ReviewerActive && rev.Identity().Can(reviewerauth.TicketsReply) {
			staff = append(staff, rev.Identity())
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"staff": staff})
}

// AdminAddTeamMember handles POST /admin/team {id, name, role, reason}. The
// answer carries the new member's token and QR code, which are never shown
// again. They can sign in once their app is registered.
func (a *Auth) AdminAddTeamMember(w http.ResponseWriter, r *http.Request) {
	admin, req, ok := a.teamMutation(w, r)
	if !ok {
		return
	}
	id, name := strings.TrimSpace(req.ID), strings.TrimSpace(req.Name)
	if !reviewerIDPattern.MatchString(id) {
		writeTeamError(w, http.StatusBadRequest, "invalid_id", "id must be 3 to 40 lowercase letters, digits, - or _")
		return
	}
	if name == "" || utf8.RuneCountInString(name) > 80 {
		writeTeamError(w, http.StatusBadRequest, "invalid_name", "name is required (1-80 characters)")
		return
	}
	role, custom, ok := a.parseTeamRole(w, r, req)
	if !ok {
		return
	}
	creds, err := enroll.New(id)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	now := time.Now().UTC()
	rev := &models.Reviewer{ID: id, Name: name, Role: role, CustomRoleID: req.CustomRoleID, CustomRole: custom, Token: creds.Token, AppSecret: creds.Secret, CreatedAt: &now, CreatedBy: admin.ID, TokenIssuedAt: &now}
	if err := a.store.AddReviewer(r.Context(), rev); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			writeTeamError(w, http.StatusConflict, "id_taken", "this id is already used")
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	a.recordTeamChange(r, admin.ID, auditTeamAdd, "REVIEWER_ADDED", id, req.Reason, "level="+describeTeamRole(rev))
	writeTeamToken(w, r, http.StatusCreated, teamMember(rev, now), creds)
}

// AdminSetTeamRole handles POST /admin/team/{id}/role {role, reason}.
func (a *Auth) AdminSetTeamRole(w http.ResponseWriter, r *http.Request) {
	admin, req, ok := a.teamMutation(w, r)
	if !ok {
		return
	}
	target, ok := a.otherTeamMember(w, r, admin)
	if !ok {
		return
	}
	role, custom, ok := a.parseTeamRole(w, r, req)
	if !ok {
		return
	}
	was, wasCustomID, wasDescribed := target.Role.Normalize(), target.CustomRoleID, describeTeamRole(target)
	if role == was && req.CustomRoleID == wasCustomID {
		writeTeamError(w, http.StatusConflict, "same_level", "the member already has this level")
		return
	}
	ctx := r.Context()
	if err := a.store.SetReviewerRole(ctx, target.ID, role, req.CustomRoleID); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	if !a.adminRemains(w, r, func() error { return a.store.SetReviewerRole(ctx, target.ID, was, wasCustomID) }) {
		return
	}
	disconnectReviewer(target.ID)
	target.Role, target.CustomRoleID, target.CustomRole = role, req.CustomRoleID, custom
	a.recordTeamChange(r, admin.ID, auditTeamRole, "REVIEWER_ROLE_CHANGED", target.ID, req.Reason, "level="+describeTeamRole(target)+" was="+wasDescribed)
	writeJSON(w, http.StatusOK, map[string]any{"member": teamMember(target, time.Now().UTC())})
}

// AdminStopTeamMember handles POST /admin/team/{id}/stop {reason}. The token
// is refused from the next request on, and an open chat is closed.
func (a *Auth) AdminStopTeamMember(w http.ResponseWriter, r *http.Request) {
	admin, req, ok := a.teamMutation(w, r)
	if !ok {
		return
	}
	target, ok := a.otherTeamMember(w, r, admin)
	if !ok {
		return
	}
	ctx, now := r.Context(), time.Now().UTC()
	stopped, err := a.store.StopReviewer(ctx, target.ID, admin.ID, now)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	if !stopped {
		writeTeamError(w, http.StatusConflict, "already_stopped", "the member is already stopped")
		return
	}
	if !a.adminRemains(w, r, func() error { return a.store.UndoStopReviewer(ctx, target.ID) }) {
		return
	}
	disconnectReviewer(target.ID)
	a.recordTeamChange(r, admin.ID, auditTeamStop, "REVIEWER_STOPPED", target.ID, req.Reason, "")
	target.StoppedAt, target.StoppedBy = &now, admin.ID
	writeJSON(w, http.StatusOK, map[string]any{"member": teamMember(target, now)})
}

// AdminRenewTeamToken handles POST /admin/team/{id}/token {reason}. The old
// token and app stop working and the answer carries the new token and QR code,
// which are never shown again. For a stopped member this is also how they come
// back. An admin's are only made on the server, their own included.
func (a *Auth) AdminRenewTeamToken(w http.ResponseWriter, r *http.Request) {
	admin, req, ok := a.teamMutation(w, r)
	if !ok {
		return
	}
	target, ok := a.teamMemberByPath(w, r)
	if !ok {
		return
	}
	// Whoever renews a token sees it, so this would be admin access.
	if target.Role == reviewerauth.RoleAdmin {
		writeAdminServerOnly(w)
		return
	}
	creds, err := enroll.New(target.ID)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	now := time.Now().UTC()
	if err := a.store.RenewReviewerToken(r.Context(), target.ID, creds.Token, creds.Secret, now); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	disconnectReviewer(target.ID)
	details := ""
	if target.StoppedAt != nil {
		details = "was stopped"
	}
	a.recordTeamChange(r, admin.ID, auditTeamToken, "REVIEWER_TOKEN_RENEWED", target.ID, req.Reason, details)
	target.TokenIssuedAt, target.StoppedAt, target.StoppedBy = &now, nil, ""
	target.AppSecret, target.AppRegisteredAt = creds.Secret, nil
	writeTeamToken(w, r, http.StatusOK, teamMember(target, now), creds)
}

// AdminRegisterTeamApp handles POST /admin/team/{id}/register {code}: the code
// that the member's app shows proves that it holds the QR code of their token.
// From then on they can sign in. It takes no reason: it completes a change
// that had one.
func (a *Auth) AdminRegisterTeamApp(w http.ResponseWriter, r *http.Request) {
	admin, ok := a.requireReviewer(w, r, reviewerauth.TeamManage)
	if !ok {
		return
	}
	var req teamRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeTeamError(w, http.StatusBadRequest, "invalid_body", "invalid JSON body")
		return
	}
	target, ok := a.teamMemberByPath(w, r)
	if !ok {
		return
	}
	if target.Role == reviewerauth.RoleAdmin {
		writeAdminServerOnly(w)
		return
	}
	if appState(target) != "waiting" {
		writeTeamError(w, http.StatusConflict, "nothing_to_register", "the member has no app that waits to be registered")
		return
	}
	if left, wait := a.limiter.TakeTry(registerLimit, target.ID); left < 0 {
		writeLoginLocked(w, wait)
		return
	}
	now := time.Now().UTC()
	registered, err := enroll.Register(r.Context(), a.store, target, req.Code, now)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	if !registered {
		writeTeamError(w, http.StatusUnprocessableEntity, "wrong_code", "the code is wrong or too old")
		return
	}
	a.limiter.RefundTry(registerLimit, target.ID)
	target.AppRegisteredAt = &now
	a.recordTeamChange(r, admin.ID, auditTeamRegister, "REVIEWER_APP_REGISTERED", target.ID, "", "")
	writeJSON(w, http.StatusOK, map[string]any{"member": teamMember(target, now)})
}

// teamMutation authenticates an admin and reads the body with its mandatory
// reason. When it returns false it has already answered.
func (a *Auth) teamMutation(w http.ResponseWriter, r *http.Request) (*models.Reviewer, *teamRequest, bool) {
	admin, ok := a.requireReviewer(w, r, reviewerauth.TeamManage)
	if !ok {
		return nil, nil, false
	}
	var req teamRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeTeamError(w, http.StatusBadRequest, "invalid_body", "invalid JSON body")
		return nil, nil, false
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if n := utf8.RuneCountInString(req.Reason); n == 0 || n > 1000 {
		writeTeamError(w, http.StatusBadRequest, "invalid_reason", "reason is required (1-1000 characters)")
		return nil, nil, false
	}
	return admin, &req, true
}

func (a *Auth) teamMemberByPath(w http.ResponseWriter, r *http.Request) (*models.Reviewer, bool) {
	rev, err := a.store.GetReviewerByID(r.Context(), r.PathValue("id"))
	if err == nil {
		err = a.store.LoadReviewerRole(r.Context(), rev)
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		writeTeamError(w, http.StatusNotFound, "not_found", "no such team member")
		return nil, false
	}
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return nil, false
	}
	return rev, true
}

// otherTeamMember is teamMemberByPath for the changes an admin cannot make to
// themselves, so that one admin always remains.
func (a *Auth) otherTeamMember(w http.ResponseWriter, r *http.Request, admin *models.Reviewer) (*models.Reviewer, bool) {
	if r.PathValue("id") == admin.ID {
		writeTeamError(w, http.StatusConflict, "own_account", "you cannot stop yourself or change your own level")
		return nil, false
	}
	return a.teamMemberByPath(w, r)
}

// adminRemains undoes a change that left no working admin. An admin cannot
// change themselves, so this only happens when two admins remove each other
// at the same moment.
func (a *Auth) adminRemains(w http.ResponseWriter, r *http.Request, undo func() error) bool {
	remains, err := a.store.HasActiveAdmin(r.Context(), time.Now().UTC())
	if err == nil && remains {
		return true
	}
	if undoErr := undo(); undoErr != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", errors.Join(err, undoErr))
		return false
	}
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return false
	}
	writeTeamError(w, http.StatusConflict, "last_admin", "this would leave the console without an admin")
	return false
}

func (a *Auth) recordTeamChange(r *http.Request, adminID, action, event, targetID, reason, details string) {
	handlerutil.ShipSecurityEvent(r.Context(), event, "auth-service", adminID, "", strings.TrimSpace("target="+targetID+" "+details), handlerutil.GetClientIP(r))
	a.recordAdminAudit(r, adminID, action, "reviewer", targetID, reason, details)
}

// disconnectReviewer closes the reviewer's open chats, which were
// authenticated with the token or level they had. Best effort: every new
// request is checked against the store anyway.
func disconnectReviewer(id string) {
	if err := jwtutil.DisconnectUser(id); err != nil {
		log.Printf("[AUTH] could not close the open chats of reviewer %s: %s", strconv.Quote(id), strconv.Quote(err.Error()))
	}
}

// parseTeamRole reads the level or custom role a team change gives someone. It
// is never admin.
func (a *Auth) parseTeamRole(w http.ResponseWriter, r *http.Request, req *teamRequest) (reviewerauth.Role, *models.CustomRole, bool) {
	if req.Role == string(reviewerauth.RoleCustom) {
		custom, ok := a.customRoleByID(w, r, req.CustomRoleID)
		return reviewerauth.RoleCustom, custom, ok
	}
	req.CustomRoleID = ""
	role, err := reviewerauth.ParseRole(req.Role)
	if err != nil {
		writeTeamError(w, http.StatusBadRequest, "invalid_role", "role must be support, manager or custom")
		return "", nil, false
	}
	if role == reviewerauth.RoleAdmin {
		writeAdminServerOnly(w)
		return "", nil, false
	}
	return role, nil, true
}

func describeTeamRole(rev *models.Reviewer) string {
	if rev.Role == reviewerauth.RoleCustom {
		return "custom(" + rev.CustomRoleID + " " + rev.RoleName() + ")"
	}
	return string(rev.Role.Normalize())
}

// writeAdminServerOnly refuses to give anyone admin access. Only
// onboard-reviewer, on the server, does that (ADR-0033): whoever gets hold of
// an admin's token must not be able to make more admins with it.
func writeAdminServerOnly(w http.ResponseWriter) {
	writeTeamError(w, http.StatusForbidden, "admin_server_only", "admin access is only given on the server, with onboard-reviewer")
}

func writeTeamToken(w http.ResponseWriter, r *http.Request, status int, member TeamMember, creds enroll.Credentials) {
	code, err := creds.QR()
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	picture, err := code.PNG(6)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, map[string]any{
		"member": member, "token": creds.Token,
		"app_key": creds.Secret, // for typing it in by hand
		"app_qr":  "data:image/png;base64," + base64.StdEncoding.EncodeToString(picture),
	})
}

func writeTeamError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "code": code, "message": message})
}
