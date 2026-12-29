// Package enroll makes what a console staff member signs in with: a token and,
// with it, the secret of an authenticator app. The console's team page and the
// onboard-reviewer command share it.
package enroll

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"fmt"
	"strings"
	"time"

	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/qr"
	"github.com/project/auth-service/internal/store"
	"github.com/project/auth-service/internal/totp"
	"github.com/project/shared/infra/jwtutil"
)

// issuer is the name the app shows above the code.
const issuer = "Waddify"

// codeDelay is how long a code may take from the member's phone to the admin
// who enters it.
const codeDelay = time.Minute

// Credentials are shown once and never stored readable.
type Credentials struct {
	ID     string // of the reviewer
	Token  string
	Secret string
}

// New makes the credentials of the reviewer id.
func New(id string) (Credentials, error) {
	token, err := jwtutil.GenerateSecureToken()
	if err != nil {
		return Credentials{}, fmt.Errorf("enroll: generate token: %w", err)
	}
	secret, err := totp.NewSecret()
	if err != nil {
		return Credentials{}, fmt.Errorf("enroll: generate app secret: %w", err)
	}
	return Credentials{ID: id, Token: token, Secret: secret}, nil
}

// QR is what the authenticator app scans.
func (c Credentials) QR() (qr.Code, error) {
	return qr.Encode(totp.URI(issuer, c.ID, c.Secret))
}

// Register checks a code that the reviewer's app showed and registers the app.
// It reports false for a wrong or old code, and when rev is out of date.
func Register(ctx context.Context, s *store.MongoDB, rev *models.Reviewer, code string, now time.Time) (bool, error) {
	secret, err := s.AppSecret(rev)
	if err != nil {
		return false, err
	}
	step, ok, err := totp.CheckLate(secret, Digits(code), now, codeDelay)
	if err != nil || !ok {
		return false, err
	}
	return s.RegisterApp(ctx, rev, step, now)
}

// Digits drops the spaces that apps show and people type inside a code.
func Digits(code string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' {
			return -1
		}
		return r
	}, code)
}

// backupCodeLength in base32 digits is 80 bits: nobody can guess one, so they
// are stored as plain digests.
const backupCodeLength = 16

// NewBackupCodes returns n codes in the form ParseBackupCode gives.
func NewBackupCodes(n int) ([]string, error) {
	codes := make([]string, n)
	for i := range codes {
		b := make([]byte, backupCodeLength*5/8)
		if _, err := rand.Read(b); err != nil {
			return nil, fmt.Errorf("enroll: generate backup code: %w", err)
		}
		codes[i] = base32.StdEncoding.EncodeToString(b)
	}
	return codes, nil
}

// ShowBackupCode groups a code for reading.
func ShowBackupCode(code string) string {
	return code[:4] + "-" + code[4:8] + "-" + code[8:12] + "-" + code[12:]
}

// ParseBackupCode returns text as a backup code, or false when it cannot be
// one.
func ParseBackupCode(text string) (string, bool) {
	code := strings.ToUpper(Digits(text))
	if len(code) != backupCodeLength {
		return "", false
	}
	_, err := base32.StdEncoding.DecodeString(code)
	return code, err == nil
}
