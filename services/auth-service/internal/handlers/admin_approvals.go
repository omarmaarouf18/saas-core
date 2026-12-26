package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/store"
	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/reviewerauth"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// requestableActions are the management actions support may ask for, with
// what each acts on. The names are the audit names.
var requestableActions = map[string]string{
	"account.suspend":        "user",
	"account.reactivate":     "user",
	"job.cancel":             "job",
	"job.complete_stuck_cod": "job",
	"reconciliation.resolve": "job",
	"service.hide":           "service",
	"service.unhide":         "service",
	"service.photo_remove":   "service",
	"subscription.activate":  "subscription",
	"subscription.revoke":    "subscription",
	"ticket.transfer":        "ticket",
}

// maxApprovalParams bounds the stored parameters. The largest are the texts
// of a notification in two languages.
const maxApprovalParams = 16 << 10

// AdminListApprovals handles GET /admin/approvals?status=&page=&limit=.
// Everyone sees their own requests, managers also those for managers, admins
// all.
func (a *Auth) AdminListApprovals(w http.ResponseWriter, r *http.Request) {
	reviewer, ok := a.requireReviewer(w, r, reviewerauth.RoleSupport)
	if !ok {
		return
	}
	levels := []reviewerauth.Role{}
	for _, level := range []reviewerauth.Role{reviewerauth.RoleManager, reviewerauth.RoleAdmin} {
		if reviewer.Role.AtLeast(level) {
			levels = append(levels, level)
		}
	}
	page, limit := handlerutil.ParsePaginationParams(r, 20, 100)
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	list, total, err := a.store.ListApprovals(r.Context(), reviewer.ID, levels, status, page, limit, time.Now().UTC())
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"approvals": list, "total": total, "page": page, "limit": limit})
}

// AdminRequestApproval handles POST /admin/approvals {action, target_id,
// params, reason}: support asks management for an action above their level.
func (a *Auth) AdminRequestApproval(w http.ResponseWriter, r *http.Request) {
	reviewer, ok := a.requireReviewer(w, r, reviewerauth.RoleSupport)
	if !ok {
		return
	}
	var req struct {
		Action   string          `json:"action"`
		TargetID string          `json:"target_id"`
		Params   json.RawMessage `json:"params"`
		Reason   string          `json:"reason"`
	}
	if !decodeApprovalBody(w, r, &req) {
		return
	}
	targetType, known := requestableActions[req.Action]
	if !known {
		writeTeamError(w, http.StatusBadRequest, "invalid_action", "this action cannot be requested")
		return
	}
	if reviewer.Role.AtLeast(reviewerauth.RoleManager) {
		writeTeamError(w, http.StatusConflict, "not_needed", "you can do this yourself")
		return
	}
	targetID, reason := strings.TrimSpace(req.TargetID), strings.TrimSpace(req.Reason)
	if targetID == "" || len(targetID) > 128 {
		writeTeamError(w, http.StatusBadRequest, "invalid_target", "target_id is required")
		return
	}
	if !validApprovalText(reason) {
		writeTeamError(w, http.StatusBadRequest, "invalid_reason", "reason is required (1-1000 characters)")
		return
	}
	params, err := canonicalParams(req.Params)
	if err != nil {
		writeTeamError(w, http.StatusBadRequest, "invalid_params", "params must be a JSON object of at most 16 KiB")
		return
	}
	stored, added, err := a.addApproval(r, reviewer, reviewerauth.RoleManager, reviewerauth.Approval{
		Action: req.Action, TargetType: targetType, TargetID: targetID, Reason: reason,
	}, params)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	if !added {
		writeTeamError(w, http.StatusConflict, "already_requested", "you already asked for this")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"approval": stored})
}

// AdminApproveRequest handles POST /admin/approvals/{id}/approve {note}. A
// manager calls it after carrying the action out with their own access, so it
// grants nothing. A request between admins is approved by the action itself.
func (a *Auth) AdminApproveRequest(w http.ResponseWriter, r *http.Request) {
	a.decideApproval(w, r, store.ApprovalApproved)
}

// AdminRejectRequest handles POST /admin/approvals/{id}/reject {note}. The
// note is mandatory: the requester reads it.
func (a *Auth) AdminRejectRequest(w http.ResponseWriter, r *http.Request) {
	a.decideApproval(w, r, store.ApprovalRejected)
}

func (a *Auth) decideApproval(w http.ResponseWriter, r *http.Request, status string) {
	reviewer, ok := a.requireReviewer(w, r, reviewerauth.RoleManager)
	if !ok {
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	if !decodeApprovalBody(w, r, &body) {
		return
	}
	note := strings.TrimSpace(body.Note)
	if (status == store.ApprovalRejected || note != "") && !validApprovalText(note) {
		writeTeamError(w, http.StatusBadRequest, "invalid_reason", "note is required (1-1000 characters)")
		return
	}
	req, ok := a.approvalByPath(w, r)
	if !ok {
		return
	}
	id := reviewerauth.Identity{ID: reviewer.ID, Name: reviewer.Name, Role: reviewer.Role}
	if !reviewerauth.Allow(w, r, "auth-service", id, req.Level) {
		return
	}
	if req.RequesterID == reviewer.ID {
		writeTeamError(w, http.StatusConflict, "own_request", "someone else has to decide your request")
		return
	}
	if status == store.ApprovalApproved && req.Level == reviewerauth.RoleAdmin {
		writeTeamError(w, http.StatusConflict, "needs_execution", "this request is approved by carrying out the action")
		return
	}
	a.settleApproval(w, r, req, reviewer.ID, store.ApprovalDecision{Status: status, By: reviewer.ID, Note: note, At: time.Now().UTC()})
}

// AdminCancelRequest handles POST /admin/approvals/{id}/cancel: the
// requester takes their request back.
func (a *Auth) AdminCancelRequest(w http.ResponseWriter, r *http.Request) {
	reviewer, ok := a.requireReviewer(w, r, reviewerauth.RoleSupport)
	if !ok {
		return
	}
	req, ok := a.approvalByPath(w, r)
	if !ok {
		return
	}
	if req.RequesterID != reviewer.ID {
		writeTeamError(w, http.StatusNotFound, "not_found", "no such request")
		return
	}
	a.settleApproval(w, r, req, reviewer.ID, store.ApprovalDecision{Status: store.ApprovalCancelled, By: reviewer.ID, At: time.Now().UTC()})
}

func (a *Auth) approvalByPath(w http.ResponseWriter, r *http.Request) (*store.ApprovalRequest, bool) {
	req, err := a.store.GetApproval(r.Context(), r.PathValue("id"))
	if errors.Is(err, mongo.ErrNoDocuments) {
		writeTeamError(w, http.StatusNotFound, "not_found", "no such request")
		return nil, false
	}
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return nil, false
	}
	return req, true
}

var approvalAudit = map[string]string{
	store.ApprovalApproved:  auditApprovalApprove,
	store.ApprovalRejected:  auditApprovalReject,
	store.ApprovalCancelled: auditApprovalCancel,
}

func (a *Auth) settleApproval(w http.ResponseWriter, r *http.Request, req *store.ApprovalRequest, actorID string, d store.ApprovalDecision) {
	settled, err := a.store.SettleApproval(r.Context(), req.ID, nil, d)
	if errors.Is(err, store.ErrNotPending) {
		writeTeamError(w, http.StatusConflict, "not_pending", "this request is no longer waiting")
		return
	}
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	a.recordApproval(r, actorID, approvalAudit[d.Status], settled, d.Note)
	writeJSON(w, http.StatusOK, map[string]any{"approval": settled})
}

// AdminApprovalGuard handles POST /admin/approvals/guard, which the other
// services call (reviewerauth.RequireSecondAdmin) with the admin's own token
// right before an action that takes two admins.
func (a *Auth) AdminApprovalGuard(w http.ResponseWriter, r *http.Request) {
	admin, ok := a.requireReviewer(w, r, reviewerauth.RoleAdmin)
	if !ok {
		return
	}
	var req struct {
		reviewerauth.Approval
		Params json.RawMessage `json:"params"`
	}
	if !decodeApprovalBody(w, r, &req) {
		return
	}
	params, err := canonicalParams(req.Params)
	if err != nil || req.Action == "" {
		writeTeamError(w, http.StatusBadRequest, "invalid_params", "action and params are required")
		return
	}
	verdict, err := a.secondAdmin(r, admin, req.Approval, params)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	writeJSON(w, http.StatusOK, verdict)
}

// requireSecondAdmin is reviewerauth.RequireSecondAdmin for this service's
// own actions.
func (a *Auth) requireSecondAdmin(w http.ResponseWriter, r *http.Request, admin *models.Reviewer, action reviewerauth.Approval) bool {
	raw, err := json.Marshal(action.Params)
	var params string
	if err == nil {
		params, err = canonicalParams(raw)
	}
	var verdict reviewerauth.ApprovalVerdict
	if err == nil {
		verdict, err = a.secondAdmin(r, admin, action, params)
	}
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return false
	}
	return verdict.Proceed(w)
}

// secondAdmin decides whether admin may carry out action now. With a request
// ID it uses up another admin's request for exactly this. Without one, it
// allows the action when no other admin can sign in, and otherwise leaves it
// waiting as a request.
func (a *Auth) secondAdmin(r *http.Request, admin *models.Reviewer, action reviewerauth.Approval, params string) (reviewerauth.ApprovalVerdict, error) {
	ctx, now := r.Context(), time.Now().UTC()
	if action.RequestID != "" {
		used, err := a.store.SettleApproval(ctx, action.RequestID, bson.M{
			"level":        reviewerauth.RoleAdmin,
			"requester_id": bson.M{"$ne": admin.ID},
			"action":       action.Action,
			"target_id":    action.TargetID,
			"params":       params,
		}, store.ApprovalDecision{Status: store.ApprovalApproved, By: admin.ID, At: now})
		if errors.Is(err, store.ErrNotPending) {
			return reviewerauth.ApprovalVerdict{}, nil
		}
		if err != nil {
			return reviewerauth.ApprovalVerdict{}, err
		}
		a.recordApproval(r, admin.ID, auditApprovalApprove, used, action.Reason)
		return reviewerauth.ApprovalVerdict{Allowed: true}, nil
	}

	other, err := a.hasOtherAdmin(ctx, admin.ID, now)
	if err != nil {
		return reviewerauth.ApprovalVerdict{}, err
	}
	if !other {
		return reviewerauth.ApprovalVerdict{Allowed: true}, nil
	}
	waiting, _, err := a.addApproval(r, admin, reviewerauth.RoleAdmin, action, params)
	if err != nil {
		return reviewerauth.ApprovalVerdict{}, err
	}
	return reviewerauth.ApprovalVerdict{WaitingID: waiting.ID}, nil
}

func (a *Auth) hasOtherAdmin(ctx context.Context, id string, now time.Time) (bool, error) {
	reviewers, err := a.store.ListReviewers(ctx)
	if err != nil {
		return false, err
	}
	for i := range reviewers {
		if rev := &reviewers[i]; rev.ID != id && rev.Role == reviewerauth.RoleAdmin && rev.Access(now) == models.ReviewerActive {
			return true, nil
		}
	}
	return false, nil
}

func (a *Auth) addApproval(r *http.Request, by *models.Reviewer, level reviewerauth.Role, action reviewerauth.Approval, params string) (*store.ApprovalRequest, bool, error) {
	stored, added, err := a.store.AddApproval(r.Context(), &store.ApprovalRequest{
		ID: "apr-" + newAdminAuditID(), Action: action.Action, TargetType: action.TargetType, TargetID: action.TargetID,
		Params: params, Reason: action.Reason, Level: level, RequesterID: by.ID, RequesterName: by.Name,
		Status: store.ApprovalPending, CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
	})
	if err == nil && added {
		a.recordApproval(r, by.ID, auditApprovalRequest, stored, action.Reason)
	}
	return stored, added, err
}

func (a *Auth) recordApproval(r *http.Request, actorID, auditAction string, req *store.ApprovalRequest, reason string) {
	details := "action=" + req.Action + " target=" + req.TargetType + ":" + req.TargetID + " requester=" + req.RequesterID
	event := "REVIEWER_APPROVAL_" + strings.ToUpper(strings.TrimPrefix(auditAction, "approval."))
	handlerutil.ShipSecurityEvent(r.Context(), event, "auth-service", actorID, "", "request="+req.ID+" "+details, handlerutil.GetClientIP(r))
	a.recordAdminAudit(r, actorID, auditAction, "approval", req.ID, reason, details)
}

func decodeApprovalBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(dst); err != nil {
		writeTeamError(w, http.StatusBadRequest, "invalid_body", "invalid JSON body")
		return false
	}
	return true
}

func validApprovalText(s string) bool {
	n := utf8.RuneCountInString(s)
	return n >= 1 && n <= 1000
}

// canonicalParams returns raw, a JSON object or nothing, with sorted keys and
// no spacing, so that equal parameters are equal strings.
func canonicalParams(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "{}", nil
	}
	if len(raw) > maxApprovalParams {
		return "", errors.New("params too large")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var object map[string]any
	if err := dec.Decode(&object); err != nil {
		return "", err
	}
	if object == nil {
		return "", errors.New("params must be an object")
	}
	out, err := json.Marshal(object)
	return string(out), err
}
