package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/project/shared/infra/jwtutil"
)

// Every failed GET /auth/reviewer/verify counts toward auth-service's per-IP
// reviewer lockout, and all calls from this service share one IP. A customer's
// JWT must therefore never be tried as a reviewer token: three customers
// opening a chat used to lock the reviewers out.
func TestUserJWTNeverReachesReviewerVerify(t *testing.T) {
	c, _, cleanup := setupTestChat(t)
	if c == nil {
		return
	}
	defer cleanup()

	verifyCalls := 0
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/reviewer/verify" {
			verifyCalls++
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer auth.Close()
	c.authServiceURL = auth.URL

	valid, err := jwtutil.GenerateToken("cust-1", "user", "tenant-1", "cust-1@example.com")
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	entryPoints := map[string]func(token string){
		"websocket": func(token string) {
			r := httptest.NewRequest(http.MethodGet, "/chat/ws", nil)
			r.Header.Set("Authorization", "Bearer "+token)
			c.HandleWebSocket(httptest.NewRecorder(), r)
		},
		"history": func(token string) {
			r := httptest.NewRequest(http.MethodGet, "/chat/history?channel=job:x", nil)
			r.Header.Set("Authorization", "Bearer "+token)
			c.GetHistory(httptest.NewRecorder(), r)
		},
		"attachments": func(token string) {
			r := httptest.NewRequest(http.MethodGet, "/chat/attachments/view", nil)
			r.Header.Set("Authorization", "Bearer "+token)
			_, _, _ = c.resolveCaller(r)
		},
	}
	for name, call := range entryPoints {
		t.Run(name, func(t *testing.T) {
			for kind, token := range map[string]string{"valid": valid, "invalid": valid + "x"} {
				verifyCalls = 0
				call(token)
				if verifyCalls != 0 {
					t.Errorf("%s customer JWT was sent to reviewer verify", kind)
				}
			}
			verifyCalls = 0
			call("opaque-reviewer-token")
			if verifyCalls != 1 {
				t.Errorf("an opaque token made %d reviewer verify calls, want 1", verifyCalls)
			}
		})
	}
}
