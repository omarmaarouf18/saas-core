package reviewerauth

import (
	"slices"
	"testing"
)

func TestRules(t *testing.T) {
	seen := map[Permission]bool{}
	for _, rule := range Rules() {
		if seen[rule.Permission] || !rule.Level.Valid() {
			t.Errorf("%s: repeated, or without a level", rule.Permission)
		}
		seen[rule.Permission] = true
		for _, need := range rule.Needs {
			if n, ok := ruleOf[need]; !ok || n.Critical {
				t.Errorf("%s needs %s, which no custom role can have", rule.Permission, need)
			}
		}
	}
}

func TestCan(t *testing.T) {
	for _, rule := range Rules() {
		for _, role := range []Role{"", RoleSupport, RoleManager, RoleAdmin} {
			// What the answer lists never adds to a level.
			id := Identity{Role: role, Permissions: []Permission{rule.Permission}}
			if got, want := id.Can(rule.Permission), role.AtLeast(rule.Level); got != want {
				t.Errorf("%q can %s: %t, want %t", role, rule.Permission, got, want)
			}
		}
		if (Identity{Role: RoleCustom}).Can(rule.Permission) {
			t.Errorf("an empty custom role can %s", rule.Permission)
		}
		stored := Identity{Role: RoleCustom, Permissions: []Permission{rule.Permission}}
		if got := stored.Can(rule.Permission); got == rule.Critical {
			t.Errorf("a custom role stored with %s: can = %t", rule.Permission, got)
		}
		if got := stored.Granted(); !rule.Critical && !slices.Equal(got, stored.Permissions) {
			t.Errorf("a role with only %s is granted %v", rule.Permission, got)
		}
	}
	for _, id := range []Identity{{Role: RoleManager}, {Role: RoleCustom, Permissions: []Permission{"not.listed"}}} {
		if id.Can("not.listed") {
			t.Errorf("%s can do something that is not listed", id.Role)
		}
	}
	if !(Identity{Role: RoleCustom}).Can(SignedIn) || !(Identity{Role: RoleAdmin}).Can("not.listed") {
		t.Error("everyone has SignedIn, and an admin has what is not listed")
	}
}

func TestHidden(t *testing.T) {
	got := Identity{Role: RoleSupport}.Hidden(JobsView, ContactView, MoneyView)
	if !slices.Equal(got, []Permission{ContactView, MoneyView}) {
		t.Errorf("hidden from support: %v", got)
	}
	if got := (Identity{Role: RoleManager}).Hidden(ContactView); got == nil || len(got) != 0 {
		t.Errorf("hidden from a manager: %#v", got)
	}
}

func TestCheckCustomRole(t *testing.T) {
	for _, ok := range [][]Permission{{JobsView}, {JobsView, JobsCancel}, {JobsCancel, JobsView}} {
		if err := CheckCustomRole(ok); err != nil {
			t.Errorf("%v: %v", ok, err)
		}
	}
	bad := [][]Permission{nil, {JobsCancel}, {JobsView, JobsView}, {"root"}, {SignedIn}}
	for _, rule := range Rules() {
		if rule.Critical {
			bad = append(bad, []Permission{rule.Permission})
		}
	}
	for _, ps := range bad {
		if CheckCustomRole(ps) == nil {
			t.Errorf("%v was accepted", ps)
		}
	}
}
