package store

import (
	"context"
	"reflect"
	"sort"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestEraseAccountData(t *testing.T) {
	s, cleanup := setupTestMongoDB(t)
	if s == nil {
		return
	}
	defer cleanup()
	ctx := context.Background()

	for _, n := range []Notification{
		{ID: "direct", TenantID: "t", UserID: "a"},
		{ID: "only-gone", TenantID: "t", UserIDs: []string{"a", "b"}},
		{ID: "shared", TenantID: "t", UserIDs: []string{"a", "stay"}, ReadBy: []string{"a", "stay"}},
		{ID: "broadcast", TenantID: "t", Roles: []string{"owner"}, ReadBy: []string{"a"}, DismissedBy: []string{"b"}},
		{ID: "other", TenantID: "t", UserID: "stay"},
	} {
		if err := s.InsertNotification(ctx, &n); err != nil {
			t.Fatal(err)
		}
	}
	for _, send := range []AdminNotificationSend{
		{ID: "by-id", Audience: AdminAudience{Kind: "user", UserID: "a", Email: "a@x.eg"}},
		{ID: "by-phone", Audience: AdminAudience{Kind: "user", Phone: "+201000000000"}},
		{ID: "to-stay", Audience: AdminAudience{Kind: "user", Email: "stay@x.eg"}},
	} {
		if err := s.CreateAdminNotificationSend(ctx, &send); err != nil {
			t.Fatal(err)
		}
	}

	for i := 0; i < 2; i++ { // the second run is a retry
		if err := s.EraseAccountData(ctx, []string{"a", "b"}, []string{"a@x.eg", "+201000000000"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.EraseAccountData(ctx, []string{"nobody"}, nil); err != nil {
		t.Fatalf("no contacts: %v", err)
	}

	cur, err := s.notifications.Find(ctx, bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	var left []Notification
	if err := cur.All(ctx, &left); err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, n := range left {
		ids = append(ids, n.ID)
		switch n.ID {
		case "shared":
			if !reflect.DeepEqual(n.UserIDs, []string{"stay"}) || !reflect.DeepEqual(n.ReadBy, []string{"stay"}) {
				t.Errorf("shared notification: %+v", n)
			}
		case "broadcast":
			if len(n.ReadBy)+len(n.DismissedBy) != 0 {
				t.Errorf("broadcast still names the users: %+v", n)
			}
		}
	}
	sort.Strings(ids)
	if want := []string{"broadcast", "other", "shared"}; !reflect.DeepEqual(ids, want) {
		t.Errorf("left: %v, want %v", ids, want)
	}

	for id, wantContact := range map[string]bool{"by-id": false, "by-phone": false, "to-stay": true} {
		send, err := s.GetAdminNotificationSendByID(ctx, id)
		if err != nil || send == nil {
			t.Fatalf("send %s: %v", id, err)
		}
		if has := send.Audience.Email+send.Audience.Phone != ""; has != wantContact {
			t.Errorf("send %s: contact kept=%t, want %t", id, has, wantContact)
		}
	}
}
