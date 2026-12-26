package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/project/chat-service/internal/store"
	"github.com/project/shared/infra/reviewerauth"
)

// TestAdminTransferTicket: a manager gives a ticket to an active colleague,
// who can then resolve it while the previous assignee cannot (ADR-0033).
func TestAdminTransferTicket(t *testing.T) {
	c, db, _, _ := setupAdminTicketsTestEnvironment(t)
	staffDown := false
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role, id, _ := strings.Cut(r.Header.Get("X-Reviewer-Token"), ":")
		switch {
		case r.URL.Path == "/auth/reviewer/verify":
			_, _ = w.Write([]byte(`{"id":"` + id + `","name":"x","role":"` + role + `"}`))
		case r.URL.Path == "/admin/staff" && role == "manager" && !staffDown:
			_, _ = w.Write([]byte(`{"staff":[{"id":"sara","name":"Sara","role":"support"},{"id":"ali","name":"Ali","role":"support"}]}`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer auth.Close()
	c.authServiceURL = auth.URL

	mux := http.NewServeMux()
	c.RegisterRoutes(mux)
	call := func(token, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/admin/tickets/"+path, strings.NewReader(body))
		req.Header.Set("X-Internal-Token", "test-internal-token")
		req.Header.Set("X-Reviewer-Token", token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	tk, err := db.CreateTicketAndAssign(t.Context(), "cust-transfer", "")
	if err != nil {
		t.Fatal(err)
	}
	transfer := func(token, ticketID, to, reason string) *httptest.ResponseRecorder {
		return call(token, "transfer", `{"ticket_id":"`+ticketID+`","assignee_id":"`+to+`","reason":"`+reason+`"}`)
	}
	expect := func(what string, rec *httptest.ResponseRecorder, status int, contains string) {
		t.Helper()
		if rec.Code != status || !strings.Contains(rec.Body.String(), contains) {
			t.Fatalf("%s: got %d %s, want %d %s", what, rec.Code, rec.Body, status, contains)
		}
	}

	expect("support", transfer("support:sara", tk.ID, "sara", "r"), 403, reviewerauth.ErrCodeInsufficientRole)
	expect("no reason", transfer("manager:mona", tk.ID, "sara", " "), 400, "invalid_reason")
	expect("no ticket id", transfer("manager:mona", "", "sara", "r"), 400, "invalid_ticket")
	expect("unknown colleague", transfer("manager:mona", tk.ID, "left", "r"), 400, "invalid_assignee")
	expect("no colleague", transfer("manager:mona", tk.ID, "", "r"), 400, "invalid_assignee")
	expect("missing ticket", transfer("manager:mona", "missing", "sara", "r"), 404, "not_found")

	expect("a waiting ticket", transfer("manager:mona", tk.ID, "sara", "knows the client"), 200, `"assigned_reviewer":"sara"`)
	expect("the same colleague", transfer("manager:mona", tk.ID, "sara", "again"), 409, "same_assignee")
	expect("a taken ticket", transfer("manager:mona", tk.ID, "ali", "sara is off"), 200, `"name":"Ali"`)

	for user, want := range map[string]bool{"ali": true, "sara": false, "cust-transfer": true} {
		if got, err := c.canAccessChannel(user, "ticket:"+tk.ID); err != nil || got != want {
			t.Errorf("%s reads the chat: %t %v, want %t", user, got, err, want)
		}
	}
	note := `{"ticket_id":"` + tk.ID + `","resolution_note":"done"}`
	expect("the previous assignee resolves", call("support:sara", "resolve", note), 403, reviewerauth.ErrCodeInsufficientRole)
	expect("the new assignee resolves", call("support:ali", "resolve", note), 200, "resolved")
	expect("a resolved ticket", transfer("manager:mona", tk.ID, "sara", "r"), 409, "already_resolved")

	staffDown = true
	expect("auth-service down", transfer("manager:mona", tk.ID, "sara", "r"), 503, "")

	recs, _, err := db.ListAdminAudit(t.Context(), store.AdminAuditFilter{Action: auditTicketTransfer}, 10)
	if err != nil || len(recs) != 2 {
		t.Fatalf("audit: %d records, %v", len(recs), err)
	}
	last := recs[0]
	if last.ActorID != "mona" || last.TargetID != tk.ID || last.Reason != "sara is off" || !strings.Contains(last.Details, "to=ali from=sara") {
		t.Errorf("audit record: %+v", last)
	}
}
