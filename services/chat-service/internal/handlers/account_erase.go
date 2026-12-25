package handlers

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/storage"
)

const (
	maxAccountEraseBodyBytes = 256 << 10
	maxAccountEraseUsers     = 1000
)

// EraseAccount deletes the chat messages, support tickets and attachments of deleted accounts (issue #61).
//
// POST /chat/internal/account/erase
// Accepts: { "user_ids": ["..."] }
//
// Only auth-service calls it, when the waiting time of a deletion is over. It
// is safe to repeat.
func (c *Chat) EraseAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed, use POST"})
		return
	}
	if c.internalServiceToken == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(c.internalServiceToken)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized internal token"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxAccountEraseBodyBytes)
	var req struct {
		UserIDs []string `json:"user_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if len(req.UserIDs) == 0 || len(req.UserIDs) > maxAccountEraseUsers {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("user_ids must hold 1 to %d ids", maxAccountEraseUsers)})
		return
	}
	for _, id := range req.UserIDs {
		if strings.TrimSpace(id) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user_ids must not contain empty ids"})
			return
		}
	}

	ctx := r.Context()
	keys, err := c.store.AccountAttachmentKeys(ctx, req.UserIDs)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to erase account data", err)
		return
	}
	if len(keys) > 0 {
		// The messages hold the only reference to the files, so they stay
		// until every file is gone.
		deleter, ok := c.storage.(storage.Deleter)
		if !ok {
			writeAttachmentStorageUnavailable(w, r)
			return
		}
		for _, key := range keys {
			if err := deleter.Delete(ctx, key); err != nil {
				handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to erase account data", err)
				return
			}
		}
	}
	if err := c.store.EraseAccountData(ctx, req.UserIDs); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to erase account data", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "erased"})
}
