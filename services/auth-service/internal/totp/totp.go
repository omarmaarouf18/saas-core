// Package totp makes and checks the six-digit codes of authenticator apps
// (RFC 6238: HMAC-SHA-1, 30 seconds, the only settings every app supports).
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- what authenticator apps use; HMAC-SHA-1 is sound here
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"time"
)

const (
	period = 30 // seconds
	// skew is how many periods a phone's clock may be off, either way.
	skew = 1
)

var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret returns a random 160-bit secret in the form apps take.
func NewSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("totp: random secret: %w", err)
	}
	return encoding.EncodeToString(b), nil
}

// URI is what the QR code of an authenticator app holds.
func URI(issuer, account, secret string) string {
	return "otpauth://totp/" + url.PathEscape(issuer) + ":" + url.PathEscape(account) +
		"?secret=" + secret + "&issuer=" + url.PathEscape(issuer)
}

// Code returns the code of secret for the period step.
func Code(secret string, step int64) (string, error) {
	key, err := encoding.DecodeString(secret)
	if err != nil {
		return "", fmt.Errorf("totp: decode secret: %w", err)
	}
	mac := hmac.New(sha1.New, key)
	_ = binary.Write(mac, binary.BigEndian, step) // a hash never fails
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0F
	n := binary.BigEndian.Uint32(sum[offset:]) & 0x7FFFFFFF
	return fmt.Sprintf("%06d", n%1_000_000), nil
}

// Step returns the period now is in.
func Step(now time.Time) int64 { return now.Unix() / period }

// Check reports whether code is right around now, and the period it is of. The
// caller refuses a period it has already accepted, so that a code works once.
func Check(secret, code string, now time.Time) (step int64, ok bool, err error) {
	return CheckLate(secret, code, now, 0)
}

// CheckLate is Check for a code that needed up to late to get here, such as
// one that was read out over the phone.
func CheckLate(secret, code string, now time.Time, late time.Duration) (step int64, ok bool, err error) {
	for s := Step(now.Add(-late)) - skew; s <= Step(now)+skew; s++ {
		want, err := Code(secret, s)
		if err != nil {
			return 0, false, err
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			step, ok = s, true
		}
	}
	return step, ok, nil
}
