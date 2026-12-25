package handlers

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/project/shared/infra/handlerutil"
)

const (
	maxAccountEraseBodyBytes = 256 << 10
	maxAccountEraseUsers     = 1000
)

// EraseAccount deletes the notifications of deleted accounts (issue #61).
//
// POST /notifications/internal/account/erase
// Accepts: { "user_ids": ["..."], "contacts": ["email or phone", ...] }
//
// Only auth-service calls it, when the waiting time of a deletion is over. It
// is safe to repeat.
func (n *Notification) EraseAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed, use POST"})
		return
	}
	if n.internalServiceToken == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(n.internalServiceToken)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized internal token"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxAccountEraseBodyBytes)
	var req struct {
		UserIDs  []string `json:"user_ids"`
		Contacts []string `json:"contacts"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if len(req.UserIDs) == 0 || len(req.UserIDs) > maxAccountEraseUsers {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("user_ids must hold 1 to %d ids", maxAccountEraseUsers)})
		return
	}
	for _, v := range append(append([]string{}, req.UserIDs...), req.Contacts...) {
		if strings.TrimSpace(v) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user_ids and contacts must not contain empty values"})
			return
		}
	}

	if !storeUsable(n.store) {
		handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "notification store unavailable", nil)
		return
	}
	if err := n.store.EraseAccountData(r.Context(), req.UserIDs, req.Contacts); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to erase account data", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "erased"})
}
