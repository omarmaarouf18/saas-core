package hub

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// EventCursor is the position of one event in a user's notification stream.
// It travels as the SSE `id:` field, and a reconnecting client returns the
// last one it received in the `Last-Event-ID` header (issue #25).
//
// The cursor carries the notification's timestamp and not only its ID, so a
// replay still knows where to resume when the user has deleted that
// notification, or it has expired. Clients must treat the value as opaque.
type EventCursor struct {
	// At is the notification's timestamp, in the millisecond precision the
	// store keeps.
	At time.Time
	// NotificationID is empty for the cursor of the `connected` event, which
	// marks a moment and not a notification.
	NotificationID string
}

// String formats the cursor as "<unix ms>" or "<unix ms>.<notification id>".
func (c EventCursor) String() string {
	ms := strconv.FormatInt(c.At.UnixMilli(), 10)
	if c.NotificationID == "" {
		return ms
	}
	return ms + "." + sanitizeEventID(c.NotificationID)
}

// ParseEventCursor reads a cursor from a Last-Event-ID value. It reports
// false for an empty value and for one this service did not write.
func ParseEventCursor(s string) (EventCursor, bool) {
	msPart, id, _ := strings.Cut(strings.TrimSpace(s), ".")
	ms, err := strconv.ParseInt(msPart, 10, 64)
	if err != nil || ms <= 0 {
		return EventCursor{}, false
	}
	return EventCursor{At: time.UnixMilli(ms).UTC(), NotificationID: id}, true
}

// sanitizeEventID drops the characters that would end or void an SSE id line.
func sanitizeEventID(id string) string {
	return strings.NewReplacer("\r", "", "\n", "", "\x00", "").Replace(id)
}

// FormatEvent renders n as the SSE event sent to clients, for live delivery
// and for replay alike.
func FormatEvent(n Notification) ([]byte, error) {
	data, err := json.Marshal(n.ToClient())
	if err != nil {
		return nil, err
	}
	cursor := EventCursor{At: n.Timestamp, NotificationID: n.ID}
	return fmt.Appendf(nil, "event: notification\nid: %s\ndata: %s\n\n", cursor, data), nil
}

// EventNotificationID returns the notification ID in an event rendered by
// FormatEvent, or "" when the event carries none.
func EventNotificationID(event []byte) string {
	for line := range bytes.Lines(event) {
		if v, ok := bytes.CutPrefix(line, []byte("id: ")); ok {
			cursor, _ := ParseEventCursor(string(v))
			return cursor.NotificationID
		}
	}
	return ""
}
