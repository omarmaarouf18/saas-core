package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/project/gateway/internal/config"
	"github.com/project/gateway/internal/proxy"
	"github.com/project/shared/infra/resilience"
)

// TestGeoFailuresDoNotBlockBooking uses the routes the gateway really loads:
// without a Google key every address lookup answers 503, and enough of them
// used to open the shared user-service breaker, so booking answered 502.
func TestGeoFailuresDoNotBlockBooking(t *testing.T) {
	for _, key := range []string{
		"INTERNAL_SERVICE_TOKEN", "ADMIN_API_TOKEN", "GATEWAY_SECRET", "TLS_CERT_PATH", "TLS_KEY_PATH",
		"TLS_CA_PATH", "EXTERNAL_TLS_CERT_PATH", "EXTERNAL_TLS_KEY_PATH", "REDIS_URI",
	} {
		t.Setenv(key, "test-"+key)
	}
	t.Setenv("USER_SERVICE_URL", "https://user-service:3003")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	userService := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/users/geo/") {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer userService.Close()

	mux := http.NewServeMux()
	registerServiceRoutes(mux, cfg.Routes, func(route config.ServiceRoute) (http.Handler, error) {
		if route.EnvKey == "USER_SERVICE_URL" {
			route.Target = userService.URL
		}
		transport := resilience.NewRoundTripper(http.DefaultTransport, "geo-breaker-test"+route.Prefix, 0, 5*time.Second,
			resilience.WithUpstream5xxPassthrough())
		return proxy.New(route, "test-secret", nil, transport)
	})

	call := func(method, path string) int {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec.Code
	}

	var last int
	for i := 0; i < 20; i++ {
		last = call(http.MethodGet, "/api/v1/users/geo/reverse")
	}
	if last != http.StatusBadGateway {
		t.Fatalf("expected the geo breaker to be open (502) after 20 failures, got %d", last)
	}
	if got := call(http.MethodPost, "/api/v1/users/jobs/track"); got != http.StatusCreated {
		t.Errorf("booking after geo failures: expected 201, got %d", got)
	}
}
