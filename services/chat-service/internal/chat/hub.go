// Package chat implements the WebSocket hub for managing real-time
// client connections, channel subscriptions, and message broadcasting.
package chat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Message represents a chat message flowing through the hub.
type Message struct {
	ID             string     `json:"id,omitempty"`
	Channel        string     `json:"channel"`                   // target channel name
	SenderID       string     `json:"sender_id,omitempty"`       // mocked user identity from token
	SenderUsername string     `json:"sender_username,omitempty"` // point-in-time snapshot username captured at send-time
	Content        string     `json:"content,omitempty"`         // message body
	Type           string     `json:"type,omitempty"`            // "message", "join", "leave", "location_update"
	Latitude       *float64   `json:"latitude,omitempty"`        // live tracking latitude
	Longitude      *float64   `json:"longitude,omitempty"`       // live tracking longitude
	EmployeeID     string     `json:"employee_id,omitempty"`     // live tracking employee id
	AttachmentKey  string     `json:"-"`                         // storage key — server-side only, never serialized to clients (A6)
	AttachmentURL  string     `json:"attachment_url,omitempty"`  // signed download/view URL
	AttachmentName string     `json:"attachment_name,omitempty"` // original filename
	AttachmentType string     `json:"attachment_type,omitempty"` // MIME content type (e.g. image/jpeg, application/pdf)
	AttachmentSize int64      `json:"attachment_size,omitempty"` // attachment file size in bytes
	CreatedAt      *time.Time `json:"created_at,omitempty"`
}

// Client represents a single WebSocket connection registered with the Hub.
type Client struct {
	ID       string          // unique connection ID (from token)
	Username string          // point-in-time username of the client resolved at connection init time
	Channels map[string]bool // channels this client is subscribed to
	Send     chan []byte     // outbound message buffer; write to it only through TrySend

	sendMu     sync.Mutex // orders TrySend against CloseSend
	sendClosed bool
}

// CloseSend safely closes the Send channel at most once, preventing panics on concurrent closes.
func (c *Client) CloseSend() {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if !c.sendClosed {
		c.sendClosed = true
		close(c.Send)
	}
}

// TrySend queues data for the client without blocking. It reports false when
// the buffer is full or the hub has already closed the client; a plain send on
// Send would panic in the second case.
func (c *Client) TrySend(data []byte) bool {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if c.sendClosed {
		return false
	}
	select {
	case c.Send <- data:
		return true
	default:
		return false
	}
}

type hubPubSubPayload struct {
	OriginInstanceID string   `json:"origin_instance_id"`
	Message          *Message `json:"message"`
}

const (
	// redisOpTimeout bounds one Redis publish, subscribe or unsubscribe.
	redisOpTimeout = 3 * time.Second
	// drainTimeout bounds how long a stopping hub keeps delivering messages
	// whose senders were already waiting (ADR-0005 addendum).
	drainTimeout = 1 * time.Second
)

// Hub maintains the set of active clients and broadcasts messages
// to clients subscribed to the target channel.
type Hub struct {
	mu         sync.RWMutex
	subMu      sync.Mutex                  // serializes dynamic Redis Pub/Sub subscribe and unsubscribe calls (Q16)
	clients    map[*Client]bool            // all connected clients
	channels   map[string]map[*Client]bool // channel → set of clients
	instanceID string                      // unique instance ID to prevent duplicate self-delivery from Redis

	rdb        *redis.Client
	pubsub     *redis.PubSub
	activeSubs map[string]int // channel -> count of local clients
	subCancel  context.CancelFunc
	subDone    chan struct{} // closed when redisSubscriberLoop has returned

	running  bool          // the event loop is taken, by Run or by Close (guarded by mu)
	stopped  bool          // clients were closed, no new ones are accepted (guarded by mu)
	stopOnce sync.Once     // closes stop
	stop     chan struct{} // closed by Close to ask Run to return
	shutOnce sync.Once     // runs shutdown
	done     chan struct{} // closed when the hub has fully stopped

	// Only Run receives from these unbuffered channels, so a plain send blocks
	// forever once the hub has stopped. Use RegisterClient, UnregisterClient
	// and Publish, which also return when the hub stops.
	Register   chan *Client  // register requests from connections
	Unregister chan *Client  // unregister requests from connections
	Broadcast  chan *Message // inbound messages to broadcast
}

// NewHub creates and returns a new Hub instance.
func NewHub() *Hub {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		bytes = []byte(fmt.Sprintf("%d", time.Now().UnixNano()))
	}
	instID := hex.EncodeToString(bytes)

	return &Hub{
		clients:    make(map[*Client]bool),
		channels:   make(map[string]map[*Client]bool),
		instanceID: instID,
		activeSubs: make(map[string]int),
		stop:       make(chan struct{}),
		done:       make(chan struct{}),
		Register:   make(chan *Client),
		Unregister: make(chan *Client),
		Broadcast:  make(chan *Message),
	}
}

// SetRedisClient configures Redis Pub/Sub cross-instance fan-out.
func (h *Hub) SetRedisClient(rdb *redis.Client) {
	if rdb == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.stopped {
		return
	}

	h.rdb = rdb
	ctx, cancel := context.WithCancel(context.Background())
	h.subCancel = cancel
	h.pubsub = rdb.Subscribe(ctx, "account:events")

	subDone := make(chan struct{})
	h.subDone = subDone
	go func(pubsub *redis.PubSub) {
		defer close(subDone)
		h.redisSubscriberLoop(ctx, pubsub)
	}(h.pubsub)
	log.Printf("[HUB] Connected to Redis Pub/Sub for cross-replica chat fan-out (Instance ID: %s)", h.instanceID)
}

// DisconnectUser closes and removes all active WebSocket connections belonging to userID (F-03).
func (h *Hub) DisconnectUser(userID string) {
	h.mu.Lock()
	var channelsToSync []string
	for client := range h.clients {
		if client.ID == userID {
			client.CloseSend()
			delete(h.clients, client)
			for ch := range client.Channels {
				if members, exists := h.channels[ch]; exists {
					delete(members, client)
					if len(members) == 0 {
						delete(h.channels, ch)
					}
				}
				if count, exists := h.activeSubs[ch]; exists {
					h.activeSubs[ch] = count - 1
					if h.activeSubs[ch] <= 0 {
						delete(h.activeSubs, ch)
						channelsToSync = append(channelsToSync, ch)
					}
				}
			}
			log.Printf("[HUB] Force disconnected suspended user: %s", userID)
		}
	}
	h.mu.Unlock()

	for _, ch := range channelsToSync {
		h.syncRedisSubscription(ch)
	}
}

// Close stops the hub and returns once it has stopped: Run has returned, the
// Redis subscriber loop has ended and every client's Send channel is closed.
// It is safe to call more than once, concurrently, and on a hub whose Run was
// never started.
func (h *Hub) Close() {
	h.stopOnce.Do(func() { close(h.stop) })

	h.mu.Lock()
	running := h.running
	h.running = true // claim the loop, so that a late Run returns at once
	h.mu.Unlock()

	if !running {
		h.shutdown()
	}
	<-h.done
}

// Done returns a channel that is closed when the hub has fully stopped.
func (h *Hub) Done() <-chan struct{} {
	return h.done
}

// RegisterClient adds a client to the hub. It reports false if the hub has
// stopped; the caller must then close the connection itself.
func (h *Hub) RegisterClient(client *Client) bool {
	select {
	case h.Register <- client:
		return true
	case <-h.done:
		return false
	}
}

// UnregisterClient removes a client from the hub. After the hub has stopped it
// is a no-op, because stopping already removed every client.
func (h *Hub) UnregisterClient(client *Client) {
	select {
	case h.Unregister <- client:
	case <-h.done:
	}
}

// Publish hands a message to the hub for delivery. It reports false if the hub
// stopped before accepting it.
func (h *Hub) Publish(msg *Message) bool {
	select {
	case h.Broadcast <- msg:
		return true
	case <-h.done:
		return false
	}
}

// shutdown closes all clients and the Redis subscription, then marks the hub
// as done. Only the first call has an effect.
func (h *Hub) shutdown() {
	h.shutOnce.Do(func() {
		h.mu.Lock()
		h.stopped = true
		cancel := h.subCancel
		pubsub := h.pubsub
		subDone := h.subDone

		for client := range h.clients {
			client.CloseSend()
			delete(h.clients, client)
		}
		h.channels = make(map[string]map[*Client]bool)
		h.activeSubs = make(map[string]int)
		h.mu.Unlock()

		h.subMu.Lock()
		if cancel != nil {
			cancel()
		}
		if pubsub != nil {
			_ = pubsub.Close()
		}
		h.subMu.Unlock()

		// Wait without subMu: the loop may need it to finish its last event.
		if subDone != nil {
			<-subDone
		}
		close(h.done)
	})
}

func (h *Hub) redisSubscriberLoop(ctx context.Context, pubsub *redis.PubSub) {
	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}

			if msg.Channel == "account:events" {
				var event struct {
					Action string `json:"action"`
					UserID string `json:"user_id"`
				}
				if err := json.Unmarshal([]byte(msg.Payload), &event); err == nil {
					if event.Action == "ACCOUNT_SUSPENDED" && event.UserID != "" {
						h.DisconnectUser(event.UserID)
					}
				}
				continue
			}

			var payload hubPubSubPayload
			if err := json.Unmarshal([]byte(msg.Payload), &payload); err != nil {
				log.Printf("[HUB] Failed to unmarshal Redis PubSub payload: %v", err)
				continue
			}

			// De-duplication: if message originated on this instance, skip local delivery
			// because it was already delivered locally in-process on origin broadcast.
			if payload.OriginInstanceID == h.instanceID {
				continue
			}

			if payload.Message != nil {
				h.deliverLocal(payload.Message)
			}
		}
	}
}

func redisChannelName(channel string) string {
	if channel == "" {
		return "chat:channel:global"
	}
	return "chat:channel:" + channel
}

// Run is the hub's main event loop. It blocks until ctx is cancelled or Close
// is called, then delivers the messages whose senders are already waiting,
// closes every client and returns. A stopped hub cannot be started again, and
// Run must be called at most once.
//
//	go hub.Run(ctx)
func (h *Hub) Run(ctx context.Context) {
	h.mu.Lock()
	if h.running {
		h.mu.Unlock()
		log.Printf("[HUB] Run ignored: the hub is already running or closed")
		return
	}
	h.running = true
	h.mu.Unlock()

	defer h.shutdown()

	for {
		select {
		case <-ctx.Done():
			h.drain()
			return

		case <-h.stop:
			h.drain()
			return

		case client := <-h.Register:
			h.mu.Lock()
			h.clients[client] = true
			h.mu.Unlock()
			log.Printf("[HUB] Client registered: %s (total: %d)", client.ID, h.ClientCount())

		case client := <-h.Unregister:
			h.mu.Lock()
			var channelsToSync []string
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				// Remove from all channel subscriptions.
				for ch := range client.Channels {
					if members, exists := h.channels[ch]; exists {
						delete(members, client)
						if len(members) == 0 {
							delete(h.channels, ch)
						}
					}
					if count, exists := h.activeSubs[ch]; exists {
						h.activeSubs[ch] = count - 1
						if h.activeSubs[ch] <= 0 {
							delete(h.activeSubs, ch)
							channelsToSync = append(channelsToSync, ch)
						}
					}
				}
				client.CloseSend()
			}
			h.mu.Unlock()

			for _, ch := range channelsToSync {
				h.syncRedisSubscription(ch)
			}
			log.Printf("[HUB] Client unregistered: %s (total: %d)", client.ID, h.ClientCount())

		case msg := <-h.Broadcast:
			// Not derived from ctx: a message already accepted is still
			// published while the hub is being stopped.
			h.broadcast(context.Background(), msg)
		}
	}
}

// drain delivers the messages whose senders are already blocked on Broadcast.
// It ends when none is waiting or after drainTimeout, whichever comes first.
func (h *Hub) drain() {
	ctx, cancel := context.WithTimeout(context.Background(), drainTimeout)
	defer cancel()

	for ctx.Err() == nil {
		select {
		case msg := <-h.Broadcast:
			h.broadcast(ctx, msg)
		default:
			return
		}
	}
}

// broadcast delivers msg to local clients, then publishes it to Redis for the
// other replicas.
func (h *Hub) broadcast(ctx context.Context, msg *Message) {
	// 1. Immediate local delivery on publishing instance (in-process)
	h.deliverLocal(msg)

	// 2. Publish to Redis for remote replica fan-out
	h.mu.RLock()
	rdb := h.rdb
	h.mu.RUnlock()

	if rdb == nil {
		return
	}

	data, err := json.Marshal(hubPubSubPayload{
		OriginInstanceID: h.instanceID,
		Message:          msg,
	})
	if err != nil {
		log.Printf("[HUB] Failed to marshal PubSub message payload: %v", err)
		return
	}

	topic := redisChannelName(msg.Channel)
	ctx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()
	if err := rdb.Publish(ctx, topic, data).Err(); err != nil {
		log.Printf("[REDIS-PUBSUB-WARNING] Failed to publish message to topic %s: %v", topic, err)
	}
}

// syncRedisSubscription safely synchronizes Redis Pub/Sub subscription state for a given channel.
// Serialized via subMu to prevent concurrent subscribe/unsubscribe race conditions (Q16).
func (h *Hub) syncRedisSubscription(channel string) {
	h.subMu.Lock()
	defer h.subMu.Unlock()

	h.mu.RLock()
	count := h.activeSubs[channel]
	pubsub := h.pubsub
	stopped := h.stopped
	h.mu.RUnlock()

	if pubsub == nil || stopped {
		return
	}

	topic := redisChannelName(channel)
	ctx, cancel := context.WithTimeout(context.Background(), redisOpTimeout)
	defer cancel()

	if count > 0 {
		if err := pubsub.Subscribe(ctx, topic); err != nil {
			log.Printf("[REDIS-PUBSUB-WARNING] Failed to subscribe to Redis topic %s: %v", topic, err)
		} else {
			log.Printf("[HUB] Subscribed to Redis topic %s for dynamic channel %q", topic, channel)
		}
	} else {
		if err := pubsub.Unsubscribe(ctx, topic); err != nil {
			log.Printf("[REDIS-PUBSUB-WARNING] Failed to unsubscribe from Redis topic %s: %v", topic, err)
		} else {
			log.Printf("[HUB] Unsubscribed from Redis topic %s (zero local subscribers for %q)", topic, channel)
		}
	}
}

// Subscribe adds a client to a named channel.
func (h *Hub) Subscribe(client *Client, channel string) {
	h.mu.Lock()
	if h.stopped {
		h.mu.Unlock()
		return
	}

	if _, exists := h.channels[channel]; !exists {
		h.channels[channel] = make(map[*Client]bool)
	}
	h.channels[channel][client] = true
	client.Channels[channel] = true

	h.activeSubs[channel]++
	isFirst := h.activeSubs[channel] == 1
	h.mu.Unlock()

	if isFirst {
		h.syncRedisSubscription(channel)
	}

	log.Printf("[HUB] Client %s joined channel %q", client.ID, channel)
}

// Unsubscribe removes a client from a named channel.
func (h *Hub) Unsubscribe(client *Client, channel string) {
	h.mu.Lock()

	isLast := false
	if members, exists := h.channels[channel]; exists {
		delete(members, client)
		if len(members) == 0 {
			delete(h.channels, channel)
		}
	}
	delete(client.Channels, channel)

	if count, exists := h.activeSubs[channel]; exists {
		h.activeSubs[channel] = count - 1
		if h.activeSubs[channel] <= 0 {
			delete(h.activeSubs, channel)
			isLast = true
		}
	}
	h.mu.Unlock()

	if isLast {
		h.syncRedisSubscription(channel)
	}

	log.Printf("[HUB] Client %s left channel %q", client.ID, channel)
}

// ClientCount returns the number of currently connected clients.
func (h *Hub) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// ChannelCount returns the number of active channels.
func (h *Hub) ChannelCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.channels)
}

func (h *Hub) deliverLocal(msg *Message) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if msg.Channel == "" {
		// Global broadcast to all connected clients.
		for client := range h.clients {
			h.sendToClient(client, msg)
		}
	} else {
		// Channel-scoped broadcast.
		if members, exists := h.channels[msg.Channel]; exists {
			for client := range members {
				h.sendToClient(client, msg)
			}
		}
	}
}

// sendToClient attempts to write serialized message bytes to a client's
// send buffer. Drops the message if the buffer is full (non-blocking).
func (h *Hub) sendToClient(client *Client, msg *Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		log.Printf("[HUB] Failed to marshal message: %v", err)
		return
	}

	if !client.TrySend(data) {
		// Client buffer full or closed — drop message to prevent blocking the hub.
		log.Printf("[HUB] Dropped message for slow client %s", client.ID)
	}
}
