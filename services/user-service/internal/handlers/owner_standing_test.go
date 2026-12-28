package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/project/shared/infra/resilience"
)

// slowStandingAuth answers every owner lookup after 20ms. Every third owner is
// suspended. It tracks how many lookups ran in total and at the same time.
type slowStandingAuth struct {
	down                 atomic.Bool
	calls, running, peak atomic.Int64
}

func (a *slowStandingAuth) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.calls.Add(1)
	running := a.running.Add(1)
	defer a.running.Add(-1)
	for peak := a.peak.Load(); running > peak && !a.peak.CompareAndSwap(peak, running); peak = a.peak.Load() {
	}
	time.Sleep(20 * time.Millisecond)
	if a.down.Load() {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	id := r.URL.Query().Get("id")
	status := "active"
	var n int
	if _, err := fmt.Sscanf(id, "owner-%d", &n); err == nil && n%3 == 0 {
		status = "suspended"
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "role": "owner", "account_status": status})
}

func newSlowStanding(t *testing.T) (*UserService, *slowStandingAuth) {
	t.Helper()
	auth := &slowStandingAuth{}
	srv := httptest.NewServer(auth)
	t.Cleanup(srv.Close)
	return &UserService{
		authServiceURL: srv.URL,
		authClient:     resilience.NewClient(srv.Client(), t.Name(), 2, 5*time.Second),
	}, auth
}

func ownerIDs(n int) []string {
	ids := make([]string, 0, 2*n)
	for i := range n {
		id := fmt.Sprintf("owner-%d", i)
		ids = append(ids, id, id) // two services each
	}
	return ids
}

func TestSuspendedOwners_LooksUpAPageInParallel(t *testing.T) {
	u, auth := newSlowStanding(t)
	start := time.Now()
	got := u.suspendedOwners(context.Background(), ownerIDs(50))
	t.Logf("50 owners in %s", time.Since(start).Round(time.Millisecond))
	for i := range 50 {
		if id := fmt.Sprintf("owner-%d", i); got[id] != (i%3 == 0) {
			t.Errorf("%s: suspended = %v, want %v", id, got[id], i%3 == 0)
		}
	}
	if n := auth.calls.Load(); n != 50 {
		t.Errorf("%d lookups for 50 owners, want 50", n)
	}
	if peak := auth.peak.Load(); peak < 2 || peak > ownerStandingWorkers {
		t.Errorf("%d lookups at the same time, want 2 to %d", peak, ownerStandingWorkers)
	}
}

// With auth-service down one owner is tried, not a whole page: a burst of
// failures would open the circuit breaker that bookings also go through.
func TestSuspendedOwners_StopsWhenAuthIsDown(t *testing.T) {
	u, auth := newSlowStanding(t)
	auth.down.Store(true)
	if got := u.suspendedOwners(context.Background(), ownerIDs(50)); got["owner-0"] {
		t.Error("an owner whose standing is unknown counts as suspended")
	}
	if n := auth.calls.Load(); n > 3 { // one lookup and its two retries
		t.Errorf("%d requests to a service that is down, want at most 3", n)
	}
}
