package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/social"
	"github.com/project/auth-service/internal/social/socialtest"
	"github.com/project/shared/infra/jwtutil"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type socialEnv struct {
	*restoreKeyEnv
	p *socialtest.Provider
	// app is sent as X-App-Client.
	app string
}

func (e *socialEnv) post(path, token string, body any) (int, map[string]any) {
	return e.call(http.MethodPost, path, token, body)
}

func setupSocial(t *testing.T) *socialEnv {
	e := setupRestoreKey(t)
	if e == nil {
		return nil
	}
	p := socialtest.New(t)
	e.a.social = p.Service()
	return &socialEnv{restoreKeyEnv: e, p: p}
}

func (e *socialEnv) signIn(provider, subject, email string, extra map[string]any) (int, map[string]any) {
	body := map[string]any{"provider": provider, "id_token": e.p.Token(provider, subject, email, extra)}
	if provider == social.Apple {
		e.p.CodeSubject = subject
		body["authorization_code"], body["name"] = "good-code", "Mona Ali"
	}
	return e.post("/auth/social/login", "", body)
}

func (e *socialEnv) complete(ticket any, fields map[string]any) (int, map[string]any) {
	fields["ticket"] = ticket
	return e.post("/auth/social/complete", "", fields)
}

// signUp makes a new account and returns its ID and session.
func (e *socialEnv) signUp(t *testing.T, provider, subject, email, username, phone string) (id, token string) {
	t.Helper()
	code, out := e.signIn(provider, subject, email, nil)
	if code != http.StatusOK || out["status"] != "signup_required" {
		t.Fatalf("sign in: %d %v", code, out)
	}
	code, out = e.complete(out["ticket"], map[string]any{"username": username, "phone": phone})
	if code != http.StatusOK || out["status"] != "success" {
		t.Fatalf("complete: %d %v", code, out)
	}
	return out["user_id"].(string), out["token"].(string)
}

func wantCode(t *testing.T, what string, code int, out map[string]any, status int, errCode string) {
	t.Helper()
	if code != status || (errCode != "" && out["code"] != errCode) || out["token"] != nil {
		t.Errorf("%s: got %d %v, want %d %s", what, code, out, status, errCode)
	}
}

func TestSocial_NewCustomer(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	code, out := e.signIn(social.Google, "g1", "mona@gmail.com", map[string]any{"name": "Mona Ali"})
	if code != http.StatusOK || out["status"] != "signup_required" || out["email"] != "mona@gmail.com" ||
		out["private_email"] != false || out["suggested_username"] != "Mona Ali" || out["token"] != nil {
		t.Fatalf("first sign-in: %d %v", code, out)
	}
	ticket := out["ticket"]
	if u, _ := e.s.FindByEmailFold(t.Context(), "mona@gmail.com"); u != nil {
		t.Fatal("the account exists before the phone number was given")
	}

	e.addUser(t, "other1", models.RoleUser, "")
	taken := e.s.GetByID(t.Context(), "other1").Phone
	for _, tc := range []struct {
		username, phone, errCode string
		status                   int
	}{
		{"Mo", "+201000000001", errCodeUsernameInvalid, 400},
		{"Mona<script>", "+201000000001", errCodeUsernameInvalid, 400},
		{"Mona Ali", "12", errCodePhoneInvalid, 400},
		{"OTHER1", "+201000000001", errCodeUsernameTaken, 409},
		{"Mona Ali", taken, errCodePhoneTaken, 409},
	} {
		code, out := e.complete(ticket, map[string]any{"username": tc.username, "phone": tc.phone})
		wantCode(t, tc.errCode, code, out, tc.status, tc.errCode)
	}

	code, out = e.complete(ticket, map[string]any{"username": " Mona Ali ", "phone": "+201000000001"})
	if code != http.StatusOK || out["status"] != "success" || out["role"] != "user" || out["username"] != "Mona Ali" || out["email"] != "mona@gmail.com" {
		t.Fatalf("complete: %d %v", code, out)
	}
	claims, err := jwtutil.ValidateToken(out["token"].(string))
	if err != nil || claims.UserID != out["user_id"] {
		t.Fatalf("the session is not valid: %v", err)
	}
	u := e.s.GetByID(t.Context(), claims.UserID)
	if u == nil || u.Role != models.RoleUser || u.Phone != "+201000000001" || u.Password != "" || u.SocialIdentity("google:g1") == nil {
		t.Fatalf("stored user: %+v", u)
	}

	code, out = e.complete(ticket, map[string]any{"username": "Second", "phone": "+201000000002"})
	wantCode(t, "a used ticket", code, out, 401, errCodeSocialTicketInvalid)

	// The next sign-in goes straight in, even after the address changed.
	code, out = e.signIn(social.Google, "g1", "renamed@gmail.com", nil)
	if code != http.StatusOK || out["user_id"] != claims.UserID || out["email"] != "mona@gmail.com" {
		t.Errorf("second sign-in: %d %v", code, out)
	}

	// No password: neither an empty nor any other one signs in.
	code, out = e.post("/auth/login", "", map[string]string{"email": "mona@gmail.com", "password": "right-password"})
	wantCode(t, "password sign-in", code, out, 401, "")
}

func TestSocial_HiddenAppleAddress(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	const relay = "x7k2@privaterelay.appleid.com"
	code, out := e.signIn(social.Apple, "a1", relay, map[string]any{"is_private_email": "true"})
	if code != http.StatusOK || out["private_email"] != true || out["suggested_username"] != "Mona Ali" {
		t.Fatalf("%d %v", code, out)
	}
	code, out = e.complete(out["ticket"], map[string]any{"username": "Mona Ali", "phone": "+201000000001"})
	if code != http.StatusOK {
		t.Fatalf("complete: %d %v", code, out)
	}
	u := e.s.GetByID(t.Context(), out["user_id"].(string))
	if u.Email != relay || strings.Contains(u.SocialIdentities[0].RefreshToken, "refresh-a1") {
		t.Errorf("stored user: %+v", u)
	}
	if got, err := e.s.Open(u.SocialIdentities[0].RefreshToken); err != nil || got != "refresh-a1" {
		t.Errorf("the Apple token: %q, %v", got, err)
	}
}

func TestSocial_SuggestedName(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	e.addUser(t, "taken1", models.RoleUser, "")
	for _, tc := range []struct{ subject, email, name, want string }{
		{"1", "a@gmail.com", "منى علي", "منى علي"},
		{"2", "a@gmail.com", "O'Brien, J.", "O Brien J"},
		{"3", "sara.m@gmail.com", "", "sara m"},
		{"4", "ab@gmail.com", "李", ""},
		{"5", "a@gmail.com", strings.Repeat("x", 60), strings.Repeat("x", 25)},
	} {
		if _, out := e.signIn(social.Google, tc.subject, tc.email, map[string]any{"name": tc.name}); out["suggested_username"] != tc.want {
			t.Errorf("%q, %s: suggested %v, want %q", tc.name, tc.email, out["suggested_username"], tc.want)
		}
	}
	_, out := e.signIn(social.Google, "6", "b@gmail.com", map[string]any{"name": "Taken1"})
	if s, _ := out["suggested_username"].(string); !strings.HasPrefix(s, "Taken1 ") || usernameProblem(s) != "" {
		t.Errorf("a taken name: %q", s)
	}
}

// The provider runs the mailbox: the existing account is linked at once.
func TestSocial_LinksOwnedAddress(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	id, _ := e.signUp(t, social.Google, "g1", "Mona@gmail.com", "Mona Ali", "+201000000001")
	code, out := e.signIn(social.Google, "g2", "mona@GMAIL.com", nil)
	if code != http.StatusOK || out["status"] != "success" || out["user_id"] != id {
		t.Fatalf("%d %v", code, out)
	}
	if n := len(e.s.GetByID(t.Context(), id).SocialIdentities); n != 2 {
		t.Errorf("%d identities, want 2", n)
	}
}

// Another company runs the mailbox: the first time takes a mailed code.
func TestSocial_LinkNeedsCode(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	e.addUser(t, "cust1", models.RoleUser, "")
	code, out := e.signIn(social.Google, "g1", "cust1@example.com", nil)
	if code != http.StatusOK || out["status"] != "code_required" || out["token"] != nil || out["email"] != "cust1@example.com" {
		t.Fatalf("%d %v", code, out)
	}
	ticket, otp := out["ticket"], out["dev_otp"].(string)

	code, out = e.complete(ticket, map[string]any{"username": "Evil", "phone": "+201000000009"})
	wantCode(t, "no code", code, out, 400, "")
	wrong := "000000"
	if otp == wrong {
		wrong = "111111"
	}
	code, out = e.complete(ticket, map[string]any{"otp": wrong})
	wantCode(t, "wrong code", code, out, 401, "")
	if len(e.s.GetByID(t.Context(), "cust1").SocialIdentities) != 0 {
		t.Fatal("linked without the code")
	}

	code, out = e.complete(ticket, map[string]any{"otp": otp})
	if code != http.StatusOK || out["user_id"] != "cust1" {
		t.Fatalf("right code: %d %v", code, out)
	}
	code, out = e.signIn(social.Google, "g1", "cust1@example.com", nil)
	if code != http.StatusOK || out["status"] != "success" || out["user_id"] != "cust1" {
		t.Errorf("second sign-in: %d %v", code, out)
	}
	if rec := e.login("cust1"); rec.Code != http.StatusOK {
		t.Errorf("the password stopped working: %d", rec.Code)
	}
}

func TestSocial_CodeGuessingLocks(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	e.addUser(t, "cust1", models.RoleUser, "")
	_, out := e.signIn(social.Google, "g1", "cust1@example.com", nil)
	ticket, otp := out["ticket"], out["dev_otp"]
	for range 6 {
		e.complete(ticket, map[string]any{"otp": "x"})
	}
	code, out := e.complete(ticket, map[string]any{"otp": otp})
	wantCode(t, "after six wrong codes", code, out, 429, "")
}

func TestSocial_TicketTries(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	_, out := e.signIn(social.Google, "g1", "a@gmail.com", nil)
	ticket := out["ticket"]
	for range maxSocialTicketTries {
		e.complete(ticket, map[string]any{"username": "x", "phone": "1"})
	}
	code, out := e.complete(ticket, map[string]any{"username": "Mona", "phone": "+201000000001"})
	wantCode(t, "one try too many", code, out, 401, errCodeSocialTicketInvalid)
	code, out = e.complete("made-up", map[string]any{"username": "Mona", "phone": "+201000000001"})
	wantCode(t, "made-up ticket", code, out, 401, errCodeSocialTicketInvalid)
}

func TestSocial_LoginRefusals(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	for name, extra := range map[string]map[string]any{
		"another app": {"aud": "other.apps.googleusercontent.com"},
		"old":         {"iat": time.Now().Add(-maxSocialTokenAge - time.Minute).Unix()},
	} {
		code, out := e.signIn(social.Google, "g1", "a@gmail.com", extra)
		wantCode(t, name, code, out, 401, errCodeSocialTokenInvalid)
	}
	for name, extra := range map[string]map[string]any{
		"unverified address": {"email_verified": false},
		"no address":         {"email": nil},
	} {
		code, out := e.signIn(social.Google, "g1", "a@gmail.com", extra)
		wantCode(t, name, code, out, 403, errCodeSocialEmailMissing)
	}

	raw := e.p.Token(social.Google, "g1", "a@gmail.com", nil)
	body := map[string]any{"provider": social.Google, "id_token": raw}
	if code, out := e.post("/auth/social/login", "", body); code != http.StatusOK {
		t.Fatalf("%d %v", code, out)
	}
	code, out := e.post("/auth/social/login", "", body)
	wantCode(t, "the same token again", code, out, 401, errCodeSocialTokenInvalid)

	code, out = e.post("/auth/social/login", "", map[string]any{"provider": social.Apple, "id_token": e.p.Token(social.Apple, "a1", "a@icloud.com", nil), "authorization_code": "bad"})
	wantCode(t, "a bad Apple code", code, out, 401, errCodeSocialTokenInvalid)
	code, out = e.post("/auth/social/login", "", map[string]any{"provider": "facebook", "id_token": raw})
	wantCode(t, "unknown provider", code, out, 503, errCodeSocialDisabled)

	e.a.social = nil
	code, out = e.signIn(social.Google, "g1", "a@gmail.com", nil)
	wantCode(t, "switched off", code, out, 503, errCodeSocialDisabled)

	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/social/login", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", rec.Code)
	}
}

func TestSocial_ProviderDown(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	e.p.SetStatus(http.StatusBadGateway)
	code, out := e.signIn(social.Google, "g1", "a@gmail.com", nil)
	wantCode(t, "provider down", code, out, 503, "")
}

// The app decides the role of a new account, once: in the first step.
func TestSocial_RoleFollowsApp(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	for i, tc := range []struct {
		app  string
		role models.Role
		kyc  models.KYCStatus
	}{
		{"", models.RoleUser, ""},
		{"customer", models.RoleUser, ""},
		{"console", models.RoleOwner, models.KYCPendingApproval},
	} {
		n := string(rune('1' + i))
		e.app = tc.app
		code, out := e.signIn(social.Google, "g"+n, "a"+n+"@gmail.com", nil)
		if code != http.StatusOK || out["status"] != "signup_required" {
			t.Fatalf("%q: %d %v", tc.app, code, out)
		}
		// Neither another app nor a field changes it afterwards.
		e.app = "console"
		code, out = e.complete(out["ticket"], map[string]any{"username": "Mona " + n, "phone": "+20100000000" + n, "role": "owner", "kyc_status": "approved"})
		if code != http.StatusOK || out["role"] != string(tc.role) {
			t.Fatalf("%q: %d %v", tc.app, code, out)
		}
		if kyc, _ := out["kyc_status"].(string); kyc != string(tc.kyc) {
			t.Errorf("%q: kyc_status %q", tc.app, kyc)
		}
		u := e.s.GetByID(t.Context(), out["user_id"].(string))
		tenant := ""
		if tc.role == models.RoleOwner {
			tenant = u.ID
		}
		claims, err := jwtutil.ValidateToken(out["token"].(string))
		if err != nil || u.Role != tc.role || u.KYCStatus != tc.kyc || u.TenantID != tenant || claims.Role != string(tc.role) || claims.TenantID != tenant {
			t.Errorf("%q: stored %+v, session %+v, %v", tc.app, u, claims, err)
		}
	}

	e.app = "employees"
	code, out := e.signIn(social.Google, "g8", "a8@gmail.com", nil)
	wantCode(t, "a stranger in the staff app", code, out, 403, errCodeSocialNoAccount)
	for _, app := range []string{"admin", "Console"} {
		e.app = app
		code, out = e.signIn(social.Google, "g9", "a9@gmail.com", nil)
		wantCode(t, app, code, out, 400, "")
	}
}

// An existing account keeps its role in every app.
func TestSocial_ExistingAccountKeepsRole(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	e.addUser(t, "cust1", models.RoleUser, "")
	e.addUser(t, "owner1", models.RoleOwner, "")
	e.addUser(t, "staff22", models.RoleEmployee, "owner1")
	for id, role := range map[string]string{"cust1": "user", "owner1": "owner", "staff22": "employee"} {
		e.app = "employees"
		code, out := e.signIn(social.Google, "g-"+id, id+"@example.com", nil)
		if code != http.StatusOK || out["status"] != "code_required" {
			t.Fatalf("%s: %d %v", id, code, out)
		}
		if code, out = e.complete(out["ticket"], map[string]any{"otp": out["dev_otp"]}); code != http.StatusOK || out["user_id"] != id || out["role"] != role {
			t.Fatalf("%s: %d %v", id, code, out)
		}
		for _, app := range []string{"customer", "console", "employees"} {
			e.app = app
			if code, out = e.signIn(social.Google, "g-"+id, id+"@example.com", nil); code != http.StatusOK || out["role"] != role {
				t.Errorf("%s in %s: %d %v", id, app, code, out)
			}
		}
	}

	if err := e.s.UpdateUser(t.Context(), "staff22", bson.M{"$set": bson.M{"is_active": false}}); err != nil {
		t.Fatal(err)
	}
	code, out := e.signIn(social.Google, "g-staff22", "staff22@example.com", nil)
	wantCode(t, "frozen by the owner", code, out, 403, "")
}

func TestSocial_OnlyActiveAccounts(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	id, _ := e.signUp(t, social.Google, "g1", "mona@gmail.com", "Mona Ali", "+201000000001")
	if _, err := e.s.SuspendUser(t.Context(), id, "test", "reviewer"); err != nil {
		t.Fatal(err)
	}
	code, out := e.signIn(social.Google, "g1", "mona@gmail.com", nil)
	wantCode(t, "suspended, linked", code, out, 403, "")
	code, out = e.signIn(social.Google, "g2", "mona@gmail.com", nil)
	wantCode(t, "suspended, not linked", code, out, 403, "")
	if len(e.s.GetByID(t.Context(), id).SocialIdentities) != 1 {
		t.Error("a suspended account was linked")
	}
}

// call sends a request as the app e.app.
func (e *socialEnv) call(method, path, token string, body any) (int, map[string]any) {
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, strings.NewReader(string(b)))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if e.app != "" {
		req.Header.Set("X-App-Client", e.app)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (e *socialEnv) proof(provider, subject string) map[string]any {
	return map[string]any{"provider": provider, "id_token": e.p.Token(provider, subject, "any@gmail.com", nil)}
}

// An account without a password confirms with a fresh sign-in.
func TestSocial_ConfirmsChanges(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	_, tok := e.signUp(t, social.Google, "g1", "mona@gmail.com", "Mona Ali", "+201000000001")

	send := func(method, path string, body map[string]any) (int, map[string]any) {
		return e.call(method, path, tok, body)
	}
	code, out := send(http.MethodGet, "/auth/user", nil)
	if m, _ := out["sign_in_methods"].([]any); code != http.StatusOK || !reflect.DeepEqual(m, []any{"google"}) {
		t.Errorf("sign_in_methods: %d %v", code, out)
	}

	change := map[string]any{"new_email": "new@example.com"}
	code, out = send(http.MethodPost, "/auth/email-change/request", change)
	wantCode(t, "email change, no proof", code, out, 400, "")
	change["social"] = e.proof(social.Google, "someone-else")
	code, out = send(http.MethodPost, "/auth/email-change/request", change)
	wantCode(t, "email change, another account", code, out, 401, errCodeSocialNotLinked)
	change["social"] = e.proof(social.Google, "g1")
	if code, out = send(http.MethodPost, "/auth/email-change/request", change); code != http.StatusOK {
		t.Errorf("email change: %d %v", code, out)
	}
	code, out = send(http.MethodPost, "/auth/email-change/request", change)
	wantCode(t, "the same proof again", code, out, 401, errCodeSocialTokenInvalid)

	code, out = send(http.MethodDelete, "/auth/user", map[string]any{})
	wantCode(t, "deletion, no proof", code, out, 400, "")
	code, out = send(http.MethodDelete, "/auth/user", map[string]any{"social": e.proof(social.Apple, "g1")})
	wantCode(t, "deletion, another provider", code, out, 401, errCodeSocialNotLinked)
	if code, out = send(http.MethodDelete, "/auth/user", map[string]any{"social": e.proof(social.Google, "g1")}); code != http.StatusOK || out["status"] != "scheduled" {
		t.Fatalf("deletion: %d %v", code, out)
	}
	if _, err := jwtutil.ValidateToken(tok); err == nil {
		t.Error("the session survived the deletion")
	}

	// Signing in brings the account back.
	code, out = e.signIn(social.Google, "g1", "mona@gmail.com", nil)
	if code != http.StatusOK || out["account_restored"] != true {
		t.Errorf("sign-in after the deletion: %d %v", code, out)
	}
}

func TestSocial_ConfirmsTwoFactorOff(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	id, tok := e.signUp(t, social.Google, "g1", "mona@gmail.com", "Mona Ali", "+201000000001")
	if err := e.s.UpdateUser(t.Context(), id, bson.M{"$set": bson.M{"two_factor_enabled": true}}); err != nil {
		t.Fatal(err)
	}
	off := func(body map[string]any) (int, map[string]any) {
		body["two_factor_enabled"] = false
		return e.call(http.MethodPatch, "/auth/user", tok, body)
	}
	for name, body := range map[string]map[string]any{
		"no proof":        {},
		"a password":      {"password": "x"},
		"another account": {"social": e.proof(social.Google, "g2")},
		"not an object":   {"social": "x"},
	} {
		if code, out := off(body); code != http.StatusBadRequest && code != http.StatusUnauthorized {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	if !e.s.GetByID(t.Context(), id).Is2FAEnabled() {
		t.Fatal("two-factor sign-in was switched off without proof")
	}
	if code, out := off(map[string]any{"social": e.proof(social.Google, "g1")}); code != http.StatusOK {
		t.Errorf("with proof: %d %v", code, out)
	}
	if e.s.GetByID(t.Context(), id).Is2FAEnabled() {
		t.Error("two-factor sign-in is still on")
	}
}

func TestSocial_EraseRevokesApple(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	ctx := context.Background()
	id, tok := e.signUp(t, social.Apple, "a1", "mona@icloud.com", "Mona Ali", "+201000000001")
	if code, out := e.call(http.MethodDelete, "/auth/user", tok, map[string]any{"social": e.proof(social.Apple, "a1")}); code != http.StatusOK {
		t.Fatalf("deletion: %d %v", code, out)
	}
	if len(e.p.Revoked) != 0 {
		t.Error("revoked while the account can still come back")
	}
	e.p.SetStatus(http.StatusBadGateway)
	e.a.purgeDueAccounts(ctx, afterDelay())
	if e.s.GetByID(ctx, id) == nil {
		t.Fatal("erased although Apple was down")
	}
	e.p.SetStatus(0)
	e.a.purgeDueAccounts(ctx, afterDelay())
	if e.s.GetByID(ctx, id) != nil || !slices.Equal(e.p.Revoked, []string{"refresh-a1"}) {
		t.Errorf("after the erase: revoked %v", e.p.Revoked)
	}
}

func TestRevokeApple_GivesUp(t *testing.T) {
	e := setupSocial(t)
	if e == nil {
		return
	}
	sealed, err := e.s.Seal("refresh-a1")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	acc := func(due time.Time, token string) []*models.User {
		return []*models.User{{ID: "u", DeleteAfter: &due, SocialIdentities: []models.SocialIdentity{{Provider: social.Google}, {Provider: social.Apple, RefreshToken: token}}}}
	}
	if err := e.a.revokeApple(t.Context(), acc(now, "not sealed"), now); err != nil {
		t.Errorf("an unreadable token holds up the erase: %v", err)
	}
	e.p.SetStatus(http.StatusBadRequest)
	if err := e.a.revokeApple(t.Context(), acc(now, sealed), now); err != nil {
		t.Errorf("a refusal holds up the erase: %v", err)
	}
	e.p.SetStatus(http.StatusBadGateway)
	if err := e.a.revokeApple(t.Context(), acc(now.Add(-time.Hour), sealed), now); err == nil {
		t.Error("Apple being down was ignored too early")
	}
	if err := e.a.revokeApple(t.Context(), acc(now.Add(-appleRevokeGrace-time.Hour), sealed), now); err != nil {
		t.Errorf("after the grace: %v", err)
	}
}
