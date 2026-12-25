package hub

import (
	"strings"
	"testing"
	"time"
)

func TestEventCursor_RoundTrip(t *testing.T) {
	at := time.Date(2026, 12, 25, 10, 0, 0, 123_456_789, time.UTC)
	for _, id := range []string{"", "notif-1", "notif-1-user.with.dots"} {
		got, ok := ParseEventCursor(EventCursor{At: at, NotificationID: id}.String())
		if !ok {
			t.Fatalf("cursor for id %q does not parse back", id)
		}
		if want := at.Truncate(time.Millisecond); !got.At.Equal(want) || got.NotificationID != id {
			t.Errorf("id %q: got %+v, want at=%v", id, got, want)
		}
	}
}

func TestParseEventCursor_RejectsForeignValues(t *testing.T) {
	for _, s := range []string{"", " ", "notif-123", "0", "-5.notif-1", ".notif-1", "99999999999999999999.x"} {
		if c, ok := ParseEventCursor(s); ok {
			t.Errorf("ParseEventCursor(%q) = %+v, want rejected", s, c)
		}
	}
}

func TestFormatEvent_CarriesCursorAndCannotBeSplit(t *testing.T) {
	event, err := FormatEvent(Notification{
		ID:        "notif-1\n\nevent: forged",
		Title:     "line\nbreak",
		Timestamp: time.UnixMilli(1700000000000),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(event), "\n"); got != 4 {
		t.Errorf("want exactly 3 fields and the blank line, got %q", event)
	}
	if got := EventNotificationID(event); got != "notif-1event: forged" {
		t.Errorf("EventNotificationID = %q", got)
	}
	if got := EventNotificationID([]byte("event: connected\ndata: {}\n\n")); got != "" {
		t.Errorf("event without id: EventNotificationID = %q, want empty", got)
	}
}
