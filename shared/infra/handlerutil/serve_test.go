package handlerutil

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

type servedFixture struct {
	url  string
	stop context.CancelFunc
	done chan error
}

func startServe(t *testing.T, drain time.Duration, build func(*http.Server) http.Handler) servedFixture {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{ReadHeaderTimeout: time.Second}
	server.Handler = build(server)
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	f := servedFixture{url: "http://" + ln.Addr().String(), stop: stop, done: make(chan error, 1)}
	go func() { f.done <- serve(ctx, server, drain, func() error { return server.Serve(ln) }) }()
	return f
}

func (f servedFixture) waitStopped(t *testing.T, within time.Duration) {
	t.Helper()
	select {
	case err := <-f.done:
		if err != nil {
			t.Fatalf("serve returned %v, want nil", err)
		}
	case <-time.After(within):
		t.Fatalf("serve did not return within %v", within)
	}
}

func TestServe_WaitsForRequestInFlight(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	f := startServe(t, 5*time.Second, func(*http.Server) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			close(started)
			<-release
			_, _ = io.WriteString(w, "saved")
		})
	})

	type answer struct {
		body string
		err  error
	}
	got := make(chan answer, 1)
	go func() {
		resp, err := http.Get(f.url)
		if err != nil {
			got <- answer{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		got <- answer{string(b), err}
	}()

	<-started
	f.stop()
	select {
	case <-f.done:
		t.Fatal("serve returned while a request was in flight")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if a := <-got; a.err != nil || a.body != "saved" {
		t.Fatalf("request in flight got %q, %v", a.body, a.err)
	}
	f.waitStopped(t, 3*time.Second)
}

func TestServe_StopsWaitingAfterDrainTimeout(t *testing.T) {
	started := make(chan struct{})
	f := startServe(t, 50*time.Millisecond, func(*http.Server) http.Handler {
		return http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			close(started)
			<-r.Context().Done()
		})
	})
	go func() {
		if resp, err := http.Get(f.url); err == nil {
			_ = resp.Body.Close()
		}
	}()
	<-started
	f.stop()
	f.waitStopped(t, 3*time.Second)
}

func TestServe_ReturnsListenError(t *testing.T) {
	want := errors.New("address in use")
	err := serve(context.Background(), &http.Server{ReadHeaderTimeout: time.Second}, time.Second, func() error { return want })
	if !errors.Is(err, want) {
		t.Fatalf("serve returned %v, want %v", err, want)
	}
}

func TestBreakOnShutdown_BreaksOpenStream(t *testing.T) {
	f := startServe(t, 30*time.Second, func(s *http.Server) http.Handler {
		return BreakOnShutdown(s, "/stream", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, "x")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}))
	})
	resp, err := http.Get(f.url + "/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if _, err := io.ReadFull(resp.Body, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}

	f.stop()
	if _, err := io.ReadAll(resp.Body); err == nil {
		t.Error("the stream ended normally; older apps would not reconnect")
	}
	f.waitStopped(t, 5*time.Second)
}
