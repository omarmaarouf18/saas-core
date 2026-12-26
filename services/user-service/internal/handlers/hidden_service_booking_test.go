package handlers

// HIDDEN-SERVICE-BOOKING: a service hidden by a reviewer takes no new booking
// on any path, while the orders booked before the hiding carry on.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/project/shared/infra/jwtutil"
	"github.com/project/user-service/internal/models"
	"github.com/project/user-service/internal/store"
)

const (
	hiddenTestOwner    = "tenant-hidden"
	hiddenTestCustomer = "cust-hidden"
	hiddenTestCourier  = "emp-under-tenant-hidden"
	hiddenTestService  = "svc-hidden"
	hiddenTestReason   = "Copyright infringement"
)

func setupHiddenService(t *testing.T) (*UserService, *store.MongoDB, func()) {
	t.Helper()
	u, s, _, cleanup := setupDispatchTestHarness(t)
	if u == nil {
		t.Skip("MongoDB not available")
	}
	ctx := context.Background()
	if err := s.UpsertSubscription(ctx, &models.Subscription{
		TenantID: hiddenTestOwner, Tier: models.PlanPaid, ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	}); err != nil {
		t.Fatalf("seed UpsertSubscription: %v", err)
	}
	mustCreateService(t, s, ctx, &models.Service{
		ID: hiddenTestService, TenantID: hiddenTestOwner, Name: "Delivery Service",
		Category: "delivery", TenantBasePrice: 25, TenantPricePerKM: 2,
		Latitude: 30.0444, Longitude: 31.2357,
	})
	if err := s.UpsertEmployeeLocation(ctx, &models.EmployeeLocation{
		TenantID: hiddenTestOwner, EmployeeID: hiddenTestCourier,
		Latitude: 30.0450, Longitude: 31.2360, UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed UpsertEmployeeLocation: %v", err)
	}
	return u, s, cleanup
}

func setHidden(t *testing.T, s *store.MongoDB, hidden bool) {
	t.Helper()
	if _, err := s.AdminSetServiceHidden(context.Background(), hiddenTestService, hidden, "reviewer-1", hiddenTestReason); err != nil {
		t.Fatalf("AdminSetServiceHidden(%v): %v", hidden, err)
	}
}

func hiddenTestToken(t *testing.T, id, role string) string {
	t.Helper()
	tok, err := jwtutil.GenerateToken(id, role, hiddenTestOwner, id+"@test.com")
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	return tok
}

func postHiddenTest(t *testing.T, h http.HandlerFunc, path string, extra map[string]any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	payload := map[string]any{
		"service_id":     hiddenTestService,
		"user_id":        hiddenTestToken(t, hiddenTestCustomer, "user"),
		"payment_method": "cod",
		"location":       models.Location{Latitude: 30.0444, Longitude: 31.2357},
		"destination":    models.Location{Latitude: 30.0500, Longitude: 31.2400},
	}
	for k, v := range extra {
		payload[k] = v
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func hiddenTestJobs(t *testing.T, s *store.MongoDB) []*models.Job {
	t.Helper()
	jobs, err := s.GetJobsByCustomer(context.Background(), hiddenTestCustomer)
	if err != nil {
		t.Fatalf("GetJobsByCustomer: %v", err)
	}
	return jobs
}

func assertServiceNotOffered(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404. Body: %s", rec.Code, rec.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["error"] != "service_not_offered" || body["message"] == "" {
		t.Errorf("unexpected body: %s", rec.Body.String())
	}
	// The moderation reason is for the owner, never for the customer.
	if strings.Contains(rec.Body.String(), hiddenTestReason) {
		t.Errorf("response leaks the hiding reason: %s", rec.Body.String())
	}
}

func TestHiddenService_RefusesNewBookings(t *testing.T) {
	u, s, cleanup := setupHiddenService(t)
	defer cleanup()
	setHidden(t, s, true)

	ownerToken := hiddenTestToken(t, hiddenTestOwner, "owner")
	courierToken := hiddenTestToken(t, hiddenTestCourier, "employee")
	for _, tc := range []struct {
		name  string
		extra map[string]any
	}{
		{"customer books by service id", nil},
		{"customer picks a courier", map[string]any{"employee_id": courierToken}},
		{"with the owner token", map[string]any{"owner_id": ownerToken}},
		{"with the owner token and a courier", map[string]any{"owner_id": ownerToken, "employee_id": courierToken}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertServiceNotOffered(t, postHiddenTest(t, u.TrackJob, "/users/jobs/track", tc.extra, nil))
			if jobs := hiddenTestJobs(t, s); len(jobs) != 0 {
				t.Errorf("a refused booking stored %d job(s)", len(jobs))
			}
		})
	}

	t.Run("quote", func(t *testing.T) {
		assertServiceNotOffered(t, postHiddenTest(t, u.QuoteJob, "/users/jobs/quote", nil, map[string]string{
			"Authorization": "Bearer " + hiddenTestToken(t, hiddenTestCustomer, "user"),
		}))
	})

	t.Run("restored service books again", func(t *testing.T) {
		setHidden(t, s, false)
		rec := postHiddenTest(t, u.TrackJob, "/users/jobs/track", nil, nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201. Body: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestHiddenService_EarlierOrderCarriesOn(t *testing.T) {
	u, s, cleanup := setupHiddenService(t)
	defer cleanup()

	key := map[string]string{"Idempotency-Key": "booked-before-hiding"}
	rec := postHiddenTest(t, u.TrackJob, "/users/jobs/track", nil, key)
	if rec.Code != http.StatusCreated {
		t.Fatalf("booking before hiding: status = %d. Body: %s", rec.Code, rec.Body.String())
	}
	var booked struct {
		Job models.Job `json:"job"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &booked); err != nil {
		t.Fatalf("decode: %v", err)
	}
	setHidden(t, s, true)

	// The app resending the same request still gets its order back.
	rec = postHiddenTest(t, u.TrackJob, "/users/jobs/track", nil, key)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), booked.Job.ID) {
		t.Errorf("replay: status = %d, want 200 with the same job. Body: %s", rec.Code, rec.Body.String())
	}

	// The courier can still accept it.
	body, _ := json.Marshal(map[string]any{"job_id": booked.Job.ID})
	req := httptest.NewRequest(http.MethodPost, "/users/employee/jobs/accept", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+hiddenTestToken(t, hiddenTestCourier, "employee"))
	acc := httptest.NewRecorder()
	u.AcceptJobOffer(acc, req)
	if acc.Code != http.StatusOK {
		t.Fatalf("accept: status = %d, want 200. Body: %s", acc.Code, acc.Body.String())
	}
	if job := s.GetJob(context.Background(), booked.Job.ID); job == nil || job.Status != models.JobStatusActive {
		t.Errorf("job after accept = %+v, want active", job)
	}
}
