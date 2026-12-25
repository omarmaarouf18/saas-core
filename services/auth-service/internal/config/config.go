package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/project/auth-service/internal/restorekey"
	"github.com/project/auth-service/internal/social"
	"github.com/project/shared/infra/jwtutil"
)

type Config struct {
	Port                 string
	MongoURI             string
	MongoDatabase        string
	AppEnv               string
	GatewaySecret        string
	InternalServiceToken string
	JWTSecret            string
	// JWTKeys selects HS256 or Ed25519 tokens (jwtutil.KeyConfigFromEnv).
	JWTKeys                jwtutil.KeyConfig
	DocumentSigningSecret  string
	DocumentEncryptionKey  string
	OTPAESKey              string
	CloudWatchLogGroup     string
	TLSCertPath            string
	TLSKeyPath             string
	TLSCAPath              string
	StorageBaseDir         string
	StorageBaseURL         string
	RedisURI               string
	UserServiceURL         string
	NotificationServiceURL string
	// ChatServiceURL and GatewayInternalURL are only used by the merged
	// GET /admin/audit fan-out (ADMIN-API-FIX).
	ChatServiceURL     string
	GatewayInternalURL string
	ResendAPIKey       string
	ResendFromEmail    string
	// RestoreKeyRPID and RestoreKeyOrigins turn on Android restore keys
	// (issue #63). Both empty: the endpoints answer 503.
	RestoreKeyRPID    string
	RestoreKeyOrigins []string
	// GoogleClientIDs are the OAuth client IDs whose ID tokens are accepted;
	// empty turns Sign in with Google off. AppleSignIn is nil while Sign in
	// with Apple is off (issue #12).
	GoogleClientIDs []string
	AppleSignIn     *social.AppleConfig
}

// devDocumentEncryptionKey is the DOCUMENT_ENCRYPTION_KEY published in
// infrastructure/.env.example. It is a syntactically valid AES-256 key, so a
// deployment that copies the example file passes every other check — but
// every document encrypted with it can be decrypted by everyone who reads
// the repository. Outside local/test the service refuses to start. The value
// is never written to a log or to an error message.
const devDocumentEncryptionKey = "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef"

// isDevOnlyAppEnv reports whether appEnv names an environment that may use
// the published development key: local development and the test suite.
func isDevOnlyAppEnv(appEnv string) bool {
	switch strings.ToLower(strings.TrimSpace(appEnv)) {
	case "local", "test":
		return true
	default:
		return false
	}
}

func Load() (*Config, error) {
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return nil, errors.New("config: required env var JWT_SECRET is empty")
	}
	jwtKeys, err := jwtutil.KeyConfigFromEnv(jwtSecret, true)
	if err != nil {
		return nil, err
	}

	docSigningSecret := os.Getenv("DOCUMENT_SIGNING_SECRET")
	if docSigningSecret == "" {
		return nil, errors.New("config: required env var DOCUMENT_SIGNING_SECRET is empty")
	}

	gatewaySecret := os.Getenv("GATEWAY_SECRET")
	if gatewaySecret == "" {
		return nil, errors.New("config: required env var GATEWAY_SECRET is empty")
	}

	internalServiceToken := os.Getenv("INTERNAL_SERVICE_TOKEN")
	if internalServiceToken == "" {
		return nil, errors.New("config: required env var INTERNAL_SERVICE_TOKEN is empty")
	}

	tlsCertPath := os.Getenv("TLS_CERT_PATH")
	if tlsCertPath == "" {
		return nil, errors.New("config: required env var TLS_CERT_PATH is empty")
	}

	tlsKeyPath := os.Getenv("TLS_KEY_PATH")
	if tlsKeyPath == "" {
		return nil, errors.New("config: required env var TLS_KEY_PATH is empty")
	}

	tlsCAPath := os.Getenv("TLS_CA_PATH")
	if tlsCAPath == "" {
		return nil, errors.New("config: required env var TLS_CA_PATH is empty")
	}

	redisURI := os.Getenv("REDIS_URI")
	if redisURI == "" {
		return nil, errors.New("config: required env var REDIS_URI is empty")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "3002"
	}

	mongoURI := os.Getenv("MONGO_URI")
	if mongoURI == "" {
		mongoURI = "mongodb://localhost:27017"
	}

	dbName := os.Getenv("AUTH_MONGO_DATABASE")
	if dbName == "" {
		dbName = os.Getenv("MONGO_INITDB_DATABASE")
	}
	if dbName == "" {
		dbName = "auth_db"
	}

	appEnv := os.Getenv("APP_ENV")
	if appEnv == "" {
		appEnv = "production"
	}

	docEncryptionKey := os.Getenv("DOCUMENT_ENCRYPTION_KEY")
	// An empty key makes the storage layer generate an ephemeral one, so every
	// document uploaded in that run becomes unreadable after a restart. Refuse
	// it outside local/test, not only for an exact "production" (staging or a
	// mistyped value such as "prod" would otherwise start with no key). The
	// error names the variable and never prints any key value.
	if docEncryptionKey == "" && !isDevOnlyAppEnv(appEnv) {
		return nil, errors.New("config: required env var DOCUMENT_ENCRYPTION_KEY is empty outside local/test")
	}
	// BE-HARDEN item 7: the key published in infrastructure/.env.example is a
	// valid key, so it passes the checks above — but it is public, so every
	// document encrypted with it is readable by anyone. Refuse to start
	// outside local/test. The error names the variable, never the key.
	if docEncryptionKey == devDocumentEncryptionKey && !isDevOnlyAppEnv(appEnv) {
		return nil, errors.New("config: refusing to start: DOCUMENT_ENCRYPTION_KEY is the published development key; generate a unique key (openssl rand -hex 32) before deploying outside local/test")
	}

	storageBaseDir := os.Getenv("STORAGE_BASE_DIR")
	if storageBaseDir == "" {
		storageBaseDir = "./data/documents"
	}

	storageBaseURL := os.Getenv("STORAGE_BASE_URL")
	if storageBaseURL == "" {
		storageBaseURL = "/api/v1"
	}

	userServiceURL := os.Getenv("USER_SERVICE_URL")
	if userServiceURL == "" {
		userServiceURL = "https://user-service:3003"
	}

	notificationServiceURL := os.Getenv("NOTIFICATION_SERVICE_URL")
	if notificationServiceURL == "" {
		notificationServiceURL = "https://notification-service:3004"
	}
	chatServiceURL := os.Getenv("CHAT_SERVICE_URL")
	if chatServiceURL == "" {
		chatServiceURL = "https://chat-service:3001"
	}
	gatewayInternalURL := os.Getenv("GATEWAY_INTERNAL_URL")
	if gatewayInternalURL == "" {
		gatewayInternalURL = "https://api-gateway:8080"
	}

	resendAPIKey := os.Getenv("RESEND_API_KEY")
	resendFromEmail := os.Getenv("RESEND_FROM_EMAIL")
	if resendAPIKey != "" && resendFromEmail == "" {
		return nil, errors.New("config: RESEND_FROM_EMAIL is required when RESEND_API_KEY is set")
	}

	restoreRPID, restoreOrigins, err := loadRestoreKeys()
	if err != nil {
		return nil, err
	}

	googleClientIDs, appleSignIn, err := loadSocialSignIn()
	if err != nil {
		return nil, err
	}

	// A5: production-shaped config must never run with isLocal. CloudWatch
	// shipping is wired only in the production compose file (staging and
	// local dev never set CLOUDWATCH_LOG_GROUP), so APP_ENV=local together
	// with a log group means a production-observed instance would serve
	// dev_otp in API responses. Refuse to start; staging is unaffected.
	// (Secret-value sniffing was rejected as the signal: staging itself
	// runs local with real secrets by design, so no secret shape can
	// distinguish it from a production misconfiguration.)
	if strings.EqualFold(appEnv, "local") && os.Getenv("CLOUDWATCH_LOG_GROUP") != "" {
		return nil, errors.New("config: refusing to start with APP_ENV=local while CLOUDWATCH_LOG_GROUP is set (production telemetry and dev_otp exposure are mutually exclusive)")
	}

	return &Config{
		Port:                   port,
		MongoURI:               mongoURI,
		MongoDatabase:          dbName,
		AppEnv:                 appEnv,
		GatewaySecret:          gatewaySecret,
		InternalServiceToken:   internalServiceToken,
		JWTSecret:              jwtSecret,
		JWTKeys:                jwtKeys,
		DocumentSigningSecret:  docSigningSecret,
		DocumentEncryptionKey:  docEncryptionKey,
		OTPAESKey:              os.Getenv("OTP_AES_KEY"),
		CloudWatchLogGroup:     os.Getenv("CLOUDWATCH_LOG_GROUP"),
		TLSCertPath:            tlsCertPath,
		TLSKeyPath:             tlsKeyPath,
		TLSCAPath:              tlsCAPath,
		RedisURI:               redisURI,
		StorageBaseDir:         storageBaseDir,
		StorageBaseURL:         storageBaseURL,
		UserServiceURL:         userServiceURL,
		NotificationServiceURL: notificationServiceURL,
		ChatServiceURL:         chatServiceURL,
		GatewayInternalURL:     gatewayInternalURL,
		ResendAPIKey:           resendAPIKey,
		ResendFromEmail:        resendFromEmail,
		RestoreKeyRPID:         restoreRPID,
		RestoreKeyOrigins:      restoreOrigins,
		GoogleClientIDs:        googleClientIDs,
		AppleSignIn:            appleSignIn,
	}, nil
}

// loadRestoreKeys reads RESTORE_KEY_RP_ID (a domain we own, which can never
// change: existing keys are tied to it) and RESTORE_KEY_ORIGINS (the signing
// certificates of our apps, comma-separated).
func loadRestoreKeys() (rpID string, origins []string, err error) {
	rpID = strings.TrimSpace(os.Getenv("RESTORE_KEY_RP_ID"))
	for _, o := range strings.Split(os.Getenv("RESTORE_KEY_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o == "" {
			continue
		}
		if err := restorekey.ParseOrigin(o); err != nil {
			return "", nil, fmt.Errorf("config: RESTORE_KEY_ORIGINS: %q: %w", o, err)
		}
		origins = append(origins, o)
	}
	if (rpID == "") != (len(origins) == 0) {
		return "", nil, errors.New("config: RESTORE_KEY_RP_ID and RESTORE_KEY_ORIGINS must be set together")
	}
	if strings.ContainsAny(rpID, ":/ ") {
		return "", nil, errors.New("config: RESTORE_KEY_RP_ID must be a bare domain, without scheme or port")
	}
	return rpID, origins, nil
}

// loadSocialSignIn reads GOOGLE_SIGN_IN_CLIENT_IDS (comma-separated; the Web
// client ID is the one the apps ask tokens for) and the four APPLE_SIGN_IN_*
// variables, which only work together. Error texts never contain the key.
func loadSocialSignIn() ([]string, *social.AppleConfig, error) {
	var google []string
	for _, id := range strings.Split(os.Getenv("GOOGLE_SIGN_IN_CLIENT_IDS"), ",") {
		if id = strings.TrimSpace(id); id == "" {
			continue
		}
		if !strings.HasSuffix(id, ".apps.googleusercontent.com") {
			return nil, nil, fmt.Errorf("config: GOOGLE_SIGN_IN_CLIENT_IDS: %q is not a Google client ID", id)
		}
		google = append(google, id)
	}

	names := []string{"APPLE_SIGN_IN_BUNDLE_ID", "APPLE_SIGN_IN_TEAM_ID", "APPLE_SIGN_IN_KEY_ID", "APPLE_SIGN_IN_KEY_P8_B64"}
	values := make([]string, len(names))
	set := 0
	for i, name := range names {
		if values[i] = strings.TrimSpace(os.Getenv(name)); values[i] != "" {
			set++
		}
	}
	if set == 0 {
		return google, nil, nil
	}
	if set != len(names) {
		return nil, nil, fmt.Errorf("config: %s must be set together", strings.Join(names, ", "))
	}
	pem, err := base64.StdEncoding.DecodeString(values[3])
	if err != nil {
		return nil, nil, errors.New("config: APPLE_SIGN_IN_KEY_P8_B64 is not valid base64")
	}
	apple := &social.AppleConfig{BundleID: values[0], TeamID: values[1], KeyID: values[2], PrivateKey: string(pem)}
	if _, err := social.New(nil, apple); err != nil {
		return nil, nil, fmt.Errorf("config: APPLE_SIGN_IN_KEY_P8_B64: %w", err)
	}
	return google, apple, nil
}
