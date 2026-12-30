package e2e

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/project/shared/infra/jwtutil"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Config struct {
	GatewayURL    string
	ConsoleURL    string
	MongoURI      string
	RedisURI      string
	JWTSecret     string
	InternalToken string
	// AdminToken guards /api/v1/admin/version-config (SEC-02). Read from
	// ADMIN_API_TOKEN; no real value is hard-coded here.
	AdminToken string
}

func LoadConfig() *Config {
	cfg := &Config{
		GatewayURL:    os.Getenv("STAGING_GATEWAY_URL"),
		ConsoleURL:    os.Getenv("STAGING_CONSOLE_URL"),
		MongoURI:      os.Getenv("STAGING_MONGO_URI"),
		RedisURI:      os.Getenv("STAGING_REDIS_URI"),
		JWTSecret:     os.Getenv("JWT_SECRET"),
		InternalToken: os.Getenv("INTERNAL_SERVICE_TOKEN"),
		AdminToken:    os.Getenv("ADMIN_API_TOKEN"),
	}
	if cfg.GatewayURL == "" {
		cfg.GatewayURL = "http://localhost:8088"
	}
	if cfg.ConsoleURL == "" {
		cfg.ConsoleURL = "http://localhost:8091"
	}
	// Fallbacks below are clearly fake placeholders matching
	// infrastructure/staging/.env.staging.example, which is what the CI
	// release gate (scripts/staging_up.sh) provisions the stack from.
	// No real secret is hard-coded here; the env vars above always win.
	if cfg.MongoURI == "" {
		cfg.MongoURI = "mongodb://staging_root:CHANGE_ME_PASSWORD@localhost:27018/?authSource=admin"
	}
	if cfg.RedisURI == "" {
		cfg.RedisURI = "redis://:CHANGE_ME_PASSWORD@localhost:6381/0"
	}
	if cfg.JWTSecret == "" {
		cfg.JWTSecret = "CHANGE_ME_64_HEX"
	}
	if cfg.InternalToken == "" {
		cfg.InternalToken = "CHANGE_ME_64_HEX"
	}
	if cfg.AdminToken == "" {
		cfg.AdminToken = "CHANGE_ME_64_HEX"
	}
	// The suite mints user tokens the way the auth-service does: Ed25519
	// when JWT_SIGNING_KEYS is set (staging_up.sh generates it; the weft chat
	// port accepts nothing else), else HS256 with JWT_SECRET.
	keys, err := jwtutil.KeyConfigFromEnv(cfg.JWTSecret, true)
	if err != nil {
		panic("e2e: " + err.Error())
	}
	if err := jwtutil.Configure(keys); err != nil {
		panic("e2e: " + err.Error())
	}
	return cfg
}

// FlushReviewerRateLimits clears any reviewer auth lockout keys in Redis
// to prevent cumulative test failures from polluting staging state.
func FlushReviewerRateLimits(ctx context.Context, redisURI string) error {
	return FlushKeysPattern(ctx, redisURI, "ratelimit:auth:reviewer*")
}

// FlushAllAuthRateLimits clears all rate limit keys in Redis
// between test runs to ensure clean isolated test runs.
func FlushAllAuthRateLimits(ctx context.Context, redisURI string) error {
	_ = FlushKeysPattern(ctx, redisURI, "ratelimit:*")
	return nil
}

func FlushKeysPattern(ctx context.Context, redisURI, pattern string) error {
	opt, err := redis.ParseURL(redisURI)
	if err != nil {
		return err
	}
	client := redis.NewClient(opt)
	defer client.Close()

	iter := client.Scan(ctx, 0, pattern, 0).Iterator()
	for iter.Next(ctx) {
		_ = client.Del(ctx, iter.Val()).Err()
	}
	return iter.Err()
}

func (c *Config) GenerateJWT(userID, role, tenantID, email string) (string, error) {
	return jwtutil.GenerateToken(userID, role, tenantID, email)
}

// ---------------------------------------------------------------------------
// Real SSE Subscription Client (Traverses Caddy -> API Gateway -> Service)
// ---------------------------------------------------------------------------

type SSEEvent struct {
	Event string
	Data  string
	ID    string
}

type SSESubscription struct {
	Events chan SSEEvent
	cancel context.CancelFunc
	resp   *http.Response
	closed bool
	mu     sync.Mutex
}

func ConnectSSE(ctx context.Context, gatewayURL, token string) (*SSESubscription, error) {
	streamCtx, streamCancel := context.WithCancel(ctx)
	targetURL := fmt.Sprintf("%s/api/v1/notifications/stream?token=%s", strings.TrimSuffix(gatewayURL, "/"), url.QueryEscape(token))
	req, err := http.NewRequestWithContext(streamCtx, "GET", targetURL, nil)
	if err != nil {
		streamCancel()
		return nil, fmt.Errorf("failed to build SSE request: %w", err)
	}

	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		streamCancel()
		return nil, fmt.Errorf("failed to connect to SSE stream: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		streamCancel()
		return nil, fmt.Errorf("SSE stream returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	sub := &SSESubscription{
		Events: make(chan SSEEvent, 50),
		cancel: streamCancel,
		resp:   resp,
	}

	go sub.readLoop()
	return sub, nil
}

func (s *SSESubscription) readLoop() {
	defer func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		_ = s.resp.Body.Close()
		close(s.Events)
	}()

	reader := bufio.NewReader(s.resp.Body)
	var currentEvent SSEEvent

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}

		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed == "" {
			// Dispatch event if there is any data or event name
			if currentEvent.Event != "" || currentEvent.Data != "" {
				s.Events <- currentEvent
				currentEvent = SSEEvent{}
			}
			continue
		}

		if strings.HasPrefix(trimmed, "event:") {
			currentEvent.Event = strings.TrimSpace(strings.TrimPrefix(trimmed, "event:"))
		} else if strings.HasPrefix(trimmed, "data:") {
			dataPart := strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
			if currentEvent.Data == "" {
				currentEvent.Data = dataPart
			} else {
				currentEvent.Data += "\n" + dataPart
			}
		} else if strings.HasPrefix(trimmed, "id:") {
			currentEvent.ID = strings.TrimSpace(strings.TrimPrefix(trimmed, "id:"))
		}
	}
}

func (s *SSESubscription) WaitForEvent(timeout time.Duration, filter func(e SSEEvent) bool) (*SSEEvent, error) {
	deadline := time.After(timeout)
	for {
		select {
		case ev, ok := <-s.Events:
			if !ok {
				return nil, fmt.Errorf("SSE stream closed while waiting for event")
			}
			if filter(ev) {
				return &ev, nil
			}
		case <-deadline:
			return nil, fmt.Errorf("timeout waiting for SSE event")
		}
	}
}

func (s *SSESubscription) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.cancel()
		_ = s.resp.Body.Close()
	}
}

// ---------------------------------------------------------------------------
// Real WebSocket Client (Traverses Caddy -> API Gateway -> chat-service)
// ---------------------------------------------------------------------------

type WSClient struct {
	Conn     *websocket.Conn
	Messages chan map[string]any
	cancel   context.CancelFunc
	closed   bool
	mu       sync.Mutex
}

func ConnectWS(ctx context.Context, gatewayURL, token string) (*WSClient, error) {
	return ConnectWSPath(ctx, gatewayURL, "/api/v1/chat/ws", token)
}

func ConnectConsoleWS(ctx context.Context, consoleURL, token string) (*WSClient, error) {
	wsCtx, wsCancel := context.WithCancel(ctx)
	u, err := url.Parse(consoleURL)
	if err != nil {
		wsCancel()
		return nil, fmt.Errorf("invalid console url: %w", err)
	}

	scheme := "ws"
	if u.Scheme == "https" {
		scheme = "wss"
	}
	wsTarget := fmt.Sprintf("%s://%s/api/chat/ws", scheme, u.Host)

	var reqHeader http.Header
	cookieVal, err := consoleGateCookieForURL(consoleURL)
	if err != nil {
		wsCancel()
		return nil, fmt.Errorf("console gate cookie: %w", err)
	}
	if cookieVal != "" {
		reqHeader = http.Header{}
		reqHeader.Set("Cookie", (&http.Cookie{Name: consoleGateCookieName, Value: cookieVal}).String())
	}

	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
		Subprotocols:     []string{"kyc-console-auth", token},
	}
	conn, resp, err := dialer.DialContext(wsCtx, wsTarget, reqHeader)
	if err != nil {
		wsCancel()
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		return nil, fmt.Errorf("WebSocket dial failed (status %d): %w", status, err)
	}

	client := &WSClient{
		Conn:     conn,
		Messages: make(chan map[string]any, 50),
		cancel:   wsCancel,
	}

	go client.readLoop()
	return client, nil
}

func ConnectWSPath(ctx context.Context, baseURL, path, token string) (*WSClient, error) {
	wsCtx, wsCancel := context.WithCancel(ctx)
	u, err := url.Parse(baseURL)
	if err != nil {
		wsCancel()
		return nil, fmt.Errorf("invalid base url: %w", err)
	}

	scheme := "ws"
	if u.Scheme == "https" {
		scheme = "wss"
	}
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	wsTarget := fmt.Sprintf("%s://%s%s%stoken=%s", scheme, u.Host, path, separator, url.QueryEscape(token))

	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
	}
	conn, resp, err := dialer.DialContext(wsCtx, wsTarget, nil)
	if err != nil {
		wsCancel()
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		return nil, fmt.Errorf("WebSocket dial failed (status %d): %w", status, err)
	}

	client := &WSClient{
		Conn:     conn,
		Messages: make(chan map[string]any, 50),
		cancel:   wsCancel,
	}

	go client.readLoop()
	return client, nil
}

func (c *WSClient) readLoop() {
	defer func() {
		c.mu.Lock()
		c.closed = true
		c.mu.Unlock()
		_ = c.Conn.Close()
		close(c.Messages)
	}()

	for {
		_, messageBytes, err := c.Conn.ReadMessage()
		if err != nil {
			return
		}

		var payload map[string]any
		if err := json.Unmarshal(messageBytes, &payload); err == nil {
			c.Messages <- payload
		}
	}
}

func (c *WSClient) Send(msg any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Conn.WriteJSON(msg)
}

func (c *WSClient) WaitForMessage(timeout time.Duration, filter func(m map[string]any) bool) (map[string]any, error) {
	deadline := time.After(timeout)
	for {
		select {
		case msg, ok := <-c.Messages:
			if !ok {
				return nil, fmt.Errorf("WebSocket connection closed")
			}
			if filter(msg) {
				return msg, nil
			}
		case <-deadline:
			return nil, fmt.Errorf("timeout waiting for WebSocket message")
		}
	}
}

func (c *WSClient) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.cancel()
		_ = c.Conn.Close()
	}
}

// ---------------------------------------------------------------------------
// Staging Database Seeding & Verification Helper
// ---------------------------------------------------------------------------

type StagingDB struct {
	client *mongo.Client
}

func ConnectStagingDB(ctx context.Context, mongoURI string) (*StagingDB, error) {
	opts := options.Client().ApplyURI(mongoURI)
	client, err := mongo.Connect(opts)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to staging mongo: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("failed to ping staging mongo: %w", err)
	}
	return &StagingDB{client: client}, nil
}

func (db *StagingDB) Close(ctx context.Context) {
	_ = db.client.Disconnect(ctx)
}

func (db *StagingDB) SeedTenantAndService(ctx context.Context, tenantID, ownerID, serviceID string, basePrice, pricePerKM, lat, lon float64) error {
	// 1. Owner in auth_db.users
	authUsers := db.client.Database("staging_auth_db").Collection("users")
	_, err := authUsers.UpdateOne(
		ctx,
		bson.M{"_id": ownerID},
		bson.M{
			"$set": bson.M{
				"_id":            ownerID,
				"username":       "owner_" + ownerID,
				"email":          ownerID + "@staging.local",
				"role":           "owner",
				"tenant_id":      tenantID,
				"is_active":      true,
				"kyc_status":     "approved",
				"account_status": "active",
				"updated_at":     time.Now().UTC(),
			},
			"$setOnInsert": bson.M{
				"created_at": time.Now().UTC(),
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return fmt.Errorf("failed to upsert owner: %w", err)
	}

	// 2. Paid Subscription in user_db.subscriptions
	userSubs := db.client.Database("staging_user_db").Collection("subscriptions")
	_, err = userSubs.UpdateOne(
		ctx,
		bson.M{"_id": tenantID},
		bson.M{
			"$set": bson.M{
				"_id":        tenantID,
				"tenant_id":  tenantID,
				"tier":       "paid",
				"plan":       "paid",
				"status":     "active",
				"expires_at": time.Now().UTC().Add(365 * 24 * time.Hour),
				"updated_at": time.Now().UTC(),
			},
			"$setOnInsert": bson.M{
				"created_at": time.Now().UTC(),
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return fmt.Errorf("failed to upsert subscription: %w", err)
	}

	// 3. Service in user_db.services
	userServices := db.client.Database("staging_user_db").Collection("services")
	_, err = userServices.UpdateOne(
		ctx,
		bson.M{"_id": serviceID},
		bson.M{
			"$set": bson.M{
				"_id":                 serviceID,
				"tenant_id":           tenantID,
				"owner_id":            ownerID,
				"name":                "Express Delivery Service",
				"category":            "delivery",
				"tenant_base_price":   basePrice,
				"tenant_price_per_km": pricePerKM,
				"latitude":            lat,
				"longitude":           lon,
				"coverage_radius_km":  50.0,
				"is_active":           true,
				"location": bson.M{
					"type":        "Point",
					"coordinates": []float64{lon, lat},
				},
				"updated_at": time.Now().UTC(),
			},
			"$setOnInsert": bson.M{
				"created_at": time.Now().UTC(),
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return fmt.Errorf("failed to upsert service: %w", err)
	}

	return nil
}

func (db *StagingDB) SeedCourier(ctx context.Context, tenantID, courierID, email string, lat, lon float64) error {
	// 1. Employee in auth_db.users
	authUsers := db.client.Database("staging_auth_db").Collection("users")
	_, err := authUsers.UpdateOne(
		ctx,
		bson.M{"_id": courierID},
		bson.M{
			"$set": bson.M{
				"_id":            courierID,
				"username":       "courier_" + courierID,
				"email":          email,
				"role":           "employee",
				"tenant_id":      tenantID,
				"is_active":      true,
				"account_status": "active",
				"updated_at":     time.Now().UTC(),
			},
			"$setOnInsert": bson.M{
				"created_at": time.Now().UTC(),
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return fmt.Errorf("failed to upsert courier: %w", err)
	}

	// 2. Active location in user_db.employee_locations
	empLocs := db.client.Database("staging_user_db").Collection("employee_locations")
	_, err = empLocs.UpdateOne(
		ctx,
		bson.M{"_id": courierID},
		bson.M{
			"$set": bson.M{
				"_id":         courierID,
				"employee_id": courierID,
				"tenant_id":   tenantID,
				"latitude":    lat,
				"longitude":   lon,
				"is_online":   true,
				"updated_at":  time.Now().UTC(),
				"location": bson.M{
					"type":        "Point",
					"coordinates": []float64{lon, lat},
				},
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return fmt.Errorf("failed to upsert courier location: %w", err)
	}

	return nil
}

func (db *StagingDB) SeedCustomer(ctx context.Context, tenantID, customerID, email string) error {
	authUsers := db.client.Database("staging_auth_db").Collection("users")
	_, err := authUsers.UpdateOne(
		ctx,
		bson.M{"_id": customerID},
		bson.M{
			"$set": bson.M{
				"_id":            customerID,
				"username":       "cust_" + customerID,
				"email":          email,
				"role":           "user",
				"tenant_id":      tenantID,
				"is_active":      true,
				"account_status": "active",
				"updated_at":     time.Now().UTC(),
			},
			"$setOnInsert": bson.M{
				"created_at": time.Now().UTC(),
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

func (db *StagingDB) SeedWallet(ctx context.Context, tenantID string, initialBalance float64) error {
	wallets := db.client.Database("staging_user_db").Collection("wallets")
	_, err := wallets.UpdateOne(
		ctx,
		bson.M{"tenant_id": tenantID},
		bson.M{
			"$set": bson.M{
				"_id":                  tenantID,
				"tenant_id":            tenantID,
				"total_balance":        initialBalance,
				"escrow_balance":       0.0,
				"withdrawable_balance": initialBalance,
				"updated_at":           time.Now().UTC(),
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

func sha256hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// SeedReviewer stores an admin, the level every console route accepts.
func (db *StagingDB) SeedReviewer(ctx context.Context, reviewerID, name, rawToken string) error {
	return db.SeedReviewerWithRole(ctx, reviewerID, name, rawToken, "admin")
}

// SeedReviewerWithRole stores a reviewer of the given level (ADR-0033) with a
// registered authenticator app and opens a console session for rawToken.
func (db *StagingDB) SeedReviewerWithRole(ctx context.Context, reviewerID, name, rawToken, role string) error {
	if !strings.HasPrefix(rawToken, "cs_") {
		return fmt.Errorf("e2e: SeedReviewerWithRole: rawToken must start with cs_")
	}
	now := time.Now().UTC()
	credentialDigest := sha256hex("credential-of-" + reviewerID)

	authDB := db.client.Database("staging_auth_db")
	_, err := authDB.Collection("reviewers").UpdateOne(
		ctx,
		bson.M{"_id": reviewerID},
		bson.M{
			"$set": bson.M{
				"_id":               reviewerID,
				"name":              name,
				"token":             credentialDigest,
				"role":              role,
				"app_secret":        "seeded",
				"app_registered_at": now,
				"token_issued_at":   now,
				"created_at":        now,
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return err
	}

	sessionDigest := sha256hex(rawToken)
	_, err = authDB.Collection("console_logins").UpdateOne(
		ctx,
		bson.M{"_id": sessionDigest},
		bson.M{
			"$set": bson.M{
				"_id":          sessionDigest,
				"kind":         "session",
				"reviewer_ids": []string{reviewerID},
				"credential":   credentialDigest,
				"expires_at":   now.Add(2 * time.Hour),
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

func (db *StagingDB) SeedKYCSubmission(ctx context.Context, userID, email, role, tenantID string) error {
	authUsers := db.client.Database("staging_auth_db").Collection("users")
	_, err := authUsers.UpdateOne(
		ctx,
		bson.M{"_id": userID},
		bson.M{
			"$set": bson.M{
				"_id":                userID,
				"username":           "kyc_user_" + userID,
				"email":              email,
				"role":               role,
				"tenant_id":          tenantID,
				"is_active":          true,
				"account_status":     "active",
				"kyc_status":         "pending_super_admin_approval",
				"id_front_doc":       "kyb/" + userID + "/id_front.png",
				"id_back_doc":        "kyb/" + userID + "/id_back.png",
				"selfie_doc":         "kyb/" + userID + "/selfie.png",
				"business_proof_doc": "kyb/" + userID + "/proof.pdf",
				"rejection_reason":   "",
				"updated_at":         time.Now().UTC(),
			},
			"$setOnInsert": bson.M{
				"created_at": time.Now().UTC(),
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

func (db *StagingDB) SeedFreeSubscription(ctx context.Context, tenantID string) error {
	userSubs := db.client.Database("staging_user_db").Collection("subscriptions")
	_, err := userSubs.UpdateOne(
		ctx,
		bson.M{"_id": tenantID},
		bson.M{
			"$set": bson.M{
				"_id":        tenantID,
				"tenant_id":  tenantID,
				"tier":       "free",
				"plan":       "free",
				"status":     "active",
				"updated_at": time.Now().UTC(),
			},
			"$setOnInsert": bson.M{
				"created_at": time.Now().UTC(),
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

func (db *StagingDB) SeedJob(ctx context.Context, jobDoc bson.M) error {
	jobs := db.client.Database("staging_user_db").Collection("jobs")
	id, ok := jobDoc["_id"]
	if !ok {
		id = jobDoc["id"]
		jobDoc["_id"] = id
	}
	_, err := jobs.UpdateOne(
		ctx,
		bson.M{"_id": id},
		bson.M{"$set": jobDoc},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

func (db *StagingDB) CleanupTestEntities(ctx context.Context, tenantIDs, userIDs []string) {
	_, _ = db.client.Database("staging_auth_db").Collection("users").DeleteMany(ctx, bson.M{"_id": bson.M{"$in": userIDs}})
	_, _ = db.client.Database("staging_auth_db").Collection("pending_signups").DeleteMany(ctx, bson.M{"email": bson.M{"$in": userIDs}})
	_, _ = db.client.Database("staging_user_db").Collection("employee_locations").DeleteMany(ctx, bson.M{"_id": bson.M{"$in": userIDs}})
	_, _ = db.client.Database("staging_user_db").Collection("services").DeleteMany(ctx, bson.M{"tenant_id": bson.M{"$in": tenantIDs}})
	_, _ = db.client.Database("staging_user_db").Collection("subscriptions").DeleteMany(ctx, bson.M{"_id": bson.M{"$in": tenantIDs}})
	_, _ = db.client.Database("staging_user_db").Collection("wallets").DeleteMany(ctx, bson.M{"tenant_id": bson.M{"$in": tenantIDs}})
	_, _ = db.client.Database("staging_user_db").Collection("ledger").DeleteMany(ctx, bson.M{"tenant_id": bson.M{"$in": tenantIDs}})
	_, _ = db.client.Database("staging_user_db").Collection("jobs").DeleteMany(ctx, bson.M{
		"$or": []bson.M{
			{"tenant_id": bson.M{"$in": tenantIDs}},
			{"owner_id": bson.M{"$in": tenantIDs}},
			{"user_id": bson.M{"$in": userIDs}},
		},
	})
	_, _ = db.client.Database("staging_user_db").Collection("ratings").DeleteMany(ctx, bson.M{"$or": []bson.M{{"rated_by": bson.M{"$in": userIDs}}, {"rated_user": bson.M{"$in": userIDs}}}})
	_, _ = db.client.Database("staging_chat_db").Collection("complaint_tickets").DeleteMany(ctx, bson.M{"customer_id": bson.M{"$in": userIDs}})
	_, _ = db.client.Database("staging_chat_db").Collection("messages").DeleteMany(ctx, bson.M{"sender_id": bson.M{"$in": userIDs}})
	_, _ = db.client.Database("staging_notification_db").Collection("notifications").DeleteMany(ctx, bson.M{"tenant_id": bson.M{"$in": tenantIDs}})
}

func DoJSONRequest(ctx context.Context, method, targetURL, token string, body any) (*http.Response, []byte, error) {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, nil, err
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	return resp, respBody, err
}

func PostJSON(ctx context.Context, targetURL, token string, body any) (*http.Response, []byte, error) {
	return DoJSONRequest(ctx, http.MethodPost, targetURL, token, body)
}

func PutJSON(ctx context.Context, targetURL, token string, body any) (*http.Response, []byte, error) {
	return DoJSONRequest(ctx, http.MethodPut, targetURL, token, body)
}

func PatchJSON(ctx context.Context, targetURL, token string, body any) (*http.Response, []byte, error) {
	return DoJSONRequest(ctx, http.MethodPatch, targetURL, token, body)
}

func DeleteJSON(ctx context.Context, targetURL, token string) (*http.Response, []byte, error) {
	return DoJSONRequest(ctx, http.MethodDelete, targetURL, token, nil)
}

func GetJSON(ctx context.Context, targetURL, token string) (*http.Response, []byte, error) {
	return DoJSONRequest(ctx, http.MethodGet, targetURL, token, nil)
}

func DoRequestWithHeaders(ctx context.Context, method, targetURL string, headers map[string]string, body []byte) (*http.Response, []byte, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return nil, nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	return resp, respBody, err
}
