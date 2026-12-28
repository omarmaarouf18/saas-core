package reviewerauth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRole_AtLeast(t *testing.T) {
	tests := []struct {
		role                    Role
		support, manager, admin bool
	}{
		{RoleSupport, true, false, false},
		{RoleManager, true, true, false},
		{RoleAdmin, true, true, true},
		{"", true, false, false},
		{"Admin", true, false, false},
		{"owner", true, false, false},
		{RoleCustom, false, false, false},
	}
	for _, tt := range tests {
		t.Run(string(tt.role), func(t *testing.T) {
			if got := tt.role.AtLeast(RoleSupport); got != tt.support {
				t.Errorf("AtLeast(support) = %t", got)
			}
			if got := tt.role.AtLeast(RoleManager); got != tt.manager {
				t.Errorf("AtLeast(manager) = %t", got)
			}
			if got := tt.role.AtLeast(RoleAdmin); got != tt.admin {
				t.Errorf("AtLeast(admin) = %t", got)
			}
			if tt.role.AtLeast("typo") {
				t.Error("an unknown minimum must be refused")
			}
		})
	}
}

func TestParseRole(t *testing.T) {
	for _, ok := range []string{"support", "manager", "admin"} {
		if r, err := ParseRole(ok); err != nil || string(r) != ok {
			t.Errorf("ParseRole(%q) = %q, %v", ok, r, err)
		}
	}
	for _, bad := range []string{"", "Admin", "root", "custom"} {
		if _, err := ParseRole(bad); err == nil {
			t.Errorf("ParseRole(%q) accepted", bad)
		}
	}
}

func TestAllow(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/admin/things", nil)

	rec := httptest.NewRecorder()
	if !Allow(rec, r, "svc", Identity{ID: "m", Role: RoleManager}, DisputesDecide) || rec.Body.Len() != 0 {
		t.Errorf("a manager was refused a manager action: %d %s", rec.Code, rec.Body)
	}

	rec = httptest.NewRecorder()
	if Allow(rec, r, "svc", Identity{ID: "s"}, DisputesDecide) {
		t.Fatal("a reviewer without a level passed a manager action")
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusForbidden || body["code"] != ErrCodeInsufficientRole || body["required_role"] != "manager" || body["required_permission"] != "disputes.decide" {
		t.Errorf("got %d %v", rec.Code, body)
	}
}

func TestAuthenticate_Role(t *testing.T) {
	for body, want := range map[string]Role{
		`{"id":"r","role":"admin"}`:   RoleAdmin,
		`{"id":"r","role":"manager"}`: RoleManager,
		`{"id":"r","role":"support"}`: RoleSupport,
		`{"id":"r","role":"custom"}`:  RoleCustom,
		`{"id":"r"}`:                  RoleSupport,
		`{"id":"r","role":"root"}`:    RoleSupport,
	} {
		id, err := newFakeAuth(t, http.StatusOK, body).verifier().Authenticate(reviewerRequest())
		if err != nil || id.Role != want {
			t.Errorf("%s: identity = %+v, err = %v, want role %s", body, id, err, want)
		}
	}
}
