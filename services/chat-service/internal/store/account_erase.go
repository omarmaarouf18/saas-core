package store

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// accountMessagesFilter matches what the users wrote anywhere, and both sides
// of their support tickets (the replies are about them).
func (s *MongoDB) accountMessagesFilter(ctx context.Context, userIDs []string) (bson.M, error) {
	in := bson.M{"$in": userIDs}
	var ticketIDs []string
	if err := s.tickets.Distinct(ctx, "_id", bson.M{"customer_id": in}).Decode(&ticketIDs); err != nil {
		return nil, fmt.Errorf("account tickets: %w", err)
	}
	channels := make([]string, 0, len(ticketIDs))
	for _, id := range ticketIDs {
		channels = append(channels, "ticket:"+id)
	}
	return bson.M{"$or": []bson.M{{"sender_id": in}, {"channel": bson.M{"$in": channels}}}}, nil
}

// AccountAttachmentKeys returns the storage keys of the attachments that
// EraseAccountData is about to orphan. Delete the files first.
func (s *MongoDB) AccountAttachmentKeys(ctx context.Context, userIDs []string) ([]string, error) {
	filter, err := s.accountMessagesFilter(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	filter["attachment_key"] = bson.M{"$gt": ""}
	var keys []string
	if err := s.messages.Distinct(ctx, "attachment_key", filter).Decode(&keys); err != nil {
		return nil, fmt.Errorf("account attachments: %w", err)
	}
	return keys, nil
}

// EraseAccountData deletes the users' messages and support tickets. Messages
// go before tickets: the tickets say which channels to empty, so a failed
// erase can be repeated.
func (s *MongoDB) EraseAccountData(ctx context.Context, userIDs []string) error {
	filter, err := s.accountMessagesFilter(ctx, userIDs)
	if err != nil {
		return err
	}
	if _, err := s.messages.DeleteMany(ctx, filter); err != nil {
		return fmt.Errorf("erase account messages: %w", err)
	}
	if _, err := s.tickets.DeleteMany(ctx, bson.M{"customer_id": bson.M{"$in": userIDs}}); err != nil {
		return fmt.Errorf("erase account tickets: %w", err)
	}
	return nil
}
