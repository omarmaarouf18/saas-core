package testmongo

import (
	"testing"
)

// unreachable is a port nothing listens on, so it fails without a database.
const unreachable = "mongodb://127.0.0.1:59999/?serverSelectionTimeoutMS=200"

func TestResolve_ExplicitAddressNeverFallsBack(t *testing.T) {
	good := URI(t)
	if got, err := resolve(unreachable, []string{good}); err == nil {
		t.Fatalf("expected an error for an unusable explicit address, got %q", got)
	}
}

func TestResolve_FallsBackToTheFirstUsableAddress(t *testing.T) {
	good := URI(t)
	got, err := resolve("", []string{unreachable, good})
	if err != nil {
		t.Fatalf("expected the usable fallback, got error: %v", err)
	}
	if got != good {
		t.Errorf("resolve picked an address other than the usable fallback")
	}
}

func TestResolve_ErrorsWhenNothingIsUsable(t *testing.T) {
	if got, err := resolve("", []string{unreachable, unreachable}); err == nil {
		t.Fatalf("expected an error, got %q", got)
	}
}
