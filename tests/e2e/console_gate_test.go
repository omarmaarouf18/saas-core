package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestConsoleGate_AddsCookieOnlyToConsoleHost(t *testing.T) {
	var codeCalls atomic.Int32
	var loginCalls atomic.Int32
	var mu sync.Mutex
	var consoleGotCookie string
	var loginBodyCode string
	var loginBodyToken string
	var otherCookies []string

	consoleSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/login/code":
			codeCalls.Add(1)
			var body struct {
				Code string `json:"code"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			mu.Lock()
			loginBodyCode = body.Code
			mu.Unlock()
			http.SetCookie(w, &http.Cookie{
				Name:     consoleTicketCookieName,
				Value:    "signed-ticket-val",
				Path:     "/",
				HttpOnly: true,
				Secure:   true,
			})
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/api/login/token":
			loginCalls.Add(1)
			ticket, err := r.Cookie(consoleTicketCookieName)
			if err != nil || ticket.Value != "signed-ticket-val" {
				http.Error(w, "ticket required", http.StatusUnauthorized)
				return
			}
			var body struct {
				Token string `json:"token"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			mu.Lock()
			loginBodyToken = body.Token
			mu.Unlock()
			http.SetCookie(w, &http.Cookie{
				Name:     consoleGateCookieName,
				Value:    "signed-gate-val",
				Path:     "/",
				HttpOnly: true,
				Secure:   true,
			})
			http.SetCookie(w, &http.Cookie{
				Name:     "__Host-device",
				Value:    "dev-val",
				Path:     "/",
				HttpOnly: true,
				Secure:   true,
			})
			http.SetCookie(w, &http.Cookie{
				Name:     consoleTicketCookieName,
				Value:    "",
				Path:     "/",
				MaxAge:   -1,
				HttpOnly: true,
				Secure:   true,
			})
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"cs_test"}`))
		default:
			c, err := r.Cookie(consoleGateCookieName)
			mu.Lock()
			if err == nil {
				consoleGotCookie = c.Value
			} else {
				consoleGotCookie = ""
			}
			mu.Unlock()
			if err != nil {
				http.Error(w, "gate required", http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer consoleSrv.Close()

	otherSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		otherCookies = append(otherCookies, r.Header.Get("Cookie"))
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer otherSrv.Close()

	gt := newConsoleGateTransport(consoleSrv.URL, http.DefaultTransport)
	gt.signIn = func() (string, error) {
		return postConsoleGateLogin(context.Background(), http.DefaultTransport, consoleSrv.URL, "ABCDEFGHIJKLMNOP", "seeded-secret-token")
	}
	client := &http.Client{Transport: gt}

	// Non-console host before sign-in must not trigger sign-in or get a cookie.
	reqOther1, err := http.NewRequest(http.MethodGet, otherSrv.URL+"/api/queue", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	reqOther1.Header.Set("X-Reviewer-Token", "rev-tok")
	respOther1, err := client.Do(reqOther1)
	if err != nil {
		t.Fatalf("other host request 1 failed: %v", err)
	}
	_ = respOther1.Body.Close()
	if codeCalls.Load() != 0 || loginCalls.Load() != 0 {
		t.Fatalf("expected 0 sign-in calls for other host, got code=%d token=%d", codeCalls.Load(), loginCalls.Load())
	}

	// Console host with X-Reviewer-Token signs in and attaches __Host-gate.
	reqConsole, err := http.NewRequest(http.MethodGet, consoleSrv.URL+"/api/queue", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	reqConsole.Header.Set("X-Reviewer-Token", "rev-tok")
	respConsole, err := client.Do(reqConsole)
	if err != nil {
		t.Fatalf("console request failed: %v", err)
	}
	_ = respConsole.Body.Close()
	if respConsole.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK from console, got %d", respConsole.StatusCode)
	}
	if codeCalls.Load() != 1 || loginCalls.Load() != 1 {
		t.Fatalf("expected 1 code call and 1 token call, got code=%d token=%d", codeCalls.Load(), loginCalls.Load())
	}
	mu.Lock()
	gotLoginCode := loginBodyCode
	gotLoginToken := loginBodyToken
	gotCookie := consoleGotCookie
	mu.Unlock()
	if gotLoginCode != "ABCDEFGHIJKLMNOP" {
		t.Fatalf("expected sign-in code %q, got %q", "ABCDEFGHIJKLMNOP", gotLoginCode)
	}
	if gotLoginToken != "seeded-secret-token" {
		t.Fatalf("expected sign-in token %q, got %q", "seeded-secret-token", gotLoginToken)
	}
	if gotCookie != "signed-gate-val" {
		t.Fatalf("expected console cookie %q, got %q", "signed-gate-val", gotCookie)
	}

	// Non-console host after sign-in still must not receive the gate cookie.
	reqOther2, err := http.NewRequest(http.MethodGet, otherSrv.URL+"/api/queue", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	reqOther2.Header.Set("X-Reviewer-Token", "rev-tok")
	respOther2, err := client.Do(reqOther2)
	if err != nil {
		t.Fatalf("other host request 2 failed: %v", err)
	}
	_ = respOther2.Body.Close()
	mu.Lock()
	for i, c := range otherCookies {
		if c != "" {
			t.Errorf("other host request %d received unexpected Cookie header %q", i+1, c)
		}
	}
	mu.Unlock()

	// Request already carrying __Host-gate must keep its own cookie untouched.
	reqPreset, err := http.NewRequest(http.MethodGet, consoleSrv.URL+"/api/queue", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	reqPreset.Header.Set("X-Reviewer-Token", "rev-tok")
	reqPreset.AddCookie(&http.Cookie{Name: consoleGateCookieName, Value: "caller-gate"})
	respPreset, err := client.Do(reqPreset)
	if err != nil {
		t.Fatalf("preset cookie request failed: %v", err)
	}
	_ = respPreset.Body.Close()
	mu.Lock()
	gotPreset := consoleGotCookie
	mu.Unlock()
	if gotPreset != "caller-gate" {
		t.Fatalf("expected preset cookie %q to be preserved, got %q", "caller-gate", gotPreset)
	}
}

func TestConsoleGate_NoCookieWithoutReviewerToken(t *testing.T) {
	var loginCalls atomic.Int32
	var mu sync.Mutex
	var lastCookie string

	consoleSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		lastCookie = r.Header.Get("Cookie")
		mu.Unlock()
		if _, err := r.Cookie(consoleGateCookieName); err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer consoleSrv.Close()

	gt := newConsoleGateTransport(consoleSrv.URL, http.DefaultTransport)
	gt.signIn = func() (string, error) {
		loginCalls.Add(1)
		return "gate-cookie", nil
	}
	client := &http.Client{Transport: gt}

	// Anonymous request before sign-in: no cookie, no sign-in, 401.
	resp1, err := client.Get(consoleSrv.URL + "/api/queue")
	if err != nil {
		t.Fatalf("anonymous request failed: %v", err)
	}
	_ = resp1.Body.Close()
	if resp1.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for anonymous request, got %d", resp1.StatusCode)
	}
	if loginCalls.Load() != 0 {
		t.Fatalf("expected 0 sign-in calls for anonymous request, got %d", loginCalls.Load())
	}
	mu.Lock()
	if lastCookie != "" {
		t.Fatalf("expected no Cookie header for anonymous request, got %q", lastCookie)
	}
	mu.Unlock()

	// Warm the gate cookie with an authenticated request.
	reqAuth, err := http.NewRequest(http.MethodGet, consoleSrv.URL+"/api/queue", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	reqAuth.Header.Set("X-Reviewer-Token", "rev-tok")
	respAuth, err := client.Do(reqAuth)
	if err != nil {
		t.Fatalf("authenticated request failed: %v", err)
	}
	_ = respAuth.Body.Close()
	if respAuth.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for authenticated request, got %d", respAuth.StatusCode)
	}

	// Anonymous request after sign-in still must not receive the gate cookie.
	resp2, err := client.Get(consoleSrv.URL + "/api/queue")
	if err != nil {
		t.Fatalf("second anonymous request failed: %v", err)
	}
	_ = resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for second anonymous request, got %d", resp2.StatusCode)
	}
	mu.Lock()
	if lastCookie != "" {
		t.Fatalf("expected no Cookie header for second anonymous request, got %q", lastCookie)
	}
	mu.Unlock()
}

func TestConsoleGate_SignsInOnceForParallelRequests(t *testing.T) {
	var codeCalls atomic.Int32
	var loginCalls atomic.Int32

	consoleSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/login/code":
			codeCalls.Add(1)
			http.SetCookie(w, &http.Cookie{
				Name:   consoleTicketCookieName,
				Value:  "parallel-ticket",
				Path:   "/",
				Secure: true,
			})
			w.WriteHeader(http.StatusOK)
		case "/api/login/token":
			loginCalls.Add(1)
			ticket, err := r.Cookie(consoleTicketCookieName)
			if err != nil || ticket.Value != "parallel-ticket" {
				http.Error(w, "ticket required", http.StatusUnauthorized)
				return
			}
			time.Sleep(20 * time.Millisecond)
			http.SetCookie(w, &http.Cookie{
				Name:   consoleGateCookieName,
				Value:  "parallel-gate",
				Path:   "/",
				Secure: true,
			})
			w.WriteHeader(http.StatusOK)
		default:
			c, err := r.Cookie(consoleGateCookieName)
			if err != nil || c.Value != "parallel-gate" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer consoleSrv.Close()

	gt := newConsoleGateTransport(consoleSrv.URL, http.DefaultTransport)
	gt.signIn = func() (string, error) {
		return postConsoleGateLogin(context.Background(), http.DefaultTransport, consoleSrv.URL, "ABCDEFGHIJKLMNOP", "parallel-seed-tok")
	}
	client := &http.Client{Transport: gt}

	const workers = 20
	start := make(chan struct{})
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			req, err := http.NewRequest(http.MethodGet, consoleSrv.URL+"/api/queue", nil)
			if err != nil {
				errs[idx] = err
				return
			}
			req.Header.Set("X-Reviewer-Token", fmt.Sprintf("rev-tok-%d", idx))
			resp, err := client.Do(req)
			if err != nil {
				errs[idx] = err
				return
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				errs[idx] = fmt.Errorf("worker %d got HTTP %d", idx, resp.StatusCode)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("worker %d failed: %v", i, err)
		}
	}
	if codeCalls.Load() != 1 || loginCalls.Load() != 1 {
		t.Fatalf("expected exactly 1 sign-in across %d parallel requests, got code=%d token=%d", workers, codeCalls.Load(), loginCalls.Load())
	}
}

func TestConsoleGate_OldConsoleSendsRequestUnchanged(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusMethodNotAllowed} {
		t.Run(fmt.Sprintf("HTTP_%d", status), func(t *testing.T) {
			var loginCalls atomic.Int32
			var mu sync.Mutex
			var lastCookie string
			var lastToken string

			consoleSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/login/code" {
					loginCalls.Add(1)
					w.WriteHeader(status)
					return
				}
				if r.URL.Path == "/api/login/token" {
					t.Errorf("old console should stop after /api/login/code returned %d", status)
					w.WriteHeader(status)
					return
				}
				mu.Lock()
				lastCookie = r.Header.Get("Cookie")
				lastToken = r.Header.Get("X-Reviewer-Token")
				mu.Unlock()
				w.WriteHeader(http.StatusOK)
			}))
			defer consoleSrv.Close()

			gt := newConsoleGateTransport(consoleSrv.URL, http.DefaultTransport)
			gt.signIn = func() (string, error) {
				return postConsoleGateLogin(context.Background(), http.DefaultTransport, consoleSrv.URL, "ABCDEFGHIJKLMNOP", "old-console-seed")
			}
			client := &http.Client{Transport: gt}

			for i := range 2 {
				req, err := http.NewRequest(http.MethodGet, consoleSrv.URL+"/api/queue", nil)
				if err != nil {
					t.Fatalf("build request %d: %v", i, err)
				}
				req.Header.Set("X-Reviewer-Token", "rev-tok")
				resp, err := client.Do(req)
				if err != nil {
					t.Fatalf("request %d failed: %v", i, err)
				}
				_ = resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("request %d expected 200 OK, got %d", i, resp.StatusCode)
				}
				mu.Lock()
				gotCookie := lastCookie
				gotToken := lastToken
				mu.Unlock()
				if gotCookie != "" {
					t.Fatalf("request %d expected no Cookie header on old console, got %q", i, gotCookie)
				}
				if gotToken != "rev-tok" {
					t.Fatalf("request %d expected X-Reviewer-Token %q, got %q", i, "rev-tok", gotToken)
				}
			}

			if got := loginCalls.Load(); got != 1 {
				t.Fatalf("expected old console (%d) to be remembered after 1 probe, got %d", status, got)
			}
		})
	}
}

func TestConsoleGate_FailedSignInReturnsErrorAndRetries(t *testing.T) {
	var loginCalls atomic.Int32
	const seedCode = "ABCDEFGHIJKLMNOP"
	const seedSecret = "super-secret-gate-seed-token"

	consoleSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/login/code":
			http.SetCookie(w, &http.Cookie{
				Name:   consoleTicketCookieName,
				Value:  "retry-ticket",
				Path:   "/",
				Secure: true,
			})
			w.WriteHeader(http.StatusOK)
		case "/api/login/token":
			ticket, err := r.Cookie(consoleTicketCookieName)
			if err != nil || ticket.Value != "retry-ticket" {
				http.Error(w, "ticket required", http.StatusUnauthorized)
				return
			}
			if loginCalls.Add(1) == 1 {
				http.Error(w, "upstream down", http.StatusInternalServerError)
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name:   consoleGateCookieName,
				Value:  "recovered-gate",
				Path:   "/",
				Secure: true,
			})
			w.WriteHeader(http.StatusOK)
		default:
			c, err := r.Cookie(consoleGateCookieName)
			if err != nil || c.Value != "recovered-gate" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer consoleSrv.Close()

	gt := newConsoleGateTransport(consoleSrv.URL, http.DefaultTransport)
	gt.signIn = func() (string, error) {
		return postConsoleGateLogin(context.Background(), http.DefaultTransport, consoleSrv.URL, seedCode, seedSecret)
	}
	client := &http.Client{Transport: gt}

	// First request fails sign-in and surfaces status + console URL, never the token or code.
	req1, err := http.NewRequest(http.MethodGet, consoleSrv.URL+"/api/queue", nil)
	if err != nil {
		t.Fatalf("build request 1: %v", err)
	}
	req1.Header.Set("X-Reviewer-Token", "rev-tok")
	resp1, err := client.Do(req1)
	if err == nil {
		_ = resp1.Body.Close()
		t.Fatalf("expected error on failed sign-in, got status %d", resp1.StatusCode)
	}
	if !strings.Contains(err.Error(), "500") || !strings.Contains(err.Error(), consoleSrv.URL) {
		t.Fatalf("expected error to include status 500 and console URL %q, got: %v", consoleSrv.URL, err)
	}
	if strings.Contains(err.Error(), seedSecret) || strings.Contains(err.Error(), seedCode) {
		t.Fatalf("error leaked reviewer credentials: %v", err)
	}

	// Next request retries sign-in and succeeds.
	req2, err := http.NewRequest(http.MethodGet, consoleSrv.URL+"/api/queue", nil)
	if err != nil {
		t.Fatalf("build request 2: %v", err)
	}
	req2.Header.Set("X-Reviewer-Token", "rev-tok")
	resp2, err := client.Do(req2)
	if err != nil {
		t.Fatalf("expected retry to succeed, got error: %v", err)
	}
	_ = resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK after retry, got %d", resp2.StatusCode)
	}

	// Third request uses the cached cookie without signing in again.
	req3, err := http.NewRequest(http.MethodGet, consoleSrv.URL+"/api/queue", nil)
	if err != nil {
		t.Fatalf("build request 3: %v", err)
	}
	req3.Header.Set("X-Reviewer-Token", "rev-tok")
	resp3, err := client.Do(req3)
	if err != nil {
		t.Fatalf("third request failed: %v", err)
	}
	_ = resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK on cached request, got %d", resp3.StatusCode)
	}
	if got := loginCalls.Load(); got != 2 {
		t.Fatalf("expected 2 sign-in calls (1 failed + 1 succeeded), got %d", got)
	}
}

func TestConsoleGate_OriginalRequestNotModified(t *testing.T) {
	var mu sync.Mutex
	var gotGate string
	var gotTheme string

	consoleSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if c, err := r.Cookie(consoleGateCookieName); err == nil {
			gotGate = c.Value
		} else {
			gotGate = ""
		}
		if c, err := r.Cookie("theme"); err == nil {
			gotTheme = c.Value
		} else {
			gotTheme = ""
		}
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer consoleSrv.Close()

	gt := newConsoleGateTransport(consoleSrv.URL, http.DefaultTransport)
	gt.signIn = func() (string, error) {
		return "gate-clone-val", nil
	}

	// Case 1: request with an existing unrelated cookie.
	req1, err := http.NewRequest(http.MethodGet, consoleSrv.URL+"/api/queue", nil)
	if err != nil {
		t.Fatalf("build request 1: %v", err)
	}
	req1.Header.Set("X-Reviewer-Token", "rev-tok")
	req1.AddCookie(&http.Cookie{Name: "theme", Value: "dark"})

	resp1, err := gt.RoundTrip(req1)
	if err != nil {
		t.Fatalf("RoundTrip 1 failed: %v", err)
	}
	_ = resp1.Body.Close()

	mu.Lock()
	if gotGate != "gate-clone-val" || gotTheme != "dark" {
		t.Fatalf("server expected gate=%q theme=%q, got gate=%q theme=%q", "gate-clone-val", "dark", gotGate, gotTheme)
	}
	mu.Unlock()

	if _, err := req1.Cookie(consoleGateCookieName); !errors.Is(err, http.ErrNoCookie) {
		t.Fatalf("original request 1 was modified with gate cookie (err=%v)", err)
	}
	if vals := req1.Header.Values("Cookie"); len(vals) != 1 || vals[0] != "theme=dark" {
		t.Fatalf("original request 1 Cookie header changed: %v", vals)
	}

	// Case 2: request with no Cookie header at all.
	req2, err := http.NewRequest(http.MethodGet, consoleSrv.URL+"/api/queue", nil)
	if err != nil {
		t.Fatalf("build request 2: %v", err)
	}
	req2.Header.Set("X-Reviewer-Token", "rev-tok")

	resp2, err := gt.RoundTrip(req2)
	if err != nil {
		t.Fatalf("RoundTrip 2 failed: %v", err)
	}
	_ = resp2.Body.Close()

	if vals := req2.Header.Values("Cookie"); len(vals) != 0 {
		t.Fatalf("original request 2 gained Cookie header: %v", vals)
	}
}

func TestConsoleGate_ConnectConsoleWSPassesCookie(t *testing.T) {
	var mu sync.Mutex
	var gotWSCookie string

	upgrader := websocket.Upgrader{
		Subprotocols: []string{"kyc-console-auth"},
		CheckOrigin:  func(r *http.Request) bool { return true },
	}

	consoleSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/login/code":
			http.SetCookie(w, &http.Cookie{
				Name:   consoleTicketCookieName,
				Value:  "ws-ticket",
				Path:   "/",
				Secure: true,
			})
			w.WriteHeader(http.StatusOK)
		case "/api/login/token":
			ticket, err := r.Cookie(consoleTicketCookieName)
			if err != nil || ticket.Value != "ws-ticket" {
				http.Error(w, "ticket required", http.StatusUnauthorized)
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name:   consoleGateCookieName,
				Value:  "ws-gate-val",
				Path:   "/",
				Secure: true,
			})
			w.WriteHeader(http.StatusOK)
		case "/api/chat/ws":
			c, err := r.Cookie(consoleGateCookieName)
			if err != nil || c.Value != "ws-gate-val" {
				http.Error(w, "gate required", http.StatusUnauthorized)
				return
			}
			mu.Lock()
			gotWSCookie = c.Value
			mu.Unlock()
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer consoleSrv.Close()

	prevTransport := http.DefaultClient.Transport
	defer func() { http.DefaultClient.Transport = prevTransport }()

	gt := newConsoleGateTransport(consoleSrv.URL, http.DefaultTransport)
	gt.signIn = func() (string, error) {
		return postConsoleGateLogin(context.Background(), http.DefaultTransport, consoleSrv.URL, "ABCDEFGHIJKLMNOP", "ws-seed-tok")
	}
	http.DefaultClient.Transport = gt

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ws, err := ConnectConsoleWS(ctx, consoleSrv.URL, "rev-tok")
	if err != nil {
		t.Fatalf("ConnectConsoleWS failed: %v", err)
	}
	ws.Close()

	mu.Lock()
	got := gotWSCookie
	mu.Unlock()
	if got != "ws-gate-val" {
		t.Fatalf("expected WS handshake to receive gate cookie %q, got %q", "ws-gate-val", got)
	}
}
