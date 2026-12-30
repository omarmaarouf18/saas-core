package middleware

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/project/gateway/internal/appcheck"
)

type fakeVerifier struct{}

func (fakeVerifier) Verify(_ context.Context, token string) error {
	switch token {
	case "ours":
		return nil
	case "keys-down":
		return appcheck.ErrUnavailable
	}
	return appcheck.ErrInvalid
}

const testProbeKey = "0123456789abcdef0123456789abcdef"

func TestAppCheck(t *testing.T) {
	internal := func(r *http.Request) {
		r.TLS = &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{{}}}}
	}
	header := func(k, v string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set(k, v) }
	}
	probe := header(appCheckProbeHeader, testProbeKey)

	for _, tc := range []struct {
		name, method, path string
		setup              func(*http.Request)
		want               int
		wantCode           string
	}{
		{"our app", "POST", "/api/v1/users/jobs/book", header(appCheckHeader, "ours"), 200, ""},
		{"no token", "POST", "/api/v1/users/jobs/book", nil, 403, codeAppNotRecognized},
		{"a bad token", "POST", "/api/v1/users/jobs/book", header(appCheckHeader, "x"), 403, codeAppNotRecognized},
		{"the state opens nothing", "GET", "/api/v1/users/services", header(appCheckStateHeader, "starting"), 403, codeAppNotRecognized},
		{"Google's keys missing", "GET", "/api/v1/users/services", header(appCheckHeader, "keys-down"), 503, codeAppCheckUnavailable},
		{"login", "POST", "/api/v1/auth/login", nil, 403, codeAppNotRecognized},
		{"chat socket", "GET", "/api/v1/chat/ws", nil, 403, codeAppNotRecognized},
		{"notification stream", "GET", "/api/v1/notifications/stream", nil, 403, codeAppNotRecognized},
		{"chat image", "GET", "/api/v1/chat/attachments/view", nil, 403, codeAppNotRecognized},
		{"unknown path", "GET", "/api/v1/admin/other", nil, 403, codeAppNotRecognized},

		{"health", "GET", "/health", nil, 200, ""},
		{"admin version", "GET", "/admin/version", nil, 200, ""},
		{"version config", "PUT", "/api/v1/admin/version-config", nil, 200, ""},
		{"internal caller", "GET", "/api/v1/users/services", internal, 200, ""},
		{"a certificate that did not verify", "GET", "/api/v1/users/services", func(r *http.Request) { r.TLS = &tls.ConnectionState{} }, 403, codeAppNotRecognized},

		{"probe reads", "GET", "/api/v1/users/jobs/mine", probe, 200, ""},
		{"probe signs in", "POST", "/api/v1/auth/login", probe, 200, ""},
		{"probe cannot book", "POST", "/api/v1/users/jobs/book", probe, 403, codeAppNotRecognized},
		{"wrong probe key", "GET", "/api/v1/users/jobs/mine", header(appCheckProbeHeader, "x"), 403, codeAppNotRecognized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, enforce := range []bool{true, false} {
				reached := false
				h := AppCheck(fakeVerifier{}, AppCheckOptions{
					Enforce: enforce, ProbeKey: testProbeKey, Counts: NewAppCheckCounts(),
				})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
				r := httptest.NewRequest(tc.method, tc.path, nil)
				if tc.setup != nil {
					tc.setup(r)
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)

				want, wantCode := tc.want, tc.wantCode
				if !enforce {
					want, wantCode = 200, "" // monitor mode never refuses
				}
				if w.Code != want || reached != (want == 200) {
					t.Errorf("enforce=%t: got %d (reached %t), want %d", enforce, w.Code, reached, want)
				}
				if wantCode != "" && !strings.Contains(w.Body.String(), `"code":"`+wantCode+`"`) {
					t.Errorf("enforce=%t: body %s lacks code %s", enforce, w.Body, wantCode)
				}
			}
		})
	}
}

func TestAppCheckWithoutProbeKey(t *testing.T) {
	h := AppCheck(fakeVerifier{}, AppCheckOptions{Enforce: true, Counts: NewAppCheckCounts()})(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("let through") }))
	r := httptest.NewRequest("GET", "/api/v1/users/services", nil)
	r.Header.Set(appCheckProbeHeader, "")
	h.ServeHTTP(httptest.NewRecorder(), r)
}

func TestAppCheckCounts(t *testing.T) {
	c := NewAppCheckCounts()
	req := func(client, version string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("X-App-Client", client)
		r.Header.Set("X-App-Version", version)
		return r
	}
	c.add("ok", req("customer", "3.1.0+900"))
	c.add("ok", req("customer", "3.1.0+901"))
	c.add("no-token", req("evil\nline", "x"))
	if got, want := c.take(), "no-token unknown/unknown=1, ok customer/3.1.0=2"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := c.take(); got != "" {
		t.Errorf("not reset: %q", got)
	}
	for i := range 500 {
		c.add("ok", req("customer", "1.0."+strings.Repeat("1", i%9+1)+strings.Repeat("0", i/9%9)))
	}
	if len(c.n) > maxAppCheckRows+5 {
		t.Errorf("%d rows, want them bounded", len(c.n))
	}
}
