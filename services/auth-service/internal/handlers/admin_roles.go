package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/project/auth-service/internal/models"
	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/reviewerauth"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// A custom role is for bringing someone in for one task. It starts empty, holds
// only what an admin picked, and never a critical permission (ADR-0033).

// customRoleItem is a role with how many staff have it.
type customRoleItem struct {
	models.CustomRole
	Members int `json:"members"`
}

// AdminListRoles handles GET /admin/roles: the custom roles, and every
// permission with the level that has it.
func (a *Auth) AdminListRoles(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireReviewer(w, r, reviewerauth.TeamManage); !ok {
		return
	}
	roles, err := a.store.ListCustomRoles(r.Context())
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	members, err := a.customRoleMembers(r)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	items := make([]customRoleItem, 0, len(roles))
	for _, role := range roles {
		items = append(items, customRoleItem{CustomRole: role, Members: len(members[role.ID])})
	}
	writeJSON(w, http.StatusOK, map[string]any{"roles": items, "permissions": reviewerauth.Rules()})
}

// AdminAddRole handles POST /admin/roles {name, permissions, reason}.
func (a *Auth) AdminAddRole(w http.ResponseWriter, r *http.Request) {
	admin, req, ok := a.roleMutation(w, r)
	if !ok || !req.valid(w) {
		return
	}
	now := time.Now().UTC()
	role := &models.CustomRole{
		ID: "role-" + newAdminAuditID(), Name: req.Name, Permissions: req.Permissions,
		CreatedAt: now, CreatedBy: admin.ID, UpdatedAt: now, UpdatedBy: admin.ID,
	}
	if err := a.store.AddCustomRole(r.Context(), role); err != nil {
		writeRoleStoreError(w, r, err)
		return
	}
	a.recordRoleChange(r, admin.ID, auditRoleAdd, "REVIEWER_CUSTOM_ROLE_ADDED", role.ID, req.Reason, describeRole(role))
	writeJSON(w, http.StatusCreated, map[string]any{"role": customRoleItem{CustomRole: *role}})
}

// AdminUpdateRole handles POST /admin/roles/{id} {name, permissions, reason}.
// Everyone who has the role gets the new permissions on their next request.
func (a *Auth) AdminUpdateRole(w http.ResponseWriter, r *http.Request) {
	admin, req, ok := a.roleMutation(w, r)
	if !ok || !req.valid(w) {
		return
	}
	role, ok := a.customRoleByID(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	was := describeRole(role)
	role.Name, role.Permissions, role.UpdatedAt, role.UpdatedBy = req.Name, req.Permissions, time.Now().UTC(), admin.ID
	if err := a.store.UpdateCustomRole(r.Context(), role); err != nil {
		writeRoleStoreError(w, r, err)
		return
	}
	a.recordRoleChange(r, admin.ID, auditRoleChange, "REVIEWER_CUSTOM_ROLE_CHANGED", role.ID, req.Reason, describeRole(role)+" was: "+was)
	members, err := a.customRoleMembers(r)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	for _, id := range members[role.ID] {
		disconnectReviewer(id)
	}
	writeJSON(w, http.StatusOK, map[string]any{"role": customRoleItem{CustomRole: *role, Members: len(members[role.ID])}})
}

// AdminDeleteRole handles POST /admin/roles/{id}/delete {reason}. A role that
// someone has cannot be deleted.
func (a *Auth) AdminDeleteRole(w http.ResponseWriter, r *http.Request) {
	admin, req, ok := a.roleMutation(w, r)
	if !ok {
		return
	}
	role, ok := a.customRoleByID(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	members, err := a.customRoleMembers(r)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	if len(members[role.ID]) > 0 {
		writeTeamError(w, http.StatusConflict, "role_in_use", "give the staff who have this role another one first")
		return
	}
	if err := a.store.DeleteCustomRole(r.Context(), role.ID); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}
	a.recordRoleChange(r, admin.ID, auditRoleDelete, "REVIEWER_CUSTOM_ROLE_DELETED", role.ID, req.Reason, describeRole(role))
	writeJSON(w, http.StatusOK, map[string]any{"deleted": role.ID})
}

// customRoleRequest is the body of every role mutation.
type customRoleRequest struct {
	Name        string                    `json:"name"`
	Permissions []reviewerauth.Permission `json:"permissions"`
	Reason      string                    `json:"reason"`
}

// valid checks the name and permissions; when it returns false it has answered.
func (req *customRoleRequest) valid(w http.ResponseWriter) bool {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || utf8.RuneCountInString(req.Name) > 60 {
		writeTeamError(w, http.StatusBadRequest, "invalid_name", "name is required (1-60 characters)")
		return false
	}
	if err := reviewerauth.CheckCustomRole(req.Permissions); err != nil {
		writeTeamError(w, http.StatusBadRequest, "invalid_permissions", err.Error())
		return false
	}
	return true
}

// roleMutation authenticates an admin and reads the body with its mandatory
// reason. When it returns false it has already answered.
func (a *Auth) roleMutation(w http.ResponseWriter, r *http.Request) (*models.Reviewer, *customRoleRequest, bool) {
	admin, ok := a.requireReviewer(w, r, reviewerauth.TeamManage)
	if !ok {
		return nil, nil, false
	}
	var req customRoleRequest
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

func (a *Auth) customRoleByID(w http.ResponseWriter, r *http.Request, id string) (*models.CustomRole, bool) {
	role, err := a.store.GetCustomRole(r.Context(), id)
	if err != nil {
		writeRoleStoreError(w, r, err)
		return nil, false
	}
	return role, true
}

// customRoleMembers returns the staff IDs of each custom role.
func (a *Auth) customRoleMembers(r *http.Request) (map[string][]string, error) {
	reviewers, err := a.store.ListReviewers(r.Context())
	if err != nil {
		return nil, err
	}
	members := map[string][]string{}
	for i := range reviewers {
		if rev := &reviewers[i]; rev.Role == reviewerauth.RoleCustom {
			members[rev.CustomRoleID] = append(members[rev.CustomRoleID], rev.ID)
		}
	}
	return members, nil
}

func (a *Auth) recordRoleChange(r *http.Request, adminID, action, event, roleID, reason, details string) {
	handlerutil.ShipSecurityEvent(r.Context(), event, "auth-service", adminID, "", "role="+roleID+" "+details, handlerutil.GetClientIP(r))
	a.recordAdminAudit(r, adminID, action, "reviewer_role", roleID, reason, details)
}

func describeRole(role *models.CustomRole) string {
	names := make([]string, 0, len(role.Permissions))
	for _, p := range role.Permissions {
		names = append(names, string(p))
	}
	return role.Name + ": " + strings.Join(names, ", ")
}

func writeRoleStoreError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, mongo.ErrNoDocuments):
		writeTeamError(w, http.StatusNotFound, "role_not_found", "no such role")
	case mongo.IsDuplicateKeyError(err):
		writeTeamError(w, http.StatusConflict, "name_taken", "another role has this name")
	default:
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
	}
}
