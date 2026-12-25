package chat

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

const stopTestTimeout = 5 * time.Second

func newStopTestClient(id string) *Client {
	return &Client{ID: id, Channels: make(map[string]bool), Send: make(chan []byte, 10)}
}

// startHub runs the hub and returns a channel that is closed when Run returns.
func startHub(ctx context.Context, h *Hub) <-chan struct{} {
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		h.Run(ctx)
	}()
	return returned
}

func waitClosed(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(stopTestTimeout):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func assertSendClosed(t *testing.T, c *Client) {
	t.Helper()
	select {
	case _, ok := <-c.Send:
		if ok {
			t.Fatalf("client %s: got a message, want a closed Send channel", c.ID)
		}
	case <-time.After(stopTestTimeout):
		t.Fatalf("client %s: Send channel was not closed", c.ID)
	}
}

func TestHub_Run_StopsOnContextCancel(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewHub()
	h.SetRedisClient(rdb)
	returned := startHub(ctx, h)

	c := newStopTestClient("c1")
	if !h.RegisterClient(c) {
		t.Fatal("RegisterClient on a running hub = false, want true")
	}
	h.Subscribe(c, "job:1")

	cancel()
	waitClosed(t, returned, "Run to return")
	waitClosed(t, h.Done(), "Done")
	assertSendClosed(t, c)
	if n := h.ClientCount(); n != 0 {
		t.Errorf("ClientCount = %d, want 0", n)
	}
	// Cancelling the context alone must also end the Redis subscriber loop.
	waitClosed(t, h.subDone, "the Redis subscriber loop to end")
}

func TestHub_Close_WaitsForRun(t *testing.T) {
	h := NewHub()
	returned := startHub(context.Background(), h)
	c := newStopTestClient("c1")
	h.RegisterClient(c)

	h.Close()
	select {
	case <-h.Done():
	default:
		t.Fatal("Close returned before the hub was done")
	}
	assertSendClosed(t, c)
	waitClosed(t, returned, "Run to return")
	h.Close() // idempotent
}

func TestHub_Close_WithoutRun(t *testing.T) {
	h := NewHub()
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		h.Close()
	}()
	waitClosed(t, closed, "Close on a hub that never ran")

	waitClosed(t, startHub(context.Background(), h), "Run on a closed hub to return")
}

// Before the stop path existed, these calls blocked forever once nothing
// received from the hub's channels.
func TestHub_CallsAfterStopDoNotBlock(t *testing.T) {
	h := NewHub()
	startHub(context.Background(), h)
	h.Close()

	finished := make(chan struct{})
	go func() {
		defer close(finished)
		c := newStopTestClient("late")
		if h.RegisterClient(c) {
			t.Error("RegisterClient on a stopped hub = true, want false")
		}
		if h.Publish(&Message{Channel: "job:1"}) {
			t.Error("Publish on a stopped hub = true, want false")
		}
		h.Subscribe(c, "job:1")
		h.UnregisterClient(c)
	}()
	waitClosed(t, finished, "calls on a stopped hub")
	if n := h.ChannelCount(); n != 0 {
		t.Errorf("ChannelCount = %d after Subscribe on a stopped hub, want 0", n)
	}
}

// A sender that is already waiting when the hub stops gets its message
// delivered, locally and to the other replicas.
func TestHub_DrainDeliversWaitingMessages(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	h := NewHub()
	h.rdb = rdb
	c := newStopTestClient("c1")
	h.clients[c] = true
	h.Subscribe(c, "job:1")

	sub := rdb.Subscribe(context.Background(), redisChannelName("job:1"))
	defer sub.Close()
	if _, err := sub.Receive(context.Background()); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	const messages = 3
	accepted := make(chan bool, messages)
	for range messages {
		go func() { accepted <- h.Publish(&Message{Channel: "job:1", Content: "hi"}) }()
	}
	time.Sleep(50 * time.Millisecond) // let the senders block; nothing receives yet

	h.drain()
	for range messages {
		select {
		case ok := <-accepted:
			if !ok {
				t.Error("Publish = false, want true")
			}
		case <-time.After(stopTestTimeout):
			t.Fatal("a waiting sender was not drained")
		}
		select {
		case <-sub.Channel():
		case <-time.After(stopTestTimeout):
			t.Fatal("a drained message was not published to Redis")
		}
	}
	if n := len(c.Send); n != messages {
		t.Errorf("client has %d queued messages, want %d", n, messages)
	}
}

// The read pump answers its client while the hub may be closing it. A plain
// send on the closed channel would panic and take the process down.
func TestClient_TrySend_AfterClose(t *testing.T) {
	c := newStopTestClient("c1")
	if !c.TrySend([]byte("a")) {
		t.Error("TrySend on an open client = false, want true")
	}
	c.CloseSend()
	if c.TrySend([]byte("b")) {
		t.Error("TrySend on a closed client = true, want false")
	}
}
