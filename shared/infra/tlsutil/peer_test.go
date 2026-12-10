package tlsutil

import (
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"net/http/httptest"
	"testing"
)

func withPeer(cert *x509.Certificate, verified bool) *tls.ConnectionState {
	cs := &tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}}
	if verified {
		cs.VerifiedChains = [][]*x509.Certificate{{cert}}
	}
	return cs
}

func TestPeerIs(t *testing.T) {
	chat := &x509.Certificate{DNSNames: []string{"chat-service", "localhost"}, Subject: pkix.Name{CommonName: "ignored"}}
	cnOnly := &x509.Certificate{Subject: pkix.Name{CommonName: "chat-service"}}
	gateway := &x509.Certificate{DNSNames: []string{"api-gateway"}}
	cases := []struct {
		name string
		tls  *tls.ConnectionState
		want bool
	}{
		{"verified chat-service", withPeer(chat, true), true},
		{"common name fallback", withPeer(cnOnly, true), true},
		{"other service", withPeer(gateway, true), false},
		{"presented but not verified", withPeer(chat, false), false},
		{"plain HTTP", nil, false},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/auth/user", nil)
		r.TLS = c.tls
		if got := PeerIs(r, CallerChatService); got != c.want {
			t.Errorf("%s: PeerIs = %v, want %v", c.name, got, c.want)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.TLS = withPeer(chat, true)
	if PeerIs(r) || PeerIs(r, "") || PeerIs(nil, CallerChatService) {
		t.Error("an empty allow list or nil request matched")
	}
	if got := PeerName(withPeer(chat, true)); got != "chat-service" {
		t.Errorf("PeerName = %q", got)
	}
}
