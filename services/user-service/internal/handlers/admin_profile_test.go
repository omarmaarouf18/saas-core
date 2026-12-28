package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/project/shared/infra/storage"
	"github.com/project/user-service/internal/models"
)

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 200 {
		t.Fatalf("answered %d %s", rec.Code, rec.Body)
	}
	return body
}

// TestAdminProfiles: an account and a service come with everything they have,
// less what the reviewer has no permission for, which is named.
func TestAdminProfiles(t *testing.T) {
	svc, db, call := setupRolesTestEnv(t)
	if svc == nil {
		return
	}
	insertRoleJob(t, db, "job-p1", models.JobStatusCompleted, "courier-1")
	insertRoleJob(t, db, "job-p2", models.JobStatusPending, "")
	if err := db.CreateService(t.Context(), &models.Service{ID: "svc-p1", TenantID: "owner-1", Name: "Fast delivery"}); err != nil {
		t.Fatal(err)
	}
	const account = "EG380019000500000000263180002"
	if err := db.Deposit(t.Context(), "owner-1", 100); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreatePayoutRequest(t.Context(), "owner-1", models.CreatePayoutRequestInput{Amount: 40, PayoutMethod: "bank_transfer", AccountDetails: account}); err != nil {
		t.Fatal(err)
	}

	owner := decodeBody(t, call("manager", "GET", "/admin/accounts/owner-1", ""))
	jobs, _ := owner["jobs"].(map[string]any)
	if len(jobs) != 1 || jobs["owner"].(map[string]any)["total"] != float64(2) {
		t.Errorf("the owner's jobs: %v", jobs)
	}
	if services, _ := owner["services"].([]any); len(services) != 1 || owner["service_count"] != float64(1) {
		t.Errorf("the owner's services: %v", owner)
	}
	if hidden, _ := owner["hidden"].([]any); hidden == nil || len(hidden) != 0 || owner["wallet"] == nil {
		t.Errorf("hidden from a manager: %v, wallet %v", owner["hidden"], owner["wallet"])
	}
	if payouts, _ := owner["payouts"].([]any); len(payouts) != 1 {
		t.Errorf("the owner's payouts: %v", owner["payouts"])
	}
	if rec := call("admin", "GET", "/admin/accounts/owner-1", ""); strings.Contains(rec.Body.String(), account) {
		t.Error("the full payout account was sent")
	}
	courier := decodeBody(t, call("manager", "GET", "/admin/accounts/courier-1", ""))
	if jobs, _ := courier["jobs"].(map[string]any); len(jobs) != 1 || jobs["courier"] == nil {
		t.Errorf("the courier's jobs: %v", jobs)
	}

	for who, want := range map[string][]any{
		"support":              {"money.view"},
		"custom:accounts.view": {"jobs.view", "services.view", "subscriptions.view", "money.view"},
	} {
		got := decodeBody(t, call(who, "GET", "/admin/accounts/owner-1", ""))
		if hidden, _ := got["hidden"].([]any); !slices.Equal(hidden, want) {
			t.Errorf("hidden from %s: %v, want %v", who, hidden, want)
		}
		for key, permission := range map[string]string{"jobs": "jobs.view", "services": "services.view", "wallet": "money.view", "payouts": "money.view"} {
			if _, sent := got[key]; sent && slices.Contains(want, any(permission)) {
				t.Errorf("%s got %s", who, key)
			}
		}
	}

	service := decodeBody(t, call("support", "GET", "/admin/services/svc-p1", ""))
	if s, _ := service["service"].(map[string]any); s["name"] != "Fast delivery" || service["jobs"] == nil {
		t.Errorf("the service: %v", service)
	}
	if got := decodeBody(t, call("custom:services.view", "GET", "/admin/services/svc-p1", "")); got["jobs"] != nil || !slices.Contains(got["hidden"].([]any), any("jobs.view")) {
		t.Errorf("the service without jobs.view: %v", got)
	}
	if rec := call("support", "GET", "/admin/services/missing", ""); rec.Code != 404 {
		t.Errorf("a missing service: %d %s", rec.Code, rec.Body)
	}
}

// TestAdminServicePhoto: a reviewer sees the photo without an app token.
func TestAdminServicePhoto(t *testing.T) {
	svc, db, call := setupRolesTestEnv(t)
	if svc == nil {
		return
	}
	files, err := storage.NewLocalStorageWithPath(t.TempDir(), "/api/v1", "/users/services/photo", "test-secret", "", "test")
	if err != nil {
		t.Fatal(err)
	}
	svc.storage = files
	const key = "services/svc-photo/shop.png"
	if err := files.Upload(t.Context(), key, strings.NewReader("png"), "image/png"); err != nil {
		t.Fatal(err)
	}
	for id, photo := range map[string]string{"svc-photo": key, "svc-plain": ""} {
		if err := db.CreateService(t.Context(), &models.Service{ID: id, TenantID: "owner-1", Name: id, PhotoURL: photo}); err != nil {
			t.Fatal(err)
		}
	}
	rec := call("custom:services.view", "GET", "/admin/services/svc-photo/photo", "")
	if rec.Code != 200 || rec.Body.String() != "png" || rec.Header().Get("Content-Type") != "image/png" {
		t.Errorf("the photo: %d %s %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	for _, id := range []string{"svc-plain", "missing"} {
		if rec := call("support", "GET", "/admin/services/"+id+"/photo", ""); rec.Code != 404 {
			t.Errorf("%s: %d %s", id, rec.Code, rec.Body)
		}
	}
}

// TestAdminOverview_OnlyPermitted: the numbers of the other pages stay out.
func TestAdminOverview_OnlyPermitted(t *testing.T) {
	svc, _, call := setupRolesTestEnv(t)
	if svc == nil {
		return
	}
	got := decodeBody(t, call("custom:jobs.view", "GET", "/admin/overview", ""))
	if _, ok := got["jobs_today"]; !ok || len(got) != 1 {
		t.Errorf("with jobs.view only: %v", got)
	}
	if got := decodeBody(t, call("support", "GET", "/admin/overview", "")); len(got) != 10 {
		t.Errorf("support sees every number: %v", got)
	}
	if rec := call("custom:", "GET", "/admin/overview", ""); strings.TrimSpace(rec.Body.String()) != "{}" {
		t.Errorf("without permissions: %s", rec.Body)
	}
}
