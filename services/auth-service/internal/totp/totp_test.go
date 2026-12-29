package totp

import (
	"testing"
	"time"
)

// The RFC 6238 test secret "12345678901234567890".
const rfcSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

func TestCode_RFC6238(t *testing.T) {
	for unix, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471",
		1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		if got, err := Code(rfcSecret, Step(time.Unix(unix, 0))); err != nil || got != want {
			t.Errorf("at %d: %q %v, want %q", unix, got, err, want)
		}
	}
}

func TestCheck_ClockSkew(t *testing.T) {
	now := time.Unix(1234567890, 0)
	for shift, want := range map[int64]bool{-2: false, -1: true, 0: true, 1: true, 2: false} {
		code, err := Code(rfcSecret, Step(now)+shift)
		if err != nil {
			t.Fatal(err)
		}
		step, ok, err := Check(rfcSecret, code, now)
		if err != nil || ok != want || ok && step != Step(now)+shift {
			t.Errorf("a code %d periods away: step %d, %v, %v", shift, step, ok, err)
		}
	}
	for _, code := range []string{"", "5924", "0059240"} {
		if _, ok, _ := Check(rfcSecret, code, now); ok {
			t.Errorf("%q was accepted", code)
		}
	}
}

func TestCheckLate(t *testing.T) {
	now := time.Unix(1234567890, 0) // the start of a period
	for shift, want := range map[int64]bool{-4: false, -3: true, 0: true, 1: true, 2: false} {
		code, err := Code(rfcSecret, Step(now)+shift)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok, err := CheckLate(rfcSecret, code, now, time.Minute); err != nil || ok != want {
			t.Errorf("a code %d periods away: %v, %v", shift, ok, err)
		}
	}
}

func TestNewSecretAndURI(t *testing.T) {
	a, err := NewSecret()
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := NewSecret(); len(a) != 32 || a == b {
		t.Errorf("secrets %q and %q", a, b)
	}
	want := "otpauth://totp/Waddify%20Console:sara_1?secret=ABC&issuer=Waddify%20Console"
	if got := URI("Waddify Console", "sara_1", "ABC"); got != want {
		t.Errorf("URI = %q", got)
	}
}
