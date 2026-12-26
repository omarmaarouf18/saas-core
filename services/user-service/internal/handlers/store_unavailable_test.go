package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/project/shared/infra/jwtutil"
)

// A database that does not answer must read as "try again" (5xx), never as a
// missing subscription, an empty market or an empty ledger.
func TestStoreUnavailable_IsNotReportedAsMissing(t *testing.T) {
	u, s, cleanup := setupTestUserService(t)
	if u == nil {
		return
	}
	defer cleanup()

	token, err := jwtutil.GenerateToken("owner-1", "owner", "owner-1", "o1@db.test")
	if err != nil {
		t.Fatal(err)
	}
	get := func(h http.HandlerFunc, path string, internal bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		if internal {
			req.Header.Set("X-Internal-Token", u.internalServiceToken)
		}
		rec := httptest.NewRecorder()
		h(rec, req)
		return rec
	}
	cases := []struct {
		name     string
		h        http.HandlerFunc
		path     string
		internal bool
		want     int
	}{
		{"paid check", u.InternalSubscriptionCheck, "/users/internal/subscription?tenant_id=owner-1", true, http.StatusInternalServerError},
		{"own subscription", u.Subscription, "/users/subscription?tenant_token=" + token, false, http.StatusServiceUnavailable},
		{"market", u.ListServices, "/users/services", false, http.StatusServiceUnavailable},
		{"ledger", u.GetLedger, "/users/ledger?tenant_token=" + token, false, http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		if rec := get(c.h, c.path, c.internal); rec.Code != http.StatusOK {
			t.Fatalf("%s with the database up: %d %s", c.name, rec.Code, rec.Body)
		}
	}

	_ = s.DropDatabase(context.Background())
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if rec := get(c.h, c.path, c.internal); rec.Code != c.want {
				t.Errorf("database down: got %d %s, want %d", rec.Code, rec.Body, c.want)
			}
		})
	}
}
