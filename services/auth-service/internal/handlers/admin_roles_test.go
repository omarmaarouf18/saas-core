package handlers

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/project/auth-service/internal/store"
	"github.com/project/shared/infra/reviewerauth"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func text(m map[string]any, keys ...string) string {
	for _, k := range keys[:len(keys)-1] {
		m, _ = m[k].(map[string]any)
	}
	s, _ := m[keys[len(keys)-1]].(string)
	return s
}

// TestCustomRoles: an admin brings someone in for one task, and they can do
// that and nothing else.
func TestCustomRoles(t *testing.T) {
	b := newLoginBench(t)
	s, call := b.s, b.call
	addStaff(t, s, "boss", "boss-token", reviewerauth.RoleAdmin)
	addStaff(t, s, "mona", "mona-token", reviewerauth.RoleManager)

	st, made := call("boss-token", "POST", "/admin/roles", `{"name":"مراجعة المستندات","permissions":["documents.view"],"reason":"one week"}`)
	id := text(made, "role", "id")
	if st != 201 || id == "" {
		t.Fatalf("make a role: %d %v", st, made)
	}
	if st, body := call("boss-token", "POST", "/admin/roles", `{"name":"مراجعة المستندات","permissions":["jobs.view"],"reason":"r"}`); st != 409 || body["code"] != "name_taken" {
		t.Errorf("the same name: %d %v", st, body)
	}
	st, added := call("boss-token", "POST", "/admin/team", `{"id":"temp","name":"Temp","role":"custom","custom_role_id":"`+id+`","reason":"r"}`)
	if st != 201 || text(added, "member", "role") != "custom" || text(added, "member", "role_name") != "مراجعة المستندات" {
		t.Fatalf("add with the role: %d %v", st, added)
	}
	token := b.enrolAndSignIn("boss-token", "temp", added)

	verify := func() []any {
		t.Helper()
		st, who := call(token, "GET", "/auth/reviewer/verify", "")
		if st != 200 || who["role"] != "custom" {
			t.Fatalf("verify: %d %v", st, who)
		}
		permissions, _ := who["permissions"].([]any)
		return permissions
	}
	if got := verify(); !slices.Equal(got, []any{"documents.view"}) {
		t.Errorf("permissions: %v", got)
	}
	reaches := func(want map[string]bool) {
		t.Helper()
		for route, allowed := range want {
			method, path, _ := strings.Cut(route, " ")
			st, body := call(token, method, path, `{"reason":"r"}`)
			if got := body["code"] != reviewerauth.ErrCodeInsufficientRole; got != allowed {
				t.Errorf("%s: %d %v, want allowed = %t", route, st, body, allowed)
			}
		}
	}
	reaches(map[string]bool{
		"GET /auth/kyb-kye/pending": true, "GET /admin/audit": true, "GET /admin/approvals": true,
		"GET /auth/accounts": false, "GET /auth/accounts/u1": false, "POST /auth/kyb-kye/review": false,
		"POST /auth/accounts/suspend": false, "POST /admin/approvals": false, "POST /admin/approvals/x/approve": false,
		"POST /admin/approvals/guard": false, "GET /admin/staff": false, "GET /admin/team": false, "POST /admin/team": false,
		"GET /admin/roles": false, "POST /admin/roles": false, "POST /admin/roles/" + id: false, "POST /admin/team/temp/role": false,
	})

	// A change applies to the token they have.
	if st, body := call("boss-token", "POST", "/admin/roles/"+id, `{"name":"Accounts","permissions":["accounts.view"],"reason":"r"}`); st != 200 {
		t.Fatalf("change the role: %d %v", st, body)
	}
	reaches(map[string]bool{"GET /auth/accounts": true, "GET /auth/kyb-kye/pending": false})

	// Whatever is stored, a critical permission gives nothing.
	if _, err := s.DatabaseForTesting().Collection("reviewer_roles").UpdateOne(t.Context(), bson.M{"_id": id}, bson.M{"$set": bson.M{
		"permissions": []string{"team.manage", "accounts.stop", "documents.decide", "accounts.view"},
	}}); err != nil {
		t.Fatal(err)
	}
	if got := verify(); !slices.Equal(got, []any{"accounts.view"}) {
		t.Errorf("a role stored with critical permissions has %v", got)
	}
	reaches(map[string]bool{"POST /admin/team": false, "POST /auth/accounts/suspend": false, "POST /auth/kyb-kye/review": false})

	// Managers see what they did.
	if st, body := call("mona-token", "GET", "/admin/audit?actor=temp", ""); st != 200 {
		t.Errorf("a manager reads their audit records: %d %v", st, body)
	}

	if st, body := call("boss-token", "POST", "/admin/roles/"+id+"/delete", `{"reason":"r"}`); st != 409 || body["code"] != "role_in_use" {
		t.Errorf("delete a role in use: %d %v", st, body)
	}
	_, list := call("boss-token", "GET", "/admin/roles", "")
	roles, _ := list["roles"].([]any)
	if len(roles) != 1 || roles[0].(map[string]any)["members"] != float64(1) || len(list["permissions"].([]any)) != len(reviewerauth.Rules()) {
		t.Errorf("list: %v", list)
	}
	if err := s.DeleteCustomRole(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if got := verify(); len(got) != 0 {
		t.Errorf("a role that is gone still gives %v", got)
	}
	if st, body := call("boss-token", "POST", "/admin/team/temp/role", `{"role":"support","reason":"r"}`); st != 200 || text(body, "member", "custom_role_id") != "" {
		t.Errorf("back to a level: %d %v", st, body)
	}

	recs, _, err := s.ListAdminAudit(t.Context(), store.AdminAuditFilter{ActorIDs: []string{"boss"}, TargetID: id}, 100)
	if err != nil || len(recs) != 2 {
		t.Errorf("audit records of the role: %+v %v", recs, err)
	}
}

func TestCustomRoles_Refusals(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	call := teamCaller(a)
	addStaff(t, s, "boss", "boss-token", reviewerauth.RoleAdmin)
	addStaff(t, s, "mona", "mona-token", reviewerauth.RoleManager)
	addStaff(t, s, "sara", "sara-token", reviewerauth.RoleSupport)

	if st, _ := call("mona-token", "GET", "/admin/roles", ""); st != 403 {
		t.Errorf("a manager lists the roles: %d", st)
	}
	if st, _ := call("mona-token", "POST", "/admin/roles", `{"name":"x","permissions":["jobs.view"],"reason":"r"}`); st != 403 {
		t.Errorf("a manager makes a role: %d", st)
	}
	_, made := call("boss-token", "POST", "/admin/roles", `{"name":"Jobs","permissions":["jobs.view"],"reason":"r"}`)
	id := text(made, "role", "id")

	for _, tc := range []struct {
		path, body string
		status     int
		code       string
	}{
		{"/admin/roles", `{"name":"x","permissions":["jobs.view"]}`, 400, "invalid_reason"},
		{"/admin/roles", `{"name":" ","permissions":["jobs.view"],"reason":"r"}`, 400, "invalid_name"},
		{"/admin/roles", `{"name":"x","permissions":[],"reason":"r"}`, 400, "invalid_permissions"},
		{"/admin/roles", `{"name":"x","permissions":["jobs.cancel"],"reason":"r"}`, 400, "invalid_permissions"},
		{"/admin/roles", `{"name":"x","permissions":["root"],"reason":"r"}`, 400, "invalid_permissions"},
		{"/admin/roles/none", `{"name":"x","permissions":["jobs.view"],"reason":"r"}`, 404, "role_not_found"},
		{"/admin/roles/none/delete", `{"reason":"r"}`, 404, "role_not_found"},
		{"/admin/team", `{"id":"new-one","name":"N","role":"custom","reason":"r"}`, 404, "role_not_found"},
		{"/admin/team/sara/role", `{"role":"custom","custom_role_id":"none","reason":"r"}`, 404, "role_not_found"},
	} {
		if st, body := call("boss-token", "POST", tc.path, tc.body); st != tc.status || body["code"] != tc.code {
			t.Errorf("%s %s: %d %v, want %d %s", tc.path, tc.body, st, body, tc.status, tc.code)
		}
	}
	for _, rule := range reviewerauth.Rules() {
		if !rule.Critical {
			continue
		}
		body := `{"name":"x","permissions":["jobs.view","` + string(rule.Permission) + `"],"reason":"r"}`
		for _, path := range []string{"/admin/roles", "/admin/roles/" + id} {
			if st, got := call("boss-token", "POST", path, body); st != 400 || got["code"] != "invalid_permissions" {
				t.Errorf("%s with %s: %d %v", path, rule.Permission, st, got)
			}
		}
	}
	if st, body := call("boss-token", "POST", "/admin/roles/"+id+"/delete", `{"reason":"r"}`); st != 200 {
		t.Errorf("delete an unused role: %d %v", st, body)
	}
}

// TestListStaff_CustomRoles: a ticket can only go to someone who answers
// tickets.
func TestListStaff_CustomRoles(t *testing.T) {
	b := newLoginBench(t)
	call := b.call
	addStaff(t, b.s, "boss", "boss-token", reviewerauth.RoleAdmin)
	for name, permissions := range map[string]string{"jobs": `"jobs.view"`, "tickets": `"tickets.view","tickets.reply"`} {
		_, made := call("boss-token", "POST", "/admin/roles", `{"name":"`+name+`","permissions":[`+permissions+`],"reason":"r"}`)
		st, added := call("boss-token", "POST", "/admin/team", `{"id":"for-`+name+`","name":"N","role":"custom","custom_role_id":"`+text(made, "role", "id")+`","reason":"r"}`)
		if st != 201 {
			t.Fatalf("add: %d %v", st, added)
		}
		if name == "tickets" {
			if _, body := call("boss-token", "GET", "/admin/staff", ""); strings.Contains(fmt.Sprint(body), "for-tickets") {
				t.Errorf("someone who cannot sign in yet is offered: %v", body)
			}
		}
		b.enrolAndSignIn("boss-token", "for-"+name, added)
	}
	_, body := call("boss-token", "GET", "/admin/staff", "")
	raw, _ := json.Marshal(body)
	if strings.Contains(string(raw), "for-jobs") || !strings.Contains(string(raw), "for-tickets") {
		t.Errorf("staff: %s", raw)
	}
}
