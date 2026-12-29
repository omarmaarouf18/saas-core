package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/project/shared/infra/jwtutil"
	"github.com/project/user-service/internal/models"
)

// TestCompleteJob_CODCashGuard (COD-CASH-GUARD): a courier's cash report is
// bounded, and one that is not the order's price is flagged for the owner.
func TestCompleteJob_CODCashGuard(t *testing.T) {
	h, s, ctx := setupCODFeeHarness(t)
	const owner, courier = "owner-cash-guard", "courier-cash-guard"
	// The service costs 100 now; an order may have been booked at another price.
	mustCreateService(t, s, ctx, &models.Service{
		ID: "svc-cash-guard", TenantID: owner, Name: "Cash Guard", Category: "cleaning",
		TenantBasePrice: 100, Latitude: 30.0444, Longitude: 31.2357,
	})
	courierToken, _ := jwtutil.GenerateToken(courier, "employee", owner, "c@guard.test")
	ownerToken, _ := jwtutil.GenerateToken(owner, "owner", owner, "o@guard.test")
	agreed := 90.0

	cases := []struct {
		name         string
		trip         float64
		agreed       *float64
		cash         any // nil: not sent
		wantCode     int
		wantRecorded float64
		wantExpected float64 // 0: no flag
	}{
		{"negative refused", 100, nil, -50, http.StatusBadRequest, 0, 0},
		{"over the limit refused", 100, nil, models.MaxCashAmount + 1, http.StatusBadRequest, 0, 0},
		{"float overflow refused", 100, nil, 1.7e308, http.StatusBadRequest, 0, 0},
		{"exact price", 100, nil, 100, http.StatusOK, 100, 0},
		{"not sent", 100, nil, nil, http.StatusOK, 100, 0},
		{"less than the price", 100, nil, 1, http.StatusOK, 1, 100},
		{"more than the price", 100, nil, 120.5, http.StatusOK, 120.5, 100},
		{"booked price, service repriced since", 80, nil, 80, http.StatusOK, 80, 0},
		{"agreed price wins", 100, &agreed, 90, http.StatusOK, 90, 0},
		{"no stored price", 0, nil, 60, http.StatusOK, 60, 100},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			jobID := "job-cash-guard-" + string(rune('a'+i))
			if err := s.CreateJob(ctx, &models.Job{
				ID: jobID, OwnerID: owner, EmployeeID: courier, UserID: "cust", ServiceID: "svc-cash-guard",
				Status: models.JobStatusActive, PaymentMethod: "cod", TripPrice: tc.trip, AgreedPrice: tc.agreed,
				Location:  models.Location{Latitude: 30.0444, Longitude: 31.2357},
				CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
			}); err != nil {
				t.Fatalf("create job: %v", err)
			}
			body := map[string]any{"job_id": jobID, "cash_collected": true, "requester_token": courierToken}
			if tc.cash != nil {
				body["actual_cash_amount"] = tc.cash
			}
			w, _ := completeViaHTTP(t, h, body)
			if w.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d: %s", w.Code, tc.wantCode, w.Body.String())
			}
			job := s.GetJob(ctx, jobID)
			if tc.wantCode != http.StatusOK {
				if job.Status != models.JobStatusActive || job.ActualCashAmount != nil {
					t.Fatalf("refused report changed the job: status=%s cash=%v", job.Status, job.ActualCashAmount)
				}
				return
			}
			if job.Status != models.JobStatusCompleted || job.ActualCashAmount == nil || *job.ActualCashAmount != tc.wantRecorded {
				t.Fatalf("status=%s cash=%v, want completed with %.2f", job.Status, job.ActualCashAmount, tc.wantRecorded)
			}
			if tc.wantExpected == 0 {
				if job.CashReview != nil {
					t.Fatalf("unexpected cash review: %+v", job.CashReview)
				}
				return
			}
			if job.CashReview == nil || job.CashReview.ExpectedAmount != tc.wantExpected || job.CashReview.RecordedAmount != tc.wantRecorded {
				t.Fatalf("cash review = %+v, want expected %.2f recorded %.2f", job.CashReview, tc.wantExpected, tc.wantRecorded)
			}
		})
	}

	// The owner's list still encodes and carries the flag.
	r := httptest.NewRequest(http.MethodGet, "/users/jobs/owner", nil)
	r.Header.Set("Authorization", "Bearer "+ownerToken)
	rec := httptest.NewRecorder()
	h.GetOwnerJobs(rec, r)
	var list []models.OwnerJobResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("owner list (%d): %v", rec.Code, err)
	}
	flagged := 0
	for _, j := range list {
		if j.CashReview != nil {
			flagged++
		}
	}
	if len(list) != len(cases) || flagged != 3 {
		t.Errorf("owner list has %d jobs, %d flagged; want %d and 3", len(list), flagged, len(cases))
	}
}

// TestJobDTO_CashReviewOwnerOnly: the courier and the customer never get it.
func TestJobDTO_CashReviewOwnerOnly(t *testing.T) {
	job := &models.Job{ID: "j", EmployeeID: "e", CashReview: &models.CashReview{ExpectedAmount: 100, RecordedAmount: 1}}
	has := func(v any) bool {
		raw, _ := json.Marshal(v)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		_, ok := m["cash_review"]
		return ok
	}
	if !has(models.NewOwnerJobResponse(job)) {
		t.Error("the owner's job lacks cash_review")
	}
	if has(models.NewCustomerJobResponse(job)) || has(models.NewEmployeeJobResponse(job, "e")) {
		t.Error("cash_review reached the customer or the courier")
	}
}
