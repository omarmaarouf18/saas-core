// Notification Service — Real-time SSE notifications with role-based broadcasting.
//
// Endpoints:
//
//	GET    /notifications/stream              — SSE stream (token, tenant_id, role)
//	POST   /notifications/send                — Push notification to connected clients
//	POST   /notifications/broadcast/job-alert — Broadcast job alert to all roles
//	GET    /notifications/history             — Query persisted notifications
//	POST   /notifications/{id}/read           — Mark notification as read
//	POST   /notifications/read-all            — Mark all notifications as read
//	DELETE /notifications/{id}                — Dismiss notification
//	DELETE /notifications                     — Clear all notifications
//	GET    /health                            — Health check with client stats
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/project/notification-service/internal/config"
	"github.com/project/notification-service/internal/fcm"
	"github.com/project/notification-service/internal/handlers"
	"github.com/project/notification-service/internal/hub"
	"github.com/project/notification-service/internal/store"
	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/jwtutil"
	"github.com/project/shared/infra/ratelimit"
	"github.com/project/shared/infra/resilience"
	"github.com/project/shared/infra/tlsutil"
)

func main() {
	// --check-env: validate config and exit without starting the server.
	// Used by the CD pipeline pre-flight to verify env vars before deployment.
	if len(os.Args) > 1 && os.Args[1] == "--check-env" {
		cfg, err := config.Load()
		if err != nil {
			fmt.Fprintf(os.Stderr, "PREFLIGHT FAILED: %v\n", err)
			os.Exit(1)
		}
		// Mints one FCM access token (sends nothing) so the push line is
		// truthful; a failed mint never fails the pre-flight.
		newFCMClient(cfg)
		fmt.Println("PREFLIGHT OK: notification-service config validated")
		os.Exit(0)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[NOTIF] Failed to load configuration: %v", err)
	}

	// Initialize JWT utility package.
	if err := jwtutil.Configure(cfg.JWTKeys); err != nil {
		log.Fatalf("[NOTIFICATION] Failed to configure JWT keys: %v", err)
	}

	// Initialize TLS configuration to fail fast if missing/unreadable.
	tlsConfig, err := tlsutil.LoadServerTLSConfig(cfg.TLSCertPath, cfg.TLSKeyPath, cfg.TLSCAPath)
	if err != nil {
		log.Fatalf("[NOTIF] Failed to load TLS configuration: %v", err)
	}

	sseHub := hub.NewSSEHub()
	fcmClient := newFCMClient(cfg)
	// auth-service only serves mTLS: the device-token lookup dials with this
	// service's certificate, like the SSE token check (PUSH-L10N item 6; a
	// plain client failed every lookup with "unknown authority").
	var authClient *http.Client
	if cfg.TLSCertPath != "" && cfg.TLSKeyPath != "" && cfg.TLSCAPath != "" {
		authClient, err = tlsutil.NewClient(cfg.TLSCertPath, cfg.TLSKeyPath, cfg.TLSCAPath)
		if err != nil {
			log.Fatalf("[NOTIF] Failed to initialize TLS client for auth-service: %v", err)
		}
		authClient.Timeout = 5 * time.Second
	}
	tokenFetcher := hub.NewHTTPDeviceTokenFetcher(cfg.AuthServiceURL, cfg.InternalServiceToken, authClient)
	sseHub.SetPushDispatcher(fcmClient, tokenFetcher)

	// Connect to Redis.
	redisClient, err := ratelimit.NewRedisClient(cfg.RedisURI)
	if err != nil {
		log.Printf("[WARN] Redis Pub/Sub initialization failed (%v) - falling back to single-instance local hub mode", err)
	} else {
		jwtutil.SetRedisClient(redisClient)
		sseHub.SetRedisClient(redisClient)
	}

	// Connect to MongoDB for notification persistence.
	//
	// The store is kept in a store.Store interface variable that stays nil
	// when MongoDB is unreachable: a typed nil (*store.MongoDB) would make
	// the interface non-nil and the first InsertNotification would panic on
	// the nil receiver. Without persistence the service still delivers
	// notifications live and over push.
	var notifStore store.Store
	mongoStore, err := store.NewMongoDB(context.Background(), cfg.MongoURI, cfg.MongoDatabase)
	if err != nil {
		log.Printf("[WARN] MongoDB initialization failed (%v) - running without notification persistence", err)
	} else {
		notifStore = mongoStore
		defer func() {
			closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = mongoStore.Close(closeCtx)
		}()
	}

	notifHandlers := handlers.NewNotification(sseHub, notifStore, cfg, redisClient)

	mux := http.NewServeMux()
	notifHandlers.RegisterRoutes(mux)

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if err := json.NewEncoder(w).Encode(map[string]any{
			"status":          "ok",
			"active_clients":  sseHub.ClientCount(),
			"clients_by_role": sseHub.ClientsByRole(),
			"dependencies":    resilience.GetBreakerStats(),
		}); err != nil {
			log.Printf("[ERROR] failed to encode health response: %v", err)
		}
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if err := json.NewEncoder(w).Encode(map[string]string{
			"service":   "notification-service",
			"version":   "0.2.0",
			"transport": "SSE",
		}); err != nil {
			log.Printf("[ERROR] failed to encode info response: %v", err)
		}
	})

	addr := ":" + cfg.Port
	server := &http.Server{
		Addr:      addr,
		Handler:   handlerutil.MaxBytesMiddleware(1 << 20)(mux),
		TLSConfig: tlsConfig,
		// ReadTimeout bounds slow-body slowloris reads (request headers
		// were already capped at 3s). IdleTimeout reaps idle keep-alive
		// connections. WriteTimeout is deliberately unset: SSE streams and
		// proxied long-lived responses must never be truncated by a write
		// deadline.
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// Graceful shutdown.
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("[NOTIF] Shutting down...")

		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("[ERROR] server shutdown error: %v", err)
		}
		sseHub.Close()
	}()

	log.Printf("Notification Service listening on %s (HTTPS/SSE)", addr)
	log.Printf("Endpoints: GET /notifications/stream, POST /notifications/send, POST /notifications/broadcast/job-alert")
	if err := server.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server error: %v", err)
	}
}

// newFCMClient builds the FCM client and, when a service-account key is
// loaded, mints one access token and logs the resulting push status:
// "push enabled (project X, token ok)" or "push disabled: token mint
// failed: <reason>". The status never contains key or token material.
func newFCMClient(cfg *config.Config) *fcm.Client {
	c := fcm.NewClient(cfg.FCMServiceAccountJSON, cfg.FCMProjectID, cfg.FCMEndpointURL, cfg.AuthServiceURL, cfg.InternalServiceToken, nil, fcm.WithAPIBaseURL(cfg.FCMAPIBaseURL))
	if cfg.FCMServiceAccountJSON == "" || cfg.FCMEndpointURL != "" {
		return c // config already logged "push disabled: ..." or the relay line
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if status := c.StartupCheck(ctx); status != "" {
		log.Printf("[FCM] %s", status)
	}
	return c
}
