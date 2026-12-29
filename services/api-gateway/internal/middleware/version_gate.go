package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/project/gateway/internal/version"
)

// opensWithoutVersion are the calls the apps make outside their API client: the
// web socket, the image view and the live notification stream.
var opensWithoutVersion = map[string]bool{
	"/api/v1/chat/ws":               true,
	"/api/v1/chat/attachments/view": true,
	"/api/v1/notifications/stream":  true,
}

type upgradeRequiredResponse struct {
	Error          string `json:"error"`
	Message        string `json:"message"`
	MinimumVersion string `json:"minimum_version"`
	LatestVersion  string `json:"latest_version"`
	CurrentVersion string `json:"current_version,omitempty"`
	DownloadURL    string `json:"download_url"`
}

func writeUpgradeRequired(w http.ResponseWriter, vConfig version.PlatformVersions, client, message, currentVersion string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUpgradeRequired) // HTTP 426
	// #nosec G705 //nolint:gosec -- application/json response; encoding/json escapes HTML
	_ = json.NewEncoder(w).Encode(upgradeRequiredResponse{
		Error:          "app_update_required",
		Message:        message,
		MinimumVersion: vConfig.MinimumSupportedVersion,
		LatestVersion:  vConfig.LatestVersion,
		CurrentVersion: currentVersion,
		DownloadURL:    vConfig.DownloadURLFor(client),
	})
}

// VersionGate is a middleware that enforces app minimum supported version policies on incoming client requests.
func VersionGate(vStore *version.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := r.URL.Path

			// Bypass version gate for health checks, admin endpoints, and exact root
			if path == "/health" || path == "/health/internal" || path == "/" || strings.HasPrefix(path, "/api/v1/admin/version-config") {
				next.ServeHTTP(w, r)
				return
			}

			// Staff console (/admin/version) and auth-service (/admin/internal/audit)
			// do not send X-App-Version; gating /admin would lock out turning
			// enforcement off. These routes keep their own mTLS and token checks.
			if path == "/admin" || strings.HasPrefix(path, "/admin/") {
				next.ServeHTTP(w, r)
				return
			}

			clientVerStr := r.Header.Get("X-App-Version")

			// Current apps open these without X-App-Version. Each keeps its own token
			// check in its service.
			if clientVerStr == "" && opensWithoutVersion[path] {
				next.ServeHTTP(w, r)
				return
			}

			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()

			vConfig, err := vStore.GetConfig(ctx)
			if err != nil {
				// On store error, allow traffic through to avoid blocking production on db failures
				next.ServeHTTP(w, r)
				return
			}

			client := r.Header.Get("X-App-Client")

			// Rollout Policy for Missing Header:
			// If X-App-Version is missing and enforce_minimum_version is false, allow request through during rollout grace period.
			if clientVerStr == "" {
				if !vConfig.EnforceMinimumVersion {
					next.ServeHTTP(w, r)
					return
				}
				writeUpgradeRequired(w, vConfig, client, "X-App-Version header is required", "")
				return
			}

			clientVer, err := version.ParseSemVer(clientVerStr)
			if err != nil {
				// If header present but unparseable, reject if enforcing
				if vConfig.EnforceMinimumVersion {
					writeUpgradeRequired(w, vConfig, client, "Invalid X-App-Version header format", clientVerStr)
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			minVer, err := version.ParseSemVer(vConfig.MinimumSupportedVersion)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}

			// If client version is below minimum supported version AND enforcement is enabled
			if clientVer.LessThan(minVer) && vConfig.EnforceMinimumVersion {
				writeUpgradeRequired(w, vConfig, client, "This version of Waddify no longer works. Install the new app, then delete the old one.", clientVerStr)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
