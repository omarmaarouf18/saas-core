package middleware

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/project/gateway/internal/appcheck"
	"github.com/project/gateway/internal/version"
	"github.com/project/shared/infra/handlerutil"
)

const (
	appCheckHeader = "X-Firebase-AppCheck"
	// appCheckStateHeader is how the app says why it sends no token: "starting"
	// or "failed". It only makes the counts readable; it opens nothing.
	appCheckStateHeader = "X-App-Check-State"
	appCheckProbeHeader = "X-App-Check-Probe"

	// The app asks for a new token and repeats the request on this code
	// (frontend/lib/core/app_check.dart).
	codeAppNotRecognized    = "app_not_recognized"
	codeAppCheckUnavailable = "app_check_unavailable"
)

// AppVerifier checks an App Check token (see package appcheck).
type AppVerifier interface {
	Verify(ctx context.Context, token string) error
}

// AppCheckOptions configures AppCheck.
type AppCheckOptions struct {
	// Enforce refuses requests; without it they are only counted.
	Enforce bool
	// ProbeKey lets the monitoring check through, for reading and signing in.
	ProbeKey string
	Counts   *AppCheckCounts
}

// AppCheck lets a request through only when it carries proof from Google or
// Apple that it comes from one of our apps, signed with one of our keys. Every
// call of the apps is checked, the live streams included.
func AppCheck(verifier AppVerifier, opts AppCheckOptions) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isAppCall(r) || isProbe(r, opts.ProbeKey) {
				next.ServeHTTP(w, r)
				return
			}

			var err error
			result := "ok"
			if token := r.Header.Get(appCheckHeader); token == "" {
				err = appcheck.ErrInvalid
				result = "no-token"
				if s := r.Header.Get(appCheckStateHeader); s == "starting" || s == "failed" {
					result += "-" + s
				}
			} else if err = verifier.Verify(r.Context(), token); errors.Is(err, appcheck.ErrUnavailable) {
				result = "unchecked"
			} else if err != nil {
				result = "bad-token"
			}
			opts.Counts.add(result, r)

			if err == nil || !opts.Enforce {
				next.ServeHTTP(w, r)
				return
			}
			if errors.Is(err, appcheck.ErrUnavailable) {
				handlerutil.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{
					"error": "the app could not be checked, try again shortly",
					"code":  codeAppCheckUnavailable,
				})
				return
			}
			handlerutil.WriteJSON(w, http.StatusForbidden, map[string]string{
				"error": "this copy of the app is not recognized",
				"code":  codeAppNotRecognized,
			})
		})
	}
}

// isAppCall is false for what is not for the apps: health checks, the root, and
// the admin routes and internal callers, which have checks of their own.
func isAppCall(r *http.Request) bool {
	if r.TLS != nil && len(r.TLS.VerifiedChains) > 0 {
		return false // a service or the console, with a certificate of the internal CA
	}
	switch r.URL.Path {
	case "/", "/health", "/health/internal", "/api/v1/admin/version-config",
		"/admin/version", "/admin/internal/audit":
		return false
	}
	return true
}

// isProbe reports whether the request is the monitoring check. Its key opens
// only what that check does, reading and signing in, so it cannot book a job.
func isProbe(r *http.Request, key string) bool {
	got := r.Header.Get(appCheckProbeHeader)
	if key == "" || subtle.ConstantTimeCompare([]byte(got), []byte(key)) != 1 {
		return false
	}
	return r.Method == http.MethodGet ||
		(r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/login")
}

// AppCheckCounts counts results by app and version, so the owner can see who
// would be refused before turning the check on.
type AppCheckCounts struct {
	mu sync.Mutex
	n  map[string]int
}

// NewAppCheckCounts returns empty counts.
func NewAppCheckCounts() *AppCheckCounts {
	return &AppCheckCounts{n: map[string]int{}}
}

// maxAppCheckRows bounds the counts: the app and version are what the caller says.
const maxAppCheckRows = 60

func (c *AppCheckCounts) add(result string, r *http.Request) {
	client := r.Header.Get("X-App-Client")
	if !slices.Contains([]string{"customer", "console", "employees"}, client) {
		client = "unknown"
	}
	ver := "unknown"
	if v, err := version.ParseSemVer(r.Header.Get("X-App-Version")); err == nil {
		ver = fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	}
	row := result + " " + client + "/" + ver
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, known := c.n[row]; !known && len(c.n) >= maxAppCheckRows {
		row = result + " other"
	}
	c.n[row]++
}

// take returns the counts as one line and starts again; "" when there are none.
func (c *AppCheckCounts) take() string {
	c.mu.Lock()
	n := c.n
	c.n = map[string]int{}
	c.mu.Unlock()
	rows := make([]string, 0, len(n))
	for row, count := range n {
		rows = append(rows, fmt.Sprintf("%s=%d", row, count))
	}
	slices.Sort(rows)
	return strings.Join(rows, ", ")
}

// LogEvery logs the counts of each period until ctx ends.
func (c *AppCheckCounts) LogEvery(ctx context.Context, period time.Duration) {
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if line := c.take(); line != "" {
				log.Printf("[APP-CHECK] last %s: %s", period, line)
			}
		}
	}
}
