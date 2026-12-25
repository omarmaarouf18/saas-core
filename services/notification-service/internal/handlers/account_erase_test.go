package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEraseAccountHandler(t *testing.T) {
	n, _, mux, _, _ := setupHandlerTestContext(t)
	n.internalServiceToken = "tok"

	call := func(method, token, body string) int {
		req := httptest.NewRequest(method, "/notifications/internal/account/erase", strings.NewReader(body))
		req.Header.Set("X-Internal-Token", token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}
	for name, tc := range map[string]struct {
		method, token, body string
		want                int
	}{
		"wrong method":  {"GET", "tok", "", 405},
		"no token":      {"POST", "", `{"user_ids":["a"]}`, 401},
		"bad json":      {"POST", "tok", `{`, 400},
		"no ids":        {"POST", "tok", `{}`, 400},
		"empty contact": {"POST", "tok", `{"user_ids":["a"],"contacts":[""]}`, 400},
		"ok":            {"POST", "tok", `{"user_ids":["a"],"contacts":["a@x.eg"]}`, 200},
	} {
		if got := call(tc.method, tc.token, tc.body); got != tc.want {
			t.Errorf("%s: %d, want %d", name, got, tc.want)
		}
	}

	// Without a store the data cannot be erased, so it must not report success.
	n.store = nil
	if got := call("POST", "tok", `{"user_ids":["a"]}`); got != http.StatusServiceUnavailable {
		t.Errorf("no store: %d, want 503", got)
	}
}
