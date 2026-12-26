package handlerutil

import (
	"context"
	"log"
	"net/http"
	"time"
)

// DrainTimeout is how long ServeTLS waits for requests in flight once it is
// told to stop. Docker kills the process 10 s after SIGTERM; the rest is for
// closing the stores.
const DrainTimeout = 7 * time.Second

// ServeTLS serves HTTPS (certificates from server.TLSConfig) until ctx ends,
// then stops accepting connections and returns when the requests in flight are
// done, or after DrainTimeout. The caller can then close what those requests
// use. The error is only for a server that could not serve.
//
// http.Server.ListenAndServeTLS alone is not enough: it returns when Shutdown
// starts, not when it ends, so a main that ends with it cuts requests off.
func ServeTLS(ctx context.Context, server *http.Server) error {
	return serve(ctx, server, DrainTimeout, func() error { return server.ListenAndServeTLS("", "") })
}

func serve(ctx context.Context, server *http.Server, drain time.Duration, listen func() error) error {
	served := make(chan error, 1)
	go func() { served <- listen() }()

	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}

	log.Println("[SERVER] Shutting down...")
	drainCtx, cancel := context.WithTimeout(context.Background(), drain)
	defer cancel()
	if err := server.Shutdown(drainCtx); err != nil {
		log.Printf("[ERROR] requests still open at shutdown: %v", err)
		_ = server.Close()
	}
	return nil
}

// BreakOnShutdown ends the requests for streamPath, which stream for as long
// as the client stays, when the shutdown of server starts. Otherwise one open
// stream would hold it up for the whole DrainTimeout.
//
// The connection is then broken instead of ended normally: app versions
// before SSE-RECONNECT connect again only after a broken connection.
func BreakOnShutdown(server *http.Server, streamPath string, next http.Handler) http.Handler {
	stopping, stop := context.WithCancel(context.Background())
	server.RegisterOnShutdown(stop)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != streamPath {
			next.ServeHTTP(w, r)
			return
		}
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		defer context.AfterFunc(stopping, cancel)()
		next.ServeHTTP(w, r.WithContext(ctx))
		if stopping.Err() != nil {
			panic(http.ErrAbortHandler)
		}
	})
}
