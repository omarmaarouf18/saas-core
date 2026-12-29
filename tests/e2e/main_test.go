package e2e

import (
	"net/http"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	http.DefaultClient.Transport = newConsoleGateTransport(defaultConsoleURL(), http.DefaultTransport)
	os.Exit(m.Run())
}
