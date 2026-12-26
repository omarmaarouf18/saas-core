package handlers

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/project/notification-service/internal/config"
	"github.com/project/notification-service/internal/hub"
	"github.com/project/notification-service/internal/store"
	"github.com/project/shared/infra/jwtutil"
	"github.com/redis/go-redis/v9"
)

// replayStore lets a test act inside the replay query.
type replayStore struct {
	*memoryStore
	onList func() error
}

func (s *replayStore) ListUnreadSince(ctx context.Context, tenantID, userID string, roles []string, since time.Time, limit int) ([]store.Notification, error) {
	if s.onList != nil {
		if err := s.onList(); err != nil {
			return nil, err
		}
	}
	return s.memoryStore.ListUnreadSince(ctx, tenantID, userID, roles, since, limit)
}

type replayFixture struct {
	t     *testing.T
	hub   *hub.SSEHub
	store *replayStore
	url   string
	n     *Notification
}

// newReplayFixture serves the stream to user "cust" (client role, tenant
// "tenant-cust") over real HTTP.
func newReplayFixture(t *testing.T) *replayFixture {
	t.Helper()
	jwtutil.Init("z8J/B2K7D3N5Q6S8V9X0A1C2E3F4G5H6J7K8M9N0P1Q2R3S4T5U6V7W8X9Y0Z1A2")

	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "cust", "role": "user", "is_active": true, "tenant_id": "tenant-cust",
		})
	}))
	t.Cleanup(auth.Close)
	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	f := &replayFixture{t: t, hub: hub.NewSSEHub(), store: &replayStore{memoryStore: newMemoryStore()}}
	n := NewNotification(f.hub, f.store, &config.Config{AuthServiceURL: auth.URL, InternalServiceToken: "secret"}, rdb)
	f.n = n
	srv := httptest.NewServer(http.HandlerFunc(n.Stream))
	t.Cleanup(srv.Close)

	token, err := jwtutil.GenerateToken("cust", "user", "tenant-cust", "cust@example.com")
	if err != nil {
		t.Fatal(err)
	}
	f.url = srv.URL + "?token=" + token
	return f
}

type sseEvent struct{ name, id, data string }

func (e sseEvent) notificationID(t *testing.T) string {
	t.Helper()
	var body struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(e.data), &body); err != nil {
		t.Fatalf("event data %q: %v", e.data, err)
	}
	return body.ID
}

// connect opens the stream and returns the connected event, a reader for the
// next event, and a function that drops the connection.
func (f *replayFixture) connect(lastEventID string) (sseEvent, func() sseEvent, func()) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	f.t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.url, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = resp.Body.Close() })
	if resp.StatusCode != http.StatusOK {
		f.t.Fatalf("stream status = %d", resp.StatusCode)
	}

	reader := bufio.NewReader(resp.Body)
	next := func() sseEvent {
		f.t.Helper()
		var ev sseEvent
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				f.t.Fatalf("reading stream: %v", err)
			}
			field, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), ": ")
			switch field {
			case "event":
				ev.name = value
			case "id":
				ev.id = value
			case "data":
				ev.data = value
			case "":
				return ev
			}
		}
	}
	connected := next()
	if connected.name != "connected" {
		f.t.Fatalf("first event = %+v, want connected", connected)
	}
	return connected, next, cancel
}

func (f *replayFixture) persist(items ...store.Notification) {
	f.t.Helper()
	for i := range items {
		if err := f.store.InsertNotification(context.Background(), &items[i]); err != nil {
			f.t.Fatal(err)
		}
	}
}

// send persists and broadcasts, like the senders do.
func (f *replayFixture) send(id string) {
	f.t.Helper()
	now := time.Now().UTC()
	f.persist(store.Notification{ID: id, Type: "popup", UserID: "cust", Title: "t", Body: "b", Timestamp: now})
	f.hub.Broadcast(hub.Notification{ID: id, Type: "popup", UserID: "cust", Title: "t", Body: "b", Timestamp: now})
}

func (f *replayFixture) expect(next func() sseEvent, ids ...string) sseEvent {
	f.t.Helper()
	var last sseEvent
	for _, want := range ids {
		last = next()
		if got := last.notificationID(f.t); got != want {
			f.t.Fatalf("next notification = %q, want %q", got, want)
		}
	}
	return last
}

// A client that drops and returns with its last id gets the gap, oldest
// first, then the live events.
func TestStream_ReplaysGapAfterReconnect(t *testing.T) {
	f := newReplayFixture(t)

	_, next, drop := f.connect("")
	f.send("seen")
	last := f.expect(next, "seen")
	drop()

	f.persist(
		store.Notification{ID: "gap-1", UserID: "cust", Timestamp: time.Now().Add(10 * time.Millisecond)},
		store.Notification{ID: "gap-2", UserID: "cust", Timestamp: time.Now().Add(20 * time.Millisecond)},
	)

	connected, next, _ := f.connect(last.id)
	if connected.id != "" {
		t.Errorf("a resuming stream must not move the cursor before the replay, got id %q", connected.id)
	}
	f.expect(next, "gap-1", "gap-2")
	f.send("live")
	f.expect(next, "live")
}

// The connected event already carries a cursor, so a client that dropped
// before any notification can resume too.
func TestStream_ConnectedCursorIsResumable(t *testing.T) {
	f := newReplayFixture(t)
	f.persist(store.Notification{ID: "old", UserID: "cust", Timestamp: time.Now().Add(-time.Hour)})

	connected, _, drop := f.connect("")
	drop()
	f.persist(store.Notification{ID: "gap", UserID: "cust", Timestamp: time.Now().Add(10 * time.Millisecond)})

	_, next, _ := f.connect(connected.id)
	f.expect(next, "gap")
}

// Without a cursor of ours there is no replay: the history covers a cold start.
func TestStream_NoReplayWithoutValidCursor(t *testing.T) {
	for _, header := range []string{"", "not-a-cursor"} {
		t.Run(fmt.Sprintf("header=%q", header), func(t *testing.T) {
			f := newReplayFixture(t)
			f.persist(store.Notification{ID: "old", UserID: "cust", Timestamp: time.Now().Add(-time.Minute)})
			connected, next, _ := f.connect(header)
			if connected.id == "" {
				t.Error("a new stream must start with a cursor")
			}
			f.send("live")
			f.expect(next, "live")
		})
	}
}

func TestStream_ReplayKeepsRecipientScoping(t *testing.T) {
	f := newReplayFixture(t)
	base := time.Now().Add(-time.Minute).UTC()
	at := func(i int) time.Time { return base.Add(time.Duration(i) * time.Second) }
	f.persist(
		store.Notification{ID: "before-cursor", UserID: "cust", Timestamp: at(-1)},
		store.Notification{ID: "same-ms", UserID: "cust", Timestamp: base},
		store.Notification{ID: "mine-other-tenant", UserID: "cust", TenantID: "tenant-owner", Roles: []string{"client"}, Timestamp: at(1)},
		store.Notification{ID: "someone-else", UserID: "other", TenantID: "tenant-cust", Timestamp: at(2)},
		store.Notification{ID: "other-tenant-broadcast", TenantID: "tenant-owner", Timestamp: at(3)},
		store.Notification{ID: "other-role", TenantID: "tenant-cust", Roles: []string{"owner"}, Timestamp: at(4)},
		store.Notification{ID: "already-read", UserID: "cust", ReadBy: []string{"cust"}, Timestamp: at(5)},
		store.Notification{ID: "dismissed", Global: true, DismissedBy: []string{"cust"}, Timestamp: at(6)},
		store.Notification{ID: "global", Global: true, Timestamp: at(7)},
	)

	// The cursor's own notification was deleted: the position still holds.
	_, next, _ := f.connect(hub.EventCursor{At: base, NotificationID: "deleted"}.String())
	f.expect(next, "same-ms", "mine-other-tenant", "global")
	f.send("live")
	f.expect(next, "live")
}

// A notification sent while the replay query runs is both in the store and
// in the live queue; the client gets it once.
func TestStream_ReplayDoesNotDuplicateLive(t *testing.T) {
	f := newReplayFixture(t)
	f.store.onList = func() error {
		f.send("racing")
		return nil
	}
	_, next, _ := f.connect(hub.EventCursor{At: time.Now().Add(-time.Second)}.String())
	f.expect(next, "racing")
	f.send("live")
	f.expect(next, "live")
}

func TestStream_ReplayFailureKeepsLiveDelivery(t *testing.T) {
	f := newReplayFixture(t)
	f.persist(store.Notification{ID: "gap", UserID: "cust", Timestamp: time.Now()})
	f.store.onList = func() error { return errors.New("mongo is down") }
	_, next, _ := f.connect(hub.EventCursor{At: time.Now().Add(-time.Second)}.String())
	f.send("live")
	f.expect(next, "live")
}

func TestStream_ReplayIsCappedToNewest(t *testing.T) {
	f := newReplayFixture(t)
	base := time.Now().Add(-time.Hour).UTC()
	var want []string
	for i := range maxReplayedNotifications + 5 {
		id := fmt.Sprintf("n-%03d", i)
		f.persist(store.Notification{ID: id, UserID: "cust", Timestamp: base.Add(time.Duration(i) * time.Second)})
		want = append(want, id)
	}
	_, next, _ := f.connect(hub.EventCursor{At: base}.String())
	f.expect(next, slices.Clone(want[5:])...)
}

// An idle stream carries heartbeats, announced in a header. They are comments
// without a blank line, so no client takes one for an event.
func TestStream_IdleStreamSendsHeartbeats(t *testing.T) {
	f := newReplayFixture(t)
	f.n.streamHeartbeat = 20 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.Header.Get(streamHeartbeatHeader) == "" {
		t.Errorf("response has no %s header", streamHeartbeatHeader)
	}

	lines := bufio.NewScanner(resp.Body)
	for lines.Scan() && lines.Text() != "" { // the connected event
	}
	for range 2 {
		if !lines.Scan() || lines.Text() != ": heartbeat" {
			t.Fatalf("idle stream sent %q, want a heartbeat comment (%v)", lines.Text(), lines.Err())
		}
	}
}
