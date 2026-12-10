package tlsutil

import (
	"crypto/tls"
	"net/http"
)

// CallerChatService is the certificate name (first DNS SAN) of the chat
// service. The weft chat port calls auth, user and notification with this
// certificate and no X-Internal-Token, so the routes it calls accept it.
const CallerChatService = "chat-service"

// PeerName returns the verified client certificate's name: its first DNS SAN,
// else its Common Name. It is "" when the connection is not TLS or the client
// presented no certificate the server verified, so an unauthenticated caller
// never gets a name. It is the same rule weft's tlsx.PeerName uses, and every
// certificate in infrastructure/certs has its service name as first DNS SAN.
func PeerName(cs *tls.ConnectionState) string {
	if cs == nil || len(cs.VerifiedChains) == 0 || len(cs.VerifiedChains[0]) == 0 {
		return ""
	}
	leaf := cs.VerifiedChains[0][0]
	if len(leaf.DNSNames) > 0 {
		return leaf.DNSNames[0]
	}
	return leaf.Subject.CommonName
}

// PeerIs reports whether r came over mTLS with a verified client certificate
// named one of names. An empty list or an unverified caller is false.
func PeerIs(r *http.Request, names ...string) bool {
	if r == nil {
		return false
	}
	peer := PeerName(r.TLS)
	if peer == "" {
		return false
	}
	for _, n := range names {
		if n != "" && peer == n {
			return true
		}
	}
	return false
}
