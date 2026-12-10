package handlers

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/project/notification-service/internal/config"
	"github.com/project/notification-service/internal/hub"
)

// peerTLS is the connection state of a caller whose client certificate the
// server verified, named by its first DNS SAN like infrastructure/certs.
func peerTLS(name string) *tls.ConnectionState {
	cert := &x509.Certificate{DNSNames: []string{name}}
	return &tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}, VerifiedChains: [][]*x509.Certificate{{cert}}}
}

// CHAT-WEFT: the weft chat service posts /notifications/send with its mTLS
// certificate and no X-Internal-Token. A verified chat-service certificate
// passes the internal check (the request then reaches the rate limiter,
// which answers 503 here because Redis is absent); every other caller
// without the token is 401.
func TestSend_ChatServiceCertificateStandsInForInternalToken(t *testing.T) {
	n := NewNotification(hub.NewSSEHub(), nil, &config.Config{
		AuthServiceURL:       "http://localhost:3002",
		AllowedOrigin:        "http://localhost:3000",
		InternalServiceToken: "0123456789abcdef0123456789abcdef",
	}, nil)
	send := func(state *tls.ConnectionState) int {
		req := newSendRequest(t, "")
		req.TLS = state
		rec := httptest.NewRecorder()
		n.Send(rec, req)
		return rec.Code
	}
	if code := send(peerTLS("chat-service")); code != http.StatusServiceUnavailable {
		t.Fatalf("chat-service certificate: %d, want past the internal check (503 from the limiter)", code)
	}
	unverified := peerTLS("chat-service")
	unverified.VerifiedChains = nil
	for name, state := range map[string]*tls.ConnectionState{
		"api-gateway certificate":  peerTLS("api-gateway"),
		"user-service certificate": peerTLS("user-service"),
		"unverified certificate":   unverified,
		"no TLS":                   nil,
	} {
		if code := send(state); code != http.StatusUnauthorized {
			t.Errorf("%s: %d, want 401", name, code)
		}
	}
}
