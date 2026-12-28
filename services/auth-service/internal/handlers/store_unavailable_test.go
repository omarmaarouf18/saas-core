package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/project/auth-service/internal/models"
	"github.com/project/shared/infra/jwtutil"
)

// A database that does not answer must read as "try again" (503). A 401 would
// sign the user out of the app, and a 404 would say the account is gone.
func TestStoreUnavailable_IsNotReportedAsMissingUser(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	defer cleanup()

	user := &models.User{ID: "usr-db-down", Username: "dbdown", Email: "dbdown@example.com", Role: models.RoleOwner, TenantID: "usr-db-down", IsActive: true}
	if err := s.CreateUser(context.Background(), user); err != nil {
		t.Fatal(err)
	}
	token, err := jwtutil.GenerateToken(user.ID, string(user.Role), user.TenantID, user.Email)
	if err != nil {
		t.Fatal(err)
	}
	do := func(h http.HandlerFunc, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		h(rec, req)
		return rec
	}
	cases := []struct {
		name         string
		h            http.HandlerFunc
		method, path string
		body         string
	}{
		{"own profile", a.GetUser, http.MethodGet, "/auth/user", ""},
		{"profile update", a.UpdateProfile, http.MethodPatch, "/auth/user", `{"phone":"+201000000001"}`},
		{"team list", a.GetEmployees, http.MethodGet, "/auth/employees", ""},
		{"session refresh", a.Refresh, http.MethodPost, "/auth/refresh", `{"token":"` + token + `"}`},
	}
	for _, c := range cases {
		if rec := do(c.h, c.method, c.path, c.body); rec.Code != http.StatusOK {
			t.Fatalf("%s with the database up: %d %s", c.name, rec.Code, rec.Body)
		}
	}

	// Refresh revoked the first token, so the outage half uses a new one.
	token, err = jwtutil.GenerateToken(user.ID, string(user.Role), user.TenantID, user.Email)
	if err != nil {
		t.Fatal(err)
	}
	cases[3].body = `{"token":"` + token + `"}`
	_ = s.DropDatabase(context.Background())
	s.Close(context.Background())
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if rec := do(c.h, c.method, c.path, c.body); rec.Code != http.StatusServiceUnavailable {
				t.Errorf("database down: got %d %s, want 503", rec.Code, rec.Body)
			}
		})
	}
}
