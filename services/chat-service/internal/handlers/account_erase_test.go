package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/project/chat-service/internal/chat"
	"github.com/project/shared/infra/storage"
)

func TestEraseAccountHandler(t *testing.T) {
	c, s, cleanup := setupTestChat(t)
	if c == nil {
		return
	}
	defer cleanup()
	ctx := context.Background()
	mux := http.NewServeMux()
	c.RegisterRoutes(mux)

	call := func(method, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/chat/internal/account/erase", strings.NewReader(body))
		req.Header.Set("X-Internal-Token", token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	const tok = "mock-internal-token"
	stor, err := storage.NewLocalStorageWithPath(t.TempDir(), "/api/v1", "/chat/attachments/view", "secret", "", "test")
	if err != nil {
		t.Fatal(err)
	}
	c.storage = stor

	for name, tc := range map[string]struct {
		method, token, body string
		want                int
	}{
		"wrong method": {"GET", tok, "", 405},
		"no token":     {"POST", "", `{"user_ids":["a"]}`, 401},
		"bad json":     {"POST", tok, `{`, 400},
		"no ids":       {"POST", tok, `{}`, 400},
		"empty id":     {"POST", tok, `{"user_ids":[" "]}`, 400},
	} {
		if rec := call(tc.method, tc.token, tc.body); rec.Code != tc.want {
			t.Errorf("%s: %d, want %d (%s)", name, rec.Code, tc.want, rec.Body)
		}
	}

	gone, err := s.CreateTicketAndAssign(ctx, "gone", "")
	if err != nil {
		t.Fatal(err)
	}
	stay, err := s.CreateTicketAndAssign(ctx, "stay", "")
	if err != nil {
		t.Fatal(err)
	}
	goneKey, stayKey := "tickets/"+gone.ID+"/1_id.jpg", "tickets/"+stay.ID+"/1_id.jpg"
	for _, k := range []string{goneKey, stayKey} {
		if err := c.storage.Upload(ctx, k, strings.NewReader("img"), "image/jpeg"); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range []chat.Message{
		{ID: "m1", Channel: "job:1", SenderID: "gone", SenderUsername: "Gone", Content: "my address is"},
		{ID: "m2", Channel: "job:1", SenderID: "stay", Content: "ok"},
		{ID: "m3", Channel: "ticket:" + gone.ID, SenderID: "gone", AttachmentKey: goneKey},
		{ID: "m4", Channel: "ticket:" + gone.ID, SenderID: "reviewer-1", Content: "hello Gone"},
		{ID: "m5", Channel: "ticket:" + stay.ID, SenderID: "stay", AttachmentKey: stayKey},
	} {
		if err := s.PersistMessage(ctx, &m); err != nil {
			t.Fatal(err)
		}
	}

	// Attachments exist but the storage cannot delete: nothing is erased, so
	// the reference to the files is not lost.
	c.storage = nil
	if rec := call("POST", tok, `{"user_ids":["gone"]}`); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("no storage: %d %s", rec.Code, rec.Body)
	}
	c.storage = stor
	if msgs, _ := s.GetHistory(ctx, "ticket:"+gone.ID, 10); len(msgs) != 2 {
		t.Fatalf("a failed erase removed messages: %d left", len(msgs))
	}

	for i := 0; i < 2; i++ { // the second run is a retry
		if rec := call("POST", tok, `{"user_ids":["gone"]}`); rec.Code != http.StatusOK {
			t.Fatalf("erase run %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}

	if msgs, _ := s.GetHistory(ctx, "job:1", 10); len(msgs) != 1 || msgs[0].ID != "m2" {
		t.Errorf("job chat after erase: %+v", msgs)
	}
	if msgs, _ := s.GetHistory(ctx, "ticket:"+gone.ID, 10); len(msgs) != 0 {
		t.Errorf("ticket chat after erase: %+v", msgs)
	}
	if msgs, _ := s.GetHistory(ctx, "ticket:"+stay.ID, 10); len(msgs) != 1 {
		t.Errorf("another user's ticket chat: %+v", msgs)
	}
	if _, err := s.GetTicket(ctx, gone.ID); err == nil {
		t.Error("the ticket is still there")
	}
	if _, err := s.GetTicket(ctx, stay.ID); err != nil {
		t.Errorf("another user's ticket: %v", err)
	}
	if f, err := c.storage.OpenFile(goneKey); err == nil {
		f.Close()
		t.Error("the attachment is still there")
	}
	f, err := c.storage.OpenFile(stayKey)
	if err != nil {
		t.Fatalf("another user's attachment: %v", err)
	}
	f.Close()
}
