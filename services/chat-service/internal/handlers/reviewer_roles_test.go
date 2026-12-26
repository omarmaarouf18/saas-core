package handlers

import (
	"encoding/json"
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
		role, permissions, _ := strings.Cut(role, "=")
		answer := map[string]any{"id": id, "name": "x", "role": role, "permissions": strings.Split(permissions, ",")}
		_ = json.NewEncoder(w).Encode(answer)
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

	// A custom role gives just what is in it.
	const viewOnly, replies = "custom=tickets.view:nour", "custom=tickets.view,tickets.reply,jobs.view:nour" // two dots would look like a JWT
	tk, err := db.CreateTicketAndAssign(t.Context(), "cust-roles", "")
	if err != nil {
		t.Fatal(err)
	}
	accept := `{"ticket_id":"` + tk.ID + `"}`
	if rec := call(c.AdminAcceptTicket, viewOnly, accept); !denied(rec) {
		t.Errorf("accepted a ticket with tickets.view only: %d %s", rec.Code, rec.Body)
	}
	if rec := call(c.AdminTransferTicket, replies, accept); !denied(rec) {
		t.Errorf("transferred a ticket without tickets.manage: %d %s", rec.Code, rec.Body)
	}
	if rec := call(c.AdminAcceptTicket, replies, accept); rec.Code != http.StatusOK {
		t.Errorf("accept with tickets.reply: %d %s", rec.Code, rec.Body)
	}
	if rec := resolve(replies, tk.ID); rec.Code != http.StatusOK {
		t.Errorf("resolve their own with tickets.reply: %d %s", rec.Code, rec.Body)
	}
	for token, want := range map[string]bool{viewOnly: false, replies: true, "custom=jobs.view:nour": false, "support:sara": true} {
		if _, err := c.verifyReviewerToken(t.Context(), token); (err == nil) != want {
			t.Errorf("%s joins the chat: %v, want %t", token, err, want)
		}
	}
	list := httptest.NewRequest(http.MethodGet, "/admin/tickets", nil)
	list.Header.Set("X-Internal-Token", "test-internal-token")
	list.Header.Set("X-Reviewer-Token", "custom=jobs.view:nour")
	rec := httptest.NewRecorder()
	if c.AdminListTickets(rec, list); !denied(rec) {
		t.Errorf("listed the tickets without tickets.view: %d %s", rec.Code, rec.Body)
	}
}
