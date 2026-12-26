package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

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
	Access         string     `json:"access"`
	CreatedAt      *time.Time `json:"created_at,omitempty"`
	CreatedBy      string     `json:"created_by,omitempty"`
	TokenIssuedAt  *time.Time `json:"token_issued_at,omitempty"`
	TokenExpiresAt *time.Time `json:"token_expires_at,omitempty"`
	StoppedAt      *time.Time `json:"stopped_at,omitempty"`
	StoppedBy      string     `json:"stopped_by,omitempty"`
}

func teamMember(rev *models.Reviewer, now time.Time) TeamMember {
	return TeamMember{
		ID: rev.ID, Name: rev.Name, Role: string(rev.Role.Normalize()), Access: rev.Access(now),
		CreatedAt: rev.CreatedAt, CreatedBy: rev.CreatedBy,
		TokenIssuedAt: rev.TokenIssuedAt, TokenExpiresAt: rev.TokenExpiresAt(),
		StoppedAt: rev.StoppedAt, StoppedBy: rev.StoppedBy,
	}
}

// teamRequest is the body of every team mutation.
type teamRequest struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Reason string `json:"reason"`
	// ConfirmID repeats the staff ID when the result is a working admin.
	ConfirmID string `json:"confirm_id"`
	// ApprovalID is the other admin's request this call approves.
	ApprovalID string `json:"approval_id"`
}

// AdminListTeam handles GET /admin/team: every console staff member.
func (a *Auth) AdminListTeam(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireReviewer(w, r, reviewerauth.RoleAdmin); !ok {
		return
	}
	reviewers, err := a.store.ListReviewers(r.Context())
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

// AdminListStaff handles GET /admin/staff: the staff who can sign in now, as
// {id, name, role}, for managers who hand work to a colleague. chat-service
// calls it with the manager's own token to check who a ticket is moved to.
func (a *Auth) AdminListStaff(w http.ResponseWriter, r *http.Request) {
	reviewer, err := a.authenticateReviewerFrom(r, tlsutil.CallerChatService)
	if err != nil {
		writeReviewerAuthError(w, err)
		return
	}
	id := reviewerauth.Identity{ID: reviewer.ID, Name: reviewer.Name, Role: reviewer.Role}
	if !reviewerauth.Allow(w, r, "auth-service", id, reviewerauth.RoleManager) {
		return
	}
	reviewers, err := a.store.ListReviewers(r.Context())
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	now := time.Now().UTC()
	staff := make([]reviewerauth.Identity, 0, len(reviewers))
	for i := range reviewers {
		if rev := &reviewers[i]; rev.Access(now) == models.ReviewerActive {
			staff = append(staff, reviewerauth.Identity{ID: rev.ID, Name: rev.Name, Role: rev.Role.Normalize()})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"staff": staff})
}

// AdminAddTeamMember handles POST /admin/team {id, name, role, reason}. The
// answer carries the new member's token, which is never shown again.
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
	role, ok := parseTeamRole(w, req.Role)
	if !ok || !confirmedAdmin(w, role, id, req) {
		return
	}
	if role == reviewerauth.RoleAdmin {
		_, err := a.store.GetReviewerByID(r.Context(), id)
		if err == nil {
			writeTeamError(w, http.StatusConflict, "id_taken", "this id is already used")
			return
		}
		if !errors.Is(err, mongo.ErrNoDocuments) {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
			return
		}
		if !a.secondAdminForTeam(w, r, admin, auditTeamAdd, id, req, map[string]string{"id": id, "name": name, "role": string(role)}) {
			return
		}
	}
	token, err := jwtutil.GenerateSecureToken()
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	now := time.Now().UTC()
	rev := &models.Reviewer{ID: id, Name: name, Role: role, Token: token, CreatedAt: &now, CreatedBy: admin.ID, TokenIssuedAt: &now}
	if err := a.store.AddReviewer(r.Context(), rev); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			writeTeamError(w, http.StatusConflict, "id_taken", "this id is already used")
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	a.recordTeamChange(r, admin.ID, auditTeamAdd, "REVIEWER_ADDED", id, req.Reason, "level="+string(role))
	writeTeamToken(w, http.StatusCreated, teamMember(rev, now), token)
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
	role, ok := parseTeamRole(w, req.Role)
	if !ok {
		return
	}
	was := target.Role.Normalize()
	if role == was {
		writeTeamError(w, http.StatusConflict, "same_level", "the member already has this level")
		return
	}
	if !confirmedAdmin(w, role, target.ID, req) {
		return
	}
	if role == reviewerauth.RoleAdmin &&
		!a.secondAdminForTeam(w, r, admin, auditTeamRole, target.ID, req, map[string]string{"role": string(role)}) {
		return
	}
	ctx := r.Context()
	if err := a.store.SetReviewerRole(ctx, target.ID, role); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	if !a.adminRemains(w, r, func() error { return a.store.SetReviewerRole(ctx, target.ID, was) }) {
		return
	}
	disconnectReviewer(target.ID)
	a.recordTeamChange(r, admin.ID, auditTeamRole, "REVIEWER_ROLE_CHANGED", target.ID, req.Reason, "level="+string(role)+" was="+string(was))
	target.Role = role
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
// token stops working and the answer carries the new one, which is never
// shown again. For a stopped member this is also how they come back. Admins
// may renew their own.
func (a *Auth) AdminRenewTeamToken(w http.ResponseWriter, r *http.Request) {
	admin, req, ok := a.teamMutation(w, r)
	if !ok {
		return
	}
	target, ok := a.teamMemberByPath(w, r)
	if !ok {
		return
	}
	if target.StoppedAt != nil && !confirmedAdmin(w, target.Role, target.ID, req) {
		return
	}
	// Whoever renews a token sees it. Alone, an admin could take over a
	// colleague's account this way and approve their own requests.
	if target.Role == reviewerauth.RoleAdmin && target.ID != admin.ID &&
		!a.secondAdminForTeam(w, r, admin, auditTeamToken, target.ID, req, map[string]string{}) {
		return
	}
	token, err := jwtutil.GenerateSecureToken()
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	now := time.Now().UTC()
	if err := a.store.RenewReviewerToken(r.Context(), target.ID, token, now); err != nil {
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
	writeTeamToken(w, http.StatusOK, teamMember(target, now), token)
}

// secondAdminForTeam is requireSecondAdmin for a change to the team.
func (a *Auth) secondAdminForTeam(w http.ResponseWriter, r *http.Request, admin *models.Reviewer, action, targetID string, req *teamRequest, params map[string]string) bool {
	return a.requireSecondAdmin(w, r, admin, reviewerauth.Approval{
		Action: action, TargetType: "reviewer", TargetID: targetID, Reason: req.Reason, RequestID: strings.TrimSpace(req.ApprovalID), Params: params,
	})
}

// teamMutation authenticates an admin and reads the body with its mandatory
// reason. When it returns false it has already answered.
func (a *Auth) teamMutation(w http.ResponseWriter, r *http.Request) (*models.Reviewer, *teamRequest, bool) {
	admin, ok := a.requireReviewer(w, r, reviewerauth.RoleAdmin)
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
		log.Printf("[AUTH] could not close the open chats of reviewer %s: %v", id, err)
	}
}

func parseTeamRole(w http.ResponseWriter, value string) (reviewerauth.Role, bool) {
	role, err := reviewerauth.ParseRole(value)
	if err != nil {
		writeTeamError(w, http.StatusBadRequest, "invalid_role", "role must be support, manager or admin")
		return "", false
	}
	return role, true
}

// confirmedAdmin requires the staff ID to be repeated before someone gets
// admin access.
func confirmedAdmin(w http.ResponseWriter, role reviewerauth.Role, id string, req *teamRequest) bool {
	if role != reviewerauth.RoleAdmin || strings.TrimSpace(req.ConfirmID) == id {
		return true
	}
	writeTeamError(w, http.StatusBadRequest, "confirmation_required", "repeat the member's id in confirm_id to give admin access")
	return false
}

func writeTeamToken(w http.ResponseWriter, status int, member TeamMember, token string) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, map[string]any{"member": member, "token": token})
}

func writeTeamError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "code": code, "message": message})
}
