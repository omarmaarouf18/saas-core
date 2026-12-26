package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/project/shared/infra/reviewerauth"
)

// TestReviewerRoles_ResolveTicket: support resolves only a ticket assigned
// to them, a manager any ticket (ADR-0033).
func TestReviewerRoles_ResolveTicket(t *testing.T) {
	c, db, _, _ := setupAdminTicketsTestEnvironment(t)
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role, id, _ := strings.Cut(r.Header.Get("X-Reviewer-Token"), ":")
		_, _ = w.Write([]byte(`{"id":"` + id + `","name":"x","role":"` + role + `"}`))
	}))
	defer auth.Close()
	c.authServiceURL = auth.URL

	call := func(handler http.HandlerFunc, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/admin/tickets", strings.NewReader(body))
		req.Header.Set("X-Internal-Token", "test-internal-token")
		req.Header.Set("X-Reviewer-Token", token)
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec
	}
	denied := func(rec *httptest.ResponseRecorder) bool {
		return rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), reviewerauth.ErrCodeInsufficientRole)
	}

	var ids []string
	for range 2 {
		tk, err := db.CreateTicketAndAssign(t.Context(), "cust-roles", "")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, tk.ID)
	}
	resolve := func(token, id string) *httptest.ResponseRecorder {
		return call(c.AdminResolveTicket, token, `{"ticket_id":"`+id+`","resolution_note":"done"}`)
	}

	if rec := resolve("support:sara", ids[0]); !denied(rec) {
		t.Errorf("support resolved an unaccepted ticket: %d %s", rec.Code, rec.Body)
	}
	if rec := call(c.AdminAcceptTicket, "support:sara", `{"ticket_id":"`+ids[0]+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("support accept: %d %s", rec.Code, rec.Body)
	}
	if rec := resolve("support:ali", ids[0]); !denied(rec) {
		t.Errorf("support resolved a colleague's ticket: %d %s", rec.Code, rec.Body)
	}
	if rec := resolve("support:sara", ids[0]); rec.Code != http.StatusOK {
		t.Errorf("support could not resolve their own ticket: %d %s", rec.Code, rec.Body)
	}
	if rec := resolve("support:ali", ids[0]); rec.Code != http.StatusConflict {
		t.Errorf("resolving a resolved ticket: %d %s", rec.Code, rec.Body)
	}
	if rec := resolve("support:ali", "missing"); rec.Code != http.StatusNotFound {
		t.Errorf("resolving a missing ticket: %d %s", rec.Code, rec.Body)
	}
	if rec := resolve("manager:mona", ids[1]); rec.Code != http.StatusOK {
		t.Errorf("a manager could not resolve any ticket: %d %s", rec.Code, rec.Body)
	}
}
