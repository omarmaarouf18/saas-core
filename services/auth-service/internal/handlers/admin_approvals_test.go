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
	addStaff(t, s, "boss", "cs_boss", reviewerauth.RoleAdmin)
	addStaff(t, s, "mona", "cs_mona", reviewerauth.RoleManager)
	addStaff(t, s, "sara", "cs_sara", reviewerauth.RoleSupport)
	addStaff(t, s, "omnia", "cs_omnia", reviewerauth.RoleSupport)
	ask := func(token, target string) (int, map[string]any) {
		return call(token, "POST", "/admin/approvals", `{"action":"account.suspend","target_id":"`+target+`","params":{"b":1, "a":"x"},"reason":"fraud"}`)
	}
	idOf := func(body map[string]any) string { return body["approval"].(map[string]any)["id"].(string) }

	st, first := ask("cs_sara", "u1")
	if st != 201 {
		t.Fatalf("ask: %d %v", st, first)
	}
	id := idOf(first)
	if st, body := ask("cs_sara", "u1"); st != 409 || body["code"] != "already_requested" {
		t.Errorf("same request again: %d %v", st, body)
	}
	for _, tc := range []struct {
		token, path, body string
		status            int
		code              string
	}{
		{"cs_mona", "", `{"action":"account.suspend","target_id":"u","reason":"r"}`, 409, "not_needed"},
		{"cs_sara", "", `{"action":"payout.reject","target_id":"u","reason":"r"}`, 400, "invalid_action"},
		{"cs_sara", "", `{"action":"job.cancel","target_id":" ","reason":"r"}`, 400, "invalid_target"},
		{"cs_sara", "", `{"action":"job.cancel","target_id":"j","reason":" "}`, 400, "invalid_reason"},
		{"cs_sara", "", `{"action":"job.cancel","target_id":"j","reason":"r","params":[1]}`, 400, "invalid_params"},
		{"cs_sara", "", `{"action":"job.cancel","target_id":"j","reason":"r","params":{"x":"` + strings.Repeat("x", maxApprovalParams) + `"}}`, 400, "invalid_params"},
		{"cs_sara", "/" + id + "/approve", `{}`, 403, reviewerauth.ErrCodeInsufficientRole},
		{"cs_omnia", "/" + id + "/cancel", `{}`, 404, "not_found"},
		{"cs_mona", "/" + id + "/reject", `{}`, 400, "invalid_reason"},
		{"cs_mona", "/nothing/approve", `{}`, 404, "not_found"},
		{"cs_mona", "/guard", `{"action":"x","params":{}}`, 403, reviewerauth.ErrCodeInsufficientRole},
	} {
		if st, body := call(tc.token, "POST", "/admin/approvals"+tc.path, tc.body); st != tc.status || body["code"] != tc.code {
			t.Errorf("%s %s %.80s: %d %v, want %d %s", tc.token, tc.path, tc.body, st, body, tc.status, tc.code)
		}
	}

	if st, body := call("cs_mona", "POST", "/admin/approvals/"+id+"/approve", `{}`); st != 200 {
		t.Fatalf("approve: %d %v", st, body)
	}
	if st, body := call("cs_mona", "POST", "/admin/approvals/"+id+"/reject", `{"note":"n"}`); st != 409 || body["code"] != "not_pending" {
		t.Errorf("decided twice: %d %v", st, body)
	}
	_, second := ask("cs_sara", "u2")
	if st, body := call("cs_sara", "POST", "/admin/approvals/"+idOf(second)+"/cancel", `{}`); st != 200 {
		t.Errorf("cancel: %d %v", st, body)
	}
	_, third := ask("cs_omnia", "u3")
	if st, body := call("cs_mona", "POST", "/admin/approvals/"+idOf(third)+"/reject", `{"note":"not enough"}`); st != 200 {
		t.Errorf("reject: %d %v", st, body)
	}

	for token, want := range map[string]float64{"cs_sara": 2, "cs_omnia": 1, "cs_mona": 3, "cs_boss": 3} {
		if _, list := call(token, "GET", "/admin/approvals", ""); list["total"] != want {
			t.Errorf("%s sees %v requests, want %v", token, list["total"], want)
		}
	}
	_, list := call("cs_mona", "GET", "/admin/approvals?status=approved", "")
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
	addStaff(t, s, "mona", "cs_mona", reviewerauth.RoleManager)
	addStaff(t, s, "sara", "cs_sara", reviewerauth.RoleSupport)
	old := &store.ApprovalRequest{ID: "apr-old", Action: "job.cancel", TargetType: "job", TargetID: "j1", Params: "{}", Reason: "r",
		Level: reviewerauth.RoleManager, RequesterID: "sara", Status: store.ApprovalPending, CreatedAt: time.Now().UTC().Add(-store.ApprovalLifetime - time.Minute)}
	if _, _, err := s.AddApproval(t.Context(), old); err != nil {
		t.Fatal(err)
	}
	if st, body := call("cs_mona", "POST", "/admin/approvals/apr-old/approve", `{}`); st != 409 || body["code"] != "not_pending" {
		t.Errorf("approve an expired request: %d %v", st, body)
	}
	_, list := call("cs_sara", "GET", "/admin/approvals?status=expired", "")
	if raw, _ := json.Marshal(list); !strings.Contains(string(raw), `"status":"expired"`) {
		t.Errorf("expired: %s", raw)
	}
	if _, list := call("cs_sara", "GET", "/admin/approvals?status=pending", ""); list["total"] != float64(0) {
		t.Errorf("an expired request is still pending: %v", list)
	}
	if st, body := call("cs_sara", "POST", "/admin/approvals", `{"action":"job.cancel","target_id":"j1","reason":"again"}`); st != 201 {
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
	addStaff(t, s, "a1", "cs_a1", reviewerauth.RoleAdmin)
	guard := func(token, requestID, params string) map[string]any {
		t.Helper()
		st, body := call(token, "POST", "/admin/approvals/guard",
			`{"action":"version.update","target_type":"version_policy","target_id":"global","reason":"r","request_id":"`+requestID+`","params":`+params+`}`)
		if st != 200 {
			t.Fatalf("guard: %d %v", st, body)
		}
		return body
	}
	if v := guard("cs_a1", "", `{"v":1}`); v["allowed"] != true {
		t.Fatalf("the only admin: %v", v)
	}

	addStaff(t, s, "a2", "cs_a2", reviewerauth.RoleAdmin)
	first := guard("cs_a1", "", `{"v":1,"w":2}`)
	id, _ := first["waiting_id"].(string)
	if first["allowed"] != false || id == "" {
		t.Fatalf("one of two admins: %v", first)
	}
	if v := guard("cs_a1", "", `{"w":2,"v":1}`); v["waiting_id"] != id {
		t.Errorf("asking again: %v, want %s", v, id)
	}
	if v := guard("cs_a1", id, `{"v":1,"w":2}`); v["allowed"] != false {
		t.Errorf("approved their own request: %v", v)
	}
	if v := guard("cs_a2", id, `{"v":1,"w":3}`); v["allowed"] != false {
		t.Errorf("approved other values: %v", v)
	}
	if st, body := call("cs_a2", "POST", "/admin/approvals/"+id+"/approve", `{}`); st != 409 || body["code"] != "needs_execution" {
		t.Errorf("approved without the action: %d %v", st, body)
	}

	var wg sync.WaitGroup
	allowed := make(chan bool, 8)
	for range cap(allowed) {
		wg.Go(func() {
			_, v := call("cs_a2", "POST", "/admin/approvals/guard",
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
