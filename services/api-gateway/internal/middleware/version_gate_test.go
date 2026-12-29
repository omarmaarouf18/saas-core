package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/project/gateway/internal/version"
)

func TestVersionGate(t *testing.T) {
	vStore := version.NewStore(nil, "")
	ctx := context.Background()

	// Initial default config: min 1.0.0, enforce false
	vGate := VersionGate(vStore)
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})
	handler := vGate(nextHandler)

	// 1. Missing header when enforce is false -> 200 OK (Grace period rollout)
	req1 := httptest.NewRequest("GET", "/api/v1/users/profile", nil)
	rr1 := httptest.NewRecorder()
	handler.ServeHTTP(rr1, req1)
	if rr1.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for missing header during grace period, got %d", rr1.Code)
	}

	// Enable enforcement and set minimum version to 1.1.0
	_, err := vStore.UpdateConfig(ctx, version.PlatformVersions{
		LatestVersion:           "1.2.0",
		MinimumSupportedVersion: "1.1.0",
		EnforceMinimumVersion:   true,
		DownloadURL:             "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest/download/app-release.apk",
	})
	if err != nil {
		t.Fatalf("Failed to update config: %v", err)
	}

	// 2. Missing header when enforce is true -> 426 Upgrade Required
	req2 := httptest.NewRequest("GET", "/api/v1/users/profile", nil)
	rr2 := httptest.NewRecorder()
	handler.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusUpgradeRequired {
		t.Fatalf("Expected 426 Upgrade Required for missing header when enforcing, got %d", rr2.Code)
	}

	// 3. Client version 1.0.0 (below 1.1.0) -> 426 Upgrade Required
	req3 := httptest.NewRequest("GET", "/api/v1/users/profile", nil)
	req3.Header.Set("X-App-Version", "1.0.0")
	rr3 := httptest.NewRecorder()
	handler.ServeHTTP(rr3, req3)
	if rr3.Code != http.StatusUpgradeRequired {
		t.Fatalf("Expected 426 Upgrade Required for client 1.0.0 (min 1.1.0), got %d", rr3.Code)
	}
	if !strings.Contains(rr3.Body.String(), "app_update_required") {
		t.Errorf("Expected body to contain app_update_required error, got %s", rr3.Body.String())
	}
	if !strings.Contains(rr3.Body.String(), "This version of Waddify no longer works. Install the new app, then delete the old one.") {
		t.Errorf("Expected body to contain update message naming Waddify, got %s", rr3.Body.String())
	}

	// 4. Client version 1.1.0 (equals min 1.1.0) -> 200 OK
	req4 := httptest.NewRequest("GET", "/api/v1/users/profile", nil)
	req4.Header.Set("X-App-Version", "1.1.0")
	rr4 := httptest.NewRecorder()
	handler.ServeHTTP(rr4, req4)
	if rr4.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for client 1.1.0, got %d", rr4.Code)
	}

	// 5. Client version 1.2.0 (greater than min 1.1.0) -> 200 OK
	req5 := httptest.NewRequest("GET", "/api/v1/users/profile", nil)
	req5.Header.Set("X-App-Version", "1.2.0+42")
	rr5 := httptest.NewRecorder()
	handler.ServeHTTP(rr5, req5)
	if rr5.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for client 1.2.0+42, got %d", rr5.Code)
	}

	// 6. Bypass paths (/health) -> 200 OK even without header
	reqHealth := httptest.NewRequest("GET", "/health", nil)
	rrHealth := httptest.NewRecorder()
	handler.ServeHTTP(rrHealth, reqHealth)
	if rrHealth.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for bypass path /health, got %d", rrHealth.Code)
	}
}

func TestVersionGate_Exemptions(t *testing.T) {
	vStore := version.NewStore(nil, "")
	_, err := vStore.UpdateConfig(context.Background(), version.PlatformVersions{
		LatestVersion:           "1.2.0",
		MinimumSupportedVersion: "1.1.0",
		EnforceMinimumVersion:   true,
		DownloadURL:             "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest/download/app-release.apk",
	})
	if err != nil {
		t.Fatalf("Failed to update config: %v", err)
	}

	handler := VersionGate(vStore)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name       string
		path       string
		appVersion string
		wantStatus int
	}{
		{name: "exact /admin passes without header", path: "/admin", wantStatus: http.StatusOK},
		{name: "/admin/version passes without header", path: "/admin/version", wantStatus: http.StatusOK},
		{name: "/admin/internal/audit passes without header", path: "/admin/internal/audit", wantStatus: http.StatusOK},
		{name: "/administrator is gated", path: "/administrator", wantStatus: http.StatusUpgradeRequired},
		{name: "/api/v1/chat/ws passes without header", path: "/api/v1/chat/ws", wantStatus: http.StatusOK},
		{name: "/api/v1/chat/attachments/view passes without header", path: "/api/v1/chat/attachments/view", wantStatus: http.StatusOK},
		{name: "/api/v1/notifications/stream passes without header", path: "/api/v1/notifications/stream", wantStatus: http.StatusOK},
		{name: "/api/v1/notifications/stream gated when version header below min", path: "/api/v1/notifications/stream", appVersion: "1.0.0", wantStatus: http.StatusUpgradeRequired},
		{name: "/api/v1/notifications/history is gated without header", path: "/api/v1/notifications/history", wantStatus: http.StatusUpgradeRequired},
		{name: "/api/v1/chat/ws gated when version header below min", path: "/api/v1/chat/ws", appVersion: "1.0.0", wantStatus: http.StatusUpgradeRequired},
		{name: "/api/v1/chat/attachments/view gated when version header below min", path: "/api/v1/chat/attachments/view", appVersion: "1.0.0", wantStatus: http.StatusUpgradeRequired},
		{name: "/api/v1/chat/ws2 is gated without header", path: "/api/v1/chat/ws2", wantStatus: http.StatusUpgradeRequired},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.appVersion != "" {
				req.Header.Set("X-App-Version", tc.appVersion)
			}
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != tc.wantStatus {
				t.Errorf("%s (X-App-Version=%q): got %d, want %d", tc.path, tc.appVersion, rr.Code, tc.wantStatus)
			}
		})
	}
}

func TestVersionGate_DownloadURLByClient(t *testing.T) {
	vStore := version.NewStore(nil, "")
	_, err := vStore.UpdateConfig(context.Background(), version.PlatformVersions{
		LatestVersion:           "3.1.0",
		MinimumSupportedVersion: "3.0.0",
		EnforceMinimumVersion:   true,
		DownloadURL:             "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest/download/app-release.apk",
	})
	if err != nil {
		t.Fatalf("Failed to update config: %v", err)
	}

	handler := VersionGate(vStore)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	kinds := []struct {
		name           string
		versionHeader  string
		wantMessage    string
		wantCurrentKey bool
	}{
		{
			name:           "missing header",
			versionHeader:  "",
			wantMessage:    "X-App-Version header is required",
			wantCurrentKey: false,
		},
		{
			name:           "invalid header",
			versionHeader:  "not-a-semver",
			wantMessage:    "Invalid X-App-Version header format",
			wantCurrentKey: true,
		},
		{
			name:           "below minimum",
			versionHeader:  "2.0.0",
			wantMessage:    "This version of Waddify no longer works. Install the new app, then delete the old one.",
			wantCurrentKey: true,
		},
	}

	clients := []struct {
		name    string
		header  string
		wantURL string
	}{
		{name: "customer", header: "customer", wantURL: "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest/download/waddify.apk"},
		{name: "console", header: "console", wantURL: "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest/download/waddify-console.apk"},
		{name: "employees", header: "employees", wantURL: "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest/download/waddify-employees.apk"},
		{name: "unknown", header: "unknown-app", wantURL: "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest"},
		{name: "none", header: "", wantURL: "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest"},
	}

	for _, kind := range kinds {
		for _, cl := range clients {
			t.Run(kind.name+"/"+cl.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, "/api/v1/users/profile", nil)
				if kind.versionHeader != "" {
					req.Header.Set("X-App-Version", kind.versionHeader)
				}
				if cl.header != "" {
					req.Header.Set("X-App-Client", cl.header)
				}
				rr := httptest.NewRecorder()
				handler.ServeHTTP(rr, req)

				if rr.Code != http.StatusUpgradeRequired {
					t.Fatalf("status = %d, want 426", rr.Code)
				}
				if ct := rr.Header().Get("Content-Type"); ct != "application/json" {
					t.Errorf("Content-Type = %q, want application/json", ct)
				}

				var body map[string]any
				if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
					t.Fatalf("invalid JSON body %q: %v", rr.Body.String(), err)
				}
				if body["error"] != "app_update_required" {
					t.Errorf("error = %v, want app_update_required", body["error"])
				}
				if body["message"] != kind.wantMessage {
					t.Errorf("message = %q, want %q", body["message"], kind.wantMessage)
				}
				if body["minimum_version"] != "3.0.0" {
					t.Errorf("minimum_version = %v, want 3.0.0", body["minimum_version"])
				}
				if body["latest_version"] != "3.1.0" {
					t.Errorf("latest_version = %v, want 3.1.0", body["latest_version"])
				}
				if body["download_url"] != cl.wantURL {
					t.Errorf("download_url = %q, want %q", body["download_url"], cl.wantURL)
				}
				cur, hasCur := body["current_version"]
				if hasCur != kind.wantCurrentKey {
					t.Errorf("current_version present = %v, want %v (body=%s)", hasCur, kind.wantCurrentKey, rr.Body.String())
				}
				if kind.wantCurrentKey && cur != kind.versionHeader {
					t.Errorf("current_version = %q, want %q", cur, kind.versionHeader)
				}
			})
		}
	}
}
