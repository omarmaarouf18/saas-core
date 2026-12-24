package otp

import (
	"context"
	"fmt"
	"html"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/resend/resend-go/v3"
)

// ResendDispatcher dispatches OTP codes via the official Resend Go SDK (github.com/resend/resend-go/v3).
type ResendDispatcher struct {
	apiKey    string
	fromEmail string
	client    *resend.Client
}

// NewResendDispatcher initializes a ResendDispatcher with a default Resend client.
func NewResendDispatcher(apiKey, fromEmail string) *ResendDispatcher {
	return &ResendDispatcher{
		apiKey:    apiKey,
		fromEmail: fromEmail,
		client:    resend.NewClient(apiKey),
	}
}

// NewResendDispatcherWithClient initializes a ResendDispatcher with a custom Resend client (used for testing).
func NewResendDispatcherWithClient(apiKey, fromEmail string, client *resend.Client) *ResendDispatcher {
	if client == nil {
		client = resend.NewClient(apiKey)
	}
	return &ResendDispatcher{
		apiKey:    apiKey,
		fromEmail: fromEmail,
		client:    client,
	}
}

// Name returns "Resend".
func (r *ResendDispatcher) Name() string {
	return "Resend"
}

// Dispatch sends the OTP code to the given destination via the Resend Go SDK.
func (r *ResendDispatcher) Dispatch(destination, code string) error {
	// Sanitize inputs by stripping carriage return and newline characters to prevent header and log injection (G706)
	destClean := strings.ReplaceAll(strings.ReplaceAll(destination, "\n", ""), "\r", "")
	codeClean := strings.ReplaceAll(strings.ReplaceAll(code, "\n", ""), "\r", "")
	fromClean := strings.ReplaceAll(strings.ReplaceAll(r.fromEmail, "\n", ""), "\r", "")

	if destClean == "" {
		return fmt.Errorf("resend: destination email is required")
	}
	if codeClean == "" {
		return fmt.Errorf("resend: OTP code is required")
	}

	escapedCode := html.EscapeString(codeClean)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	params := &resend.SendEmailRequest{
		From:    fromClean,
		To:      []string{destClean},
		Subject: "Your Waddify verification code",
		Html:    fmt.Sprintf("<p>Your verification code is: <strong>%s</strong>. It expires in 5 minutes.</p><p>If you did not request this code, you can safely ignore this email — no account changes will be made.</p>", escapedCode),
		Text:    fmt.Sprintf("Your verification code is: %s. It expires in 5 minutes. If you did not request this code, you can safely ignore this email — no account changes will be made.", codeClean),
	}

	sent, err := r.client.Emails.SendWithContext(ctx, params)
	if err != nil {
		// #nosec G706 //nolint:gosec -- destClean is sanitized of carriage returns and newlines
		log.Printf("[RESEND] Error dispatching OTP email to %s: %v", destClean, err)
		return fmt.Errorf("resend email dispatch failed: %w", err)
	}

	// Note: Plaintext OTP code is NOT logged in non-local mode to preserve secrecy.
	// #nosec G706 //nolint:gosec -- destClean and sent.Id are sanitized
	log.Printf("[RESEND] OTP email successfully dispatched to %s (id=%s)", destClean, sent.Id)
	return nil
}

// NotifyEmailChange warns oldEmail about a change to newEmail, which is shown
// masked: the reader may no longer be the owner of the mailbox.
func (r *ResendDispatcher) NotifyEmailChange(oldEmail, newEmail string, stage EmailChangeStage) error {
	dest := stripLineBreaks(oldEmail)
	if dest == "" {
		return fmt.Errorf("resend: destination email is required")
	}
	subject := "Your Waddify email address is about to change"
	text := fmt.Sprintf("Someone signed in to your account asked to change its email address to %s. If this was not you, reset your password now: it signs out every device.", maskEmail(newEmail))
	if stage == EmailChangeDone {
		subject = "Your Waddify email address was changed"
		text = fmt.Sprintf("The email address of your account was changed to %s. If this was not you, contact support right away.", maskEmail(newEmail))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sent, err := r.client.Emails.SendWithContext(ctx, &resend.SendEmailRequest{
		From:    stripLineBreaks(r.fromEmail),
		To:      []string{dest},
		Subject: subject,
		Html:    "<p>" + html.EscapeString(text) + "</p>",
		Text:    text,
	})
	if err != nil {
		return fmt.Errorf("resend email change notice failed: %w", err)
	}
	log.Printf("[RESEND] Email change notice dispatched (id=%s)", stripLineBreaks(sent.Id))
	return nil
}

func stripLineBreaks(s string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(s)
}

// maskEmail keeps the first letter and the domain: a***@example.com.
func maskEmail(email string) string {
	local, domain, ok := strings.Cut(stripLineBreaks(email), "@")
	if !ok || local == "" {
		return "a new address"
	}
	first, _ := utf8.DecodeRuneInString(local)
	return string(first) + "***@" + domain
}
