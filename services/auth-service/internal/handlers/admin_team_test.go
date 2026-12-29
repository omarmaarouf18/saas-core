package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/store"
	"github.com/project/shared/infra/reviewerauth"
)

// teamCaller serves the auth routes and calls them with a reviewer token.
func teamCaller(a *Auth) func(token, method, path, body string) (int, map[string]any) {
	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	return func(token, method, path, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-Internal-Token", "mock-internal-token")
		req.Header.Set("X-Reviewer-Token", token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
}

func addStaff(t *testing.T, s *store.MongoDB, id, token string, role reviewerauth.Role) {
	t.Helper()
	if err := s.AddReviewer(t.Context(), &models.Reviewer{ID: id, Name: id, Token: token, Role: role}); err != nil {
		t.Fatal(err)
	}
}

func TestTeam_Lifecycle(t *testing.T) {
	b := newLoginBench(t)
	s, call := b.s, b.call
	addStaff(t, s, "boss", "boss-token", reviewerauth.RoleAdmin)
	verify := func(token string) (int, map[string]any) { return call(token, "GET", "/auth/reviewer/verify", "") }

	st, added := call("boss-token", "POST", "/admin/team", `{"id":"sara","name":"سارة","role":"support","reason":"new hire"}`)
	first, _ := added["token"].(string)
	if st != 201 || len(first) != 64 {
		t.Fatalf("add: %d %v", st, added)
	}
	session := b.enrolAndSignIn("boss-token", "sara", added)
	if st, who := verify(session); st != 200 || who["role"] != "support" || who["token_expires_at"] == nil {
		t.Fatalf("the new member signs in: %d %v", st, who)
	}
	if st, body := call("boss-token", "POST", "/admin/team", `{"id":"sara","name":"x","role":"support","reason":"r"}`); st != 409 || body["code"] != "id_taken" {
		t.Fatalf("duplicate id: %d %v", st, body)
	}

	if st, body := call("boss-token", "POST", "/admin/team/sara/role", `{"role":"manager","reason":"promoted"}`); st != 200 {
		t.Fatalf("role: %d %v", st, body)
	}
	if _, who := verify(session); who["role"] != "manager" {
		t.Fatalf("the level applies to the session she has: %v", who)
	}

	st, renewed := call("boss-token", "POST", "/admin/team/sara/token", `{"reason":"lost laptop"}`)
	second, _ := renewed["token"].(string)
	if st != 200 || second == first {
		t.Fatalf("renew: %d %v", st, renewed)
	}
	if st, body := verify(first); st != 401 || body["code"] == "code_required" {
		t.Fatalf("the old token is still known: %d %v", st, body)
	}
	session = b.enrolAndSignIn("boss-token", "sara", renewed)
	if st, _ := verify(session); st != 200 {
		t.Fatalf("the renewed token: %d", st)
	}

	if st, body := call("boss-token", "POST", "/admin/team/sara/stop", `{"reason":"left"}`); st != 200 {
		t.Fatalf("stop: %d %v", st, body)
	}
	if st, body := verify(session); st != 401 || body["code"] != "reviewer_stopped" {
		t.Fatalf("stopped member: %d %v", st, body)
	}
	if st, body := call("boss-token", "POST", "/admin/team/sara/stop", `{"reason":"left"}`); st != 409 {
		t.Fatalf("second stop: %d %v", st, body)
	}
	_, back := call("boss-token", "POST", "/admin/team/sara/token", `{"reason":"came back"}`)
	if st, _ := verify(b.enrolAndSignIn("boss-token", "sara", back)); st != 200 {
		t.Fatalf("a renewed token ends the stop: %d", st)
	}
	if st, _ := verify(session); st != 401 {
		t.Fatalf("the session from before the stop works again: %d", st)
	}

	_, list := call("boss-token", "GET", "/admin/team", "")
	raw, _ := json.Marshal(list)
	if list["total"] != float64(2) || strings.Contains(string(raw), `"token"`) {
		t.Fatalf("list: %s", raw)
	}

	recs, _, err := s.ListAdminAudit(t.Context(), store.AdminAuditFilter{ActorIDs: []string{"boss"}, TargetID: "sara"}, 100)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, rec := range recs {
		got[rec.Action]++
		if (rec.Reason == "" && rec.Action != auditTeamRegister) || strings.Contains(rec.Details, second) {
			t.Errorf("audit record: %+v", rec)
		}
	}
	if got[auditTeamAdd] != 1 || got[auditTeamRole] != 1 || got[auditTeamStop] != 1 || got[auditTeamToken] != 2 || got[auditTeamRegister] != 3 {
		t.Errorf("audited actions: %v", got)
	}
}

// TestListStaff: managers see who can sign in now, and nothing more.
func TestListStaff(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	call := teamCaller(a)
	addStaff(t, s, "boss", "boss-token", reviewerauth.RoleAdmin)
	addStaff(t, s, "mona", "mona-token", reviewerauth.RoleManager)
	addStaff(t, s, "old", "old-token", "")
	addStaff(t, s, "sara", "sara-token", reviewerauth.RoleSupport)
	if st, body := call("boss-token", "POST", "/admin/team/sara/stop", `{"reason":"left"}`); st != 200 {
		t.Fatalf("stop: %d %v", st, body)
	}

	if st, body := call("old-token", "GET", "/admin/staff", ""); st != 403 || body["required_role"] != "manager" {
		t.Errorf("support: %d %v", st, body)
	}
	st, body := call("mona-token", "GET", "/admin/staff", "")
	raw, _ := json.Marshal(body)
	want := `{"staff":[{"id":"boss","name":"boss","role":"admin"},{"id":"mona","name":"mona","role":"manager"},{"id":"old","name":"old","role":"support"}]}`
	if st != 200 || string(raw) != want {
		t.Errorf("manager: %d %s", st, raw)
	}
}

func TestTeam_Refusals(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	call := teamCaller(a)
	addStaff(t, s, "boss", "boss-token", reviewerauth.RoleAdmin)
	addStaff(t, s, "mona", "mona-token", reviewerauth.RoleManager)
	addStaff(t, s, "sara", "sara-token", reviewerauth.RoleSupport)

	for _, token := range []string{"mona-token", "sara-token"} {
		for _, rt := range [][2]string{{"GET", "/admin/team"}, {"POST", "/admin/team"}, {"POST", "/admin/team/sara/role"}, {"POST", "/admin/team/sara/stop"}, {"POST", "/admin/team/sara/token"}} {
			if st, body := call(token, rt[0], rt[1], `{"reason":"r"}`); st != 403 || body["code"] != reviewerauth.ErrCodeInsufficientRole {
				t.Errorf("%s %s with %s: %d %v", rt[0], rt[1], token, st, body)
			}
		}
	}

	for _, tc := range []struct {
		path, body string
		status     int
		code       string
	}{
		{"/admin/team", `{"id":"new-one","name":"N","role":"support"}`, 400, "invalid_reason"},
		{"/admin/team", `{"id":"New One","name":"N","role":"support","reason":"r"}`, 400, "invalid_id"},
		{"/admin/team", `{"id":"new-one","name":" ","role":"support","reason":"r"}`, 400, "invalid_name"},
		{"/admin/team", `{"id":"new-one","name":"N","role":"owner","reason":"r"}`, 400, "invalid_role"},
		{"/admin/team/sara/role", `{"role":"support","reason":"r"}`, 409, "same_level"},
		{"/admin/team/nobody/role", `{"role":"support","reason":"r"}`, 404, "not_found"},
		{"/admin/team/nobody/stop", `{"reason":"r"}`, 404, "not_found"},
		{"/admin/team/nobody/token", `{"reason":"r"}`, 404, "not_found"},
		{"/admin/team/boss/role", `{"role":"support","reason":"r"}`, 409, "own_account"},
		{"/admin/team/boss/stop", `{"reason":"r"}`, 409, "own_account"},
	} {
		if st, body := call("boss-token", "POST", tc.path, tc.body); st != tc.status || body["code"] != tc.code {
			t.Errorf("%s %s: %d %v, want %d %s", tc.path, tc.body, st, body, tc.status, tc.code)
		}
	}
}

// No endpoint gives admin access, whether the caller is the only admin or
// another one approves.
func TestTeam_AdminIsServerOnly(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	call := teamCaller(a)
	addStaff(t, s, "a1", "a1-token", reviewerauth.RoleAdmin)
	addStaff(t, s, "sara", "sara-token", reviewerauth.RoleSupport)

	refused := func(when string) {
		t.Helper()
		for path, body := range map[string]string{
			"/admin/team":            `{"id":"new-admin","name":"N","role":"admin","confirm_id":"new-admin","reason":"r"`,
			"/admin/team/sara/role":  `{"role":"admin","confirm_id":"sara","reason":"r"`,
			"/admin/team/a2/token":   `{"confirm_id":"a2","reason":"r"`,
			"/admin/team/gone/token": `{"confirm_id":"gone","reason":"r"`,
		} {
			for _, approval := range []string{"", `,"approval_id":"` + strings.Repeat("a", 24) + `"`} {
				if st, got := call("a1-token", "POST", path, body+approval+"}"); st != 403 || got["code"] != "admin_server_only" || got["token"] != nil {
					t.Errorf("%s: %s %s: %d %v", when, path, approval, st, got)
				}
			}
		}
	}
	addStaff(t, s, "a2", "a2-token", reviewerauth.RoleAdmin)
	addStaff(t, s, "gone", "gone-token", reviewerauth.RoleAdmin)
	if st, body := call("a1-token", "POST", "/admin/team/gone/stop", `{"reason":"r"}`); st != 200 {
		t.Fatalf("stop an admin: %d %v", st, body)
	}
	refused("two admins")
	if st, body := call("a1-token", "POST", "/admin/team/a2/stop", `{"reason":"r"}`); st != 200 {
		t.Fatalf("stop an admin: %d %v", st, body)
	}
	refused("one admin")

	// A request that asks for it, from before this rule or made by hand,
	// changes nothing.
	addStaff(t, s, "a3", "a3-token", reviewerauth.RoleAdmin)
	_, waiting := call("a3-token", "POST", "/admin/approvals/guard",
		`{"action":"team.role_change","target_type":"reviewer","target_id":"sara","reason":"r","params":{"role":"admin"}}`)
	id, _ := waiting["waiting_id"].(string)
	if id == "" {
		t.Fatalf("no request was made: %v", waiting)
	}
	if st, got := call("a1-token", "POST", "/admin/team/sara/role", `{"role":"admin","confirm_id":"sara","reason":"r","approval_id":"`+id+`"}`); st != 403 {
		t.Errorf("with an approval: %d %v", st, got)
	}

	admins := 0
	reviewers, err := s.ListReviewers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, rev := range reviewers {
		if rev.Role == reviewerauth.RoleAdmin {
			admins++
		}
	}
	if admins != 4 || len(reviewers) != 5 {
		t.Errorf("%d admins of %d staff after the refusals", admins, len(reviewers))
	}
	if st, body := call("a1-token", "POST", "/admin/team/a1/token", `{"reason":"mine"}`); st != 403 || body["token"] != nil {
		t.Errorf("an admin renews their own token: %d %v", st, body)
	}
}

// Two admins who remove each other at the same moment must not leave the
// console without one: the change that finds no admin left is undone.
func TestTeam_LastAdminIsKept(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	addStaff(t, s, "a1", "a1-token", reviewerauth.RoleAdmin)
	addStaff(t, s, "a2", "a2-token", reviewerauth.RoleAdmin)
	now := time.Now().UTC()
	for _, id := range []string{"a1", "a2"} {
		if _, err := s.StopReviewer(t.Context(), id, "other", now); err != nil {
			t.Fatal(err)
		}
	}
	rec := httptest.NewRecorder()
	if a.adminRemains(rec, httptest.NewRequest("POST", "/", nil), func() error { return s.UndoStopReviewer(t.Context(), "a2") }) {
		t.Fatal("a console without an admin was accepted")
	}
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "last_admin") {
		t.Fatalf("answer: %d %s", rec.Code, rec.Body)
	}
	if st, _ := teamCaller(a)("a2-token", "GET", "/admin/team", ""); st != 200 {
		t.Fatalf("the change was not undone: %d", st)
	}
}

func TestReviewerToken_Expires(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	call := teamCaller(a)

	// A token from before tokens expired starts its 90 days at its first use.
	addStaff(t, s, "old", "old-token", reviewerauth.RoleAdmin)
	if st, _ := call("old-token", "GET", "/auth/reviewer/verify", ""); st != 200 {
		t.Fatalf("a token without a date: %d", st)
	}
	rev, err := s.GetReviewerByID(t.Context(), "old")
	if err != nil || rev.TokenIssuedAt == nil || time.Since(*rev.TokenIssuedAt) > time.Minute {
		t.Fatalf("the clock did not start: %+v %v", rev, err)
	}

	past := time.Now().UTC().Add(-models.ReviewerTokenTTL - time.Minute)
	if err := s.AddReviewer(t.Context(), &models.Reviewer{ID: "late", Name: "late", Token: "late-token", Role: reviewerauth.RoleSupport, TokenIssuedAt: &past}); err != nil {
		t.Fatal(err)
	}
	// Retrying it must not lock out the reviewers behind the same address.
	for range 30 {
		if st, body := call("late-token", "GET", "/auth/reviewer/verify", ""); st != 401 || body["code"] != "reviewer_token_expired" {
			t.Fatalf("expired token: %d %v", st, body)
		}
	}
	if st, _ := call("old-token", "GET", "/auth/reviewer/verify", ""); st != 200 {
		t.Fatalf("another reviewer was locked out: %d", st)
	}
}
