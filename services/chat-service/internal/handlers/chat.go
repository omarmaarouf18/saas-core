// Package handlers implements HTTP/WebSocket handlers for the chat-service.
package handlers

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/project/chat-service/internal/chat"
	"github.com/project/chat-service/internal/config"
	"github.com/project/chat-service/internal/store"
	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/jwtutil"
	"github.com/project/shared/infra/ratelimit"
	"github.com/project/shared/infra/resilience"
	"github.com/project/shared/infra/storage"
	"github.com/project/shared/infra/tlsutil"
	"github.com/redis/go-redis/v9"
)

const (
	// Time allowed to write a message to the peer.
	writeWait = 10 * time.Second
	// Time allowed to read the next pong message from the peer.
	pongWait = 60 * time.Second
	// Send pings to peer with this period. Must be less than pongWait.
	pingPeriod = (pongWait * 9) / 10
	// Maximum message size allowed from peer (64 KB).
	maxMessageSize = 64 * 1024
	// defaultTokenCacheCap caps tokenCache in memory (#22).
	// 10,000 entries require < 1 MB memory while easily serving peak concurrent
	// WebSocket connections across reconnection bursts and guarding against unbounded growth.
	defaultTokenCacheCap = 10000
)

// validTicketContextIDRegex enforces that ticket context_id is an identifier (alphanumeric, dashes, colons, underscores, max 64 chars)
var validTicketContextIDRegex = regexp.MustCompile(`^[a-zA-Z0-9_\-\.:]{1,64}$`)

// validBroadcastChannelRegex restricts location broadcast channels to job:<id> or fleet:<id> (#26).
// Senders: user-service jobs_handlers.go lines ~1732, ~1746, ~2008.
// ID format: alphanumeric, dashes, underscores, length 1-128 chars.
var validBroadcastChannelRegex = regexp.MustCompile(`^(job|fleet):[a-zA-Z0-9_\-]{1,128}$`)

const (
	ErrCodeInvalidChannel     = "invalid_channel"
	ErrCodeInvalidCoordinates = "invalid_coordinates"
	ErrCodeInvalidRequest     = "invalid_request"
	// ErrCodeAttachmentStorageUnavailable is the one stable code for
	// "attachment storage cannot be used right now". Always 503.
	ErrCodeAttachmentStorageUnavailable = "attachment_storage_unavailable"
)

// isDevOnlyEnv reports whether appEnv names local development or the test
// suite. It mirrors config.isDevOnlyAppEnv: trimmed, case-insensitive, and
// only "local" or "test".
func isDevOnlyEnv(appEnv string) bool {
	switch strings.ToLower(strings.TrimSpace(appEnv)) {
	case "local", "test":
		return true
	default:
		return false
	}
}

// writeAttachmentStorageUnavailable answers 503 attachment_storage_unavailable.
// The underlying error is logged by WriteSafeError, never returned.
func writeAttachmentStorageUnavailable(w http.ResponseWriter, r *http.Request) {
	handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, ErrCodeAttachmentStorageUnavailable, "attachment storage unavailable", errors.New("storage not initialized"))
}

func isValidCoordinate(lat, lon float64) bool {
	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90.0 || lat > 90.0 {
		return false
	}
	if math.IsNaN(lon) || math.IsInf(lon, 0) || lon < -180.0 || lon > 180.0 {
		return false
	}
	return true
}

// wsMessage is the expected JSON structure from WebSocket clients.
type wsMessage struct {
	Action  string `json:"action"`            // "subscribe", "unsubscribe", "message"
	Channel string `json:"channel,omitempty"` // target channel
	Content string `json:"content,omitempty"` // message content
}

// Chat holds dependencies for the WebSocket handlers.
type Chat struct {
	hub                    *chat.Hub
	store                  *store.MongoDB
	storage                storage.Storage
	authServiceURL         string
	userServiceURL         string
	tokenCache             map[string]cachedToken
	tokenCacheMu           sync.Mutex
	tokenCacheCap          int
	limiter                *handlerutil.RateLimiter
	wsLimiter              *handlerutil.RateLimiter
	wsMessageLimiter       *handlerutil.RateLimiter
	wsSubscribeLimiter     *handlerutil.RateLimiter
	internalServiceToken   string
	allowedOrigin          string
	authClient             *resilience.ResilienceClient
	userClient             *resilience.ResilienceClient
	notificationClient     *resilience.ResilienceClient
	notificationServiceURL string
	pumps                  atomic.Int64 // running read and write pumps
}

// WaitForConnections blocks until every WebSocket pump has returned or ctx is
// done. Call it after the HTTP server and the hub have stopped: closing the hub
// is what makes the pumps flush their queued messages and exit.
//
// It polls a counter instead of using a sync.WaitGroup, because a connection
// may still arrive during the wait if the HTTP shutdown timed out, and a
// WaitGroup does not allow Add from zero concurrently with Wait.
func (c *Chat) WaitForConnections(ctx context.Context) error {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for c.pumps.Load() > 0 {
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// NewChat creates a new Chat handler group.
func NewChat(hub *chat.Hub, s *store.MongoDB, cfg *config.Config, rdb *redis.Client, stor ...storage.Storage) *Chat {
	allowedOrigin := cfg.AllowedOrigin
	if allowedOrigin == "" {
		allowedOrigin = "http://localhost:3000"
	}
	handlerutil.InitCloudWatch(cfg.CloudWatchLogGroup)

	var client *http.Client
	if cfg.TLSCertPath != "" && cfg.TLSKeyPath != "" && cfg.TLSCAPath != "" {
		var err error
		client, err = tlsutil.NewClient(cfg.TLSCertPath, cfg.TLSKeyPath, cfg.TLSCAPath)
		if err != nil {
			log.Fatalf("[CHAT] Failed to initialize TLS http client: %v", err)
		}
	} else {
		client = http.DefaultClient
	}

	rl := ratelimit.NewRateLimiter(rdb, 5, 1*time.Minute, "chat")
	wsRl := ratelimit.NewRateLimiter(rdb, 30, 1*time.Minute, "chat:ws")
	wsMsgRl := ratelimit.NewRateLimiter(rdb, 60, 1*time.Minute, "chat:wsmsg")
	wsSubRl := ratelimit.NewRateLimiter(rdb, 30, 1*time.Minute, "chat:wssub")

	authClient := resilience.NewClient(client, "auth-service", 2, 5*time.Second)
	userClient := resilience.NewClient(client, "user-service", 2, 5*time.Second)
	notificationClient := resilience.NewClient(client, "notification-service", 2, 5*time.Second)

	var chatStorage storage.Storage
	if len(stor) > 0 && stor[0] != nil {
		chatStorage = stor[0]
	} else {
		// Assign to a concrete *LocalStorage first: assigning the result
		// straight into the storage.Storage interface would store a typed
		// nil on error and make the interface non-nil (KEY-FAILFAST).
		st, err := storage.NewLocalStorageWithPath(
			cfg.StorageBaseDir,
			cfg.StorageBaseURL,
			"/chat/attachments/view",
			cfg.AttachmentSigningSecret,
			cfg.AttachmentEncryptionKey,
			cfg.AppEnv,
		)
		if err != nil && isDevOnlyEnv(cfg.AppEnv) {
			// Local/test only: a missing or unwritable configured directory
			// should not block development. Outside local/test an ephemeral
			// temp directory would silently lose attachments, so it is not
			// used there (config.Load already refuses an unusable key).
			if tmpDir, tmpErr := os.MkdirTemp("", "chat_attachments_*"); tmpErr == nil {
				st, err = storage.NewLocalStorageWithPath(
					tmpDir,
					cfg.StorageBaseURL,
					"/chat/attachments/view",
					cfg.AttachmentSigningSecret,
					cfg.AttachmentEncryptionKey,
					cfg.AppEnv,
				)
			} else {
				err = tmpErr
			}
		}
		if err != nil {
			log.Printf("[CHAT] Attachment storage unavailable; upload and view will answer 503 %s: %v", ErrCodeAttachmentStorageUnavailable, err)
			chatStorage = nil
		} else {
			chatStorage = st
		}
	}

	return &Chat{
		hub:                    hub,
		store:                  s,
		storage:                chatStorage,
		authServiceURL:         cfg.AuthServiceURL,
		userServiceURL:         cfg.UserServiceURL,
		notificationServiceURL: cfg.NotificationServiceURL,
		tokenCache:             make(map[string]cachedToken),
		tokenCacheCap:          defaultTokenCacheCap,
		limiter:                handlerutil.NewRateLimiter(rl),
		wsLimiter:              handlerutil.NewRateLimiter(wsRl),
		wsMessageLimiter:       handlerutil.NewRateLimiter(wsMsgRl),
		wsSubscribeLimiter:     handlerutil.NewRateLimiter(wsSubRl),
		internalServiceToken:   cfg.InternalServiceToken,
		allowedOrigin:          allowedOrigin,
		authClient:             authClient,
		userClient:             userClient,
		notificationClient:     notificationClient,
	}
}

// RegisterRoutes mounts chat endpoints on the given ServeMux.
// Paths include the /chat/ prefix to align with the gateway's routing:
//
//	/api/v1/chat/ws → chat-service → /chat/ws
func (c *Chat) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/chat/ws", c.HandleWebSocket)
	mux.HandleFunc("/chat/history", c.GetHistory)
	mux.HandleFunc("/chat/internal/broadcast-location", c.BroadcastLocation)
	mux.HandleFunc("/chat/tickets", c.HandleCreateTicket)
	mux.HandleFunc("/chat/tickets/mine", c.GetCustomerTickets)
	mux.HandleFunc("/tickets/mine", c.GetCustomerTickets)
	mux.HandleFunc("/chat/admin/tickets", c.AdminListTickets)
	mux.HandleFunc("/admin/tickets", c.AdminListTickets)
	mux.HandleFunc("/chat/admin/tickets/accept", c.AdminAcceptTicket)
	mux.HandleFunc("/admin/tickets/accept", c.AdminAcceptTicket)
	mux.HandleFunc("/chat/admin/tickets/resolve", c.AdminResolveTicket)
	mux.HandleFunc("/admin/tickets/resolve", c.AdminResolveTicket)
	mux.HandleFunc("/chat/tickets/{id}/attachment", c.UploadTicketAttachment)
	mux.HandleFunc("/tickets/{id}/attachment", c.UploadTicketAttachment)
	mux.HandleFunc("/chat/tickets/attachment", c.UploadTicketAttachment)
	mux.HandleFunc("/tickets/attachment", c.UploadTicketAttachment)
	mux.HandleFunc("/chat/attachments/view", c.ViewAttachment)
	mux.HandleFunc("/attachments/view", c.ViewAttachment)
	mux.HandleFunc("/chat/internal/overview-stats", c.GetInternalOverviewStats)
	mux.HandleFunc("/chat/internal/admin-audit", c.InternalListAdminAudit)
	mux.HandleFunc("/chat/internal/account/erase", c.EraseAccount)
}

type cachedToken struct {
	expiry   time.Time
	username string
}

// verifyToken checks if the user is active/valid in auth-service and retrieves their username.
// Cache Reconnection & Simultaneous Connection behavior:
// - Querying auth-service's GetUser once per WebSocket connection caches the username in memory for 5 seconds.
// - If the same user connects simultaneously from another tab/device or reconnects after a disconnect:
//   - If within 5 seconds: verifyToken returns the cached username immediately, bypassing the auth-service HTTP request.
//   - If after 5 seconds: verifyToken fetches the latest username from auth-service, updating the cache.
//     This prevents hitting auth-service repeatedly during reconnection loops or simultaneous logins while allowing updates to propagate.
func (c *Chat) verifyToken(id string) (bool, string, error) {
	if id == "" {
		return false, "", nil
	}

	c.tokenCacheMu.Lock()
	cached, found := c.tokenCache[id]
	if found {
		if !time.Now().Before(cached.expiry) {
			delete(c.tokenCache, id)
			found = false
		}
	}
	c.tokenCacheMu.Unlock()

	if found {
		return true, cached.username, nil
	}

	// Verify against auth-service (internal service-to-service call)
	authURL := fmt.Sprintf("%s/auth/user?%s", c.authServiceURL, url.Values{"id": {id}}.Encode())
	// #nosec G704 //nolint:gosec -- target is internal service URL, ID is encoded with url.Values
	req, err := http.NewRequest("GET", authURL, nil)
	if err != nil {
		log.Printf("[CHAT] Error building auth-service request: %v", err)
		return false, "", err
	}
	req.Header.Set("X-Internal-Token", c.internalServiceToken)
	resp, err := c.authClient.Do(req)
	if err != nil {
		log.Printf("[CHAT] Error calling auth-service: %v", err)
		return false, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		var user struct {
			ID       string `json:"id"`
			Username string `json:"username"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&user); err == nil && user.ID != "" {
			c.setCachedToken(id, user.Username, time.Now().Add(5*time.Second))
			return true, user.Username, nil
		}
	}
	return false, "", nil
}

func (c *Chat) setCachedToken(id, username string, expiry time.Time) {
	c.tokenCacheMu.Lock()
	defer c.tokenCacheMu.Unlock()

	capLimit := c.tokenCacheCap
	if capLimit <= 0 {
		capLimit = defaultTokenCacheCap
	}

	// Only sweep expired entries when the cache is at or over its capacity.
	// This avoids an O(N) map scan under the mutex on every insert below capacity.
	if len(c.tokenCache) >= capLimit {
		now := time.Now()
		for k, v := range c.tokenCache {
			if !now.Before(v.expiry) {
				delete(c.tokenCache, k)
			}
		}

		// If still at or over cap after removing expired entries, evict the entry closest to expiry.
		if len(c.tokenCache) >= capLimit {
			var oldestKey string
			var oldestExpiry time.Time
			first := true
			for k, v := range c.tokenCache {
				if first || v.expiry.Before(oldestExpiry) {
					oldestKey = k
					oldestExpiry = v.expiry
					first = false
				}
			}
			if !first {
				delete(c.tokenCache, oldestKey)
			}
		}
	}

	c.tokenCache[id] = cachedToken{
		expiry:   expiry,
		username: username,
	}
}

func (c *Chat) canAccessChannel(userID, channel string) (bool, error) {
	if strings.HasPrefix(channel, "ticket:") {
		ticketID := strings.TrimPrefix(channel, "ticket:")
		ticket, err := c.store.GetTicket(context.Background(), ticketID)
		if err != nil {
			return false, nil
		}
		return userID == ticket.CustomerID || (ticket.AssignedAgentID != "" && userID == ticket.AssignedAgentID) || (ticket.AssignedReviewer != "" && userID == ticket.AssignedReviewer), nil
	}

	if strings.HasPrefix(channel, "fleet:") {
		ownerID := strings.TrimPrefix(channel, "fleet:")
		if ownerID == "" || userID != ownerID {
			return false, nil
		}

		url := fmt.Sprintf("%s/auth/user?%s", c.authServiceURL, url.Values{"id": {userID}}.Encode())
		// #nosec G704 //nolint:gosec -- target is internal service URL, userID is validated
		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return false, err
		}
		req.Header.Set("X-Internal-Token", c.internalServiceToken)

		resp, err := c.authClient.Do(req)
		if err != nil {
			return false, err
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return false, fmt.Errorf("unexpected status code from auth-service: %d", resp.StatusCode)
		}

		var user struct {
			ID   string `json:"id"`
			Role string `json:"role"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
			return false, err
		}

		return user.ID == userID && user.Role == "owner", nil
	}

	if !strings.HasPrefix(channel, "job:") {
		return false, nil
	}
	jobID := strings.TrimPrefix(channel, "job:")
	if jobID == "" {
		return false, nil
	}

	url := fmt.Sprintf("%s/users/jobs/get?%s", c.userServiceURL, url.Values{"id": {jobID}}.Encode())
	// #nosec G704 //nolint:gosec -- target is internal service URL, jobID is validated
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("X-Internal-Token", c.internalServiceToken)

	resp, err := c.userClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("unexpected status code from user-service: %d", resp.StatusCode)
	}

	var job struct {
		OwnerID                  string `json:"owner_id"`
		EmployeeID               string `json:"employee_id"`
		UserID                   string `json:"user_id"`
		Status                   string `json:"status"`
		CurrentOfferedEmployeeID string `json:"current_offered_employee_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&job); err != nil {
		return false, err
	}
	isOfferedCourier := job.Status == "pending_dispatch" && job.CurrentOfferedEmployeeID != "" && userID == job.CurrentOfferedEmployeeID
	return userID == job.OwnerID || userID == job.UserID || (job.EmployeeID != "" && userID == job.EmployeeID) || isOfferedCourier, nil
}

// HandleWebSocket upgrades the HTTP connection to a WebSocket protocol.
// The client may provide the token via:
// - Header: Authorization: Bearer <token>
// - Header: X-Reviewer-Token: <token>
// - WebSocket subprotocol: Sec-WebSocket-Protocol: kyc-console-auth, <token>
// - Query parameter: GET /chat/ws?token=<user_token> (deprecated: leaks into access logs)
func (c *Chat) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	ip := handlerutil.GetIP(r)
	if limited, remaining := c.wsLimiter.CheckAndRecord(ip); limited {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many requests, locked out for %.0f seconds", remaining.Seconds()),
		})
		return
	}

	var token string
	var requestedAuthSubprotocol bool

	// 1. Extract from WebSocket subprotocols (e.g., "Sec-WebSocket-Protocol: kyc-console-auth, <token>")
	for _, h := range r.Header.Values("Sec-WebSocket-Protocol") {
		for _, v := range strings.Split(h, ",") {
			part := strings.TrimSpace(v)
			if part == "kyc-console-auth" {
				requestedAuthSubprotocol = true
			} else if requestedAuthSubprotocol && token == "" && part != "" {
				token = part
			}
		}
	}

	// 2. Extract from standard headers
	if token == "" {
		if auth := r.Header.Get("Authorization"); auth != "" {
			if strings.HasPrefix(auth, "Bearer ") {
				token = strings.TrimPrefix(auth, "Bearer ")
			} else {
				token = auth
			}
		}
	}
	if token == "" {
		token = r.Header.Get("X-Reviewer-Token")
	}
	if token == "" {
		token = r.Header.Get("X-Auth-Token")
	}

	// 3. Fallback: Parse the token query parameter (deprecated)
	if token == "" {
		token = r.URL.Query().Get("token")
	}

	if token == "" {
		http.Error(w, `{"error": "missing token"}`, http.StatusUnauthorized)
		return
	}

	var userID string
	var username string
	agent, err := c.store.GetAgentByToken(r.Context(), token)
	if err == nil && agent != nil {
		// NOTE: Support agents are system operator identities stored in the support_agents collection,
		// which does not have a profile or username field. Reusing "Agent " + agent.ID is intentional
		// as system support operators do not have an associated models.User account.
		userID = agent.ID
		username = "Agent " + agent.ID
	} else if reviewer, rerr := c.verifyReviewerToken(r.Context(), token); rerr == nil && reviewer != nil {
		userID = reviewer.ID
		username = reviewer.Name
		if username == "" {
			username = "Reviewer " + reviewer.ID
		}
	} else {
		// 1. Primary trust boundary: Validate JWT token signature and expiry locally
		claims, err := jwtutil.ValidateToken(token)
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusForbidden, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
			return
		}

		// 2. Secondary trust boundary: verify against auth-service (using user ID)
		active, uname, err := c.verifyToken(claims.UserID)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error":   "service_unavailable",
				"message": "Authentication service is temporarily unavailable. Please try again later.",
			})
			return
		}
		if !active {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "user associated with token is not active or verified"})
			return
		}
		userID = claims.UserID
		username = uname
	}

	// Upgrade HTTP → WebSocket.
	var upgrader = websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			return c.isOriginAllowed(r.Header.Get("Origin"))
		},
	}
	var respHeader http.Header
	if requestedAuthSubprotocol {
		upgrader.Subprotocols = []string{"kyc-console-auth"}
		respHeader = http.Header{
			"Sec-WebSocket-Protocol": []string{"kyc-console-auth"},
		}
	}
	// Count both pumps before the upgrade: http.Server.Shutdown waits for this
	// request until the connection is hijacked, so WaitForConnections, which
	// runs after it, cannot miss a connection.
	c.pumps.Add(2)
	conn, err := upgrader.Upgrade(w, r, respHeader)
	if err != nil {
		c.pumps.Add(-2)
		// #nosec G706 //nolint:gosec -- userID is from verified JWT claims, log injection not possible
		log.Printf("[WS] Upgrade failed for user=%s: %v", userID, err)
		return
	}

	// Create a new hub client.
	client := &chat.Client{
		ID:       userID,
		Username: username,
		Channels: make(map[string]bool),
		Send:     make(chan []byte, 256),
	}

	// Register with the hub.
	if !c.hub.RegisterClient(client) {
		c.pumps.Add(-2)
		_ = conn.WriteControl(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseGoingAway, "server shutting down"),
			time.Now().Add(writeWait))
		_ = conn.Close()
		return
	}

	// #nosec G706 //nolint:gosec -- userID is from verified JWT claims, RemoteAddr is net.Addr, log injection not possible
	log.Printf("[WS] Connection established: user_id=%s remote=%s", userID, conn.RemoteAddr())

	// Launch read/write pumps in separate goroutines.
	// #nosec G118 //nolint:gosec -- websocket write pump outlives request context scope
	go c.writePump(conn, client)
	// #nosec G118 //nolint:gosec -- websocket read pump outlives request context scope
	go c.readPump(conn, client)
}

// GET /chat/history?channel=<channel>&limit=<n>
func (c *Chat) GetHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed, use GET"})
		return
	}

	channel := r.URL.Query().Get("channel")
	if channel == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "channel parameter is required"})
		return
	}

	requesterToken := r.Header.Get("X-Reviewer-Token")
	if requesterToken == "" {
		authHeader := r.Header.Get("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			requesterToken = strings.TrimPrefix(authHeader, "Bearer ")
		}
	}
	if requesterToken == "" {
		requesterToken = r.URL.Query().Get("requester_id")
	}
	if requesterToken == "" {
		requesterToken = r.URL.Query().Get("token")
	}
	if requesterToken == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requester_id parameter is required"})
		return
	}

	var userID string
	agent, err := c.store.GetAgentByToken(r.Context(), requesterToken)
	if err == nil && agent != nil {
		userID = agent.ID
	} else if reviewer, rerr := c.verifyReviewerToken(r.Context(), requesterToken); rerr == nil && reviewer != nil {
		userID = reviewer.ID
	} else {
		claims, err := jwtutil.ValidateToken(requesterToken)
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusForbidden, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
			return
		}

		active, _, err := c.verifyToken(claims.UserID)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error":   "service_unavailable",
				"message": "Authentication service is temporarily unavailable. Please try again later.",
			})
			return
		}
		if !active {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "user associated with token is not active or verified"})
			return
		}
		userID = claims.UserID
	}

	allowed, err := c.canAccessChannel(userID, channel)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error":   "service_unavailable",
			"message": "User service is temporarily unavailable. Please try again later.",
		})
		return
	}
	if !allowed {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "not authorized for this channel"})
		return
	}

	limitStr := r.URL.Query().Get("limit")
	limit := int64(50)
	if limitStr != "" {
		const maxHistoryLimit = 500
		if l, err := strconv.ParseInt(limitStr, 10, 64); err == nil && l > 0 {
			if l > maxHistoryLimit {
				l = maxHistoryLimit
			}
			limit = l
		}
	}

	history, err := c.store.GetHistory(r.Context(), channel, limit)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to retrieve chat history", err)
		return
	}

	writeJSON(w, http.StatusOK, history)
}

// readPump reads messages from the WebSocket connection and dispatches
// them to the hub based on the action type.
func (c *Chat) readPump(conn *websocket.Conn, client *chat.Client) {
	defer c.pumps.Add(-1)
	defer func() {
		c.hub.UnregisterClient(client)
		_ = conn.Close()
		log.Printf("[WS] Read pump closed: %s", client.ID)
	}()

	conn.SetReadLimit(maxMessageSize)
	_ = conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				log.Printf("[WS] Unexpected close from %s: %v", client.ID, err)
			}
			break
		}

		var msg wsMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			log.Printf("[WS] Invalid JSON from %s: %v", client.ID, err)
			continue
		}

		switch msg.Action {
		case "subscribe":
			if msg.Channel != "" {
				// Per-client post-handshake flood guard: bound subscription
				// attempts before each triggers an outbound authz call.
				if limited, remaining := c.wsSubscribeLimiter.CheckAndRecord(client.ID); limited {
					sendWSError(client, msg.Channel, "rate_limited", fmt.Sprintf("subscribe rate limit exceeded; retry in %.0f seconds", remaining.Seconds()))
					continue
				}
				allowed, err := c.canAccessChannel(client.ID, msg.Channel)
				if err != nil {
					denied, _ := json.Marshal(map[string]string{
						"type":    "error",
						"channel": msg.Channel,
						"error":   "service_unavailable",
						"message": "User service is temporarily unavailable. Please try again later.",
					})
					client.TrySend(denied)
					continue
				}
				if !allowed {
					denied, _ := json.Marshal(map[string]string{
						"type":    "error",
						"channel": msg.Channel,
						"error":   "not authorized for this channel",
					})
					client.TrySend(denied)
					continue // do NOT fall through to hub.Subscribe
				}

				c.hub.Subscribe(client, msg.Channel)
				// Send confirmation back to the client.
				confirm, _ := json.Marshal(map[string]string{
					"type":    "subscribed",
					"channel": msg.Channel,
				})
				client.TrySend(confirm)
			}

		case "unsubscribe":
			if msg.Channel != "" {
				c.hub.Unsubscribe(client, msg.Channel)
				confirm, _ := json.Marshal(map[string]string{
					"type":    "unsubscribed",
					"channel": msg.Channel,
				})
				client.TrySend(confirm)
			}

		case "message":
			if msg.Content != "" {
				// Per-client post-handshake flood guard: bound messages before
				// each triggers an authz call, a Mongo persist, and a fan-out.
				if limited, remaining := c.wsMessageLimiter.CheckAndRecord(client.ID); limited {
					log.Printf("[WS RATE LIMITED] Client %s exceeded message rate on channel %q", client.ID, msg.Channel)
					sendWSError(client, msg.Channel, "rate_limited", fmt.Sprintf("message rate limit exceeded; retry in %.0f seconds", remaining.Seconds()))
					continue
				}
				allowed, err := c.canAccessChannel(client.ID, msg.Channel)
				if err != nil {
					denied, _ := json.Marshal(map[string]string{
						"type":    "error",
						"channel": msg.Channel,
						"error":   "service_unavailable",
						"message": "User service is temporarily unavailable. Please try again later.",
					})
					client.TrySend(denied)
					continue
				}
				if !allowed {
					log.Printf("[CHAT BLOCKED] Client %s attempted to send message to channel %q, but access is unauthorized", client.ID, msg.Channel)
					clientIP := conn.RemoteAddr().String()
					if idx := strings.LastIndex(clientIP, ":"); idx != -1 {
						clientIP = clientIP[:idx]
					}
					handlerutil.ShipSecurityEvent(context.Background(), "CHAT_BLOCKED", "chat-service", client.ID, "", fmt.Sprintf("attempted to send message to channel %s", msg.Channel), clientIP)
					denied, _ := json.Marshal(map[string]string{
						"type":    "error",
						"channel": msg.Channel,
						"error":   "not authorized for this channel",
					})
					client.TrySend(denied)
					continue
				}

				// Capture point-in-time snapshot of the username at send-time (not live-resolved later).
				// Consistent with Slack/Discord design, if the username changes in the future,
				// historical messages will still display the username that was active when sent.
				senderUsername := client.Username
				if strings.HasPrefix(msg.Channel, "ticket:") {
					ticketID := strings.TrimPrefix(msg.Channel, "ticket:")
					ticket, err := c.store.GetTicket(context.Background(), ticketID)
					if err == nil && ticket != nil {
						// Reviewer/agent messages sent in ticket channels use "Support Team" label
						// consistent with AdminResolveTicket, protecting reviewer privacy.
						if client.ID != ticket.CustomerID {
							senderUsername = "Support Team"
						}
					}
				}

				chatMsg := &chat.Message{
					Channel:        msg.Channel,
					SenderID:       client.ID,
					SenderUsername: senderUsername,
					Content:        msg.Content,
					Type:           "message",
				}

				// Persist message to MongoDB store
				if err := c.store.PersistMessage(context.Background(), chatMsg); err != nil {
					log.Printf("[WS] Failed to persist message: %v", err)
					denied, _ := json.Marshal(map[string]string{
						"type":    "error",
						"channel": msg.Channel,
						"error":   "failed to persist message",
					})
					client.TrySend(denied)
					continue
				}

				if !c.hub.Publish(chatMsg) {
					log.Printf("[WS] Hub stopped: message %s is stored but was not delivered live", chatMsg.ID)
				}
			}

		default:
			log.Printf("[WS] Unknown action %q from %s", msg.Action, client.ID)
		}
	}
}

// writePump pumps messages from the hub to the WebSocket connection.
// It also sends periodic pings to detect dead connections.
func (c *Chat) writePump(conn *websocket.Conn, client *chat.Client) {
	defer c.pumps.Add(-1)
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = conn.Close()
		log.Printf("[WS] Write pump closed: %s", client.ID)
	}()

	for {
		select {
		case message, ok := <-client.Send:
			_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				// Hub closed the channel — send a close frame.
				_ = conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			if _, err := w.Write(message); err != nil {
				return
			}

			// Batch any queued messages into the current write.
			n := len(client.Send)
			for i := 0; i < n; i++ {
				if _, err := w.Write([]byte("\n")); err != nil {
					return
				}
				if _, err := w.Write(<-client.Send); err != nil {
					return
				}
			}

			if err := w.Close(); err != nil {
				return
			}

		case <-ticker.C:
			// Defense-in-depth: check if user token has been revoked / suspended (F-03)
			if jwtutil.IsUserRevoked(client.ID) {
				log.Printf("[WS] Terminating connection on heartbeat: user %s is revoked", client.ID)
				_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "account suspended"))
				return
			}
			_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// POST /chat/internal/broadcast-location
// ---------------------------------------------------------------------------

func (c *Chat) BroadcastLocation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	// Validate internal token
	gotToken := r.Header.Get("X-Internal-Token")
	// Empty-secret guard (QA audit Q23): never authenticate when unconfigured.
	if c.internalServiceToken == "" || subtle.ConstantTimeCompare([]byte(gotToken), []byte(c.internalServiceToken)) != 1 {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: invalid internal token"})
		return
	}

	var req struct {
		Channel    string  `json:"channel"`
		Latitude   float64 `json:"latitude"`
		Longitude  float64 `json:"longitude"`
		EmployeeID string  `json:"employee_id"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	if req.Channel == "" || req.EmployeeID == "" {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, ErrCodeInvalidRequest, "channel and employee_id are required", nil)
		return
	}

	if !validBroadcastChannelRegex.MatchString(req.Channel) {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, ErrCodeInvalidChannel, "channel must be job:<id> or fleet:<id>", nil)
		return
	}

	if !isValidCoordinate(req.Latitude, req.Longitude) {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, ErrCodeInvalidCoordinates, "latitude must be between -90 and 90, longitude between -180 and 180", nil)
		return
	}

	msg := &chat.Message{
		Channel:    req.Channel,
		Type:       "location_update",
		Latitude:   &req.Latitude,
		Longitude:  &req.Longitude,
		EmployeeID: req.EmployeeID,
	}

	if !c.hub.Publish(msg) {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "service is shutting down"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "success", "message": "location broadcasted"})
}

func (c *Chat) HandleCreateTicket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed, use POST"})
		return
	}

	token := r.URL.Query().Get("token")
	if token == "" {
		authHeader := r.Header.Get("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			token = strings.TrimPrefix(authHeader, "Bearer ")
		}
	}
	if token == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing token"})
		return
	}

	claims, err := jwtutil.ValidateToken(token)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusForbidden, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
		return
	}

	// Rate limiting check
	if limited, remaining := c.limiter.CheckAndRecord("ticket_create:" + claims.UserID); limited {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many requests, locked out for %.0f seconds", remaining.Seconds()),
		})
		return
	}

	var req struct {
		ContextID string `json:"context_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	contextID := strings.TrimSpace(req.ContextID)
	if contextID != "" {
		if len(contextID) > 64 || !validTicketContextIDRegex.MatchString(contextID) {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error":   "invalid_context_id",
				"code":    "invalid_context_id",
				"message": "context_id must be empty or a valid identifier format (up to 64 alphanumeric characters, dashes, and underscores)",
			})
			return
		}
	}

	ticket, err := c.store.CreateTicketAndAssign(r.Context(), claims.UserID, contextID)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to create ticket", err)
		return
	}

	// Structured logs
	handlerutil.ShipSecurityEvent(r.Context(), "TICKET_CREATED", "chat-service", claims.UserID, "", fmt.Sprintf("created ticket %s", ticket.ID), handlerutil.GetClientIP(r))
	if ticket.AssignedAgentID != "" {
		handlerutil.ShipSecurityEvent(r.Context(), "TICKET_ASSIGNED", "chat-service", ticket.AssignedAgentID, "", fmt.Sprintf("ticket %s assigned to agent %s", ticket.ID, ticket.AssignedAgentID), handlerutil.GetClientIP(r))
	} else {
		handlerutil.ShipSecurityEvent(r.Context(), "TICKET_QUEUED", "chat-service", claims.UserID, "", fmt.Sprintf("ticket %s queued - no agents available", ticket.ID), handlerutil.GetClientIP(r))
	}

	writeJSON(w, http.StatusCreated, ticket)
}

// CustomerListTicketsResponse is the JSON payload for GET /chat/tickets/mine.
type CustomerListTicketsResponse struct {
	Tickets []store.ComplaintTicket `json:"tickets"`
	Total   int                     `json:"total"`
	Page    int                     `json:"page"`
	Limit   int                     `json:"limit"`
}

// GetCustomerTickets lists support tickets submitted by the authenticated customer.
// GET /chat/tickets/mine & GET /tickets/mine
func (c *Chat) GetCustomerTickets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed, use GET"})
		return
	}

	token := r.URL.Query().Get("token")
	if token == "" {
		authHeader := r.Header.Get("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			token = strings.TrimPrefix(authHeader, "Bearer ")
		}
	}
	if token == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing token"})
		return
	}

	claims, err := jwtutil.ValidateToken(token)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeInvalidToken, "invalid or expired token", err)
		return
	}

	// Rate limiting check
	if limited, remaining := c.limiter.CheckAndRecord("tickets_mine:" + claims.UserID); limited {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many requests, locked out for %.0f seconds", remaining.Seconds()),
		})
		return
	}

	page := int64(1)
	if pStr := r.URL.Query().Get("page"); pStr != "" {
		if p, err := strconv.ParseInt(pStr, 10, 64); err == nil && p > 0 {
			page = p
		}
	}

	limit := int64(20)
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if l, err := strconv.ParseInt(lStr, 10, 64); err == nil && l > 0 && l <= 100 {
			limit = l
		}
	}

	tickets, total, err := c.store.ListCustomerTickets(r.Context(), claims.UserID, page, limit)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to list customer tickets", err)
		return
	}

	handlerutil.ShipSecurityEvent(r.Context(), "CUSTOMER_TICKETS_LISTED", "chat-service", claims.UserID, "", fmt.Sprintf("listed %d tickets (total=%d, page=%d)", len(tickets), total, page), handlerutil.GetClientIP(r))

	writeJSON(w, http.StatusOK, CustomerListTicketsResponse{
		Tickets: tickets,
		Total:   int(total),
		Page:    int(page),
		Limit:   int(limit),
	})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	handlerutil.WriteJSON(w, status, data)
}

// sendWSError pushes an error frame to a WebSocket client without blocking
// the read pump when the client's send buffer is full.
func sendWSError(client *chat.Client, channel, code, message string) {
	b, _ := json.Marshal(map[string]string{
		"type":    "error",
		"channel": channel,
		"error":   code,
		"message": message,
	})
	client.TrySend(b)
}

// isOriginAllowed enforces the WebSocket origin allow-list. Non-browser
// clients (dart:io WebSocket on Android/iOS, CLI tools) send NO Origin header
// and are admitted — browser-style CSRF does not apply to them. A PRESENT
// Origin must match any entry in the configured origin allow-list
// (comma-separated), the official reviewer console domain, or the default
// local origin (http://localhost:3000) for mobile release and dev compatibility.
func (c *Chat) isOriginAllowed(origin string) bool {
	if origin == "" || origin == "http://localhost:3000" {
		return true
	}
	if c.allowedOrigin == "*" {
		return true
	}
	for _, o := range strings.Split(c.allowedOrigin, ",") {
		if strings.TrimSpace(o) == origin {
			return true
		}
	}
	if origin == "https://kyc.logiclinkeg.tech" {
		return true
	}
	return false
}

// resolveCaller identifies the caller across support agents, reviewers, and customers.
func (c *Chat) resolveCaller(r *http.Request) (string, string, error) {
	token := r.Header.Get("X-Reviewer-Token")
	if token == "" {
		token = r.Header.Get("X-Agent-Token")
	}
	if token == "" {
		authHeader := r.Header.Get("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			token = strings.TrimPrefix(authHeader, "Bearer ")
		}
	}
	if token == "" {
		token = r.URL.Query().Get("token")
	}
	if token == "" {
		token = r.URL.Query().Get("requester_id")
	}
	if token == "" {
		return "", "", fmt.Errorf("missing authentication token")
	}

	// 1. Support agent token check
	agent, err := c.store.GetAgentByToken(r.Context(), token)
	if err == nil && agent != nil {
		return agent.ID, "Agent " + agent.ID, nil
	}

	// 2. Reviewer token check
	if reviewer, rerr := c.verifyReviewerToken(r.Context(), token); rerr == nil && reviewer != nil {
		name := reviewer.Name
		if name == "" {
			name = "Reviewer " + reviewer.ID
		}
		return reviewer.ID, name, nil
	}

	// 3. User JWT check
	claims, err := jwtutil.ValidateToken(token)
	if err == nil && claims != nil {
		if c.authServiceURL != "" {
			active, uname, verr := c.verifyToken(claims.UserID)
			if verr == nil && active {
				if uname == "" {
					uname = claims.Email
				}
				if uname == "" {
					uname = claims.UserID
				}
				return claims.UserID, uname, nil
			}
		}
		name := claims.Email
		if name == "" {
			name = claims.UserID
		}
		return claims.UserID, name, nil
	}

	return "", "", fmt.Errorf("invalid token")
}

// extractTicketID extracts the ticket ID from PathValue, URL path, query, or form.
func extractTicketID(r *http.Request) string {
	if id := r.PathValue("id"); id != "" {
		return id
	}
	path := strings.Trim(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if part == "tickets" && i+1 < len(parts) {
			candidate := parts[i+1]
			if candidate != "attachment" && candidate != "mine" && candidate != "accept" && candidate != "resolve" {
				return candidate
			}
		}
	}
	if id := r.URL.Query().Get("ticket_id"); id != "" {
		return id
	}
	return r.FormValue("ticket_id")
}

// UploadTicketAttachment handles file upload for a ticket chat channel.
// POST /chat/tickets/{id}/attachment
func (c *Chat) UploadTicketAttachment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	if c.storage == nil {
		writeAttachmentStorageUnavailable(w, r)
		return
	}

	callerID, callerUsername, err := c.resolveCaller(r)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeUnauthorized, "unauthorized", err)
		return
	}

	ticketID := extractTicketID(r)
	if ticketID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ticket_id is required"})
		return
	}

	ticket, err := c.store.GetTicket(r.Context(), ticketID)
	if err != nil || ticket == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "ticket not found"})
		return
	}

	allowed, err := c.canAccessChannel(callerID, "ticket:"+ticketID)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "service temporarily unavailable", err)
		return
	}
	if !allowed {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "not authorized for this ticket"})
		return
	}

	// Bound upload body to 10MB
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	// #nosec G120 //nolint:gosec -- body is bounded by http.MaxBytesReader, preventing memory exhaustion
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		if strings.Contains(err.Error(), "request body too large") || strings.Contains(err.Error(), "too large") {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "file exceeds maximum allowed size of 10MB"})
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file is required"})
		return
	}
	defer file.Close()

	if header.Size <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file cannot be empty"})
		return
	}
	if header.Size > 10<<20 {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "file exceeds maximum allowed size of 10MB"})
		return
	}

	// Sniff MIME type
	sniffBuf := make([]byte, 512)
	n, err := file.Read(sniffBuf)
	if err != nil && err != io.EOF {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInternal, "failed to read file", err)
		return
	}
	detectedType := http.DetectContentType(sniffBuf[:n])
	baseType := strings.TrimSpace(strings.Split(detectedType, ";")[0])
	if bytes.HasPrefix(sniffBuf[:n], []byte("%PDF-")) {
		baseType = "application/pdf"
	}

	if baseType != "image/jpeg" && baseType != "image/png" && baseType != "application/pdf" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported file type: only JPEG, PNG, and PDF files are allowed"})
		return
	}

	var reader io.Reader
	if seeker, ok := file.(io.Seeker); ok {
		if _, err := seeker.Seek(0, io.SeekStart); err != nil {
			reader = io.MultiReader(bytes.NewReader(sniffBuf[:n]), file)
		} else {
			reader = file
		}
	} else {
		reader = io.MultiReader(bytes.NewReader(sniffBuf[:n]), file)
	}

	filename := filepath.Base(header.Filename)
	if filename == "" || filename == "." || filename == "/" {
		filename = "attachment"
	}
	key := fmt.Sprintf("tickets/%s/%d_%s", ticketID, time.Now().UnixNano(), filename)

	if err := c.storage.Upload(r.Context(), key, reader, baseType); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to store attachment", err)
		return
	}

	claims := storage.DocClaims{
		Key:      key,
		TicketID: ticketID,
		UserID:   callerID,
	}
	signedURL, err := c.storage.GetSignedURLWithClaims(r.Context(), "/chat/attachments/view", claims, 24*time.Hour)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to generate signed URL", err)
		return
	}

	content := strings.TrimSpace(r.FormValue("content"))
	if content == "" {
		content = header.Filename
	}

	now := time.Now().UTC()
	msg := &chat.Message{
		Channel:        "ticket:" + ticketID,
		SenderID:       callerID,
		SenderUsername: callerUsername,
		Content:        content,
		Type:           "attachment",
		AttachmentKey:  key,
		AttachmentURL:  signedURL,
		AttachmentName: header.Filename,
		AttachmentType: baseType,
		AttachmentSize: header.Size,
		CreatedAt:      &now,
	}

	if err := c.store.PersistMessage(r.Context(), msg); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to persist message", err)
		return
	}

	if !c.hub.Publish(msg) {
		log.Printf("[CHAT] Hub stopped: attachment message %s is stored but was not delivered live", msg.ID)
	}

	handlerutil.ShipSecurityEvent(r.Context(), "TICKET_ATTACHMENT_UPLOADED", "chat-service", callerID, ticket.CustomerID, fmt.Sprintf("uploaded attachment %s (key=%s, size=%d, type=%s) for ticket %s", header.Filename, key, header.Size, baseType, ticketID), handlerutil.GetClientIP(r))

	writeJSON(w, http.StatusOK, msg)
}

// ViewAttachment verifies access and streams the decrypted attachment file.
// GET /chat/attachments/view?token=...
func (c *Chat) ViewAttachment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use GET"})
		return
	}

	if c.storage == nil {
		writeAttachmentStorageUnavailable(w, r)
		return
	}

	tokenStr := r.URL.Query().Get("token")
	if tokenStr == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing token query parameter"})
		return
	}

	claims, err := c.storage.ValidateSignedURLTokenWithClaims(tokenStr)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusForbidden, handlerutil.ErrCodeInvalidToken, "invalid or expired attachment token", err)
		return
	}

	// Verify channel access for ticket attachments
	if claims.TicketID != "" {
		callerID, _, err := c.resolveCaller(r)
		checkUser := claims.UserID
		if err == nil && callerID != "" {
			checkUser = callerID
		}

		if checkUser == "" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "unauthorized attachment access"})
			return
		}

		allowed, err := c.canAccessChannel(checkUser, "ticket:"+claims.TicketID)
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "service temporarily unavailable", err)
			return
		}
		if !allowed {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "not authorized to view attachments for this ticket"})
			return
		}
	}

	fileRC, err := c.storage.OpenFile(claims.Key)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "attachment not found or failed to decrypt"})
		return
	}
	defer fileRC.Close()

	ext := strings.ToLower(filepath.Ext(claims.Key))
	contentType := "application/octet-stream"
	switch ext {
	case ".jpg", ".jpeg":
		contentType = "image/jpeg"
	case ".png":
		contentType = "image/png"
	case ".pdf":
		contentType = "application/pdf"
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")

	filename := filepath.Base(claims.Key)
	if idx := strings.Index(filename, "_"); idx != -1 {
		filename = filename[idx+1:]
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, filename))

	handlerutil.ShipSecurityEvent(r.Context(), "TICKET_ATTACHMENT_VIEWED", "chat-service", claims.UserID, "", fmt.Sprintf("viewed attachment key=%s ticket=%s", claims.Key, claims.TicketID), handlerutil.GetClientIP(r))

	if _, err := io.Copy(w, fileRC); err != nil {
		log.Printf("[CHAT] Error streaming attachment: %v", err)
	}
}
