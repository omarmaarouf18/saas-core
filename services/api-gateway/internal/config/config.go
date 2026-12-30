// Package config loads gateway configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strings"
)

// ServiceRoute maps a URL path prefix to a backend service address.
type ServiceRoute struct {
	Prefix      string // path prefix to match  (e.g., "/api/v1/auth/")
	Target      string // backend URL           (e.g., "http://auth-service:3002")
	StripPrefix string // prefix stripped before forwarding (e.g., "/api/v1")
	EnvKey      string // env var name the target was read from
}

// Config holds all runtime configuration for the API Gateway.
type Config struct {
	Port                 string
	Routes               []ServiceRoute
	GatewaySecret        string
	AllowedOrigin        string
	TLSCertPath          string
	TLSKeyPath           string
	TLSCAPath            string
	ExternalTLSCertPath  string
	ExternalTLSKeyPath   string
	InternalServiceToken string
	// AdminAPIToken guards the admin version-config endpoint. It is a
	// separate credential from InternalServiceToken (SEC-02): the internal
	// token is known to every service, the admin token only to operators.
	AdminAPIToken   string
	RedisURI        string
	TrustedProxyIPs []string
	MongoURI        string
	AppEnv          string
	MongoDatabase   string
	AuthServiceURL  string
	AppCheck        AppCheck
}

// The values of APP_CHECK_MODE.
const (
	// AppCheckOff checks nothing.
	AppCheckOff = "off"
	// AppCheckMonitor checks and counts, and lets every request through.
	AppCheckMonitor = "monitor"
	// AppCheckEnforce refuses requests that do not come from our apps.
	AppCheckEnforce = "enforce"
)

// AppCheck says how requests are checked for coming from our own apps
// (docs/runbooks/APP-CHECK.md).
type AppCheck struct {
	Mode          string
	ProjectNumber string   // of the Firebase project
	AppIDs        []string // Firebase app IDs, such as 1:123:android:abc
	ProbeKey      string   // lets the monitoring check through; may be empty
}

func loadAppCheck() (AppCheck, error) {
	ac := AppCheck{
		Mode:          envOrDefault("APP_CHECK_MODE", AppCheckOff),
		ProjectNumber: strings.TrimSpace(os.Getenv("APP_CHECK_PROJECT_NUMBER")),
		ProbeKey:      os.Getenv("APP_CHECK_PROBE_KEY"),
	}
	for _, id := range strings.Split(os.Getenv("APP_CHECK_APP_IDS"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			ac.AppIDs = append(ac.AppIDs, id)
		}
	}
	switch ac.Mode {
	case AppCheckOff:
		return ac, nil
	case AppCheckMonitor, AppCheckEnforce:
	default:
		return ac, fmt.Errorf("config: APP_CHECK_MODE %q must be off, monitor or enforce", ac.Mode)
	}
	if ac.ProjectNumber == "" || strings.Trim(ac.ProjectNumber, "0123456789") != "" {
		return ac, fmt.Errorf("config: APP_CHECK_PROJECT_NUMBER must be the Firebase project number when APP_CHECK_MODE is %s", ac.Mode)
	}
	if len(ac.AppIDs) == 0 {
		return ac, fmt.Errorf("config: APP_CHECK_APP_IDS is required when APP_CHECK_MODE is %s", ac.Mode)
	}
	for _, id := range ac.AppIDs {
		// The app ID holds the project number: catches a list from another project.
		if !strings.HasPrefix(id, "1:"+ac.ProjectNumber+":") {
			return ac, fmt.Errorf("config: APP_CHECK_APP_IDS: %q is not an app of project %s", id, ac.ProjectNumber)
		}
	}
	if ac.ProbeKey != "" && len(ac.ProbeKey) < 32 {
		return ac, fmt.Errorf("config: APP_CHECK_PROBE_KEY must have at least 32 characters")
	}
	return ac, nil
}

// Load reads configuration from environment variables.
// Falls back to sensible defaults for local development.
func Load() (*Config, error) {
	gatewaySecret := os.Getenv("GATEWAY_SECRET")
	if gatewaySecret == "" {
		return nil, fmt.Errorf("config: required env var GATEWAY_SECRET is required and must not be empty")
	}

	internalServiceToken := os.Getenv("INTERNAL_SERVICE_TOKEN")
	if internalServiceToken == "" {
		return nil, fmt.Errorf("config: required env var INTERNAL_SERVICE_TOKEN is required and must not be empty")
	}

	// SEC-02: dedicated admin credential for /api/v1/admin/version-config.
	// Required (fail closed at startup / --check-env): without it the
	// endpoint would have to fall back to the shared internal token, which
	// is exactly the exposure this removes.
	adminAPIToken := os.Getenv("ADMIN_API_TOKEN")
	if adminAPIToken == "" {
		return nil, fmt.Errorf("config: required env var ADMIN_API_TOKEN is required and must not be empty")
	}

	tlsCertPath := os.Getenv("TLS_CERT_PATH")
	if tlsCertPath == "" {
		return nil, fmt.Errorf("config: required env var TLS_CERT_PATH is empty")
	}

	tlsKeyPath := os.Getenv("TLS_KEY_PATH")
	if tlsKeyPath == "" {
		return nil, fmt.Errorf("config: required env var TLS_KEY_PATH is empty")
	}

	tlsCAPath := os.Getenv("TLS_CA_PATH")
	if tlsCAPath == "" {
		return nil, fmt.Errorf("config: required env var TLS_CA_PATH is empty")
	}

	externalTLSCertPath := os.Getenv("EXTERNAL_TLS_CERT_PATH")
	if externalTLSCertPath == "" {
		return nil, fmt.Errorf("config: required env var EXTERNAL_TLS_CERT_PATH is empty")
	}

	externalTLSKeyPath := os.Getenv("EXTERNAL_TLS_KEY_PATH")
	if externalTLSKeyPath == "" {
		return nil, fmt.Errorf("config: required env var EXTERNAL_TLS_KEY_PATH is empty")
	}

	redisURI := os.Getenv("REDIS_URI")
	if redisURI == "" {
		return nil, fmt.Errorf("config: required env var REDIS_URI is empty")
	}

	trustedProxyRaw := envOrDefault("TRUSTED_PROXY_IPS", "127.0.0.1,::1")
	var trustedProxyIPs []string
	for _, ip := range strings.Split(trustedProxyRaw, ",") {
		ip = strings.TrimSpace(ip)
		if ip != "" {
			trustedProxyIPs = append(trustedProxyIPs, ip)
		}
	}

	appCheck, err := loadAppCheck()
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		AppCheck:             appCheck,
		Port:                 envOrDefault("PORT", "8080"),
		GatewaySecret:        gatewaySecret,
		AllowedOrigin:        envOrDefault("ALLOWED_ORIGIN", "http://localhost:3000"),
		TLSCertPath:          tlsCertPath,
		TLSKeyPath:           tlsKeyPath,
		TLSCAPath:            tlsCAPath,
		ExternalTLSCertPath:  externalTLSCertPath,
		ExternalTLSKeyPath:   externalTLSKeyPath,
		InternalServiceToken: internalServiceToken,
		AdminAPIToken:        adminAPIToken,
		RedisURI:             redisURI,
		TrustedProxyIPs:      trustedProxyIPs,
		MongoURI:             os.Getenv("MONGO_URI"),
		AppEnv:               os.Getenv("APP_ENV"),
		MongoDatabase:        envOrDefault("GATEWAY_MONGO_DATABASE", "gateway_db"),
		AuthServiceURL:       envOrDefault("AUTH_SERVICE_URL", "https://auth-service:3002"),
	}

	// Each route is defined by: path prefix → env var → default address.
	routeDefs := []struct {
		prefix     string
		envKey     string
		defaultURL string
	}{
		{"/api/v1/auth/", "AUTH_SERVICE_URL", "https://auth-service:3002"},
		{"/api/v1/users/", "USER_SERVICE_URL", "https://user-service:3003"},
		// Address lookups answer 503 while Google Maps is down or has no key.
		// Their own route gives them their own circuit breaker, so those
		// failures cannot stop booking on the rest of user-service.
		{"/api/v1/users/geo/", "USER_SERVICE_URL", "https://user-service:3003"},
		{"/api/v1/chat/", "CHAT_SERVICE_URL", "https://chat-service:3001"},
		{"/api/v1/notifications/", "NOTIFICATION_SERVICE_URL", "https://notification-service:3004"},
	}

	for _, rd := range routeDefs {
		target := envOrDefault(rd.envKey, rd.defaultURL)
		if target == "" {
			return nil, fmt.Errorf("config: required env var %s is empty", rd.envKey)
		}
		if tlsCertPath != "" && !strings.HasPrefix(target, "https://") {
			return nil, fmt.Errorf("config: route %s target %q must use https scheme when mTLS client config is active", rd.prefix, target)
		}
		cfg.Routes = append(cfg.Routes, ServiceRoute{
			Prefix:      rd.prefix,
			Target:      target,
			StripPrefix: "/api/v1",
			EnvKey:      rd.envKey,
		})
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
