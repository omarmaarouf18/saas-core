package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/project/user-service/internal/models"
)

func TestAdminTrends(t *testing.T) {
	svc, db, call := setupRolesTestEnv(t)
	if svc == nil {
		return
	}
	now := time.Now().UTC()
	price, cash := 80.0, 95.0
	job := func(id, owner, customer string, daysAgo int, status models.JobStatus, change func(*models.Job)) {
		t.Helper()
		j := &models.Job{ID: id, OwnerID: owner, UserID: customer, Status: status, PaymentMethod: "cod", AgreedPrice: &price, CreatedAt: now.AddDate(0, 0, -daysAgo).Add(-time.Hour)}
		if change != nil {
			change(j)
		}
		if err := db.CreateJob(t.Context(), j); err != nil {
			t.Fatal(err)
		}
	}
	job("w1", "own-a", "c1", 1, models.JobStatusCompleted, func(j *models.Job) {
		j.ActualCashAmount = &cash
		j.StatusHistory = []models.JobStatusHistoryEntry{{Status: models.JobStatusPending, At: j.CreatedAt}, {Status: models.JobStatusCompleted, At: j.CreatedAt.Add(30 * time.Minute)}}
	})
	job("w2", "own-a", "c1", 1, models.JobStatusCompleted, func(j *models.Job) { j.PaymentMethod = "escrow" }) // no history
	job("w3", "own-b", "c2", 2, models.JobStatusCompleted, nil)
	job("w4", "own-b", "c3", 2, models.JobStatusCancelled, nil)
	job("b1", "own-a", "c1", 9, models.JobStatusActive, nil)
	job("old", "own-a", "c1", 20, models.JobStatusCompleted, nil)

	var got AdminTrendsResponse
	rec := call("manager", "GET", "/admin/overview/trends", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	w := got.Jobs.Week
	if w.Total != 4 || w.Delivered != 3 || w.Cancelled != 1 || w.Cash != 3 || w.Customers != 3 || w.Owners != 2 {
		t.Errorf("the week: %+v", w)
	}
	if w.DeliveryMinutes == nil || *w.DeliveryMinutes != 30 {
		t.Errorf("delivery minutes: %v", w.DeliveryMinutes)
	}
	if b := got.Jobs.Before; b.Total != 1 || b.Delivered != 0 || b.DeliveryMinutes != nil {
		t.Errorf("the week before: %+v", b)
	}
	if v := got.DeliveredValue; v == nil || v.Week != cash+2*price || v.Before != 0 {
		t.Errorf("delivered value: %+v", v)
	}
	if o := got.TopOwners; len(o) != 2 || o[0].OwnerID != "own-a" || o[0].Delivered != 2 {
		t.Errorf("top owners: %+v", o)
	}
	var days int64
	for _, d := range got.Jobs.Daily {
		days += d.Total
	}
	if days != 5 {
		t.Errorf("jobs per day: %+v", got.Jobs.Daily)
	}
	if got.Accounts != "unavailable" || got.Tickets != "unavailable" {
		t.Errorf("services that do not answer: %v %v", got.Accounts, got.Tickets)
	}

	// The answer holds only what the reviewer may see.
	if body := call("support", "GET", "/admin/overview/trends", "").Body.String(); strings.Contains(body, "delivered_value") {
		t.Errorf("support sees money: %s", body)
	}
	only := decodeBody(t, call("custom:jobs.view", "GET", "/admin/overview/trends", ""))
	if _, ok := only["jobs"]; !ok || len(only) != 1 {
		t.Errorf("with jobs.view only: %v", only)
	}
	if rec := call("custom:", "GET", "/admin/overview/trends", ""); strings.TrimSpace(rec.Body.String()) != "{}" {
		t.Errorf("without permissions: %s", rec.Body)
	}
}

// TestInternalStats_Trends: a service from before the trends counts as not
// answering, its other figures notwithstanding.
func TestInternalStats_Trends(t *testing.T) {
	answer := `{"open_tickets":3}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(answer)) }))
	defer srv.Close()
	ask := func() any {
		return trendFigures(internalStats(t.Context(), nil, srv.URL, "/stats", "token"), ticketTrendKeys)
	}
	if got := ask(); got != "unavailable" {
		t.Errorf("old service: %v", got)
	}
	answer = `{"open_tickets":3,"tickets_7d":4,"tickets_prev_7d":0}`
	if got, ok := ask().(map[string]int64); !ok || len(got) != 2 || got["tickets_7d"] != 4 {
		t.Errorf("new service: %v", got)
	}
}
