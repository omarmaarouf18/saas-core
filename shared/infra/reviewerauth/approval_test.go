package reviewerauth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequireSecondAdmin(t *testing.T) {
	for _, tc := range []struct {
		name        string
		status      int
		body        string
		wantProceed bool
		wantStatus  int
		wantBody    string
	}{
		{"allowed", 200, `{"allowed":true}`, true, 200, ""},
		{"waiting", 200, `{"allowed":false,"waiting_id":"apr-1"}`, false, 409, `"request_id":"apr-1"`},
		{"invalid", 200, `{"allowed":false}`, false, 409, ErrCodeApprovalInvalid},
		{"an empty answer refuses", 200, `{}`, false, 409, ErrCodeApprovalInvalid},
		{"auth-service refuses", 403, `{"allowed":true}`, false, 503, ""},
		{"nonsense", 200, `<html>`, false, 503, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			auth := newFakeAuth(t, tc.status, tc.body)
			rec := httptest.NewRecorder()
			got := auth.verifier().RequireSecondAdmin(rec, reviewerRequest(), Approval{Action: "version.update", Params: map[string]int{"n": 1}})
			if got != tc.wantProceed || rec.Code != tc.wantStatus || !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Errorf("proceed %t, answered %d %s", got, rec.Code, rec.Body)
			}
			if auth.path != "/admin/approvals/guard" || auth.got.Get(ReviewerTokenHeader) != "rev-tok" || auth.got.Get(InternalTokenHeader) != internalTok {
				t.Errorf("asked %s with %v", auth.path, auth.got)
			}
		})
	}

	down := newFakeAuth(t, 200, `{"allowed":true}`)
	v := down.verifier()
	down.Close()
	rec := httptest.NewRecorder()
	if v.RequireSecondAdmin(rec, reviewerRequest(), Approval{}) || rec.Code != http.StatusServiceUnavailable {
		t.Errorf("auth-service down: %d", rec.Code)
	}
}
