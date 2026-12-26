package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/project/shared/infra/reviewerauth"
	"github.com/project/user-service/internal/models"
	"github.com/project/user-service/internal/store"
)

// setupRolesTestEnv returns the admin jobs environment with an auth-service
// that accepts the tokens "support", "manager", "admin" and "none" (a
// reviewer stored without a level), and a function to call a route as one.
func setupRolesTestEnv(t *testing.T) (*UserService, *store.MongoDB, func(role, method, path, body string) *httptest.ResponseRecorder) {
	t.Helper()
	svc, db, _ := setupAdminJobsTestEnv(t)
	if svc == nil {
		return nil, nil, nil
	}
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/reviewer/verify":
			role := r.Header.Get("X-Reviewer-Token")
			answer := map[string]string{"id": "rev-" + role, "name": role}
			if role != "none" {
				answer["role"] = role
			}
			_ = json.NewEncoder(w).Encode(answer)
		case "/auth/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": r.URL.Query().Get("id"), "phone": "+201099998888", "is_active": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(auth.Close)
	svc.authServiceURL = auth.URL

	mux := http.NewServeMux()
	svc.RegisterRoutes(mux)
	call := func(role, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-Internal-Token", "test-internal-token")
		req.Header.Set("X-Reviewer-Token", role)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	return svc, db, call
}

func deniedForRole(rec *httptest.ResponseRecorder) bool {
	return rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), reviewerauth.ErrCodeInsufficientRole)
}

// TestReviewerRoles_RouteMatrix checks the lowest level each console route
// accepts (ADR-0033), on both of its paths.
func TestReviewerRoles_RouteMatrix(t *testing.T) {
	svc, _, call := setupRolesTestEnv(t)
	if svc == nil {
		return
	}
	routes := []struct {
		method, path string
		minimum      reviewerauth.Role
	}{
		{"GET", "/admin/overview", reviewerauth.RoleSupport},
		{"GET", "/admin/jobs", reviewerauth.RoleSupport},
		{"GET", "/admin/jobs/j1", reviewerauth.RoleSupport},
		{"POST", "/admin/jobs/j1/reveal-phones", reviewerauth.RoleSupport},
		{"POST", "/admin/jobs/j1/cancel", reviewerauth.RoleSupport},
		{"POST", "/admin/jobs/j1/complete-stuck-cod", reviewerauth.RoleManager},
		{"GET", "/admin/reconciliation/queue", reviewerauth.RoleSupport},
		{"POST", "/admin/reconciliation/resolve", reviewerauth.RoleManager},
		{"GET", "/admin/subscriptions", reviewerauth.RoleSupport},
		{"GET", "/admin/subscriptions/queue", reviewerauth.RoleSupport},
		{"POST", "/admin/subscriptions/activate", reviewerauth.RoleManager},
		{"POST", "/admin/subscriptions/revoke", reviewerauth.RoleManager},
		{"GET", "/admin/services", reviewerauth.RoleSupport},
		{"POST", "/admin/services/s1/hide", reviewerauth.RoleManager},
		{"POST", "/admin/services/s1/unhide", reviewerauth.RoleManager},
		{"POST", "/admin/services/s1/photo/remove", reviewerauth.RoleManager},
		{"GET", "/admin/payouts", reviewerauth.RoleManager},
		{"POST", "/admin/payouts/reject", reviewerauth.RoleManager},
		{"POST", "/admin/payouts/reveal-account", reviewerauth.RoleAdmin},
	}
	for _, rt := range routes {
		for _, path := range []string{rt.path, "/users" + rt.path} {
			for _, role := range []string{"none", "support", "manager", "admin"} {
				rec := call(role, rt.method, path, `{}`)
				want := reviewerauth.Role(role).AtLeast(rt.minimum)
				if got := !deniedForRole(rec); got != want {
					t.Errorf("%s %s as %s: allowed = %t, want %t (%d %s)", rt.method, path, role, got, want, rec.Code, rec.Body)
				}
			}
		}
	}
}

func insertRoleJob(t *testing.T, db *store.MongoDB, id string, status models.JobStatus, courier string) {
	t.Helper()
	now := time.Now().UTC()
	if err := db.CreateJob(t.Context(), &models.Job{
		ID: id, OwnerID: "owner-1", UserID: "cust-1", EmployeeID: courier, Status: status, PaymentMethod: "cod",
		Recipient: &models.JobRecipient{Name: "Mona", Phone: "+201011111222"}, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestReviewerRoles_JobPhones(t *testing.T) {
	svc, db, call := setupRolesTestEnv(t)
	if svc == nil {
		return
	}
	insertRoleJob(t, db, "job-phones", models.JobStatusActive, "courier-1")

	body := call("support", "GET", "/admin/jobs/job-phones", "").Body.String()
	if strings.Contains(body, "+201099998888") || strings.Contains(body, "+201011111222") || !strings.Contains(body, `"phones_masked":true`) {
		t.Errorf("support sees an unmasked phone: %s", body)
	}
	body = call("manager", "GET", "/admin/jobs/job-phones", "").Body.String()
	if !strings.Contains(body, "+201099998888") || !strings.Contains(body, "+201011111222") || !strings.Contains(body, `"phones_masked":false`) {
		t.Errorf("a manager does not see the phones: %s", body)
	}

	if rec := call("support", "POST", "/admin/jobs/job-phones/reveal-phones", `{"reason":"  "}`); rec.Code != http.StatusBadRequest {
		t.Errorf("reveal without a reason: %d %s", rec.Code, rec.Body)
	}
	rec := call("support", "POST", "/admin/jobs/job-phones/reveal-phones", `{"reason":"customer asked for a call"}`)
	var phones map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &phones); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || phones["customer_phone"] != "+201099998888" || phones["courier_phone"] != "+201099998888" || phones["recipient_phone"] != "+201011111222" {
		t.Errorf("reveal: %d %v", rec.Code, phones)
	}
	recs, total, err := db.ListAdminAudit(t.Context(), store.AdminAuditFilter{ActorIDs: []string{"rev-support"}, Action: auditJobPhoneReveal}, 10)
	if err != nil || total != 1 || recs[0].TargetID != "job-phones" || recs[0].Reason != "customer asked for a call" {
		t.Errorf("reveal audit: %+v total=%d err=%v", recs, total, err)
	}
}

func TestReviewerRoles_CancelBeforeCourier(t *testing.T) {
	svc, db, call := setupRolesTestEnv(t)
	if svc == nil {
		return
	}
	insertRoleJob(t, db, "job-open", models.JobStatusPendingDispatch, "")
	insertRoleJob(t, db, "job-taken", models.JobStatusActive, "courier-1")

	if rec := call("support", "POST", "/admin/jobs/job-taken/cancel", `{"reason":"asked"}`); !deniedForRole(rec) {
		t.Errorf("support cancelled a taken job: %d %s", rec.Code, rec.Body)
	}
	if got := db.GetJob(t.Context(), "job-taken").Status; got != models.JobStatusActive {
		t.Errorf("the refused cancel changed the job to %s", got)
	}
	if rec := call("support", "POST", "/admin/jobs/job-open/cancel", `{"reason":"asked"}`); rec.Code != http.StatusOK {
		t.Errorf("support could not cancel an open job: %d %s", rec.Code, rec.Body)
	}
	if rec := call("manager", "POST", "/admin/jobs/job-taken/cancel", `{"reason":"asked"}`); rec.Code != http.StatusOK {
		t.Errorf("a manager could not cancel a taken job: %d %s", rec.Code, rec.Body)
	}
}

func TestReviewerRoles_PayoutAccount(t *testing.T) {
	svc, db, call := setupRolesTestEnv(t)
	if svc == nil {
		return
	}
	const account = "EG380019000500000000263180002"
	if err := db.Deposit(t.Context(), "tenant-1", 100); err != nil {
		t.Fatal(err)
	}
	p, err := db.CreatePayoutRequest(t.Context(), "tenant-1", models.CreatePayoutRequestInput{Amount: 40, PayoutMethod: "bank_transfer", AccountDetails: account})
	if err != nil {
		t.Fatal(err)
	}

	for _, role := range []string{"manager", "admin"} {
		body := call(role, "GET", "/admin/payouts", "").Body.String()
		if strings.Contains(body, account) || !strings.Contains(body, "••••0002") {
			t.Errorf("list as %s: %s", role, body)
		}
	}
	if rec := call("admin", "POST", "/admin/payouts/reveal-account", `{"payout_id":"`+p.ID+`"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("reveal without a reason: %d", rec.Code)
	}
	if rec := call("admin", "POST", "/admin/payouts/reveal-account", `{"payout_id":"nope","reason":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("reveal of a missing payout: %d", rec.Code)
	}
	rec := call("admin", "POST", "/admin/payouts/reveal-account", `{"payout_id":"`+p.ID+`","reason":"transfer today"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), account) {
		t.Errorf("reveal: %d %s", rec.Code, rec.Body)
	}
	if _, total, err := db.ListAdminAudit(t.Context(), store.AdminAuditFilter{Action: auditPayoutAccountReveal, TargetID: p.ID}, 10); err != nil || total != 1 {
		t.Errorf("reveal audit records = %d, %v", total, err)
	}
}

func TestReviewerRoles_ActivationNeedsReason(t *testing.T) {
	svc, _, call := setupRolesTestEnv(t)
	if svc == nil {
		return
	}
	rec := call("manager", "POST", "/admin/subscriptions/activate", `{"tenant_id":"t1"}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "reason") {
		t.Errorf("activation without a reason: %d %s", rec.Code, rec.Body)
	}
}

func TestMaskAccountDetails(t *testing.T) {
	for in, want := range map[string]string{"": "", "  ": "", "12345678": "••••", "user@instapay": "••••apay"} {
		if got := maskAccountDetails(in); got != want {
			t.Errorf("maskAccountDetails(%q) = %q, want %q", in, got, want)
		}
	}
}
