package handlers

// OFF-MARKET-SERVICES: the services of a suspended owner are neither listed nor
// bookable, and the details of an off-market service are for its owner only.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/project/user-service/internal/config"
	"github.com/project/user-service/internal/models"
	"github.com/project/user-service/internal/store"
	"github.com/redis/go-redis/v9"
)

// standingAuth is an auth-service whose owner can be suspended, or which can
// be down, while the test runs.
type standingAuth struct {
	mu        sync.Mutex
	suspended bool
	down      bool
	calls     int
}

func (a *standingAuth) set(suspended, down bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.suspended, a.down = suspended, down
}

func (a *standingAuth) callCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.calls
}

func (a *standingAuth) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	suspended, down := a.suspended, a.down
	a.calls++
	a.mu.Unlock()
	if down {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	id := r.URL.Query().Get("id")
	role, status := "owner", "active"
	if id == hiddenTestCustomer {
		role = "user"
	} else if suspended {
		status = "suspended"
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id": id, "role": role, "tenant_id": id, "kyc_status": "approved",
		"is_active": status == "active", "account_status": status,
	})
}

type standingHarness struct {
	t       *testing.T
	store   *store.MongoDB
	auth    *standingAuth
	authURL string
	rdb     *redis.Client
}

func setupStanding(t *testing.T) *standingHarness {
	t.Helper()
	_, s, cleanup := setupHiddenService(t)
	t.Cleanup(cleanup)
	auth := &standingAuth{}
	srv := httptest.NewServer(auth)
	t.Cleanup(srv.Close)
	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return &standingHarness{t: t, store: s, auth: auth, authURL: srv.URL, rdb: rdb}
}

// service returns a user-service that has not looked up any owner yet.
func (h *standingHarness) service() (*UserService, *http.ServeMux) {
	u := NewUserService(h.store, &config.Config{
		AuthServiceURL: h.authURL, InternalServiceToken: "internal", AppEnv: "test",
	}, h.rdb)
	mux := http.NewServeMux()
	u.RegisterRoutes(mux)
	return u, mux
}

func getService(mux http.Handler, target string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func (h *standingHarness) listed(mux http.Handler) bool {
	h.t.Helper()
	rec := getService(mux, "/users/services", nil)
	if rec.Code != http.StatusOK {
		h.t.Fatalf("list: status = %d. Body: %s", rec.Code, rec.Body.String())
	}
	return strings.Contains(rec.Body.String(), `"`+hiddenTestService+`"`)
}

func TestSuspendedOwner_ServicesOffTheMarket(t *testing.T) {
	h := setupStanding(t)
	h.auth.set(true, false)
	u, mux := h.service()

	if h.listed(mux) {
		t.Error("the service of a suspended owner is listed")
	}
	for _, target := range []string{"/users/services?id=" + hiddenTestService, "/users/services/" + hiddenTestService} {
		if rec := getService(mux, target, nil); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want 404", target, rec.Code)
		}
	}
	t.Run("booking", func(t *testing.T) {
		assertServiceNotOffered(t, postHiddenTest(t, u.TrackJob, "/users/jobs/track", nil, nil))
		if jobs := hiddenTestJobs(t, h.store); len(jobs) != 0 {
			t.Errorf("a refused booking stored %d job(s)", len(jobs))
		}
	})
	t.Run("quote", func(t *testing.T) {
		assertServiceNotOffered(t, postHiddenTest(t, u.QuoteJob, "/users/jobs/quote", nil, nil))
	})

	t.Run("reactivated", func(t *testing.T) {
		h.auth.set(false, false)
		u, mux := h.service()
		if !h.listed(mux) {
			t.Error("the service of a reactivated owner is not listed")
		}
		if rec := postHiddenTest(t, u.TrackJob, "/users/jobs/track", nil, nil); rec.Code != http.StatusCreated {
			t.Errorf("booking: status = %d, want 201. Body: %s", rec.Code, rec.Body.String())
		}
	})
}

// A customer who loaded the list just before the suspension cannot book.
func TestSuspendedOwner_BookingIgnoresCachedStanding(t *testing.T) {
	h := setupStanding(t)
	u, mux := h.service()
	if !h.listed(mux) {
		t.Fatal("the service is not listed before the suspension")
	}
	h.auth.set(true, false)
	assertServiceNotOffered(t, postHiddenTest(t, u.TrackJob, "/users/jobs/track", nil, nil))
}

func TestListServices_OwnerStandingLookups(t *testing.T) {
	h := setupStanding(t)
	mustCreateService(t, h.store, context.Background(), &models.Service{
		ID: "svc-second", TenantID: hiddenTestOwner, Name: "Second", Category: "delivery",
		Latitude: 30.0444, Longitude: 31.2357,
	})
	_, mux := h.service()
	for range 3 {
		h.listed(mux)
	}
	if n := h.auth.callCount(); n != 1 {
		t.Errorf("3 lists of 2 services of one owner made %d lookups, want 1", n)
	}

	h.auth.set(false, true)
	_, mux = h.service()
	if !h.listed(mux) {
		t.Error("the marketplace is empty while auth-service is down")
	}
}

func TestHiddenService_DetailsOnlyForItsOwner(t *testing.T) {
	h := setupStanding(t)
	setHidden(t, h.store, true)
	_, mux := h.service()
	bearer := func(id, role string) map[string]string {
		return map[string]string{"Authorization": "Bearer " + hiddenTestToken(t, id, role)}
	}

	for _, base := range []string{"/users/services?id=" + hiddenTestService, "/users/services/" + hiddenTestService + "?x=1"} {
		for _, tc := range []struct {
			name    string
			target  string
			headers map[string]string
			want    int
		}{
			{"nobody", base, nil, http.StatusNotFound},
			{"a customer", base, bearer(hiddenTestCustomer, "user"), http.StatusNotFound},
			{"another owner", base, bearer("tenant-other", "owner"), http.StatusNotFound},
			{"the public owner id", base + "&owner_id=" + hiddenTestOwner, nil, http.StatusNotFound},
			{"its owner", base, bearer(hiddenTestOwner, "owner"), http.StatusOK},
			{"an internal caller", base, map[string]string{"X-Internal-Token": "internal"}, http.StatusOK},
		} {
			t.Run(base+"/"+tc.name, func(t *testing.T) {
				rec := getService(mux, tc.target, tc.headers)
				if rec.Code != tc.want {
					t.Fatalf("status = %d, want %d. Body: %s", rec.Code, tc.want, rec.Body.String())
				}
				if leaks := strings.Contains(rec.Body.String(), hiddenTestReason); leaks != (tc.want == http.StatusOK) {
					t.Errorf("hiding reason in the answer = %v. Body: %s", leaks, rec.Body.String())
				}
			})
		}
	}
}
