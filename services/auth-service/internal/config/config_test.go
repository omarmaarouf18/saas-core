package config_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"os"
	"strings"
	"testing"

	"github.com/project/auth-service/internal/config"
)

func TestLoad_DefaultAppEnv(t *testing.T) {
	// Set required environment variables to prevent Load() from failing
	os.Setenv("JWT_SECRET", "dummy-jwt-secret")
	os.Setenv("DOCUMENT_SIGNING_SECRET", "dummy-doc-signing-secret")
	os.Setenv("DOCUMENT_ENCRYPTION_KEY", "dummy-doc-encryption-key")
	os.Setenv("GATEWAY_SECRET", "dummy-gateway-secret")
	os.Setenv("INTERNAL_SERVICE_TOKEN", "dummy-token")
	os.Setenv("TLS_CERT_PATH", "dummy-cert")
	os.Setenv("TLS_KEY_PATH", "dummy-key")
	os.Setenv("TLS_CA_PATH", "dummy-ca")
	os.Setenv("REDIS_URI", "redis://localhost:6379")

	// Unset APP_ENV to test default fallback
	os.Unsetenv("APP_ENV")

	defer func() {
		os.Unsetenv("JWT_SECRET")
		os.Unsetenv("DOCUMENT_SIGNING_SECRET")
		os.Unsetenv("DOCUMENT_ENCRYPTION_KEY")
		os.Unsetenv("GATEWAY_SECRET")
		os.Unsetenv("INTERNAL_SERVICE_TOKEN")
		os.Unsetenv("TLS_CERT_PATH")
		os.Unsetenv("TLS_KEY_PATH")
		os.Unsetenv("TLS_CA_PATH")
		os.Unsetenv("REDIS_URI")
	}()

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error loading config: %v", err)
	}

	if cfg.AppEnv != "production" {
		t.Errorf("expected default AppEnv to be 'production', got %q", cfg.AppEnv)
	}

	isLocal := strings.EqualFold(cfg.AppEnv, "local")
	if isLocal {
		t.Errorf("expected isLocal to be false, got true")
	}
}

func TestLoad_MissingDocumentEncryptionKeyInProduction(t *testing.T) {
	os.Setenv("JWT_SECRET", "dummy-jwt-secret")
	os.Setenv("DOCUMENT_SIGNING_SECRET", "dummy-doc-signing-secret")
	os.Setenv("GATEWAY_SECRET", "dummy-gateway-secret")
	os.Setenv("INTERNAL_SERVICE_TOKEN", "dummy-token")
	os.Setenv("TLS_CERT_PATH", "dummy-cert")
	os.Setenv("TLS_KEY_PATH", "dummy-key")
	os.Setenv("TLS_CA_PATH", "dummy-ca")
	os.Setenv("REDIS_URI", "redis://localhost:6379")
	os.Setenv("APP_ENV", "production")
	os.Unsetenv("DOCUMENT_ENCRYPTION_KEY")

	defer func() {
		os.Unsetenv("JWT_SECRET")
		os.Unsetenv("DOCUMENT_SIGNING_SECRET")
		os.Unsetenv("GATEWAY_SECRET")
		os.Unsetenv("INTERNAL_SERVICE_TOKEN")
		os.Unsetenv("TLS_CERT_PATH")
		os.Unsetenv("TLS_KEY_PATH")
		os.Unsetenv("TLS_CA_PATH")
		os.Unsetenv("REDIS_URI")
		os.Unsetenv("APP_ENV")
	}()

	_, err := config.Load()
	if err == nil {
		t.Fatalf("expected error when DOCUMENT_ENCRYPTION_KEY is missing in production mode, got nil")
	}
	if !strings.Contains(err.Error(), "DOCUMENT_ENCRYPTION_KEY") {
		t.Errorf("expected error to mention DOCUMENT_ENCRYPTION_KEY, got %v", err)
	}
}

func TestLoad_ResendConfig(t *testing.T) {
	os.Setenv("JWT_SECRET", "dummy-jwt-secret")
	os.Setenv("DOCUMENT_SIGNING_SECRET", "dummy-doc-signing-secret")
	os.Setenv("DOCUMENT_ENCRYPTION_KEY", "dummy-doc-encryption-key")
	os.Setenv("GATEWAY_SECRET", "dummy-gateway-secret")
	os.Setenv("INTERNAL_SERVICE_TOKEN", "dummy-token")
	os.Setenv("TLS_CERT_PATH", "dummy-cert")
	os.Setenv("TLS_KEY_PATH", "dummy-key")
	os.Setenv("TLS_CA_PATH", "dummy-ca")
	os.Setenv("REDIS_URI", "redis://localhost:6379")

	defer func() {
		os.Unsetenv("JWT_SECRET")
		os.Unsetenv("DOCUMENT_SIGNING_SECRET")
		os.Unsetenv("DOCUMENT_ENCRYPTION_KEY")
		os.Unsetenv("GATEWAY_SECRET")
		os.Unsetenv("INTERNAL_SERVICE_TOKEN")
		os.Unsetenv("TLS_CERT_PATH")
		os.Unsetenv("TLS_KEY_PATH")
		os.Unsetenv("TLS_CA_PATH")
		os.Unsetenv("REDIS_URI")
		os.Unsetenv("RESEND_API_KEY")
		os.Unsetenv("RESEND_FROM_EMAIL")
	}()

	// Case (a): RESEND_API_KEY set + RESEND_FROM_EMAIL empty -> Load() returns error
	os.Setenv("RESEND_API_KEY", "re_test_123")
	os.Unsetenv("RESEND_FROM_EMAIL")
	if _, err := config.Load(); err == nil {
		t.Errorf("expected error when RESEND_API_KEY is set and RESEND_FROM_EMAIL is empty, got nil")
	}

	// Case (b): Both set -> Load() succeeds
	os.Setenv("RESEND_FROM_EMAIL", "Quick Delivery <onboarding@resend.dev>")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("expected success when both RESEND_API_KEY and RESEND_FROM_EMAIL are set, got: %v", err)
	}
	if cfg.ResendAPIKey != "re_test_123" || cfg.ResendFromEmail != "Quick Delivery <onboarding@resend.dev>" {
		t.Errorf("unexpected Resend config values: key=%q, from=%q", cfg.ResendAPIKey, cfg.ResendFromEmail)
	}

	// Case (c): Both empty -> Load() succeeds
	os.Unsetenv("RESEND_API_KEY")
	os.Unsetenv("RESEND_FROM_EMAIL")
	cfg, err = config.Load()
	if err != nil {
		t.Fatalf("expected success when both RESEND_API_KEY and RESEND_FROM_EMAIL are empty, got: %v", err)
	}
	if cfg.ResendAPIKey != "" || cfg.ResendFromEmail != "" {
		t.Errorf("expected empty Resend config values when unset, got key=%q from=%q", cfg.ResendAPIKey, cfg.ResendFromEmail)
	}
}

func TestLoad_MongoDatabaseDefaults(t *testing.T) {
	os.Setenv("JWT_SECRET", "dummy-jwt-secret")
	os.Setenv("DOCUMENT_SIGNING_SECRET", "dummy-doc-signing-secret")
	os.Setenv("DOCUMENT_ENCRYPTION_KEY", "dummy-doc-encryption-key")
	os.Setenv("GATEWAY_SECRET", "dummy-gateway-secret")
	os.Setenv("INTERNAL_SERVICE_TOKEN", "dummy-token")
	os.Setenv("TLS_CERT_PATH", "dummy-cert")
	os.Setenv("TLS_KEY_PATH", "dummy-key")
	os.Setenv("TLS_CA_PATH", "dummy-ca")
	os.Setenv("REDIS_URI", "redis://localhost:6379")

	defer func() {
		os.Unsetenv("JWT_SECRET")
		os.Unsetenv("DOCUMENT_SIGNING_SECRET")
		os.Unsetenv("DOCUMENT_ENCRYPTION_KEY")
		os.Unsetenv("GATEWAY_SECRET")
		os.Unsetenv("INTERNAL_SERVICE_TOKEN")
		os.Unsetenv("TLS_CERT_PATH")
		os.Unsetenv("TLS_KEY_PATH")
		os.Unsetenv("TLS_CA_PATH")
		os.Unsetenv("REDIS_URI")
		os.Unsetenv("AUTH_MONGO_DATABASE")
		os.Unsetenv("MONGO_INITDB_DATABASE")
	}()

	os.Unsetenv("AUTH_MONGO_DATABASE")
	os.Unsetenv("MONGO_INITDB_DATABASE")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error loading config: %v", err)
	}
	if cfg.MongoDatabase != "auth_db" {
		t.Errorf("expected default MongoDatabase to be 'auth_db', got %q", cfg.MongoDatabase)
	}

	os.Setenv("AUTH_MONGO_DATABASE", "custom_auth_db")
	cfg, err = config.Load()
	if err != nil {
		t.Fatalf("unexpected error loading config: %v", err)
	}
	if cfg.MongoDatabase != "custom_auth_db" {
		t.Errorf("expected MongoDatabase to be 'custom_auth_db', got %q", cfg.MongoDatabase)
	}
}

func TestLoad_RefusesLocalWithCloudWatch(t *testing.T) {
	os.Setenv("JWT_SECRET", "dummy-jwt-secret")
	os.Setenv("DOCUMENT_SIGNING_SECRET", "dummy-doc-signing-secret")
	os.Setenv("GATEWAY_SECRET", "dummy-gateway-secret")
	os.Setenv("INTERNAL_SERVICE_TOKEN", "dummy-token")
	os.Setenv("TLS_CERT_PATH", "dummy-cert")
	os.Setenv("TLS_KEY_PATH", "dummy-key")
	os.Setenv("TLS_CA_PATH", "dummy-ca")
	os.Setenv("REDIS_URI", "redis://localhost:6379")
	os.Setenv("APP_ENV", "local")
	os.Setenv("CLOUDWATCH_LOG_GROUP", "prod-log-group")
	defer func() {
		os.Unsetenv("JWT_SECRET")
		os.Unsetenv("DOCUMENT_SIGNING_SECRET")
		os.Unsetenv("GATEWAY_SECRET")
		os.Unsetenv("INTERNAL_SERVICE_TOKEN")
		os.Unsetenv("TLS_CERT_PATH")
		os.Unsetenv("TLS_KEY_PATH")
		os.Unsetenv("TLS_CA_PATH")
		os.Unsetenv("REDIS_URI")
		os.Unsetenv("APP_ENV")
		os.Unsetenv("CLOUDWATCH_LOG_GROUP")
	}()

	if _, err := config.Load(); err == nil {
		t.Fatalf("expected Load to refuse local + CloudWatch, got nil error")
	} else if !strings.Contains(err.Error(), "CLOUDWATCH_LOG_GROUP") {
		t.Fatalf("expected CloudWatch refusal, got: %v", err)
	}
}

func TestLoad_AllowsLocalWithoutCloudWatch(t *testing.T) {
	os.Setenv("JWT_SECRET", "dummy-jwt-secret")
	os.Setenv("DOCUMENT_SIGNING_SECRET", "dummy-doc-signing-secret")
	os.Setenv("GATEWAY_SECRET", "dummy-gateway-secret")
	os.Setenv("INTERNAL_SERVICE_TOKEN", "dummy-token")
	os.Setenv("TLS_CERT_PATH", "dummy-cert")
	os.Setenv("TLS_KEY_PATH", "dummy-key")
	os.Setenv("TLS_CA_PATH", "dummy-ca")
	os.Setenv("REDIS_URI", "redis://localhost:6379")
	os.Setenv("APP_ENV", "local")
	os.Unsetenv("CLOUDWATCH_LOG_GROUP")
	defer func() {
		os.Unsetenv("JWT_SECRET")
		os.Unsetenv("DOCUMENT_SIGNING_SECRET")
		os.Unsetenv("GATEWAY_SECRET")
		os.Unsetenv("INTERNAL_SERVICE_TOKEN")
		os.Unsetenv("TLS_CERT_PATH")
		os.Unsetenv("TLS_KEY_PATH")
		os.Unsetenv("TLS_CA_PATH")
		os.Unsetenv("REDIS_URI")
		os.Unsetenv("APP_ENV")
	}()

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("local without CloudWatch (staging shape) must start, got: %v", err)
	}
	if cfg.AppEnv != "local" {
		t.Errorf("expected AppEnv local, got %q", cfg.AppEnv)
	}
}

// TestLoad_RefusesEmptyDocumentEncryptionKeyOutsideLocalTest covers issue #29:
// an empty key is refused outside local/test, not only for an exact
// "production". Staging or a mistyped environment must not start with an
// ephemeral key, because every document uploaded in that run would become
// unreadable after a restart.
func TestLoad_RefusesEmptyDocumentEncryptionKeyOutsideLocalTest(t *testing.T) {
	setRequired := func(t *testing.T) {
		t.Setenv("JWT_SECRET", "dummy-jwt-secret")
		t.Setenv("DOCUMENT_SIGNING_SECRET", "dummy-doc-signing-secret")
		t.Setenv("GATEWAY_SECRET", "dummy-gateway-secret")
		t.Setenv("INTERNAL_SERVICE_TOKEN", "dummy-token")
		t.Setenv("TLS_CERT_PATH", "dummy-cert")
		t.Setenv("TLS_KEY_PATH", "dummy-key")
		t.Setenv("TLS_CA_PATH", "dummy-ca")
		t.Setenv("REDIS_URI", "redis://localhost:6379")
		t.Setenv("DOCUMENT_ENCRYPTION_KEY", "")
	}

	// Every environment that is not local/test refuses to start. APP_ENV is
	// compared trimmed and case-insensitively; an unset APP_ENV means
	// production.
	for _, env := range []string{"", "production", "PRODUCTION", " production ", "staging", "prod", "Production"} {
		t.Run("refuses "+env, func(t *testing.T) {
			setRequired(t)
			if env == "" {
				t.Setenv("APP_ENV", "")
				os.Unsetenv("APP_ENV")
			} else {
				t.Setenv("APP_ENV", env)
			}
			_, err := config.Load()
			if err == nil {
				t.Fatalf("APP_ENV=%q: expected Load to refuse an empty DOCUMENT_ENCRYPTION_KEY, got nil", env)
			}
			if !strings.Contains(err.Error(), "DOCUMENT_ENCRYPTION_KEY") {
				t.Errorf("APP_ENV=%q: the error must name the variable, got: %v", env, err)
			}
		})
	}

	// local and test may start without a key: the storage layer generates an
	// ephemeral one for development.
	for _, env := range []string{"local", "LOCAL", " local ", "test", "TEST", " test "} {
		t.Run("allows "+env, func(t *testing.T) {
			setRequired(t)
			t.Setenv("APP_ENV", env)
			if _, err := config.Load(); err != nil {
				t.Fatalf("APP_ENV=%q: expected Load to accept an empty key, got: %v", env, err)
			}
		})
	}
}

// publishedDevDocKey is the DOCUMENT_ENCRYPTION_KEY published in
// infrastructure/.env.example. The literal is repeated here on purpose: the
// test has to pin the published value, not the constant of the package, so a
// drifting blocklist fails the test.
const publishedDevDocKey = "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef"

// BE-HARDEN item 7: the published development key is a valid AES-256 key, so
// it passes every format check — but it is public, so every document
// encrypted with it can be decrypted by anyone. The service must refuse to
// start with it outside local/test.
func TestLoad_RefusesPublishedDevDocumentEncryptionKey(t *testing.T) {
	t.Setenv("JWT_SECRET", "dummy-jwt-secret")
	t.Setenv("DOCUMENT_SIGNING_SECRET", "dummy-doc-signing-secret")
	t.Setenv("GATEWAY_SECRET", "dummy-gateway-secret")
	t.Setenv("INTERNAL_SERVICE_TOKEN", "dummy-token")
	t.Setenv("TLS_CERT_PATH", "dummy-cert")
	t.Setenv("TLS_KEY_PATH", "dummy-key")
	t.Setenv("TLS_CA_PATH", "dummy-ca")
	t.Setenv("REDIS_URI", "redis://localhost:6379")
	t.Setenv("DOCUMENT_ENCRYPTION_KEY", publishedDevDocKey)

	// Every environment that is not local/test refuses to start. APP_ENV is
	// compared trimmed and case-insensitively; an unset APP_ENV means
	// production.
	for _, env := range []string{"", "production", "PRODUCTION", " production ", "staging", "prod"} {
		t.Run("refuses "+env, func(t *testing.T) {
			if env == "" {
				t.Setenv("APP_ENV", "")
				os.Unsetenv("APP_ENV")
			} else {
				t.Setenv("APP_ENV", env)
			}
			_, err := config.Load()
			if err == nil {
				t.Fatalf("APP_ENV=%q: expected Load to refuse the published dev key, got nil", env)
			}
			if !strings.Contains(err.Error(), "DOCUMENT_ENCRYPTION_KEY") {
				t.Errorf("APP_ENV=%q: the error must name the variable, got: %v", env, err)
			}
			if strings.Contains(err.Error(), publishedDevDocKey) {
				t.Errorf("APP_ENV=%q: the error must not contain the key: %v", env, err)
			}
		})
	}

	// local and test may use it: the local dev stack copies the example file.
	for _, env := range []string{"local", "LOCAL", " local ", "test", "TEST", " test "} {
		t.Run("allows "+env, func(t *testing.T) {
			t.Setenv("APP_ENV", env)
			if _, err := config.Load(); err != nil {
				t.Fatalf("APP_ENV=%q: expected Load to accept the published dev key, got: %v", env, err)
			}
		})
	}
}

func TestLoad_RestoreKeys(t *testing.T) {
	const origin = "android:apk-key-hash:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	for name, tc := range map[string]struct {
		rpID, origins string
		want          int // accepted origins, -1 when Load must refuse
	}{
		"off":              {"", "", 0},
		"one app":          {"waddify.example", origin, 1},
		"several apps":     {"waddify.example", origin + " , " + origin + ",", 2},
		"no origins":       {"waddify.example", "", -1},
		"no domain":        {"", origin, -1},
		"malformed origin": {"waddify.example", "AA:BB:CC", -1},
		"a URL":            {"https://waddify.example", origin, -1},
	} {
		t.Run(name, func(t *testing.T) {
			for _, k := range []string{"JWT_SECRET", "DOCUMENT_SIGNING_SECRET", "GATEWAY_SECRET", "INTERNAL_SERVICE_TOKEN", "TLS_CERT_PATH", "TLS_KEY_PATH", "TLS_CA_PATH", "REDIS_URI"} {
				t.Setenv(k, "dummy")
			}
			t.Setenv("APP_ENV", "test")
			t.Setenv("RESTORE_KEY_RP_ID", tc.rpID)
			t.Setenv("RESTORE_KEY_ORIGINS", tc.origins)
			cfg, err := config.Load()
			if tc.want < 0 {
				if err == nil || !strings.Contains(err.Error(), "RESTORE_KEY_") {
					t.Fatalf("expected a refusal that names the variable, got %v", err)
				}
				return
			}
			if err != nil || len(cfg.RestoreKeyOrigins) != tc.want || cfg.RestoreKeyRPID != tc.rpID {
				t.Fatalf("got %+v, %v", cfg, err)
			}
		})
	}
}

func TestLoad_SocialSignIn(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	p8 := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	const google = "1-a.apps.googleusercontent.com"
	for name, tc := range map[string]struct {
		google, bundle, team, keyID, p8 string
		wantGoogle                      int
		wantApple                       bool
		refused                         string // part of the error
	}{
		"off":               {},
		"google":            {google: google + " , 2-b.apps.googleusercontent.com,", wantGoogle: 2},
		"not a client ID":   {google: "GOCSPX-secret", refused: "GOOGLE_SIGN_IN_CLIENT_IDS"},
		"apple":             {bundle: "app.waddify", team: "T", keyID: "K", p8: p8, wantApple: true},
		"apple, incomplete": {bundle: "app.waddify", team: "T", p8: p8, refused: "APPLE_SIGN_IN_KEY_ID"},
		"apple, not base64": {bundle: "app.waddify", team: "T", keyID: "K", p8: "-----BEGIN", refused: "APPLE_SIGN_IN_KEY_P8_B64"},
		"apple, not a key":  {bundle: "app.waddify", team: "T", keyID: "K", p8: "aGVsbG8=", refused: "APPLE_SIGN_IN_KEY_P8_B64"},
	} {
		t.Run(name, func(t *testing.T) {
			for _, k := range []string{"JWT_SECRET", "DOCUMENT_SIGNING_SECRET", "GATEWAY_SECRET", "INTERNAL_SERVICE_TOKEN", "TLS_CERT_PATH", "TLS_KEY_PATH", "TLS_CA_PATH", "REDIS_URI"} {
				t.Setenv(k, "dummy")
			}
			t.Setenv("APP_ENV", "test")
			t.Setenv("GOOGLE_SIGN_IN_CLIENT_IDS", tc.google)
			t.Setenv("APPLE_SIGN_IN_BUNDLE_ID", tc.bundle)
			t.Setenv("APPLE_SIGN_IN_TEAM_ID", tc.team)
			t.Setenv("APPLE_SIGN_IN_KEY_ID", tc.keyID)
			t.Setenv("APPLE_SIGN_IN_KEY_P8_B64", tc.p8)
			cfg, err := config.Load()
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refused) || (tc.p8 != "" && strings.Contains(err.Error(), tc.p8)) {
					t.Fatalf("expected a refusal that names %s and not its value, got %v", tc.refused, err)
				}
				return
			}
			if err != nil || len(cfg.GoogleClientIDs) != tc.wantGoogle || (cfg.AppleSignIn != nil) != tc.wantApple {
				t.Fatalf("got %+v, %v", cfg, err)
			}
		})
	}
}
