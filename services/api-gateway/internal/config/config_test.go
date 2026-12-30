package config

import (
	"os"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	clearEnv := func() {
		os.Unsetenv("GATEWAY_SECRET")
		os.Unsetenv("INTERNAL_SERVICE_TOKEN")
		os.Unsetenv("ADMIN_API_TOKEN")
		os.Unsetenv("TLS_CERT_PATH")
		os.Unsetenv("TLS_KEY_PATH")
		os.Unsetenv("TLS_CA_PATH")
		os.Unsetenv("EXTERNAL_TLS_CERT_PATH")
		os.Unsetenv("EXTERNAL_TLS_KEY_PATH")
		os.Unsetenv("REDIS_URI")
		os.Unsetenv("PORT")
		os.Unsetenv("ALLOWED_ORIGIN")
		os.Unsetenv("AUTH_SERVICE_URL")
		os.Unsetenv("USER_SERVICE_URL")
		os.Unsetenv("CHAT_SERVICE_URL")
		os.Unsetenv("NOTIFICATION_SERVICE_URL")
	}

	clearEnv()
	defer clearEnv()

	// 1. Missing GATEWAY_SECRET
	_, err := Load()
	if err == nil {
		t.Errorf("Expected error for missing GATEWAY_SECRET, got nil")
	}

	// 2. Missing INTERNAL_SERVICE_TOKEN
	os.Setenv("GATEWAY_SECRET", "secret")
	_, err = Load()
	if err == nil {
		t.Errorf("Expected error for missing INTERNAL_SERVICE_TOKEN, got nil")
	}

	// 3. Missing ADMIN_API_TOKEN
	os.Setenv("INTERNAL_SERVICE_TOKEN", "token")
	_, err = Load()
	if err == nil {
		t.Errorf("Expected error for missing ADMIN_API_TOKEN, got nil")
	}

	// 4. Missing TLS_CERT_PATH
	os.Setenv("ADMIN_API_TOKEN", "admin-token")
	_, err = Load()
	if err == nil {
		t.Errorf("Expected error for missing TLS_CERT_PATH, got nil")
	}

	// 5. Missing TLS_KEY_PATH
	os.Setenv("TLS_CERT_PATH", "/path/to/cert")
	_, err = Load()
	if err == nil {
		t.Errorf("Expected error for missing TLS_KEY_PATH, got nil")
	}

	// 6. Missing TLS_CA_PATH
	os.Setenv("TLS_KEY_PATH", "/path/to/key")
	_, err = Load()
	if err == nil {
		t.Errorf("Expected error for missing TLS_CA_PATH, got nil")
	}

	// 7. Missing EXTERNAL_TLS_CERT_PATH
	os.Setenv("TLS_CA_PATH", "/path/to/ca")
	_, err = Load()
	if err == nil {
		t.Errorf("Expected error for missing EXTERNAL_TLS_CERT_PATH, got nil")
	}

	// 8. Missing EXTERNAL_TLS_KEY_PATH
	os.Setenv("EXTERNAL_TLS_CERT_PATH", "/path/to/extcert")
	_, err = Load()
	if err == nil {
		t.Errorf("Expected error for missing EXTERNAL_TLS_KEY_PATH, got nil")
	}

	// 9. Missing REDIS_URI
	os.Setenv("EXTERNAL_TLS_KEY_PATH", "/path/to/extkey")
	_, err = Load()
	if err == nil {
		t.Errorf("Expected error for missing REDIS_URI, got nil")
	}

	// 10. Success with defaults
	os.Setenv("REDIS_URI", "redis://localhost:6379")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Unexpected error loading config: %v", err)
	}

	if cfg.Port != "8080" {
		t.Errorf("Expected default Port '8080', got %q", cfg.Port)
	}
	if cfg.AllowedOrigin != "http://localhost:3000" {
		t.Errorf("Expected default AllowedOrigin, got %q", cfg.AllowedOrigin)
	}
	if cfg.AdminAPIToken != "admin-token" {
		t.Errorf("Expected AdminAPIToken to be loaded from ADMIN_API_TOKEN, got %q", cfg.AdminAPIToken)
	}
	if len(cfg.Routes) != 5 {
		t.Errorf("Expected 5 default routes, got %d", len(cfg.Routes))
	}
	for _, route := range cfg.Routes {
		if !strings.HasPrefix(route.Target, "https://") {
			t.Errorf("Route %s target %q must use https scheme when mTLS client config is active", route.Prefix, route.Target)
		}
	}
}

func TestLoadAppCheck(t *testing.T) {
	const app = "1:123:android:abc"
	for _, tc := range []struct {
		name, mode, project, apps, probe string
		wantErr                          string
	}{
		{name: "off by default"},
		{name: "off needs nothing", mode: "off"},
		{name: "monitor", mode: "monitor", project: "123", apps: app + ", 1:123:ios:def"},
		{name: "enforce", mode: "enforce", project: "123", apps: app, probe: "0123456789abcdef0123456789abcdef"},
		{name: "typo in the mode", mode: "enforced", project: "123", apps: app, wantErr: "APP_CHECK_MODE"},
		{name: "no project", mode: "enforce", apps: app, wantErr: "APP_CHECK_PROJECT_NUMBER"},
		{name: "project ID instead of number", mode: "enforce", project: "our-app", apps: app, wantErr: "APP_CHECK_PROJECT_NUMBER"},
		{name: "no apps", mode: "monitor", project: "123", apps: " , ", wantErr: "APP_CHECK_APP_IDS"},
		{name: "app of another project", mode: "enforce", project: "123", apps: "1:999:android:abc", wantErr: "APP_CHECK_APP_IDS"},
		{name: "short probe key", mode: "enforce", project: "123", apps: app, probe: "short", wantErr: "APP_CHECK_PROBE_KEY"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("APP_CHECK_MODE", tc.mode)
			t.Setenv("APP_CHECK_PROJECT_NUMBER", tc.project)
			t.Setenv("APP_CHECK_APP_IDS", tc.apps)
			t.Setenv("APP_CHECK_PROBE_KEY", tc.probe)
			ac, err := loadAppCheck()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("got %v, want an error about %s", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.mode == "" && ac.Mode != AppCheckOff {
				t.Errorf("mode %q, want off", ac.Mode)
			}
			if tc.name == "monitor" && len(ac.AppIDs) != 2 {
				t.Errorf("app IDs %q", ac.AppIDs)
			}
		})
	}
}
