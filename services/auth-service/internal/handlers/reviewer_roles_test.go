package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/store"
	"github.com/project/shared/infra/reviewerauth"
)

// roleTestCaller adds a reviewer per level, "none" being one stored before
// levels existed, and returns a function that calls a route as one of them.
func roleTestCaller(t *testing.T, a *Auth, s *store.MongoDB) func(who, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	for who, role := range map[string]reviewerauth.Role{
		"none": "", "support": reviewerauth.RoleSupport, "manager": reviewerauth.RoleManager, "manager2": reviewerauth.RoleManager, "admin": reviewerauth.RoleAdmin,
	} {
		if err := s.AddReviewer(t.Context(), &models.Reviewer{ID: "rev-" + who, Name: who, Token: "roles-token-" + who, Role: role}); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	return func(who, method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		req.Header.Set("X-Internal-Token", "mock-internal-token")
		req.Header.Set("X-Reviewer-Token", "roles-token-"+who)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
}

// TestReviewerRoles_RouteMatrix checks the lowest level each console route
// accepts (ADR-0033).
func TestReviewerRoles_RouteMatrix(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	call := roleTestCaller(t, a, s)

	for _, rt := range []struct {
		method, path string
		minimum      reviewerauth.Role
	}{
		{"GET", "/auth/accounts", reviewerauth.RoleSupport},
		{"GET", "/auth/accounts/u1", reviewerauth.RoleSupport},
		{"POST", "/auth/accounts/suspend", reviewerauth.RoleManager},
		{"POST", "/auth/accounts/u1/suspend", reviewerauth.RoleManager},
		{"POST", "/auth/accounts/reactivate", reviewerauth.RoleManager},
		{"POST", "/auth/accounts/u1/reactivate", reviewerauth.RoleManager},
		{"GET", "/auth/kyb-kye/pending", reviewerauth.RoleManager},
		{"POST", "/auth/kyb-kye/review", reviewerauth.RoleManager},
		{"POST", "/auth/reviewer/user-documents", reviewerauth.RoleManager},
		{"GET", "/auth/documents/view", reviewerauth.RoleManager},
		{"GET", "/admin/audit", reviewerauth.RoleSupport},
	} {
		for _, who := range []string{"none", "support", "manager", "admin"} {
			rec := call(who, rt.method, rt.path)
			if rec.Code == http.StatusUnauthorized || rec.Code == http.StatusTooManyRequests {
				t.Fatalf("%s %s as %s: not authenticated: %d", rt.method, rt.path, who, rec.Code)
			}
			denied := rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), reviewerauth.ErrCodeInsufficientRole)
			if want := reviewerauth.Role(who).AtLeast(rt.minimum); denied == want {
				t.Errorf("%s %s as %s: denied = %t (%d %s)", rt.method, rt.path, who, denied, rec.Code, rec.Body)
			}
		}
	}
}

func TestVerifyReviewer_ReturnsRole(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	call := roleTestCaller(t, a, s)

	for who, want := range map[string]string{"none": "support", "support": "support", "manager": "manager", "admin": "admin"} {
		var body struct {
			ID, Role    string
			Permissions []string
		}
		if err := json.Unmarshal(call(who, "GET", "/auth/reviewer/verify").Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Role != want || body.ID != "rev-"+who || len(body.Permissions) == 0 {
			t.Errorf("%s: %+v, want role %s and its permissions", who, body, want)
		}
	}
}

// TestAdminAudit_Scope: support sees their own records, a manager also those
// of support, an admin everyone's.
func TestAdminAudit_Scope(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	call := roleTestCaller(t, a, s)
	for _, who := range []string{"none", "support", "manager", "manager2", "admin"} {
		if err := s.AppendAdminAudit(t.Context(), &store.AdminAuditRecord{ID: "a-" + who, Source: "auth-service", ActorID: "rev-" + who, Action: "x.y", CreatedAt: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	remote := newAuditSourceServer(t, "/users/internal/admin-audit", auditEntriesHandler(nil))
	a.userServiceURL = remote.URL

	for who, want := range map[string][]string{
		"support": {"rev-support"},
		"manager": {"rev-manager", "rev-none", "rev-support"},
		"admin":   {"rev-admin", "rev-manager", "rev-manager2", "rev-none", "rev-support"},
	} {
		var page AdminAuditResponse
		if err := json.Unmarshal(call(who, "GET", "/admin/audit").Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range page.Entries {
			got = append(got, e.ActorID)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) || page.Total != int64(len(want)) {
			t.Errorf("%s sees %v (total %d), want %v", who, got, page.Total, want)
		}
		if last := remote.queries[len(remote.queries)-1]; strings.Count(last, "actor_id=") != len(want) && who != "admin" {
			t.Errorf("%s: the scope did not reach the other services: %s", who, last)
		}
	}

	for _, tt := range []struct {
		who, actor string
		want       int
	}{
		{"support", "rev-support", http.StatusOK},
		{"support", "rev-none", http.StatusForbidden},
		{"manager", "rev-support", http.StatusOK},
		{"manager", "rev-manager2", http.StatusForbidden},
		{"manager", "rev-admin", http.StatusForbidden},
		{"admin", "rev-manager", http.StatusOK},
	} {
		if rec := call(tt.who, "GET", "/admin/audit?actor="+tt.actor); rec.Code != tt.want {
			t.Errorf("%s asking for %s: %d %s", tt.who, tt.actor, rec.Code, rec.Body)
		}
	}
}
