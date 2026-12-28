package main

import (
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// countingUpstream is a TLS backend that counts the connections opened to it.
func countingUpstream(t *testing.T) (url string, opened *atomic.Int64) {
	t.Helper()
	opened = new(atomic.Int64)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(2 * time.Millisecond)
		_, _ = io.WriteString(w, "ok")
	}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			opened.Add(1)
		}
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv.URL, opened
}

func testUpstreamTransport(t *testing.T) *http.Transport {
	t.Helper()
	// #nosec G402 -- the test server has a self-signed certificate
	transport := newUpstreamTransport(&tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12})
	t.Cleanup(transport.CloseIdleConnections)
	return transport
}

func fetch(t *testing.T, client *http.Client, url string) {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Errorf("GET: %v", err)
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
}

// The gateway sends every request to a handful of hosts. A burst must leave
// its connections open for the next one instead of paying a TLS handshake for
// nearly every request.
func TestUpstreamTransport_ReusesConnectionsBetweenBursts(t *testing.T) {
	url, opened := countingUpstream(t)
	client := &http.Client{Transport: testUpstreamTransport(t)}
	const parallel, bursts = 20, 10
	for range bursts {
		var wg sync.WaitGroup
		for range parallel {
			wg.Go(func() { fetch(t, client, url) })
		}
		wg.Wait()
	}
	n := opened.Load()
	t.Logf("%d requests opened %d connections", parallel*bursts, n)
	if n > 3*parallel {
		t.Errorf("%d requests in bursts of %d opened %d connections, want at most %d", parallel*bursts, parallel, n, 3*parallel)
	}
}
