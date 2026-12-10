// Chat Service — Real-time messaging via WebSocket.
//
// Endpoints (relative to this service):
//
//	GET  /chat/ws?token=<id>  — Upgrade to WebSocket, join hub
//	GET  /health              — Health check
//
// Via the API Gateway:
//
//	GET  /api/v1/chat/ws?token=<id>
//
// WebSocket message protocol (JSON):
//
//	→ { "action": "subscribe",   "channel": "general" }
//	→ { "action": "unsubscribe", "channel": "general" }
//	→ { "action": "message",     "channel": "general", "content": "hello" }
//	← { "type": "message", "channel": "general", "sender_id": "...", "content": "hello" }
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/project/chat-service/internal/chat"
	"github.com/project/chat-service/internal/config"
	"github.com/project/chat-service/internal/handlers"
	"github.com/project/chat-service/internal/store"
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
		_, err := config.Load()
		if err != nil {
			fmt.Fprintf(os.Stderr, "PREFLIGHT FAILED: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("PREFLIGHT OK: chat-service config validated")
		os.Exit(0)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[CHAT] Failed to load configuration: %v", err)
	}

	// Initialize JWT utility package.
	if err := jwtutil.Configure(cfg.JWTKeys); err != nil {
		log.Fatalf("[CHAT] Failed to configure JWT keys: %v", err)
	}

	// Initialize TLS configuration to fail fast if missing/unreadable.
	tlsConfig, err := tlsutil.LoadServerTLSConfig(cfg.TLSCertPath, cfg.TLSKeyPath, cfg.TLSCAPath)
	if err != nil {
		log.Fatalf("[CHAT] Failed to load TLS configuration: %v", err)
	}

	// Connect to MongoDB.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	mongoStore, err := store.NewMongoDB(ctx, cfg.MongoURI, cfg.MongoDatabase)
	if err != nil {
		log.Fatalf("[CHAT] Failed to initialize MongoDB store: %v", err)
	}

	// Sweep any stranded support agents from previous unclean shutdowns
	if recovered, err := mongoStore.SweepStrandedAgents(ctx); err != nil {
		log.Printf("[CHAT] Warning: failed to sweep stranded agents on startup: %v", err)
	} else if recovered > 0 {
		log.Printf("[CHAT] Swept and recovered %d stranded support agents on startup", recovered)
	}

	// Create and start the WebSocket hub.
	hub := chat.NewHub()
	go hub.Run()

	// Connect to Redis.
	redisClient, err := ratelimit.NewRedisClient(cfg.RedisURI)
	if err != nil {
		log.Printf("[WARN] Redis Pub/Sub initialization failed (%v) - falling back to single-instance local hub mode", err)
	} else {
		jwtutil.SetRedisClient(redisClient)
		hub.SetRedisClient(redisClient)
	}

	// Create handler group and register routes.
	chatHandlers := handlers.NewChat(hub, mongoStore, cfg, redisClient)

	mux := http.NewServeMux()

	// WebSocket endpoint.
	chatHandlers.RegisterRoutes(mux)

	// Health check with connection stats.
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
			"status":          "ok",
			"active_clients":  hub.ClientCount(),
			"active_channels": hub.ChannelCount(),
			"dependencies":    resilience.GetBreakerStats(),
		})
	})

	// Service info (root).
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		handlerutil.WriteJSON(w, http.StatusOK, map[string]string{
			"service": "chat-service",
			"version": "0.1.0",
		})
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
		log.Println("[CHAT] Shutting down...")

		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("[ERROR] server shutdown error: %v", err)
		}
		hub.Close()
		if err := mongoStore.Close(shutdownCtx); err != nil {
			log.Printf("[ERROR] mongo store close error: %v", err)
		}
	}()

	log.Printf("Chat Service listening on %s (HTTPS)", addr)
	log.Printf("WebSocket endpoint: GET /chat/ws?token=<user_token>")
	if err := server.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server error: %v", err)
	}
}
