package reviewerauth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

const internalTok = "internal-tok"

// fakeAuth is an auth-service that records the headers of the last call.
type fakeAuth struct {
	*httptest.Server
	calls int
	got   http.Header
	path  string
}

func newFakeAuth(t *testing.T, status int, body string) *fakeAuth {
	t.Helper()
	f := &fakeAuth{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls++
		f.got, f.path = r.Header.Clone(), r.URL.Path
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeAuth) verifier() Verifier {
	return Verifier{AuthServiceURL: f.URL, InternalToken: internalTok, Client: http.DefaultClient}
}

func request(headers map[string]string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/admin/things", nil)
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	return r
}

func reviewerRequest() *http.Request {
	return request(map[string]string{InternalTokenHeader: internalTok, ReviewerTokenHeader: "rev-tok"})
}

func TestAuthenticate_Success(t *testing.T) {
	auth := newFakeAuth(t, http.StatusOK, `{"id":"rev-1","name":"Sara"}`)
	v := auth.verifier()
	v.AuthServiceURL += "/" // a trailing slash in the config is tolerated

	r := reviewerRequest()
	r.Header.Set(ConsoleClientIPHeader, "203.0.113.10")
	r.Header.Set("X-Forwarded-For", "198.51.100.7")
	r.Header.Set("X-Real-IP", "198.51.100.8")
	id, err := v.Authenticate(r)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if !reflect.DeepEqual(*id, Identity{ID: "rev-1", Name: "Sara", Role: RoleSupport}) {
		t.Errorf("identity = %+v", *id)
	}
	if auth.path != "/auth/reviewer/verify" {
		t.Errorf("path = %q", auth.path)
	}
	for header, want := range map[string]string{
		InternalTokenHeader:   internalTok,
		ReviewerTokenHeader:   "rev-tok",
		ConsoleClientIPHeader: "203.0.113.10",
		"X-Forwarded-For":     "",
		"X-Real-IP":           "",
	} {
		if got := auth.got.Get(header); got != want {
			t.Errorf("auth-service got %s = %q, want %q", header, got, want)
		}
	}
}

func TestAuthenticate_RejectsBeforeCallingAuthService(t *testing.T) {
	auth := newFakeAuth(t, http.StatusOK, `{"id":"rev-1"}`)
	noToken := auth.verifier()
	noToken.InternalToken = ""

	tests := []struct {
		name    string
		v       Verifier
		headers map[string]string
	}{
		{"missing internal token", auth.verifier(), map[string]string{ReviewerTokenHeader: "rev-tok"}},
		{"wrong internal token", auth.verifier(), map[string]string{InternalTokenHeader: "nope", ReviewerTokenHeader: "rev-tok"}},
		{"no internal token configured", noToken, map[string]string{ReviewerTokenHeader: "rev-tok"}},
		{"missing reviewer token", auth.verifier(), map[string]string{InternalTokenHeader: internalTok}},
		{"authorization header not enabled", auth.verifier(), map[string]string{InternalTokenHeader: internalTok, "Authorization": "Bearer rev-tok"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.v.Authenticate(request(tt.headers)); !errors.Is(err, ErrUnauthorized) {
				t.Errorf("err = %v, want ErrUnauthorized", err)
			}
		})
	}
	if auth.calls != 0 {
		t.Errorf("auth-service was called %d times", auth.calls)
	}
}

func TestAuthenticate_AuthorizationHeader(t *testing.T) {
	for _, header := range []string{"Bearer rev-tok", "rev-tok"} {
		auth := newFakeAuth(t, http.StatusOK, `{"id":"rev-1"}`)
		v := auth.verifier()
		v.AllowAuthorizationHeader = true
		r := request(map[string]string{InternalTokenHeader: internalTok, "Authorization": header})
		if _, err := v.Authenticate(r); err != nil {
			t.Fatalf("Authorization %q: %v", header, err)
		}
		if got := auth.got.Get(ReviewerTokenHeader); got != "rev-tok" {
			t.Errorf("Authorization %q: forwarded token = %q", header, got)
		}
	}
}

func TestAuthenticate_AuthServiceAnswers(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"401", http.StatusUnauthorized, "", ErrUnauthorized},
		{"403", http.StatusForbidden, "", ErrUnauthorized},
		{"429", http.StatusTooManyRequests, "", ErrUnavailable},
		{"404", http.StatusNotFound, "", ErrUnavailable},
		{"500", http.StatusInternalServerError, "", ErrUnavailable},
		{"not JSON", http.StatusOK, "<html>", ErrUnavailable},
		{"no id", http.StatusOK, `{"name":"Sara"}`, ErrUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			auth := newFakeAuth(t, tt.status, tt.body)
			id, err := auth.verifier().Authenticate(reviewerRequest())
			if !errors.Is(err, tt.want) || id != nil {
				t.Errorf("got (%v, %v), want error %v", id, err, tt.want)
			}
		})
	}

	t.Run("unreachable", func(t *testing.T) {
		auth := newFakeAuth(t, http.StatusOK, "")
		auth.Close()
		if _, err := auth.verifier().Authenticate(reviewerRequest()); !errors.Is(err, ErrUnavailable) {
			t.Errorf("err = %v, want ErrUnavailable", err)
		}
	})
}

func TestVerifyToken_SendsNoConsoleIP(t *testing.T) {
	auth := newFakeAuth(t, http.StatusOK, `{"id":"rev-1"}`)
	if _, err := auth.verifier().VerifyToken(t.Context(), "rev-tok"); err != nil {
		t.Fatalf("VerifyToken: %v", err)
	}
	if _, sent := auth.got[ConsoleClientIPHeader]; sent {
		t.Error("X-Console-Client-IP was sent for a token no internal token vouched for")
	}
	if _, err := auth.verifier().VerifyToken(t.Context(), ""); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("empty token: err = %v, want ErrUnauthorized", err)
	}
}

func TestFindStaff(t *testing.T) {
	auth := newFakeAuth(t, http.StatusOK, `{"staff":[{"id":"sara","name":"Sara","role":"owner"}]}`)
	got, err := auth.verifier().FindStaff(reviewerRequest(), "sara")
	if err != nil || !reflect.DeepEqual(*got, Identity{ID: "sara", Name: "Sara", Role: RoleSupport}) {
		t.Fatalf("FindStaff = %+v, %v", got, err)
	}
	if auth.path != "/admin/staff" || auth.got.Get(ReviewerTokenHeader) != "rev-tok" {
		t.Errorf("asked %s as %q", auth.path, auth.got.Get(ReviewerTokenHeader))
	}
	for _, id := range []string{"", "ali"} {
		if _, err := auth.verifier().FindStaff(reviewerRequest(), id); !errors.Is(err, ErrNoSuchStaff) {
			t.Errorf("FindStaff(%q): %v, want ErrNoSuchStaff", id, err)
		}
	}
	for _, down := range []*fakeAuth{newFakeAuth(t, http.StatusForbidden, `{}`), newFakeAuth(t, http.StatusOK, `not json`)} {
		if _, err := down.verifier().FindStaff(reviewerRequest(), "sara"); !errors.Is(err, ErrUnavailable) {
			t.Errorf("FindStaff: %v, want ErrUnavailable", err)
		}
	}
}
