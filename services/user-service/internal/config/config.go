package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/project/shared/infra/jwtutil"
)

type Config struct {
	AppEnv                 string
	AllowTestPaymentBypass bool
	// DigitalPaymentsEnabled turns on non-COD payment methods (wallet
	// bookings, payouts). Default false: production is cash-on-delivery only.
	DigitalPaymentsEnabled bool
	Port                   string
	MongoURI               string
	MongoDatabase          string
	JWTSecret              string
	// JWTKeys selects HS256 or Ed25519 tokens (jwtutil.KeyConfigFromEnv).
	JWTKeys                jwtutil.KeyConfig
	InternalServiceToken   string
	AuthServiceURL         string
	ChatServiceURL         string
	NotificationServiceURL string
	CloudWatchLogGroup     string
	TLSCertPath            string
	TLSKeyPath             string
	TLSCAPath              string
	RedisURI               string
	StorageBaseDir         string
	StorageBaseURL         string
	DocumentEncryptionKey  string
	// GoogleMapsServerKey authenticates user-service calls to Google Maps
	// Platform (Places API New, Geocoding API, and future Routes API). Optional:
	// when empty, geo endpoints answer 503 geo_unavailable and nothing else changes.
	GoogleMapsServerKey string
	// Warnings are non-fatal config problems for --check-env to report
	// (e.g. an unusable DOCUMENT_ENCRYPTION_KEY in local/test).
	Warnings []string
}

// devDocumentEncryptionKey is the DOCUMENT_ENCRYPTION_KEY published in
// infrastructure/.env.example. It is a syntactically valid AES-256 key, so a
// deployment that copies the example file passes every other check — but
// every document encrypted with it can be decrypted by everyone who reads
// the repository. Outside local/test the service refuses to start. The value
// is never written to a log or to an error message.
const devDocumentEncryptionKey = "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef"

// isDevOnlyAppEnv reports whether appEnv names an environment that may use
// the published development key and the test payment bypass: local development
// and the test suite.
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
	jwtKeys, err := jwtutil.KeyConfigFromEnv(jwtSecret, false)
	if err != nil {
		return nil, err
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
		port = "3003"
	}

	mongoURI := os.Getenv("MONGO_URI")
	if mongoURI == "" {
		mongoURI = "mongodb://localhost:27017/user_db"
	}

	dbName := os.Getenv("USER_MONGO_DATABASE")
	if dbName == "" {
		dbName = os.Getenv("MONGO_INITDB_DATABASE")
	}
	if dbName == "" {
		dbName = "user_db"
	}

	authServiceURL := os.Getenv("AUTH_SERVICE_URL")
	if authServiceURL == "" {
		authServiceURL = "http://localhost:3002"
	}

	chatServiceURL := os.Getenv("CHAT_SERVICE_URL")
	if chatServiceURL == "" {
		chatServiceURL = "http://localhost:3001"
	}

	notificationServiceURL := os.Getenv("NOTIFICATION_SERVICE_URL")
	if notificationServiceURL == "" {
		notificationServiceURL = "http://localhost:3004"
	}

	appEnv := os.Getenv("APP_ENV")
	if appEnv == "" {
		appEnv = "production"
	}

	allowTestPaymentBypass := os.Getenv("ALLOW_TEST_PAYMENT_BYPASS") == "true"
	if allowTestPaymentBypass && !isDevOnlyAppEnv(appEnv) {
		return nil, errors.New("config: ALLOW_TEST_PAYMENT_BYPASS=true is strictly forbidden unless APP_ENV is local or test")
	}

	digitalPaymentsEnabled, err := loadDigitalPaymentsEnabled()
	if err != nil {
		return nil, err
	}

	storageBaseDir := os.Getenv("STORAGE_BASE_DIR")
	if storageBaseDir == "" {
		storageBaseDir = "./data/service_photos"
	}
	storageBaseURL := os.Getenv("STORAGE_BASE_URL")
	if storageBaseURL == "" {
		storageBaseURL = "/api/v1"
	}
	docEncKey := os.Getenv("DOCUMENT_ENCRYPTION_KEY")
	// BE-HARDEN item 7: the key published in infrastructure/.env.example is a
	// valid key, so it passes the format check below — but it is public, so
	// every document encrypted with it is readable by anyone. Refuse to start
	// outside local/test. The error names the variable, never the key.
	if docEncKey == devDocumentEncryptionKey && !isDevOnlyAppEnv(appEnv) {
		return nil, errors.New("config: refusing to start: DOCUMENT_ENCRYPTION_KEY is the published development key; generate a unique key (openssl rand -hex 32) before deploying outside local/test")
	}
	var warnings []string
	if err := ValidateDocumentEncryptionKey(docEncKey); err != nil {
		// Service photos are never stored unencrypted or under a throwaway
		// key: without a valid key photo upload/read answer 503
		// photo_storage_unavailable. Every environment that is not local/test
		// refuses to start (KEY-FAILFAST); only local/test keep the warning
		// and the 503 behaviour.
		if !isDevOnlyAppEnv(appEnv) {
			return nil, fmt.Errorf("config: %v; service photos cannot be stored encrypted", err)
		}
		warnings = append(warnings, fmt.Sprintf("%v; service photo upload and read will answer 503 photo_storage_unavailable", err))
	}

	return &Config{
		AppEnv:                 appEnv,
		AllowTestPaymentBypass: allowTestPaymentBypass,
		DigitalPaymentsEnabled: digitalPaymentsEnabled,
		Port:                   port,
		MongoURI:               mongoURI,
		MongoDatabase:          dbName,
		JWTSecret:              jwtSecret,
		JWTKeys:                jwtKeys,
		InternalServiceToken:   internalServiceToken,
		AuthServiceURL:         authServiceURL,
		ChatServiceURL:         chatServiceURL,
		NotificationServiceURL: notificationServiceURL,
		CloudWatchLogGroup:     os.Getenv("CLOUDWATCH_LOG_GROUP"),
		TLSCertPath:            tlsCertPath,
		TLSKeyPath:             tlsKeyPath,
		TLSCAPath:              tlsCAPath,
		RedisURI:               redisURI,
		StorageBaseDir:         storageBaseDir,
		StorageBaseURL:         storageBaseURL,
		DocumentEncryptionKey:  docEncKey,
		GoogleMapsServerKey:    strings.TrimSpace(os.Getenv("GOOGLE_MAPS_SERVER_KEY")),
		Warnings:               warnings,
	}, nil
}

// ValidateDocumentEncryptionKey checks that hexKey is a usable AES-256 key:
// exactly 64 hex characters (32 bytes). The error never contains the key.
func ValidateDocumentEncryptionKey(hexKey string) error {
	if hexKey == "" {
		return errors.New("DOCUMENT_ENCRYPTION_KEY is empty")
	}
	keyBytes, err := hex.DecodeString(hexKey)
	if err != nil {
		return errors.New("DOCUMENT_ENCRYPTION_KEY is not a valid hex string")
	}
	if len(keyBytes) != 32 {
		return fmt.Errorf("DOCUMENT_ENCRYPTION_KEY must be 32 bytes (64 hex characters), got %d bytes", len(keyBytes))
	}
	return nil
}

// parseBoolEnv parses an optional boolean env var. Empty means unset.
func parseBoolEnv(name string) (value, set bool, err error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "":
		return false, false, nil
	case "true", "1":
		return true, true, nil
	case "false", "0":
		return false, true, nil
	default:
		return false, true, fmt.Errorf("config: %s must be true or false, got %q", name, os.Getenv(name))
	}
}

// loadDigitalPaymentsEnabled reads DIGITAL_PAYMENTS_ENABLED (default false).
// ELECTRONIC_PAYMENTS_ENABLED is the older, undocumented name of the same
// switch; it is still honoured when the new name is unset so an existing
// deployment does not silently change behaviour, and the two must agree
// when both are set.
func loadDigitalPaymentsEnabled() (bool, error) {
	digital, digitalSet, err := parseBoolEnv("DIGITAL_PAYMENTS_ENABLED")
	if err != nil {
		return false, err
	}
	legacy, legacySet, err := parseBoolEnv("ELECTRONIC_PAYMENTS_ENABLED")
	if err != nil {
		return false, err
	}
	switch {
	case digitalSet && legacySet && digital != legacy:
		return false, errors.New("config: DIGITAL_PAYMENTS_ENABLED and the deprecated ELECTRONIC_PAYMENTS_ENABLED disagree; remove ELECTRONIC_PAYMENTS_ENABLED")
	case digitalSet:
		return digital, nil
	case legacySet:
		log.Printf("[CONFIG] ELECTRONIC_PAYMENTS_ENABLED is deprecated; use DIGITAL_PAYMENTS_ENABLED")
		return legacy, nil
	}
	return false, nil
}
