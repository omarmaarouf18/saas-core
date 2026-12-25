package handlers

import (
	"net/http"

	"github.com/project/shared/infra/handlerutil"
)

// Stable client error codes that handlerutil does not define.
const (
	errCodeNotFound     = "not_found"
	errCodeRoleMismatch = "role_mismatch"
)

// writeRoleMismatch answers a valid token whose role may not call the
// endpoint. The token's role and the allowed roles are only logged.
func writeRoleMismatch(w http.ResponseWriter, r *http.Request, err error) {
	handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, errCodeRoleMismatch, "role mismatch", err)
}
