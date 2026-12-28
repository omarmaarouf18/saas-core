package handlers

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/store"
	"github.com/project/shared/infra/reviewerauth"
)

// TestAccountProfile: opening an account shows what was collected from it and
// the people it is linked to, less what the reviewer has no permission for.
func TestAccountProfile(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()
	call := teamCaller(a)
	addStaff(t, s, "mona", "mona-token", reviewerauth.RoleManager)
	addStaff(t, s, "sara", "sara-token", reviewerauth.RoleSupport)

	const phone = "+201011112222"
	for _, u := range []*models.User{
		{
			ID: "own-1", Email: "a@example.com", Username: "ahmed", Role: models.RoleOwner, Phone: phone, IsActive: true, Password: "pw-hash",
			FrequentAddresses: []string{"12 Nile St"}, IDFrontDoc: "docs/own-1/front.jpg", BusinessProofDoc: "docs/own-1/proof.pdf",
			ReviewerID: "mona", RejectionReason: "blurred",
			DeviceTokens: []models.DeviceToken{{Token: "push-secret", Platform: "android", Locale: "ar"}},
		},
		{ID: "emp-1", Email: "m@example.com", Username: "mohamed", Role: models.RoleEmployee, OwnerID: "own-1", TenantID: "own-1", IsActive: true},
		{ID: "cust-1", Email: "c@example.com", Username: "customer", Role: models.RoleUser, IsActive: true},
	} {
		if err := s.CreateUser(t.Context(), u); err != nil {
			t.Fatal(err)
		}
	}

	st, owner := call("mona-token", "GET", "/auth/accounts/own-1", "")
	if st != 200 || owner["phone"] != phone || len(owner["frequent_addresses"].([]any)) != 1 || len(owner["hidden"].([]any)) != 0 {
		t.Fatalf("a manager opens the owner: %d %v", st, owner)
	}
	if !slices.Equal(owner["documents"].([]any), []any{"id_front", "business_proof"}) || text(owner, "review", "rejection_reason") != "blurred" {
		t.Errorf("documents and review: %v %v", owner["documents"], owner["review"])
	}
	people, _ := owner["people"].([]any)
	if len(people) != 1 || text(people[0].(map[string]any), "id") != "emp-1" || text(people[0].(map[string]any), "role") != "employee" {
		t.Errorf("the owner's people: %v", people)
	}
	raw, _ := json.Marshal(owner)
	for _, secret := range []string{"push-secret", "pw-hash", "docs/own-1"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("the profile has %s", secret)
		}
	}
	if _, employee := call("mona-token", "GET", "/auth/accounts/emp-1", ""); text(employee, "company", "id") != "own-1" || employee["people"] != nil {
		t.Errorf("the employee's company: %v", employee)
	}
	if _, customer := call("mona-token", "GET", "/auth/accounts/cust-1", ""); customer["company"] != nil || customer["people"] != nil {
		t.Errorf("a customer has no company: %v", customer)
	}

	st, masked := call("sara-token", "GET", "/auth/accounts/own-1", "")
	if st != 200 || masked["phone"] == phone || masked["phone"] == "" || masked["frequent_addresses"] != nil ||
		!slices.Equal(masked["hidden"].([]any), []any{"contact.view", "documents.view"}) {
		t.Errorf("support opens the owner: %d %v", st, masked)
	}
	if st, _ := call("sara-token", "POST", "/auth/reviewer/user-documents", `{"user_id":"own-1","reason":"r"}`); st != 403 {
		t.Errorf("support opens the documents: %d", st)
	}
	if st, _ := call("sara-token", "GET", "/auth/accounts/nobody", ""); st != 404 {
		t.Errorf("a missing account: %d", st)
	}
	if st, _ := call("sara-token", "POST", "/auth/accounts/own-1", `{}`); st != 405 {
		t.Errorf("POST: %d", st)
	}

	recs, _, err := s.ListAdminAudit(t.Context(), store.AdminAuditFilter{ActorIDs: []string{"sara"}, TargetID: "own-1"}, 10)
	if err != nil || len(recs) != 1 || recs[0].Action != auditAccountView || recs[0].Details != "masked contact details" {
		t.Errorf("audit: %+v %v", recs, err)
	}

	st, named := call("sara-token", "GET", "/auth/accounts?ids=emp-1,%20own-1,emp-1,nobody", "")
	accounts, _ := named["accounts"].([]any)
	if st != 200 || len(accounts) != 2 {
		t.Errorf("look up by id: %d %v", st, named)
	}
}

func TestSplitIDs(t *testing.T) {
	if got := splitIDs(" a, b,,a,c "); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("got %v", got)
	}
	long := strings.Repeat("x,", 3)
	for i := range maxAccountIDs + 20 {
		long += "id" + strings.Repeat("y", i) + ","
	}
	if got := splitIDs(long); len(got) != maxAccountIDs {
		t.Errorf("%d ids looked up", len(got))
	}
}
