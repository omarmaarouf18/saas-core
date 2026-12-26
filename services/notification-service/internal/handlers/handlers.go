// Package handlers implements HTTP handlers for the notification-service.
package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/project/notification-service/internal/config"
	"github.com/project/notification-service/internal/hub"
	"github.com/project/notification-service/internal/store"
	"github.com/project/notification-service/internal/templates"
	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/jwtutil"
	"github.com/project/shared/infra/ratelimit"
	"github.com/project/shared/infra/resilience"
	"github.com/project/shared/infra/tlsutil"
	"github.com/redis/go-redis/v9"
)

// maxConcurrentStreamsPerTenant caps simultaneously open SSE streams for a
// single tenant identity so one token cannot exhaust server FDs/memory.
const maxConcurrentStreamsPerTenant = 5

const (
	// maxReplayedNotifications caps one Last-Event-ID replay. A client that
	// missed more gets the newest ones and finds the rest in the history.
	maxReplayedNotifications = 100
	// replayQueryTimeout bounds how long a slow store can hold back the live
	// events of a resuming stream.
	replayQueryTimeout = 3 * time.Second
)

// Notification holds dependencies for notification handlers.
type Notification struct {
	hub                  *hub.SSEHub
	store                store.Store
	authServiceURL       string
	allowedOrigin        string
	limiter              *ratelimit.RateLimiter
	streamLimiter        *ratelimit.RateLimiter
	adminSendLimiter     *ratelimit.RateLimiter
	streamCaps           map[string]int
	streamCapsMu         sync.Mutex
	internalServiceToken string
	resilienceClient     *resilience.ResilienceClient
	httpClient           *http.Client
	// persistWarnOnce logs the "persistence is off" notice once, so a
	// Mongo-less instance does not repeat it on every notification.
	persistWarnOnce sync.Once
	// streamHeartbeat is how often an open stream writes a heartbeat.
	streamHeartbeat time.Duration
}

// defaultStreamHeartbeat keeps proxies from closing an idle stream, and lets
// both sides notice a connection that died silently.
const defaultStreamHeartbeat = 30 * time.Second

// streamHeartbeatHeader tells the app to expect a heartbeat this often, in
// seconds, so it can give up on a stream that went silent. An app that talks to
// a server without heartbeats must not do that.
const streamHeartbeatHeader = "X-Heartbeat-Seconds"

// NewNotification creates a new handler group.
func NewNotification(h *hub.SSEHub, st store.Store, cfg *config.Config, rdb *redis.Client) *Notification {
	allowedOrigin := cfg.AllowedOrigin
	if allowedOrigin == "" {
		allowedOrigin = "http://localhost:3000"
	}

	var client *http.Client
	if cfg.TLSCertPath != "" && cfg.TLSKeyPath != "" && cfg.TLSCAPath != "" {
		var err error
		client, err = tlsutil.NewClient(cfg.TLSCertPath, cfg.TLSKeyPath, cfg.TLSCAPath)
		if err != nil {
			log.Fatalf("[NOTIF] Failed to initialize TLS http client: %v", err)
		}
	} else {
		client = http.DefaultClient
	}

	// Internal dispatch limiter: sized for high-throughput inter-service notification fanout (300 req/min).
	rl := ratelimit.NewRateLimiter(rdb, 300, 1*time.Minute, "notification")
	streamRl := ratelimit.NewRateLimiter(rdb, 30, 1*time.Minute, "notification:stream")
	adminSendRl := ratelimit.NewRateLimiter(rdb, 5, 1*time.Hour, "notification:admin:send")

	resClient := resilience.NewClient(client, "auth-service", 2, 5*time.Second)

	return &Notification{
		hub:                  h,
		store:                st,
		authServiceURL:       cfg.AuthServiceURL,
		allowedOrigin:        allowedOrigin,
		limiter:              rl,
		streamLimiter:        streamRl,
		adminSendLimiter:     adminSendRl,
		streamCaps:           make(map[string]int),
		internalServiceToken: cfg.InternalServiceToken,
		resilienceClient:     resClient,
		httpClient:           client,
		streamHeartbeat:      defaultStreamHeartbeat,
	}
}

// SetStore dynamically sets the persistence store.
func (n *Notification) SetStore(st store.Store) {
	n.store = st
}

// storeUsable reports whether the persistence store can really be used.
//
// A typed nil (a *store.MongoDB that is nil because MongoDB was unreachable
// at startup) must never reach the store.Store interface: the interface
// value would be non-nil and the first InsertNotification would panic on the
// nil receiver. The store is skipped instead, so the notification is still
// delivered live and over push.
func storeUsable(st store.Store) bool {
	if st == nil {
		return false
	}
	v := reflect.ValueOf(st)
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return !v.IsNil()
	default:
		return true
	}
}

// persistNotification stores the notification when a persistence store is
// available. Without one the notification is only delivered live and over
// push (the service starts with "running without notification persistence"),
// and the notice is logged once, not on every notification.
func (n *Notification) persistNotification(ctx context.Context, notif *hub.Notification, roles []string) {
	storeDoc := &store.Notification{
		ID:        notif.ID,
		Type:      notif.Type,
		TenantID:  notif.TenantID,
		UserID:    notif.UserID,
		UserIDs:   notif.UserIDs,
		JobID:     notif.JobID,
		Global:    notif.Global,
		Title:     notif.Title,
		Body:      notif.Body,
		Roles:     roles,
		Timestamp: notif.Timestamp,
		Params:    notif.Params,
	}
	n.persistStoreDoc(ctx, storeDoc, notif.ID)
}

// persistStoreDoc writes one document to the persistence store when a store
// is available. Without one the document is skipped, so a notification is
// still delivered live and over push.
func (n *Notification) persistStoreDoc(ctx context.Context, doc *store.Notification, notificationID string) {
	if !storeUsable(n.store) {
		n.persistWarnOnce.Do(func() {
			log.Printf("[NOTIF-STORE] notification persistence is unavailable; notifications are delivered live and over push only")
		})
		return
	}
	if err := n.store.InsertNotification(ctx, doc); err != nil {
		log.Printf("[NOTIF-STORE] Failed to persist notification %s: %v", notificationID, err)
	}
}

// rateLimit evaluates the Redis-backed rate limiter for key.
//
// The limiter fails closed: a limiter without a usable Redis client (Redis
// was unreachable at startup) cannot evaluate the budget, so it denies the
// request and the caller answers 503 service_unavailable. A real rate limit
// hit is reported as limited and keeps its 429 answer.
func (n *Notification) rateLimit(limiter *ratelimit.RateLimiter, key string) (limited bool, remaining time.Duration, unavailable bool) {
	if limiter == nil {
		return false, 0, false
	}
	limited, remaining, err := limiter.CheckAndRecordDetailed(key)
	if err != nil {
		return false, 0, true
	}
	return limited, remaining, false
}

// writeRateLimiterUnavailable answers the stable 503 body for a limiter that
// could not run.
func writeRateLimiterUnavailable(w http.ResponseWriter, r *http.Request, err error) {
	handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable,
		"rate limiter unavailable, please try again later", err)
}

// RegisterRoutes mounts notification endpoints.
func (n *Notification) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/notifications/stream", n.Stream)
	mux.HandleFunc("/notifications/send", n.Send)
	mux.HandleFunc("/notifications/broadcast/job-alert", n.BroadcastJobAlert)
	mux.HandleFunc("/notifications/history", n.History)
	mux.HandleFunc("/notifications/read-all", n.ReadAll)
	mux.HandleFunc("/notifications/{id}/read", n.MarkRead)
	mux.HandleFunc("/notifications/internal/by-job", n.GetNotificationsByJob)
	mux.HandleFunc("/notifications/internal/account/erase", n.EraseAccount)
	mux.HandleFunc("/admin/notifications/send", n.AdminSendNotification)
	mux.HandleFunc("/notifications/internal/admin-audit", n.InternalListAdminAudit)
	mux.HandleFunc("/notifications/admin/send", n.AdminSendNotification)
	mux.HandleFunc("/admin/notifications/sends", n.AdminListNotificationSends)
	mux.HandleFunc("/notifications/admin/sends", n.AdminListNotificationSends)
	mux.HandleFunc("/admin/notifications/sends/{id}", n.AdminGetNotificationSend)
	mux.HandleFunc("/notifications/admin/sends/{id}", n.AdminGetNotificationSend)
	mux.HandleFunc("/notifications/{id}", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodDelete:
			n.Delete(w, r)
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use DELETE"})
		}
	})
	deleteHandler := func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodDelete:
			n.DeleteAll(w, r)
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use DELETE"})
		}
	}
	mux.HandleFunc("/notifications", deleteHandler)
	mux.HandleFunc("/notifications/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/notifications/" {
			deleteHandler(w, r)
			return
		}
		http.NotFound(w, r)
	})
}

// ---------------------------------------------------------------------------
// GET /notifications/stream?token=<id>&tenant_id=<tid>&role=<role>
// ---------------------------------------------------------------------------

// Stream establishes an SSE connection for real-time notifications.
//
// Every notification event carries an SSE id. A client that reconnects with
// the last one in the Last-Event-ID header first receives what it missed
// (see replayMissed), then the live events.
func (n *Notification) Stream(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", n.allowedOrigin)

	if r.Method != http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusMethodNotAllowed)
		writeBytes(w, []byte(`{"error":"use GET"}`))
		return
	}

	token := r.URL.Query().Get("token")
	if token == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		writeBytes(w, []byte(`{"error":"token required"}`))
		return
	}

	userID, tenantID, role, ok, err := n.resolveToken(token)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		writeBytes(w, []byte(`{"error": "service_unavailable", "message": "Authentication service is temporarily unavailable. Please try again later."}`))
		return
	}
	if !ok {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		writeBytes(w, []byte(`{"error": "invalid or inactive token"}`))
		return
	}

	// Rate-limit new stream registrations per tenant and cap concurrent
	// streams per tenant so one identity cannot exhaust server resources.
	limited, remaining, unavailable := n.rateLimit(n.streamLimiter, "sse:"+tenantID)
	if unavailable {
		writeRateLimiterUnavailable(w, r, ratelimit.ErrNoRedisClient)
		return
	}
	if limited {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		writeBytes(w, []byte(fmt.Sprintf(`{"error":"too many requests","message":"stream registration limit exceeded; retry in %.0f seconds"}`, remaining.Seconds())))
		return
	}
	if !n.acquireStreamSlot(tenantID) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		writeBytes(w, []byte(`{"error":"too many requests","message":"concurrent stream limit exceeded for this account"}`))
		return
	}
	defer n.releaseStreamSlot(tenantID)

	// Set SSE headers.
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set(streamHeartbeatHeader, strconv.Itoa(int(n.streamHeartbeat.Seconds())))

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, `{"error":"streaming not supported"}`, http.StatusInternalServerError)
		return
	}

	// Ensure the SSE handler's Redis subscription is fully established
	// before the connection is considered ready (closing the Q18 startup-window race).
	waitCtx, waitCancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer waitCancel()
	if err := n.hub.WaitForReady(waitCtx); err != nil {
		log.Printf("[NOTIF] Subscription readiness wait warning: %v — proceeding in degraded mode", err)
	}

	client := &hub.SSEClient{
		ID:       userID,
		UserID:   userID,
		TenantID: tenantID,
		Role:     role,
		Send:     make(chan []byte, 64),
	}

	// A stream that does not resume gets its starting cursor with the
	// connected event, so a client that drops before its first notification
	// can still resume. A resuming client keeps the cursor it sent until the
	// replay moves it forward: a connection lost mid-replay must not skip the
	// rest of the gap.
	cursor, resuming := hub.ParseEventCursor(r.Header.Get("Last-Event-ID"))
	cursorLine := ""
	if !resuming {
		cursorLine = fmt.Sprintf("id: %s\n", hub.EventCursor{At: time.Now()})
	}

	// Register before the replay reads the store. Senders persist first and
	// broadcast second, so a notification sent around now is in the store, in
	// client.Send, or in both (then the stream loop skips the second copy).
	n.hub.Register(client)
	defer n.hub.Unregister(client)

	// Send initial connection event.
	// #nosec G705 -- userID and role are checked/resolved server-side and do not contain HTML/XSS payloads
	fmt.Fprintf(w, "event: connected\n%sdata: {\"client_id\":%q,\"role\":%q}\n\n", cursorLine, userID, role)
	flusher.Flush()

	cleanTenantID := strings.ReplaceAll(strings.ReplaceAll(tenantID, "\n", ""), "\r", "")
	log.Printf("[NOTIF] SSE stream opened: tenant_id=%s role=%s", cleanTenantID, role) // #nosec G706 //nolint:gosec -- tenantID is authenticated and CR/LF sanitized

	var replayed map[string]bool
	if resuming {
		var err error
		if replayed, err = n.replayMissed(r.Context(), w, client, cursor); err != nil {
			log.Printf("[ERROR] failed to write replayed notifications: %v", err)
			return
		}
		flusher.Flush()
	}

	// Stream loop.
	revokedTicker := time.NewTicker(15 * time.Second)
	defer revokedTicker.Stop()
	heartbeatTicker := time.NewTicker(n.streamHeartbeat)
	defer heartbeatTicker.Stop()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			log.Printf("[NOTIF] SSE stream closed (client disconnect) tenant_id=%s", cleanTenantID) // #nosec G706 //nolint:gosec -- tenantID is authenticated and CR/LF sanitized
			return
		case <-heartbeatTicker.C:
			// One comment line and no blank line: apps before SSE-RECONNECT
			// would take a blank line for an empty event.
			if _, err := io.WriteString(w, ": heartbeat\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-revokedTicker.C:
			// Defense-in-depth: check if user token has been revoked / suspended (F-03)
			if jwtutil.IsUserRevoked(userID) {
				log.Printf("[NOTIF] SSE stream terminated: user %s is revoked", userID)
				return
			}
		case msg, ok := <-client.Send:
			if !ok {
				return
			}
			if len(replayed) > 0 && replayed[hub.EventNotificationID(msg)] {
				continue
			}
			if _, err := w.Write(msg); err != nil {
				log.Printf("[ERROR] failed to write stream chunk: %v", err)
				return
			}
			flusher.Flush()
		}
	}
}

// replayMissed writes the notifications client missed since cursor, oldest
// first, and returns the IDs it wrote. They come from the durable history
// under the same recipient-first scoping, without the ones the user has
// already read or dismissed (for example on another device).
//
// Replay is best effort: without a usable store, or when the query fails, the
// stream goes on live and the notifications stay available in the history.
// The error is only for a failed write, which means the client is gone.
func (n *Notification) replayMissed(ctx context.Context, w io.Writer, client *hub.SSEClient, cursor hub.EventCursor) (map[string]bool, error) {
	if !storeUsable(n.store) {
		return nil, nil
	}
	queryCtx, cancel := context.WithTimeout(ctx, replayQueryTimeout)
	defer cancel()
	items, err := n.store.ListUnreadSince(queryCtx, client.TenantID, client.UserID, resolveUserRoles(client.Role), cursor.At, maxReplayedNotifications)
	if err != nil {
		log.Printf("[NOTIF] SSE replay skipped, history query failed: %v", err)
		return nil, nil
	}

	replayed := make(map[string]bool, len(items))
	for _, it := range items {
		if it.ID == cursor.NotificationID {
			continue
		}
		event, err := hub.FormatEvent(hub.Notification{
			ID:        it.ID,
			Type:      it.Type,
			TenantID:  it.TenantID,
			UserID:    it.UserID,
			JobID:     it.JobID,
			Title:     it.Title,
			Body:      it.Body,
			Timestamp: it.Timestamp,
			Params:    it.Params,
		})
		if err != nil {
			log.Printf("[NOTIF] SSE replay skipped notification %s: %v", it.ID, err)
			continue
		}
		if _, err := w.Write(event); err != nil {
			return replayed, err
		}
		replayed[it.ID] = true
	}
	log.Printf("[NOTIF] SSE stream resumed: %d missed notifications replayed", len(replayed))
	return replayed, nil
}

func (n *Notification) resolveToken(token string) (string, string, hub.Role, bool, error) {
	if token == "" {
		return "", "", "", false, nil
	}

	// 1. Primary trust boundary: Validate JWT token signature and expiry locally
	claims, err := jwtutil.ValidateToken(token)
	if err != nil {
		log.Printf("[NOTIF] JWT validation failed: %v", err)
		return "", "", "", false, nil
	}

	// 2. Secondary trust boundary: verify against auth-service using extracted user ID (internal call)
	authURL := fmt.Sprintf("%s/auth/user?%s", n.authServiceURL, url.Values{"id": {claims.UserID}}.Encode())
	// #nosec G704 -- authServiceURL is config-controlled and claims.UserID is cryptographically verified from JWT
	req, err := http.NewRequest("GET", authURL, nil)
	if err != nil {
		log.Printf("[NOTIF] Error building auth-service request: %v", err)
		return "", "", "", false, err
	}
	req.Header.Set("X-Internal-Token", n.internalServiceToken)
	resp, err := n.resilienceClient.Do(req)
	if err != nil {
		log.Printf("[NOTIF] Error calling auth-service: %v", err)
		return "", "", "", false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// #nosec G706 -- claims.UserID is validated and sourced from cryptographically signed JWT token
		log.Printf("[NOTIF] Auth service returned status %d for user ID %s", resp.StatusCode, claims.UserID)
		return "", "", "", false, nil
	}

	var user struct {
		ID       string `json:"id"`
		Role     string `json:"role"`
		TenantID string `json:"tenant_id"`
		IsActive bool   `json:"is_active"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		log.Printf("[NOTIF] Failed to decode user from auth-service: %v", err)
		return "", "", "", false, err
	}

	if !user.IsActive {
		log.Printf("[NOTIF] User %s is not active", user.ID)
		return "", "", "", false, nil
	}

	var r hub.Role
	switch user.Role {
	case "owner":
		r = hub.RoleOwner
	case "employee":
		r = hub.RoleEmployee
	case "user", "client":
		r = hub.RoleClient
	default:
		r = hub.RoleClient
	}

	return user.ID, user.TenantID, r, true, nil
}

func (n *Notification) authenticateHeader(r *http.Request) (userID, tenantID string, role hub.Role, status int, errMsg string) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return "", "", "", http.StatusUnauthorized, "authorization header required"
	}
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
		return "", "", "", http.StatusUnauthorized, "invalid authorization format, expected Bearer <token>"
	}
	token := strings.TrimSpace(parts[1])
	if token == "" {
		return "", "", "", http.StatusUnauthorized, "bearer token cannot be empty"
	}

	uID, tID, rRole, ok, err := n.resolveToken(token)
	if err != nil {
		return "", "", "", http.StatusServiceUnavailable, "authentication service temporarily unavailable"
	}
	if !ok {
		return "", "", "", http.StatusUnauthorized, "invalid or expired token"
	}
	return uID, tID, rRole, http.StatusOK, ""
}

// ---------------------------------------------------------------------------
// POST /notifications/send
// ---------------------------------------------------------------------------

// sendRequest is the expected JSON body for POST /notifications/send.
type sendRequest struct {
	Type     string     `json:"type"`
	TenantID string     `json:"tenant_id"`
	UserID   string     `json:"user_id,omitempty"`
	UserIDs  []string   `json:"user_ids,omitempty"`
	JobID    string     `json:"job_id,omitempty"`
	Global   bool       `json:"global,omitempty"`
	Title    string     `json:"title"`
	Body     string     `json:"body"`
	Roles    []hub.Role `json:"roles,omitempty"` // empty = broadcast to all roles
	// Params are named values for the AR/EN push templates (PUSH-L10N,
	// internal/templates). Optional: without them a device with a locale
	// gets the template only when it needs no parameter, else this title
	// and body.
	Params map[string]string `json:"params,omitempty"`
}

// maxNotificationParams bounds the params map of one notification.
const maxNotificationParams = 16

// Send pushes a notification to matching connected clients.
func (n *Notification) Send(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	gotToken := r.Header.Get("X-Internal-Token")
	// Empty-secret guard (QA audit Q23): never authenticate when unconfigured.
	// The weft chat service holds no internal token; its verified mTLS
	// certificate stands in for it on this route (CHAT-WEFT).
	tokenOK := n.internalServiceToken != "" && subtle.ConstantTimeCompare([]byte(gotToken), []byte(n.internalServiceToken)) == 1
	if !tokenOK && !tlsutil.PeerIs(r, tlsutil.CallerChatService) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized: internal token required"})
		return
	}

	ip := handlerutil.GetIP(r)
	limited, remaining, unavailable := n.rateLimit(n.limiter, ip)
	if unavailable {
		writeRateLimiterUnavailable(w, r, ratelimit.ErrNoRedisClient)
		return
	}
	if limited {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many requests, locked out for %.0f seconds", remaining.Seconds()),
		})
		return
	}

	var req sendRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}
	if req.Title == "" || req.Body == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "title and body required"})
		return
	}
	if req.TenantID == "" && !req.Global {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id is required unless global is true"})
		return
	}
	if len(req.Params) > maxNotificationParams {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("at most %d params", maxNotificationParams)})
		return
	}

	notif := hub.Notification{
		ID:        fmt.Sprintf("notif-%d", time.Now().UnixNano()),
		Type:      req.Type,
		TenantID:  req.TenantID,
		UserID:    req.UserID,
		UserIDs:   req.UserIDs,
		JobID:     req.JobID,
		Global:    req.Global,
		Title:     req.Title,
		Body:      req.Body,
		Roles:     req.Roles,
		Timestamp: time.Now().UTC(),
		Params:    req.Params,
	}
	if notif.Type == "" {
		notif.Type = "popup"
	}

	roles := make([]string, len(notif.Roles))
	for i, r := range notif.Roles {
		roles[i] = string(r)
	}
	n.persistNotification(r.Context(), &notif, roles)

	n.hub.Broadcast(notif)

	writeJSON(w, http.StatusOK, map[string]any{
		"message":        "notification dispatched",
		"notification":   notif,
		"active_clients": n.hub.ClientCount(),
	})
}

// ---------------------------------------------------------------------------
// POST /notifications/broadcast/job-alert
// ---------------------------------------------------------------------------

type jobAlertRequest struct {
	TenantID    string `json:"tenant_id"`
	JobID       string `json:"job_id"`
	EmployeeID  string `json:"employee_id,omitempty"`
	ServiceName string `json:"service_name"`
	Description string `json:"description"`
}

// BroadcastJobAlert sends a New Job Alert to all role pools for a tenant.
func (n *Notification) BroadcastJobAlert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	gotToken := r.Header.Get("X-Internal-Token")
	// Empty-secret guard (QA audit Q23): never authenticate when unconfigured.
	if n.internalServiceToken == "" || subtle.ConstantTimeCompare([]byte(gotToken), []byte(n.internalServiceToken)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized: internal token required"})
		return
	}

	var req jobAlertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}
	if req.TenantID == "" || req.JobID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id and job_id required"})
		return
	}

	notif := hub.Notification{
		ID:        fmt.Sprintf("job-alert-%d", time.Now().UnixNano()),
		Type:      "job_alert",
		TenantID:  req.TenantID,
		UserID:    req.EmployeeID,
		JobID:     req.JobID,
		Title:     "🆕 New Job Alert",
		Body:      fmt.Sprintf("New job %s for service %s: %s", req.JobID, req.ServiceName, req.Description),
		Roles:     []hub.Role{hub.RoleOwner, hub.RoleEmployee, hub.RoleClient},
		Timestamp: time.Now().UTC(),
		Params:    map[string]string{"service_name": req.ServiceName},
	}

	roles := make([]string, len(notif.Roles))
	for i, r := range notif.Roles {
		roles[i] = string(r)
	}
	storeDoc := &store.Notification{
		ID:        notif.ID,
		Type:      notif.Type,
		TenantID:  notif.TenantID,
		UserID:    "", // Clear persisted UserID so role-broadcast alert is scoped by Roles, not an exclusive single employee
		JobID:     notif.JobID,
		Title:     notif.Title,
		Body:      notif.Body,
		Roles:     roles,
		Timestamp: notif.Timestamp,
		Params:    notif.Params,
	}
	n.persistStoreDoc(r.Context(), storeDoc, notif.ID)

	n.hub.Broadcast(notif)

	writeJSON(w, http.StatusOK, map[string]any{
		"message":         "job alert broadcast sent",
		"notification":    notif,
		"active_clients":  n.hub.ClientCount(),
		"clients_by_role": n.hub.ClientsByRole(),
	})
}

// ---------------------------------------------------------------------------
// GET /notifications/history?limit=&before=
// ---------------------------------------------------------------------------

// History returns the authenticated user's persisted notification history.
func (n *Notification) History(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use GET"})
		return
	}

	userID, tenantID, role, status, errMsg := n.authenticateHeader(r)
	if status != http.StatusOK {
		writeJSON(w, status, map[string]string{"error": errMsg})
		return
	}

	limit := 30
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if parsed, err := strconv.Atoi(lStr); err == nil && parsed > 0 {
			limit = parsed
			if limit > 100 {
				limit = 100
			}
		}
	}

	var before *time.Time
	if bStr := r.URL.Query().Get("before"); bStr != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, bStr); err == nil {
			before = &parsed
		} else if parsed, err := time.Parse(time.RFC3339, bStr); err == nil {
			before = &parsed
		}
	}

	if !storeUsable(n.store) {
		writeJSON(w, http.StatusOK, map[string]any{
			"notifications": []store.Notification{},
			"has_more":      false,
		})
		return
	}

	roles := []string{string(role)}
	items, err := n.store.ListForUser(r.Context(), tenantID, userID, roles, limit, before)
	if err != nil {
		log.Printf("[NOTIF] Failed to list notifications: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list notifications"})
		return
	}

	hasMore := len(items) == limit

	// A6: project to the client-safe shape — routing metadata (other
	// recipients in user_ids, role/global targeting) is never parsed by
	// the Flutter client and must not leave the server.
	clientItems := make([]notificationHistoryItem, 0, len(items))
	for _, it := range items {
		clientItems = append(clientItems, notificationHistoryItem{
			ID:        it.ID,
			Type:      it.Type,
			TenantID:  it.TenantID,
			UserID:    it.UserID,
			JobID:     it.JobID,
			EventType: hub.JobEventType(it.Type, it.JobID),
			Title:     it.Title,
			Body:      it.Body,
			Timestamp: it.Timestamp,
			IsRead:    it.IsRead,
			Params:    it.Params,
			Texts:     templates.RenderAll(it.Type, it.Params),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"notifications": clientItems,
		"has_more":      hasMore,
	})
}

func resolveUserRoles(role hub.Role) []string {
	if role == "" {
		return nil
	}
	return []string{string(role)}
}

// notificationHistoryItem is the client-safe history projection (A6).
type notificationHistoryItem struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	TenantID  string    `json:"tenant_id"`
	UserID    string    `json:"user_id,omitempty"`
	JobID     string    `json:"job_id,omitempty"`
	EventType string    `json:"event_type,omitempty"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Timestamp time.Time `json:"timestamp"`
	IsRead    bool      `json:"is_read"`
	// PUSH-L10N: see hub.ClientNotification.
	Params map[string]string         `json:"params,omitempty"`
	Texts  map[string]templates.Text `json:"texts,omitempty"`
}

// ---------------------------------------------------------------------------
// POST /notifications/{id}/read
// ---------------------------------------------------------------------------

// MarkRead marks a single notification as read for the authenticated user.
func (n *Notification) MarkRead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	userID, tenantID, role, status, errMsg := n.authenticateHeader(r)
	if status != http.StatusOK {
		writeJSON(w, status, map[string]string{"error": errMsg})
		return
	}

	id := r.PathValue("id")
	if id == "" {
		trimmed := strings.TrimPrefix(r.URL.Path, "/notifications/")
		id = strings.TrimSuffix(trimmed, "/read")
	}
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "notification id required"})
		return
	}

	if storeUsable(n.store) {
		roles := resolveUserRoles(role)
		err := n.store.MarkRead(r.Context(), tenantID, userID, roles, id)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "notification not found"})
				return
			}
			log.Printf("[NOTIF] Failed to mark read: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to mark notification as read"})
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "notification marked as read"})
}

// ---------------------------------------------------------------------------
// POST /notifications/read-all
// ---------------------------------------------------------------------------

// ReadAll marks all notifications read for the authenticated user.
func (n *Notification) ReadAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	userID, tenantID, role, status, errMsg := n.authenticateHeader(r)
	if status != http.StatusOK {
		writeJSON(w, status, map[string]string{"error": errMsg})
		return
	}

	if storeUsable(n.store) {
		roles := resolveUserRoles(role)
		if err := n.store.MarkAllRead(r.Context(), tenantID, userID, roles); err != nil {
			log.Printf("[NOTIF] Failed to mark all read: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to mark all notifications as read"})
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "all notifications marked as read"})
}

// ---------------------------------------------------------------------------
// DELETE /notifications/{id}
// ---------------------------------------------------------------------------

// Delete removes a single notification for the authenticated user.
func (n *Notification) Delete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use DELETE"})
		return
	}

	userID, tenantID, role, status, errMsg := n.authenticateHeader(r)
	if status != http.StatusOK {
		writeJSON(w, status, map[string]string{"error": errMsg})
		return
	}

	id := r.PathValue("id")
	if id == "" {
		id = strings.TrimPrefix(r.URL.Path, "/notifications/")
	}
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "notification id required"})
		return
	}

	if storeUsable(n.store) {
		roles := resolveUserRoles(role)
		err := n.store.Delete(r.Context(), tenantID, userID, roles, id)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "notification not found"})
				return
			}
			log.Printf("[NOTIF] Failed to delete: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete notification"})
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "notification deleted"})
}

// ---------------------------------------------------------------------------
// DELETE /notifications
// ---------------------------------------------------------------------------

// DeleteAll clears all notifications for the authenticated user.
func (n *Notification) DeleteAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use DELETE"})
		return
	}

	userID, tenantID, role, status, errMsg := n.authenticateHeader(r)
	if status != http.StatusOK {
		writeJSON(w, status, map[string]string{"error": errMsg})
		return
	}

	if storeUsable(n.store) {
		roles := resolveUserRoles(role)
		if err := n.store.DeleteAll(r.Context(), tenantID, userID, roles); err != nil {
			log.Printf("[NOTIF] Failed to delete all: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete all notifications"})
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "all notifications deleted"})
}

func writeBytes(w http.ResponseWriter, data []byte) {
	handlerutil.WriteBytes(w, data)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	handlerutil.WriteJSON(w, status, data)
}

// acquireStreamSlot reserves one concurrent SSE stream slot for the tenant,
// returning false when the tenant already holds the maximum allowed.
func (n *Notification) acquireStreamSlot(tenantID string) bool {
	n.streamCapsMu.Lock()
	defer n.streamCapsMu.Unlock()
	if n.streamCaps[tenantID] >= maxConcurrentStreamsPerTenant {
		return false
	}
	n.streamCaps[tenantID]++
	return true
}

// releaseStreamSlot returns a previously acquired SSE stream slot.
func (n *Notification) releaseStreamSlot(tenantID string) {
	n.streamCapsMu.Lock()
	defer n.streamCapsMu.Unlock()
	if n.streamCaps[tenantID] > 0 {
		n.streamCaps[tenantID]--
	}
}

// GetNotificationsByJob returns notifications sent for a given job.
// GET /notifications/internal/by-job?job_id=...
func (n *Notification) GetNotificationsByJob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	internalToken := r.Header.Get("X-Internal-Token")
	if n.internalServiceToken == "" || subtle.ConstantTimeCompare([]byte(internalToken), []byte(n.internalServiceToken)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized internal token"})
		return
	}

	jobID := strings.TrimSpace(r.URL.Query().Get("job_id"))
	if jobID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing job_id parameter"})
		return
	}

	items, err := n.store.ListByJobID(r.Context(), jobID, 50)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to query notifications", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"job_id":        jobID,
		"notifications": items,
	})
}
