package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/project/shared/infra/reviewerauth"
)

// TestReviewerRoles_Notifications: support has no access, a manager reaches
// one user or one tenant, an admin also a role or everyone (ADR-0033).
func TestReviewerRoles_Notifications(t *testing.T) {
	n, _, mux, _, mockAuth := setupAdminNotificationTestContext(t)
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/reviewer/verify" {
			role := r.Header.Get("X-Reviewer-Token")
			if role == "custom" {
				_, _ = fmt.Fprint(w, `{"id":"rev-custom","name":"x","role":"custom","permissions":["notifications.view","notifications.send","notifications.broadcast"]}`)
				return
			}
			_, _ = fmt.Fprintf(w, `{"id":"rev-%s","name":"x","role":"%s"}`, role, role)
			return
		}
		mockAuth.Config.Handler.ServeHTTP(w, r)
	}))
	defer auth.Close()
	n.authServiceURL = auth.URL

	allowed := func(role, method, path, body string) bool {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-Internal-Token", n.internalServiceToken)
		req.Header.Set("X-Reviewer-Token", role)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), reviewerauth.ErrCodeInsufficientRole) {
			return false
		}
		if rec.Code >= 400 && rec.Code != http.StatusNotFound {
			t.Errorf("%s %s as %s: %d %s", method, path, role, rec.Code, rec.Body)
		}
		return true
	}
	send := func(kind, extra string) string {
		return `{"reason":"r","dry_run":true,"audience":{"kind":"` + kind + `","user_id":"u1","tenant_id":"t1","role":"customer"},` +
			`"title":{"ar":"a","en":"a"},"body":{"ar":"b","en":"b"}` + extra + `}`
	}

	for _, tt := range []struct {
		name, method, path, body string
		minimum                  reviewerauth.Role
	}{
		{"list", "GET", "/admin/notifications/sends", "", reviewerauth.RoleManager},
		{"detail", "GET", "/admin/notifications/sends/s1", "", reviewerauth.RoleManager},
		{"one user", "POST", "/admin/notifications/send", send("user", ""), reviewerauth.RoleManager},
		{"one tenant", "POST", "/admin/notifications/send", send("tenant", ""), reviewerauth.RoleManager},
		{"test send of a broadcast", "POST", "/admin/notifications/send", send("everyone", `,"test_user_id":"u1"`), reviewerauth.RoleManager},
		{"role", "POST", "/admin/notifications/send", send("role", ""), reviewerauth.RoleAdmin},
		{"everyone", "POST", "/admin/notifications/send", send("everyone", ""), reviewerauth.RoleAdmin},
		{"everyone, odd case", "POST", "/admin/notifications/send", send(" Everyone", ""), reviewerauth.RoleAdmin},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, role := range []reviewerauth.Role{reviewerauth.RoleSupport, reviewerauth.RoleManager, reviewerauth.RoleAdmin} {
				if got, want := allowed(string(role), tt.method, tt.path, tt.body), role.AtLeast(tt.minimum); got != want {
					t.Errorf("as %s: allowed = %t, want %t", role, got, want)
				}
			}
			// A custom role reads, and never sends, whatever is stored in it.
			if got, want := allowed("custom", tt.method, tt.path, tt.body), tt.method == "GET"; got != want {
				t.Errorf("as a custom role: allowed = %t, want %t", got, want)
			}
		})
	}
}
