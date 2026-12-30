package handlers

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/project/auth-service/internal/enroll"
	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/store"
	"github.com/project/auth-service/internal/totp"
	"github.com/project/shared/infra/reviewerauth"
)

// loginBench signs people in the way the console does.
type loginBench struct {
	t *testing.T
	s *store.MongoDB
	h http.Handler
	// ip and device are the browser's.
	ip, device string
}

func newLoginBench(t *testing.T) *loginBench {
	a, s, cleanup := setupTestAuth(t)
	t.Cleanup(cleanup)
	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	return &loginBench{t: t, s: s, h: mux, ip: "198.51.100.1"}
}

func (b *loginBench) call(token, method, path, body string) (int, map[string]any) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-Internal-Token", "mock-internal-token")
	req.Header.Set("X-Reviewer-Token", token)
	req.Header.Set(ConsoleClientIPHeader, b.ip)
	if b.device != "" {
		req.Header.Set(consoleDeviceHeader, b.device)
	}
	rec := httptest.NewRecorder()
	b.h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// add stores a member whose app is registered.
func (b *loginBench) add(id string, role reviewerauth.Role) enroll.Credentials {
	b.t.Helper()
	creds, err := enroll.New(id)
	if err != nil {
		b.t.Fatal(err)
	}
	now := time.Now().UTC()
	rev := &models.Reviewer{ID: id, Name: id, Role: role, Token: creds.Token, AppSecret: creds.Secret, TokenIssuedAt: &now}
	if err := b.s.AddReviewer(b.t.Context(), rev); err != nil {
		b.t.Fatal(err)
	}
	if ok, err := b.s.RegisterApp(b.t.Context(), rev, 1, now); err != nil || !ok {
		b.t.Fatalf("register: %v %v", ok, err)
	}
	return creds
}

// appCode is what the app shows, shift periods from now.
func (b *loginBench) appCode(secret string, shift int64) string {
	b.t.Helper()
	code, err := totp.Code(secret, totp.Step(time.Now())+shift)
	if err != nil {
		b.t.Fatal(err)
	}
	return code
}

func (b *loginBench) enterCode(code string) (int, map[string]any) {
	return b.call("", "POST", "/admin/login/code", fmt.Sprintf(`{"code":%q}`, code))
}

func (b *loginBench) enterToken(ticket, token string) (int, map[string]any) {
	return b.call(token, "POST", "/admin/login/token", fmt.Sprintf(`{"ticket":%q}`, ticket))
}

// ticket enters a code that must be right.
func (b *loginBench) ticket(code string) string {
	b.t.Helper()
	st, body := b.enterCode(code)
	if st != 200 || body["expires_in"] != float64(300) {
		b.t.Fatalf("code: %d %v", st, body)
	}
	return body["ticket"].(string)
}

func (b *loginBench) signIn(creds enroll.Credentials) string {
	b.t.Helper()
	st, body := b.enterToken(b.ticket(b.appCode(creds.Secret, 0)), creds.Token)
	if st != 200 {
		b.t.Fatalf("token: %d %v", st, body)
	}
	return body["token"].(string)
}

// enrolAndSignIn registers the app that came with a new token and signs in.
func (b *loginBench) enrolAndSignIn(admin, id string, made map[string]any) string {
	b.t.Helper()
	key, _ := made["app_key"].(string)
	token, _ := made["token"].(string)
	if st, body := b.call(admin, "POST", "/admin/team/"+id+"/register", fmt.Sprintf(`{"code":%q}`, b.appCode(key, -1))); st != 200 {
		b.t.Fatalf("register: %d %v", st, body)
	}
	return b.signIn(enroll.Credentials{Token: token, Secret: key})
}

func (b *loginBench) want(what string, wantStatus int, wantCode string, st int, body map[string]any) {
	b.t.Helper()
	if code, _ := body["code"].(string); st != wantStatus || code != wantCode {
		b.t.Errorf("%s: %d %v, want %d %q", what, st, body, wantStatus, wantCode)
	}
}

func TestConsoleLogin_BothLayers(t *testing.T) {
	b := newLoginBench(t)
	sara := b.add("sara", reviewerauth.RoleSupport)
	mona := b.add("mona", reviewerauth.RoleManager)

	// The token alone opens nothing, on any route.
	st, body := b.call(sara.Token, "GET", "/auth/reviewer/verify", "")
	b.want("the token alone", 401, "code_required", st, body)
	st, body = b.enterToken("", sara.Token)
	b.want("the token step without a code", 401, "code_required", st, body)

	code := b.appCode(sara.Secret, 0)
	ticket := b.ticket(code)
	st, body = b.enterCode(code)
	b.want("the same code again", 401, "wrong_code", st, body)
	st, body = b.call(ticket, "GET", "/auth/reviewer/verify", "")
	b.want("a ticket is no session", 401, "", st, body)

	// Someone else's working token gets the same answer as a made-up one.
	st, body = b.enterToken(ticket, mona.Token)
	b.want("another person's token", 401, "wrong_token", st, body)
	if body["attempts_left"] != float64(4) {
		t.Errorf("tries left: %v", body)
	}
	st, body = b.enterToken(ticket, "made-up")
	b.want("a made-up token", 401, "wrong_token", st, body)

	st, body = b.enterToken(ticket, sara.Token)
	session, _ := body["token"].(string)
	if st != 200 || !strings.HasPrefix(session, consoleSessionPrefix) {
		t.Fatalf("both layers: %d %v", st, body)
	}
	if st, who := b.call(session, "GET", "/auth/reviewer/verify", ""); st != 200 || who["id"] != "sara" || who["role"] != "support" {
		t.Errorf("the session: %d %v", st, who)
	}
	st, body = b.enterToken(ticket, sara.Token)
	b.want("the ticket again", 401, "code_expired", st, body)

	if st, body := b.call(session, "POST", "/admin/logout", ""); st != 200 {
		t.Errorf("sign out: %d %v", st, body)
	}
	st, body = b.call(session, "GET", "/auth/reviewer/verify", "")
	b.want("after signing out", 401, "session_ended", st, body)
}

func TestConsoleLogin_NeedsTheConsole(t *testing.T) {
	b := newLoginBench(t)
	for _, rt := range [][2]string{{"POST", "/admin/login/code"}, {"POST", "/admin/login/token"}, {"POST", "/admin/logout"}} {
		rec := httptest.NewRecorder()
		b.h.ServeHTTP(rec, httptest.NewRequest(rt[0], rt[1], strings.NewReader("{}")))
		if rec.Code != 401 {
			t.Errorf("%s %s without the internal token: %d", rt[0], rt[1], rec.Code)
		}
	}
}

func TestConsoleLogin_TicketRunsOut(t *testing.T) {
	b := newLoginBench(t)
	sara := b.add("sara", reviewerauth.RoleSupport)

	ticket := b.ticket(b.appCode(sara.Secret, 0))
	for range loginTicketTries - 1 {
		st, body := b.enterToken(ticket, "guess")
		b.want("a guess", 401, "wrong_token", st, body)
	}
	st, body := b.enterToken(ticket, "guess")
	b.want("the last guess", 401, "code_used_up", st, body)
	st, body = b.enterToken(ticket, sara.Token)
	b.want("the right token too late", 401, "code_expired", st, body)

	if err := b.s.AddLoginTicket(t.Context(), "old", []string{"sara"}, time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	st, body = b.enterToken("old", sara.Token)
	b.want("after five minutes", 401, "code_expired", st, body)
}

func TestConsoleLogin_Limits(t *testing.T) {
	b := newLoginBench(t)
	sara := b.add("sara", reviewerauth.RoleSupport)
	codes, err := enroll.NewBackupCodes(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.s.SetBackupCodes(t.Context(), "sara", codes); err != nil {
		t.Fatal(err)
	}

	// Sent at the same moment, still no more than five are checked.
	var wg sync.WaitGroup
	results := make(chan string, 30)
	for range 30 {
		wg.Go(func() {
			_, body := b.enterCode("000000x") // never right
			results <- body["code"].(string)
		})
	}
	wg.Wait()
	close(results)
	got := map[string]int{}
	for code := range results {
		got[code]++
	}
	if got["wrong_code"] != 5 || got["locked"] != 25 {
		t.Errorf("30 tries at once: %v", got)
	}
	st, body := b.enterCode(b.appCode(sara.Secret, 0))
	b.want("the right code from a locked address", 429, "locked", st, body)
	if wait, _ := body["retry_after"].(float64); wait < 800 || wait > 900 {
		t.Errorf("retry after: %v", body)
	}

	// Strangers at many addresses use up what they share.
	for i := range 15 {
		b.ip = fmt.Sprintf("203.0.113.%d", i)
		st, body := b.enterCode("000000x")
		b.want("a stranger", 401, "wrong_code", st, body)
	}
	b.ip = "203.0.113.200"
	st, body = b.enterCode("000000x")
	b.want("one more stranger", 429, "locked", st, body)

	// That locks out neither a browser that signed in before nor whoever has
	// a backup code.
	b.device = "saras-laptop"
	b.signIn(sara)
	b.device = ""
	b.ticket(strings.ToLower(enroll.ShowBackupCode(codes[0])))
	st, body = b.enterCode(codes[0])
	b.want("the backup code again", 401, "wrong_code", st, body)
}

// Right codes give no new tries for wrong ones.
func TestConsoleLogin_OwnCodeDoesNotClearTheLimit(t *testing.T) {
	b := newLoginBench(t)
	sara := b.add("sara", reviewerauth.RoleSupport)
	for i := range 5 {
		if i == 3 {
			b.ticket(b.appCode(sara.Secret, 0))
		}
		st, body := b.enterCode("000000x")
		b.want("a wrong code", 401, "wrong_code", st, body)
	}
	st, body := b.enterCode("000000x")
	b.want("the sixth", 429, "locked", st, body)
}

func TestConsoleLogin_IPv6CountsByNetwork(t *testing.T) {
	b := newLoginBench(t)
	b.add("sara", reviewerauth.RoleSupport)
	for i := range 5 {
		b.ip = fmt.Sprintf("2001:db8:1:2::%d", i+1)
		b.enterCode("000000x")
	}
	b.ip = "2001:db8:1:2:ffff::9"
	st, body := b.enterCode("000000x")
	b.want("the same network", 429, "locked", st, body)
	b.ip = "2001:db8:1:3::1"
	st, body = b.enterCode("000000x")
	b.want("another network", 401, "wrong_code", st, body)
}

func TestConsoleLogin_SessionsEnd(t *testing.T) {
	b := newLoginBench(t)
	boss := b.signIn(b.add("boss", reviewerauth.RoleAdmin))
	sara := b.signIn(b.add("sara", reviewerauth.RoleSupport))
	mona := b.signIn(b.add("mona", reviewerauth.RoleManager))

	if st, body := b.call(boss, "POST", "/admin/team/sara/stop", `{"reason":"left"}`); st != 200 {
		t.Fatalf("stop: %d %v", st, body)
	}
	st, body := b.call(sara, "GET", "/auth/reviewer/verify", "")
	b.want("the session of a stopped member", 401, "reviewer_stopped", st, body)
	for _, id := range []string{"sara", "mona"} {
		if st, body := b.call(boss, "POST", "/admin/team/"+id+"/token", `{"reason":"lost phone"}`); st != 200 {
			t.Fatalf("renew: %d %v", st, body)
		}
	}
	st, body = b.call(sara, "GET", "/auth/reviewer/verify", "")
	b.want("the old session of a member who came back", 401, "session_ended", st, body)
	st, body = b.call(mona, "GET", "/auth/reviewer/verify", "")
	b.want("the session of a renewed member", 401, "session_ended", st, body)

	rev, err := b.s.GetReviewerByID(t.Context(), "boss")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := b.s.OpenSession(t.Context(), "cs_old", rev, now, now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	st, body = b.call("cs_old", "GET", "/auth/reviewer/verify", "")
	b.want("an old session", 401, "session_ended", st, body)
	// Tabs that were left open must not lock the console for everyone.
	for range 30 {
		b.call("cs_old", "GET", "/auth/reviewer/verify", "")
	}
	if st, body := b.call(boss, "GET", "/auth/reviewer/verify", ""); st != 200 {
		t.Errorf("after many calls with an old session: %d %v", st, body)
	}
}

// A bare token never authenticates any more, even for a member without an app;
// they get in only after their token is renewed and an app is registered.
func TestConsoleLogin_TokenAloneIsRefused(t *testing.T) {
	b := newLoginBench(t)
	boss := b.signIn(b.add("boss", reviewerauth.RoleAdmin))
	sara := b.add("sara", reviewerauth.RoleSupport)
	if err := b.s.AddReviewer(t.Context(), &models.Reviewer{ID: "old", Name: "old", Token: "old-token", Role: reviewerauth.RoleSupport}); err != nil {
		t.Fatal(err)
	}

	// GET /admin/login no longer exists.
	if st, _ := b.call("", "GET", "/admin/login", ""); st != 404 {
		t.Errorf("GET /admin/login: %d, want 404", st)
	}

	// Member without an app: token-only sign-in is refused with code_required,
	// and verify with the bare token is refused with app_not_registered.
	st, body := b.enterToken("", "old-token")
	b.want("old member without ticket", 401, "code_required", st, body)
	st, body = b.call("old-token", "GET", "/auth/reviewer/verify", "")
	b.want("old member bare token verify", 401, "app_not_registered", st, body)

	// Member with a registered app: both are refused with code_required.
	st, body = b.enterToken("", sara.Token)
	b.want("registered member without ticket", 401, "code_required", st, body)
	st, body = b.call(sara.Token, "GET", "/auth/reviewer/verify", "")
	b.want("registered member bare token verify", 401, "code_required", st, body)

	// Even a session opened directly for a member without an app is refused.
	oldRev, err := b.s.GetReviewerByID(t.Context(), "old")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := b.s.OpenSession(t.Context(), "cs_noapp", oldRev, now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	st, body = b.call("cs_noapp", "GET", "/auth/reviewer/verify", "")
	b.want("session of member without app", 401, "app_not_registered", st, body)

	// After renewing and registering an app, the member signs in normally.
	st, renewed := b.call(boss, "POST", "/admin/team/old/token", `{"reason":"link app"}`)
	if st != 200 {
		t.Fatalf("renew: %d %v", st, renewed)
	}
	session := b.enrolAndSignIn(boss, "old", renewed)
	if st, who := b.call(session, "GET", "/auth/reviewer/verify", ""); st != 200 || who["id"] != "old" {
		t.Errorf("after renewing and registering: %d %v", st, who)
	}
}

func TestTeam_TokenAndAppTogether(t *testing.T) {
	b := newLoginBench(t)
	boss := b.signIn(b.add("boss", reviewerauth.RoleAdmin))
	member := func(body map[string]any) map[string]any {
		m, _ := body["member"].(map[string]any)
		return m
	}

	st, added := b.call(boss, "POST", "/admin/team", `{"id":"sara","name":"سارة","role":"support","reason":"new hire"}`)
	key, _ := added["app_key"].(string)
	picture, _ := added["app_qr"].(string)
	png, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(picture, "data:image/png;base64,"))
	if st != 201 || len(key) != 32 || err != nil || !strings.HasPrefix(string(png), "\x89PNG") {
		t.Fatalf("add: %d %v", st, added)
	}
	if m := member(added); m["access"] != "unregistered" || m["app"] != "waiting" {
		t.Errorf("the new member: %v", m)
	}
	token := added["token"].(string)
	st, body := b.call(token, "GET", "/auth/reviewer/verify", "")
	b.want("before registering", 401, "app_not_registered", st, body)
	st, body = b.enterCode(b.appCode(key, 0))
	b.want("a code before registering", 401, "wrong_code", st, body)

	register := func(code string) (int, map[string]any) {
		return b.call(boss, "POST", "/admin/team/sara/register", fmt.Sprintf(`{"code":%q}`, code))
	}
	st, body = register(b.appCode(key, -5))
	b.want("a code from minutes ago", 422, "wrong_code", st, body)
	// A minute on its way from the member to the admin.
	st, body = register(b.appCode(key, -2))
	if st != 200 || member(body)["access"] != "active" || member(body)["app"] != "registered" {
		t.Fatalf("register: %d %v", st, body)
	}
	st, body = register(b.appCode(key, 0))
	b.want("registering twice", 409, "nothing_to_register", st, body)
	session := b.signIn(enroll.Credentials{Token: token, Secret: key})
	st, body = b.call(session, "POST", "/admin/team/sara/register", `{"code":"1"}`)
	b.want("a member registers", 403, reviewerauth.ErrCodeInsufficientRole, st, body)

	_, list := b.call(boss, "GET", "/admin/team", "")
	raw, _ := json.Marshal(list)
	if !strings.Contains(string(raw), `"last_sign_in_at"`) || strings.Contains(string(raw), "secret") || strings.Contains(string(raw), key) {
		t.Errorf("list: %s", raw)
	}

	// A new token comes with a new app, and the old one stops.
	_, renewed := b.call(boss, "POST", "/admin/team/sara/token", `{"reason":"90 days"}`)
	if renewed["app_key"] == key || member(renewed)["app"] != "waiting" {
		t.Errorf("renewed: %v", renewed)
	}
	st, body = register(b.appCode(key, 0))
	b.want("the old app", 422, "wrong_code", st, body)
	for range 4 {
		register("000000x")
	}
	st, body = register("000000x")
	b.want("too many wrong codes", 429, "locked", st, body)
}

// An admin's token and app are only made and registered on the server.
func TestTeam_AdminAppIsServerOnly(t *testing.T) {
	b := newLoginBench(t)
	boss := b.signIn(b.add("boss", reviewerauth.RoleAdmin))
	b.add("other", reviewerauth.RoleAdmin)
	for _, path := range []string{"/admin/team/boss/token", "/admin/team/other/token", "/admin/team/boss/register", "/admin/team/other/register"} {
		st, body := b.call(boss, "POST", path, `{"reason":"r","code":"123456"}`)
		b.want(path, 403, "admin_server_only", st, body)
		if body["token"] != nil || body["app_qr"] != nil {
			t.Errorf("%s gave credentials", path)
		}
	}
}
