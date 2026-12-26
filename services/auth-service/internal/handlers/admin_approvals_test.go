package handlers

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/project/auth-service/internal/store"
	"github.com/project/shared/infra/reviewerauth"
)

func TestApprovals_SupportAsksManagement(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	call := teamCaller(a)
	addStaff(t, s, "boss", "boss-token", reviewerauth.RoleAdmin)
	addStaff(t, s, "mona", "mona-token", reviewerauth.RoleManager)
	addStaff(t, s, "sara", "sara-token", reviewerauth.RoleSupport)
	addStaff(t, s, "omnia", "omnia-token", reviewerauth.RoleSupport)
	ask := func(token, target string) (int, map[string]any) {
		return call(token, "POST", "/admin/approvals", `{"action":"account.suspend","target_id":"`+target+`","params":{"b":1, "a":"x"},"reason":"fraud"}`)
	}
	idOf := func(body map[string]any) string { return body["approval"].(map[string]any)["id"].(string) }

	st, first := ask("sara-token", "u1")
	if st != 201 {
		t.Fatalf("ask: %d %v", st, first)
	}
	id := idOf(first)
	if st, body := ask("sara-token", "u1"); st != 409 || body["code"] != "already_requested" {
		t.Errorf("same request again: %d %v", st, body)
	}
	for _, tc := range []struct {
		token, path, body string
		status            int
		code              string
	}{
		{"mona-token", "", `{"action":"account.suspend","target_id":"u","reason":"r"}`, 409, "not_needed"},
		{"sara-token", "", `{"action":"payout.reject","target_id":"u","reason":"r"}`, 400, "invalid_action"},
		{"sara-token", "", `{"action":"job.cancel","target_id":" ","reason":"r"}`, 400, "invalid_target"},
		{"sara-token", "", `{"action":"job.cancel","target_id":"j","reason":" "}`, 400, "invalid_reason"},
		{"sara-token", "", `{"action":"job.cancel","target_id":"j","reason":"r","params":[1]}`, 400, "invalid_params"},
		{"sara-token", "", `{"action":"job.cancel","target_id":"j","reason":"r","params":{"x":"` + strings.Repeat("x", maxApprovalParams) + `"}}`, 400, "invalid_params"},
		{"sara-token", "/" + id + "/approve", `{}`, 403, reviewerauth.ErrCodeInsufficientRole},
		{"omnia-token", "/" + id + "/cancel", `{}`, 404, "not_found"},
		{"mona-token", "/" + id + "/reject", `{}`, 400, "invalid_reason"},
		{"mona-token", "/nothing/approve", `{}`, 404, "not_found"},
		{"mona-token", "/guard", `{"action":"x","params":{}}`, 403, reviewerauth.ErrCodeInsufficientRole},
	} {
		if st, body := call(tc.token, "POST", "/admin/approvals"+tc.path, tc.body); st != tc.status || body["code"] != tc.code {
			t.Errorf("%s %s %.80s: %d %v, want %d %s", tc.token, tc.path, tc.body, st, body, tc.status, tc.code)
		}
	}

	if st, body := call("mona-token", "POST", "/admin/approvals/"+id+"/approve", `{}`); st != 200 {
		t.Fatalf("approve: %d %v", st, body)
	}
	if st, body := call("mona-token", "POST", "/admin/approvals/"+id+"/reject", `{"note":"n"}`); st != 409 || body["code"] != "not_pending" {
		t.Errorf("decided twice: %d %v", st, body)
	}
	_, second := ask("sara-token", "u2")
	if st, body := call("sara-token", "POST", "/admin/approvals/"+idOf(second)+"/cancel", `{}`); st != 200 {
		t.Errorf("cancel: %d %v", st, body)
	}
	_, third := ask("omnia-token", "u3")
	if st, body := call("mona-token", "POST", "/admin/approvals/"+idOf(third)+"/reject", `{"note":"not enough"}`); st != 200 {
		t.Errorf("reject: %d %v", st, body)
	}

	for token, want := range map[string]float64{"sara-token": 2, "omnia-token": 1, "mona-token": 3, "boss-token": 3} {
		if _, list := call(token, "GET", "/admin/approvals", ""); list["total"] != want {
			t.Errorf("%s sees %v requests, want %v", token, list["total"], want)
		}
	}
	_, list := call("mona-token", "GET", "/admin/approvals?status=approved", "")
	raw, _ := json.Marshal(list["approvals"])
	if list["total"] != float64(1) || !strings.Contains(string(raw), `"params":{"a":"x","b":1}`) || !strings.Contains(string(raw), `"decided_by":"mona"`) {
		t.Errorf("approved requests: %s", raw)
	}
}

func TestApprovals_Expire(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	call := teamCaller(a)
	addStaff(t, s, "mona", "mona-token", reviewerauth.RoleManager)
	addStaff(t, s, "sara", "sara-token", reviewerauth.RoleSupport)
	old := &store.ApprovalRequest{ID: "apr-old", Action: "job.cancel", TargetType: "job", TargetID: "j1", Params: "{}", Reason: "r",
		Level: reviewerauth.RoleManager, RequesterID: "sara", Status: store.ApprovalPending, CreatedAt: time.Now().UTC().Add(-store.ApprovalLifetime - time.Minute)}
	if _, _, err := s.AddApproval(t.Context(), old); err != nil {
		t.Fatal(err)
	}
	if st, body := call("mona-token", "POST", "/admin/approvals/apr-old/approve", `{}`); st != 409 || body["code"] != "not_pending" {
		t.Errorf("approve an expired request: %d %v", st, body)
	}
	_, list := call("sara-token", "GET", "/admin/approvals?status=expired", "")
	if raw, _ := json.Marshal(list); !strings.Contains(string(raw), `"status":"expired"`) {
		t.Errorf("expired: %s", raw)
	}
	if _, list := call("sara-token", "GET", "/admin/approvals?status=pending", ""); list["total"] != float64(0) {
		t.Errorf("an expired request is still pending: %v", list)
	}
	if st, body := call("sara-token", "POST", "/admin/approvals", `{"action":"job.cancel","target_id":"j1","reason":"again"}`); st != 201 {
		t.Errorf("ask again: %d %v", st, body)
	}
}

func TestApprovals_SecondAdmin(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	call := teamCaller(a)
	addStaff(t, s, "a1", "a1-token", reviewerauth.RoleAdmin)
	guard := func(token, requestID, params string) map[string]any {
		t.Helper()
		st, body := call(token, "POST", "/admin/approvals/guard",
			`{"action":"version.update","target_type":"version_policy","target_id":"global","reason":"r","request_id":"`+requestID+`","params":`+params+`}`)
		if st != 200 {
			t.Fatalf("guard: %d %v", st, body)
		}
		return body
	}
	if v := guard("a1-token", "", `{"v":1}`); v["allowed"] != true {
		t.Fatalf("the only admin: %v", v)
	}

	addStaff(t, s, "a2", "a2-token", reviewerauth.RoleAdmin)
	first := guard("a1-token", "", `{"v":1,"w":2}`)
	id, _ := first["waiting_id"].(string)
	if first["allowed"] != false || id == "" {
		t.Fatalf("one of two admins: %v", first)
	}
	if v := guard("a1-token", "", `{"w":2,"v":1}`); v["waiting_id"] != id {
		t.Errorf("asking again: %v, want %s", v, id)
	}
	if v := guard("a1-token", id, `{"v":1,"w":2}`); v["allowed"] != false {
		t.Errorf("approved their own request: %v", v)
	}
	if v := guard("a2-token", id, `{"v":1,"w":3}`); v["allowed"] != false {
		t.Errorf("approved other values: %v", v)
	}
	if st, body := call("a2-token", "POST", "/admin/approvals/"+id+"/approve", `{}`); st != 409 || body["code"] != "needs_execution" {
		t.Errorf("approved without the action: %d %v", st, body)
	}

	var wg sync.WaitGroup
	allowed := make(chan bool, 8)
	for range cap(allowed) {
		wg.Go(func() {
			_, v := call("a2-token", "POST", "/admin/approvals/guard",
				`{"action":"version.update","target_type":"version_policy","target_id":"global","reason":"r","request_id":"`+id+`","params":{"v":1,"w":2}}`)
			allowed <- v["allowed"] == true
		})
	}
	wg.Wait()
	close(allowed)
	uses := 0
	for ok := range allowed {
		if ok {
			uses++
		}
	}
	if uses != 1 {
		t.Errorf("the request was used %d times", uses)
	}
}

// Giving admin access takes two admins.
func TestApprovals_AdminAccess(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	call := teamCaller(a)
	addStaff(t, s, "a1", "a1-token", reviewerauth.RoleAdmin)
	addStaff(t, s, "a2", "a2-token", reviewerauth.RoleAdmin)
	addStaff(t, s, "sara", "sara-token", reviewerauth.RoleSupport)

	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/admin/team", `{"id":"new-admin","name":"N","role":"admin","confirm_id":"new-admin","reason":"r"`, 201},
		{"/admin/team/sara/role", `{"role":"admin","confirm_id":"sara","reason":"r"`, 200},
		{"/admin/team/a2/token", `{"reason":"r"`, 200},
	} {
		st, body := call("a1-token", "POST", tc.path, tc.body+"}")
		id, _ := body["request_id"].(string)
		if st != 409 || body["code"] != reviewerauth.ErrCodeApprovalRequired || id == "" || body["token"] != nil {
			t.Fatalf("%s alone: %d %v", tc.path, st, body)
		}
		if st, body := call("a1-token", "POST", tc.path, tc.body+`,"approval_id":"`+id+`"}`); st != 409 || body["code"] != reviewerauth.ErrCodeApprovalInvalid {
			t.Errorf("%s with their own approval: %d %v", tc.path, st, body)
		}
		if tc.path == "/admin/team/a2/token" {
			continue // a2 renews their own token without a request
		}
		if st, body := call("a2-token", "POST", tc.path, tc.body+`,"approval_id":"`+id+`"}`); st != tc.status {
			t.Errorf("%s approved: %d %v", tc.path, st, body)
		}
	}
	if st, body := call("a2-token", "POST", "/admin/team/a2/token", `{"reason":"mine"}`); st != 200 {
		t.Errorf("renew their own: %d %v", st, body)
	}
	if st, body := call("a1-token", "POST", "/admin/team/sara/stop", `{"reason":"r"}`); st != 200 {
		t.Errorf("stopping needs one admin: %d %v", st, body)
	}
}
