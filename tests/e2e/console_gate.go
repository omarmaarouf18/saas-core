package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const consoleGateCookieName = "__Host-gate"

// consoleGateTransport adds the console's __Host-gate cookie to requests
// targeting the console with an X-Reviewer-Token header.
type consoleGateTransport struct {
	base       http.RoundTripper
	consoleURL string
	target     *url.URL

	// signIn fetches the __Host-gate cookie value, or returns ("", nil) when
	// the console predates the gate (404/405). Tests override it to avoid a DB.
	signIn func() (string, error)

	mu        sync.Mutex
	decided   bool
	cookieVal string
}

func newConsoleGateTransport(consoleURL string, base http.RoundTripper) *consoleGateTransport {
	if base == nil {
		base = http.DefaultTransport
	}
	trimmed := strings.TrimRight(strings.TrimSpace(consoleURL), "/")
	var target *url.URL
	if u, err := url.Parse(trimmed); err == nil && u.Scheme != "" && u.Host != "" {
		target = u
	}
	t := &consoleGateTransport{
		base:       base,
		consoleURL: trimmed,
		target:     target,
	}
	t.signIn = t.defaultSignIn
	return t
}

func defaultConsoleURL() string {
	if v := os.Getenv("STAGING_CONSOLE_URL"); v != "" {
		return v
	}
	return "http://localhost:8091"
}

func (t *consoleGateTransport) baseTransport() http.RoundTripper {
	if t.base != nil {
		return t.base
	}
	return http.DefaultTransport
}

func (t *consoleGateTransport) matchesURL(u *url.URL) bool {
	if t.target == nil || u == nil {
		return false
	}
	return strings.EqualFold(u.Scheme, t.target.Scheme) && strings.EqualFold(u.Host, t.target.Host)
}

func (t *consoleGateTransport) shouldAttachGate(req *http.Request) bool {
	if req == nil || !t.matchesURL(req.URL) {
		return false
	}
	// Requests without X-Reviewer-Token stay anonymous so 401 checks still hit
	// the gate or auth layer without a cookie.
	if req.Header.Get("X-Reviewer-Token") == "" {
		return false
	}
	if _, err := req.Cookie(consoleGateCookieName); err == nil {
		return false
	}
	return true
}

func (t *consoleGateTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.baseTransport()
	if !t.shouldAttachGate(req) {
		return base.RoundTrip(req)
	}

	cookieVal, err := t.gateCookie()
	if err != nil {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, err
	}
	if cookieVal == "" {
		return base.RoundTrip(req)
	}

	cloned := req.Clone(req.Context())
	cloned.AddCookie(&http.Cookie{Name: consoleGateCookieName, Value: cookieVal})
	return base.RoundTrip(cloned)
}

func (t *consoleGateTransport) gateCookie() (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.decided {
		return t.cookieVal, nil
	}

	fn := t.signIn
	if fn == nil {
		fn = t.defaultSignIn
	}
	val, err := fn()
	if err != nil {
		return "", err
	}

	t.cookieVal = val
	t.decided = true
	return t.cookieVal, nil
}

func (t *consoleGateTransport) defaultSignIn() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	idSuffix, err := randomHex(8)
	if err != nil {
		return "", fmt.Errorf("console gate (%s): generate reviewer id: %w", t.consoleURL, err)
	}
	rawToken, err := randomHex(32)
	if err != nil {
		return "", fmt.Errorf("console gate (%s): generate reviewer token: %w", t.consoleURL, err)
	}
	reviewerID := "e2e_console_gate_" + idSuffix

	cfg := LoadConfig()
	db, err := ConnectStagingDB(ctx, cfg.MongoURI)
	if err != nil {
		return "", fmt.Errorf("console gate (%s): connect staging db: %w", t.consoleURL, err)
	}
	defer func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer closeCancel()
		db.Close(closeCtx)
	}()

	if err := db.SeedReviewerWithRole(ctx, reviewerID, "E2E Console Gate", rawToken, "support"); err != nil {
		return "", fmt.Errorf("console gate (%s): seed reviewer: %w", t.consoleURL, err)
	}
	defer func() {
		delCtx, delCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer delCancel()
		_, _ = db.client.Database("staging_auth_db").Collection("reviewers").DeleteOne(delCtx, bson.M{"_id": reviewerID})
	}()

	return postConsoleGateLogin(ctx, t.baseTransport(), t.consoleURL, rawToken)
}

func postConsoleGateLogin(ctx context.Context, base http.RoundTripper, consoleURL, rawToken string) (string, error) {
	loginURL := strings.TrimRight(consoleURL, "/") + "/api/login/token"
	payload, err := json.Marshal(struct {
		Token string `json:"token"`
	}{Token: rawToken})
	if err != nil {
		return "", fmt.Errorf("console gate sign-in to %s: marshal request: %w", loginURL, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, loginURL, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("console gate sign-in to %s: build request: %w", loginURL, err)
	}
	req.Header.Set("Content-Type", "application/json")

	// Use the base transport directly so sign-in never re-enters this RoundTripper.
	client := &http.Client{Transport: base}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("console gate sign-in to %s: %w", loginURL, err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return "", nil
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("console gate sign-in to %s returned HTTP %d", loginURL, resp.StatusCode)
	}

	// The gate cookie is marked Secure; plain HTTP tests read it directly from
	// Set-Cookie headers because a cookie jar would drop it.
	for _, c := range resp.Cookies() {
		if c.Name == consoleGateCookieName && c.Value != "" {
			return c.Value, nil
		}
	}
	return "", fmt.Errorf("console gate sign-in to %s returned HTTP %d without %s cookie", loginURL, resp.StatusCode, consoleGateCookieName)
}

func consoleGateCookieForURL(rawURL string) (string, error) {
	gt, ok := http.DefaultClient.Transport.(*consoleGateTransport)
	if !ok || gt == nil {
		return "", nil
	}
	u, err := url.Parse(rawURL)
	if err != nil || !gt.matchesURL(u) {
		return "", nil
	}
	return gt.gateCookie()
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
