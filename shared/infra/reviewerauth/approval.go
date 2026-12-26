package reviewerauth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/project/shared/infra/handlerutil"
)

// Codes of the 409 answers to an action that takes two admins (ADR-0033).
const (
	// ErrCodeApprovalRequired: nothing happened yet, and `request_id` now
	// waits for another admin.
	ErrCodeApprovalRequired = "approval_required"
	// ErrCodeApprovalInvalid: the approval is missing, used, expired, the
	// caller's own, or for something else.
	ErrCodeApprovalInvalid = "approval_invalid"
)

// Approval describes an action that takes two admins.
type Approval struct {
	// Action is the action's admin audit name.
	Action     string `json:"action"`
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	Reason     string `json:"reason"`
	// RequestID is the other admin's request this call approves, "" when the
	// call is the first one.
	RequestID string `json:"request_id"`
	// Params is everything that decides what the action does, under the names
	// the action's own endpoint takes: the approving admin's console sends
	// them back to it.
	Params any `json:"params"`
}

// RequireSecondAdmin reports whether the action may go ahead: r approves
// another admin's request for exactly this, or no other admin can sign in.
// Otherwise it has answered, and the action waits as a request. r must be an
// authenticated admin's. Call it last, right before the action: a true result
// uses the request up.
func (v Verifier) RequireSecondAdmin(w http.ResponseWriter, r *http.Request, a Approval) bool {
	verdict, err := v.askSecondAdmin(r, a)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "Authentication service is temporarily unavailable. Please try again later.", err)
		return false
	}
	return verdict.Proceed(w)
}

func (v Verifier) askSecondAdmin(r *http.Request, a Approval) (*ApprovalVerdict, error) {
	body, err := json.Marshal(a)
	if err != nil {
		return nil, fmt.Errorf("encode approval: %w", err)
	}
	// #nosec G704 //nolint:gosec -- the URL is built from trusted internal config
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, strings.TrimSuffix(v.AuthServiceURL, "/")+"/admin/approvals/guard", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(InternalTokenHeader, v.InternalToken)
	req.Header.Set(ReviewerTokenHeader, r.Header.Get(ReviewerTokenHeader))
	if ip := r.Header.Get(ConsoleClientIPHeader); ip != "" {
		req.Header.Set(ConsoleClientIPHeader, ip)
	}
	resp, err := v.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("reach auth-service: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("approval guard status %d", resp.StatusCode)
	}
	var verdict ApprovalVerdict
	if err := json.NewDecoder(resp.Body).Decode(&verdict); err != nil {
		return nil, fmt.Errorf("decode approval verdict: %w", err)
	}
	return &verdict, nil
}

// ApprovalVerdict is auth-service's answer about an Approval. The zero value
// refuses.
type ApprovalVerdict struct {
	Allowed bool `json:"allowed"`
	// WaitingID is the request that waits for another admin.
	WaitingID string `json:"waiting_id,omitempty"`
}

// Proceed reports whether the action may go ahead; when not, it answers.
func (v ApprovalVerdict) Proceed(w http.ResponseWriter) bool {
	if v.Allowed {
		return true
	}
	code, message := ErrCodeApprovalInvalid, "this request is not waiting for your approval, or it asks for something else"
	if v.WaitingID != "" {
		code, message = ErrCodeApprovalRequired, "another admin has to approve this first"
	}
	handlerutil.WriteJSON(w, http.StatusConflict, map[string]string{
		"error": code, "code": code, "message": message, "request_id": v.WaitingID,
	})
	return false
}
