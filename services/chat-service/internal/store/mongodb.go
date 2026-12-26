package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"regexp"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/project/chat-service/internal/chat"
	"github.com/project/shared/infra/jwtutil"
	"github.com/project/shared/infra/redact"
)

// ErrTicketAlreadyResolved indicates that the ticket has already reached resolved status.
var ErrTicketAlreadyResolved = errors.New("ticket is already resolved")

// ErrTicketNotOwn is returned by AdminResolveOwnTicket for a ticket that is
// not assigned to the reviewer.
var ErrTicketNotOwn = errors.New("ticket is not assigned to this reviewer")

// ErrTicketSameAssignee is returned by AdminTransferTicket when the ticket is
// already assigned to that reviewer.
var ErrTicketSameAssignee = errors.New("ticket is already assigned to this reviewer")

// ErrTicketNotFound indicates that no ticket has the given ID.
var ErrTicketNotFound = errors.New("ticket not found")

type SupportAgent struct {
	ID              string `bson:"_id" json:"agent_id"`
	Status          string `bson:"status" json:"status"` // "available", "busy", "offline"
	AssignedTickets int    `bson:"assigned_tickets" json:"assigned_tickets"`
	CurrentTicketID string `bson:"current_ticket_id,omitempty" json:"current_ticket_id,omitempty"`
	// Token is the agent's bearer credential: stored as a SHA-256 digest and
	// never serialized (json:"-") so it cannot leak through any response.
	Token string `bson:"token" json:"-"`
}

type ComplaintTicket struct {
	ID               string     `bson:"_id" json:"ticket_id"`
	CustomerID       string     `bson:"customer_id" json:"customer_id"`
	AssignedAgentID  string     `bson:"assigned_agent_id,omitempty" json:"assigned_agent_id,omitempty"`
	AssignedReviewer string     `bson:"assigned_reviewer,omitempty" json:"assigned_reviewer,omitempty"`
	ContextID        string     `bson:"context_id,omitempty" json:"context_id,omitempty"`
	Subject          string     `bson:"subject,omitempty" json:"subject,omitempty"`
	Status           string     `bson:"status" json:"status"` // "pending", "assigned", "resolved"
	ResolutionNote   string     `bson:"resolution_note,omitempty" json:"resolution_note,omitempty"`
	ResolvedBy       string     `bson:"resolved_by,omitempty" json:"resolved_by,omitempty"`
	ResolvedAt       *time.Time `bson:"resolved_at,omitempty" json:"resolved_at,omitempty"`
	CreatedAt        time.Time  `bson:"created_at" json:"created_at"`
	UpdatedAt        time.Time  `bson:"updated_at,omitempty" json:"updated_at,omitempty"`
}

type MongoDB struct {
	client   *mongo.Client
	db       *mongo.Database
	messages *mongo.Collection
	agents   *mongo.Collection
	tickets  *mongo.Collection
}

// NewMongoDB connects to MongoDB and initializes collections.
func NewMongoDB(ctx context.Context, uri, dbName string) (*MongoDB, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		return nil, fmt.Errorf("store: failed to connect to MongoDB: %w", err)
	}

	if err := client.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("store: failed to ping MongoDB: %w", err)
	}

	db := client.Database(dbName)
	store := &MongoDB{
		client:   client,
		db:       db,
		messages: db.Collection("messages"),
		agents:   db.Collection("support_agents"),
		tickets:  db.Collection("complaint_tickets"),
	}

	if err := store.ensureIndexes(ctx); err != nil {
		return nil, fmt.Errorf("store: failed to ensure indexes: %w", err)
	}
	if err := store.ensureAdminAuditIndexes(ctx); err != nil {
		return nil, err
	}

	log.Printf("[CHAT-STORE] Connected to MongoDB: %s/%s", redact.RedactURI(uri), dbName)
	return store, nil
}

func (s *MongoDB) Close(ctx context.Context) error {
	return s.client.Disconnect(ctx)
}

func (s *MongoDB) DropDatabase(ctx context.Context) error {
	return s.db.Drop(ctx)
}

func (s *MongoDB) ensureIndexes(ctx context.Context) error {
	// Index on (channel, timestamp)
	_, err := s.messages.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "channel", Value: 1},
			{Key: "timestamp", Value: 1},
		},
	})
	if err != nil {
		return fmt.Errorf("chat_messages channel-timestamp index: %w", err)
	}

	// Index on sender_id: account deletion removes everything a user wrote.
	_, err = s.messages.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "sender_id", Value: 1}},
	})
	if err != nil {
		return fmt.Errorf("chat_messages sender_id index: %w", err)
	}

	// Index on support_agents.status
	_, err = s.agents.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "status", Value: 1},
		},
	})
	if err != nil {
		return fmt.Errorf("support_agents status index: %w", err)
	}

	// Unique index on support_agents.token
	_, err = s.agents.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "token", Value: 1},
		},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		return fmt.Errorf("support_agents token index: %w", err)
	}

	// Index on complaint_tickets.customer_id
	_, err = s.tickets.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "customer_id", Value: 1},
		},
	})
	if err != nil {
		return fmt.Errorf("complaint_tickets customer_id index: %w", err)
	}

	// Index on complaint_tickets.assigned_agent_id
	_, err = s.tickets.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "assigned_agent_id", Value: 1},
		},
	})
	if err != nil {
		return fmt.Errorf("complaint_tickets assigned_agent_id index: %w", err)
	}

	return nil
}

// PersistMessage stores a chat message in MongoDB
func (s *MongoDB) PersistMessage(ctx context.Context, msg *chat.Message) error {
	if msg.ID == "" {
		msgUUID, err := jwtutil.GenerateUUID()
		if err != nil {
			b := make([]byte, 8)
			_, _ = rand.Read(b)
			msgUUID = fmt.Sprintf("%d-%s", time.Now().UnixNano(), hex.EncodeToString(b))
		}
		msg.ID = fmt.Sprintf("msg-%s", msgUUID)
	}

	if msg.CreatedAt == nil || msg.CreatedAt.IsZero() {
		now := time.Now().UTC()
		msg.CreatedAt = &now
	}

	doc := bson.M{
		"_id":             msg.ID,
		"channel":         msg.Channel,
		"sender_id":       msg.SenderID,
		"sender_username": msg.SenderUsername,
		"content":         msg.Content,
		"type":            msg.Type,
		"timestamp":       *msg.CreatedAt,
	}

	if msg.AttachmentKey != "" {
		doc["attachment_key"] = msg.AttachmentKey
		doc["attachment_url"] = msg.AttachmentURL
		doc["attachment_name"] = msg.AttachmentName
		doc["attachment_type"] = msg.AttachmentType
		doc["attachment_size"] = msg.AttachmentSize
	}

	_, err := s.messages.InsertOne(ctx, doc)
	if err != nil {
		return fmt.Errorf("store: failed to insert message: %w", err)
	}
	return nil
}

// GetHistory returns the most recent persisted messages for a channel, sorted oldest-to-newest
func (s *MongoDB) GetHistory(ctx context.Context, channel string, limit int64) ([]chat.Message, error) {
	if limit <= 0 {
		limit = 50
	}

	// First find the most recent messages, sorted by timestamp descending
	opts := options.Find().
		SetSort(bson.D{{Key: "timestamp", Value: -1}}).
		SetLimit(limit)

	cursor, err := s.messages.Find(ctx, bson.M{"channel": channel}, opts)
	if err != nil {
		return nil, fmt.Errorf("store: failed to find messages: %w", err)
	}
	defer cursor.Close(ctx)

	var dbMsgs []struct {
		ID             string    `bson:"_id"`
		Channel        string    `bson:"channel"`
		SenderID       string    `bson:"sender_id"`
		SenderUsername string    `bson:"sender_username"`
		Content        string    `bson:"content"`
		Type           string    `bson:"type"`
		AttachmentKey  string    `bson:"attachment_key"`
		AttachmentURL  string    `bson:"attachment_url"`
		AttachmentName string    `bson:"attachment_name"`
		AttachmentType string    `bson:"attachment_type"`
		AttachmentSize int64     `bson:"attachment_size"`
		Timestamp      time.Time `bson:"timestamp"`
	}
	if err := cursor.All(ctx, &dbMsgs); err != nil {
		return nil, fmt.Errorf("store: failed to decode messages: %w", err)
	}

	// Reverse them to be sorted oldest-to-newest
	n := len(dbMsgs)
	res := make([]chat.Message, n)
	for i, m := range dbMsgs {
		t := m.Timestamp
		res[n-1-i] = chat.Message{
			ID:             m.ID,
			Channel:        m.Channel,
			SenderID:       m.SenderID,
			SenderUsername: m.SenderUsername,
			Content:        m.Content,
			Type:           m.Type,
			AttachmentKey:  m.AttachmentKey,
			AttachmentURL:  m.AttachmentURL,
			AttachmentName: m.AttachmentName,
			AttachmentType: m.AttachmentType,
			AttachmentSize: m.AttachmentSize,
			CreatedAt:      &t,
		}
	}

	return res, nil
}

// hashAgentToken returns the SHA-256 hex digest used for bearer-token storage
// at rest. Raw tokens are never persisted; lookups hash before querying, with
// a plaintext fallback for rows written before this hardening.
func hashAgentToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// AddSupportAgent inserts a new support agent. The token is stored as a
// SHA-256 digest, never plaintext.
func (s *MongoDB) AddSupportAgent(ctx context.Context, agent *SupportAgent) error {
	agent.Token = hashAgentToken(agent.Token)
	_, err := s.agents.InsertOne(ctx, agent)
	return err
}

// GetAgent retrieves an agent by ID.
func (s *MongoDB) GetAgent(ctx context.Context, agentID string) (*SupportAgent, error) {
	var agent SupportAgent
	err := s.agents.FindOne(ctx, bson.M{"_id": agentID}).Decode(&agent)
	if err != nil {
		return nil, err
	}
	return &agent, nil
}

// GetAgentByToken retrieves an agent by their unique token, hashing the
// presented credential first with a legacy plaintext fallback (migration
// window for pre-hardening rows).
func (s *MongoDB) GetAgentByToken(ctx context.Context, token string) (*SupportAgent, error) {
	var agent SupportAgent
	err := s.agents.FindOne(ctx, bson.M{"token": hashAgentToken(token)}).Decode(&agent)
	if err != nil {
		err = s.agents.FindOne(ctx, bson.M{"token": token}).Decode(&agent)
	}
	if err != nil {
		return nil, err
	}
	return &agent, nil
}

// GetTicket retrieves a ticket by ID.
func (s *MongoDB) GetTicket(ctx context.Context, ticketID string) (*ComplaintTicket, error) {
	var ticket ComplaintTicket
	err := s.tickets.FindOne(ctx, bson.M{"_id": ticketID}).Decode(&ticket)
	if err != nil {
		return nil, err
	}
	return &ticket, nil
}

// CreateTicketAndAssign creates a new support ticket in "pending" status.
// Every new ticket is unassigned until explicitly accepted by a reviewer.
func (s *MongoDB) CreateTicketAndAssign(ctx context.Context, customerID, contextID string) (*ComplaintTicket, error) {
	tktUUID, err := jwtutil.GenerateUUID()
	if err != nil {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		tktUUID = fmt.Sprintf("%d-%s", time.Now().UnixNano(), hex.EncodeToString(b))
	}
	ticket := &ComplaintTicket{
		ID:         fmt.Sprintf("tkt-%s", tktUUID),
		CustomerID: customerID,
		ContextID:  contextID,
		Status:     "pending",
		CreatedAt:  time.Now().UTC(),
	}

	_, err = s.tickets.InsertOne(ctx, ticket)
	if err != nil {
		return nil, fmt.Errorf("failed to insert ticket: %w", err)
	}

	return ticket, nil
}

// SweepStrandedAgents finds agents in "busy" status whose current_ticket_id either does not exist
// or is already resolved/closed, and resets their status to "available" with current_ticket_id cleared.
func (s *MongoDB) SweepStrandedAgents(ctx context.Context) (int64, error) {
	cursor, err := s.agents.Find(ctx, bson.M{"status": "busy"})
	if err != nil {
		return 0, fmt.Errorf("sweep: query busy agents: %w", err)
	}
	defer cursor.Close(ctx)

	var busyAgents []SupportAgent
	if err := cursor.All(ctx, &busyAgents); err != nil {
		return 0, fmt.Errorf("sweep: decode busy agents: %w", err)
	}

	var recovered int64
	for _, agent := range busyAgents {
		if agent.CurrentTicketID == "" {
			res, updateErr := s.agents.UpdateOne(ctx,
				bson.M{"_id": agent.ID, "status": "busy"},
				bson.M{"$set": bson.M{"status": "available", "current_ticket_id": ""}},
			)
			if updateErr == nil && res.ModifiedCount > 0 {
				recovered++
			}
			continue
		}

		var ticket ComplaintTicket
		err := s.tickets.FindOne(ctx, bson.M{"_id": agent.CurrentTicketID}).Decode(&ticket)
		if err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				// Stranded: referenced ticket does not exist
				res, updateErr := s.agents.UpdateOne(ctx,
					bson.M{"_id": agent.ID, "status": "busy", "current_ticket_id": agent.CurrentTicketID},
					bson.M{"$set": bson.M{"status": "available", "current_ticket_id": ""}},
				)
				if updateErr == nil && res.ModifiedCount > 0 {
					recovered++
				}
			}
			continue
		}

		if ticket.Status == "resolved" || ticket.Status == "closed" {
			// Stranded: ticket already reached terminal resolved/closed state
			res, updateErr := s.agents.UpdateOne(ctx,
				bson.M{"_id": agent.ID, "status": "busy", "current_ticket_id": agent.CurrentTicketID},
				bson.M{"$set": bson.M{"status": "available", "current_ticket_id": ""}},
			)
			if updateErr == nil && res.ModifiedCount > 0 {
				recovered++
			}
		}
	}
	return recovered, nil
}

// ListTickets returns paginated complaint tickets, optionally filtered by status and search (ADR-0023).
func (s *MongoDB) ListTickets(ctx context.Context, status, search string, page, limit int64) ([]ComplaintTicket, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	skip := (page - 1) * limit

	filter := bson.M{}
	if status != "" {
		filter["status"] = status
	}
	if search != "" {
		escaped := regexp.QuoteMeta(search)
		filter["$or"] = []bson.M{
			{"_id": bson.M{"$regex": escaped, "$options": "i"}},
			{"customer_id": bson.M{"$regex": escaped, "$options": "i"}},
			{"context_id": bson.M{"$regex": escaped, "$options": "i"}},
			{"subject": bson.M{"$regex": escaped, "$options": "i"}},
			{"assigned_agent_id": bson.M{"$regex": escaped, "$options": "i"}},
		}
	}

	total, err := s.tickets.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count tickets: %w", err)
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}}).
		SetSkip(skip).
		SetLimit(limit)

	cursor, err := s.tickets.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to find tickets: %w", err)
	}
	defer cursor.Close(ctx)

	var tickets []ComplaintTicket
	if err := cursor.All(ctx, &tickets); err != nil {
		return nil, 0, fmt.Errorf("failed to decode tickets: %w", err)
	}
	if tickets == nil {
		tickets = []ComplaintTicket{}
	}
	return tickets, total, nil
}

// ListCustomerTickets returns paginated complaint tickets belonging to a specific customer, sorted newest first.
func (s *MongoDB) ListCustomerTickets(ctx context.Context, customerID string, page, limit int64) ([]ComplaintTicket, int64, error) {
	if customerID == "" {
		return []ComplaintTicket{}, 0, nil
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	skip := (page - 1) * limit

	filter := bson.M{"customer_id": customerID}

	total, err := s.tickets.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count customer tickets: %w", err)
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}}).
		SetSkip(skip).
		SetLimit(limit)

	cursor, err := s.tickets.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to find customer tickets: %w", err)
	}
	defer cursor.Close(ctx)

	var tickets []ComplaintTicket
	if err := cursor.All(ctx, &tickets); err != nil {
		return nil, 0, fmt.Errorf("failed to decode customer tickets: %w", err)
	}
	if tickets == nil {
		tickets = []ComplaintTicket{}
	}
	return tickets, total, nil
}

// AdminResolveTicket atomically marks a ticket as resolved with mandatory notes and releases agent (ADR-0023).
func (s *MongoDB) AdminResolveTicket(ctx context.Context, ticketID, resolutionNote, reviewerID string) (*ComplaintTicket, error) {
	return s.adminResolveTicket(ctx, ticketID, resolutionNote, reviewerID, false)
}

// AdminResolveOwnTicket is AdminResolveTicket for a ticket assigned to
// reviewerID; otherwise it returns ErrTicketNotOwn.
func (s *MongoDB) AdminResolveOwnTicket(ctx context.Context, ticketID, resolutionNote, reviewerID string) (*ComplaintTicket, error) {
	return s.adminResolveTicket(ctx, ticketID, resolutionNote, reviewerID, true)
}

func (s *MongoDB) adminResolveTicket(ctx context.Context, ticketID, resolutionNote, reviewerID string, ownOnly bool) (*ComplaintTicket, error) {
	now := time.Now().UTC()

	// CAS: only tickets not already resolved can be resolved
	filter := bson.M{
		"_id":    ticketID,
		"status": bson.M{"$ne": "resolved"},
	}
	if ownOnly {
		filter["assigned_reviewer"] = reviewerID
	}
	update := bson.M{
		"$set": bson.M{
			"status":          "resolved",
			"resolution_note": resolutionNote,
			"resolved_by":     reviewerID,
			"resolved_at":     now,
			"updated_at":      now,
		},
	}

	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	res := s.tickets.FindOneAndUpdate(ctx, filter, update, opts)
	if res.Err() != nil {
		if res.Err() == mongo.ErrNoDocuments {
			var existing ComplaintTicket
			if err := s.tickets.FindOne(ctx, bson.M{"_id": ticketID}).Decode(&existing); err == nil {
				if existing.Status == "resolved" {
					return nil, fmt.Errorf("%w: %s", ErrTicketAlreadyResolved, ticketID)
				}
				if ownOnly && existing.AssignedReviewer != reviewerID {
					return nil, fmt.Errorf("%w: %s", ErrTicketNotOwn, ticketID)
				}
				return nil, fmt.Errorf("ticket %s was concurrently modified", ticketID)
			}
			return nil, fmt.Errorf("ticket %s not found", ticketID)
		}
		return nil, fmt.Errorf("failed to resolve ticket: %w", res.Err())
	}

	var updated ComplaintTicket
	if err := res.Decode(&updated); err != nil {
		return nil, fmt.Errorf("failed to decode resolved ticket: %w", err)
	}

	// Release assigned support agent if one was assigned
	if updated.AssignedAgentID != "" {
		_, _ = s.agents.UpdateOne(ctx,
			bson.M{"_id": updated.AssignedAgentID, "current_ticket_id": ticketID},
			bson.M{"$set": bson.M{"status": "available", "current_ticket_id": ""}},
		)
	}

	return &updated, nil
}

// AdminAcceptTicket atomically assigns a pending ticket to a reviewer (CAS: status "pending" -> "assigned").
func (s *MongoDB) AdminAcceptTicket(ctx context.Context, ticketID, reviewerID string) (*ComplaintTicket, error) {
	now := time.Now().UTC()

	filter := bson.M{
		"_id":    ticketID,
		"status": "pending",
	}
	update := bson.M{
		"$set": bson.M{
			"status":            "assigned",
			"assigned_agent_id": reviewerID,
			"assigned_reviewer": reviewerID,
			"updated_at":        now,
		},
	}

	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	res := s.tickets.FindOneAndUpdate(ctx, filter, update, opts)
	if res.Err() != nil {
		if res.Err() == mongo.ErrNoDocuments {
			var existing ComplaintTicket
			if err := s.tickets.FindOne(ctx, bson.M{"_id": ticketID}).Decode(&existing); err == nil {
				if existing.Status == "assigned" {
					return nil, fmt.Errorf("ticket %s is already assigned", ticketID)
				}
				if existing.Status == "resolved" {
					return nil, fmt.Errorf("ticket %s is already resolved", ticketID)
				}
				return nil, fmt.Errorf("ticket %s is not in pending status (status: %s)", ticketID, existing.Status)
			}
			return nil, fmt.Errorf("ticket %s not found", ticketID)
		}
		return nil, fmt.Errorf("failed to accept ticket: %w", res.Err())
	}

	var updated ComplaintTicket
	if err := res.Decode(&updated); err != nil {
		return nil, fmt.Errorf("failed to decode accepted ticket: %w", err)
	}

	return &updated, nil
}

// AdminTransferTicket assigns an open ticket, accepted or not, to toID. It
// returns the ticket as it is now and who had it before, "" when nobody did.
func (s *MongoDB) AdminTransferTicket(ctx context.Context, ticketID, toID string) (*ComplaintTicket, string, error) {
	now := time.Now().UTC()
	filter := bson.M{
		"_id":               ticketID,
		"status":            bson.M{"$ne": "resolved"},
		"assigned_reviewer": bson.M{"$ne": toID},
	}
	update := bson.M{"$set": bson.M{
		"status":            "assigned",
		"assigned_agent_id": toID,
		"assigned_reviewer": toID,
		"updated_at":        now,
	}}

	var ticket ComplaintTicket
	err := s.tickets.FindOneAndUpdate(ctx, filter, update, options.FindOneAndUpdate().SetReturnDocument(options.Before)).Decode(&ticket)
	if errors.Is(err, mongo.ErrNoDocuments) {
		err = s.tickets.FindOne(ctx, bson.M{"_id": ticketID}).Decode(&ticket)
		switch {
		case errors.Is(err, mongo.ErrNoDocuments):
			return nil, "", fmt.Errorf("%w: %s", ErrTicketNotFound, ticketID)
		case err != nil:
			return nil, "", fmt.Errorf("failed to read ticket: %w", err)
		case ticket.Status == "resolved":
			return nil, "", fmt.Errorf("%w: %s", ErrTicketAlreadyResolved, ticketID)
		default:
			return nil, "", fmt.Errorf("%w: %s", ErrTicketSameAssignee, ticketID)
		}
	}
	if err != nil {
		return nil, "", fmt.Errorf("failed to transfer ticket: %w", err)
	}

	previous := ticket.AssignedAgentID
	if previous != "" {
		// A support agent, unlike a reviewer, is busy with one ticket.
		_, _ = s.agents.UpdateOne(ctx,
			bson.M{"_id": previous, "current_ticket_id": ticketID},
			bson.M{"$set": bson.M{"status": "available", "current_ticket_id": ""}},
		)
	}
	ticket.Status, ticket.AssignedAgentID, ticket.AssignedReviewer, ticket.UpdatedAt = "assigned", toID, toID, now
	return &ticket, previous, nil
}

// GetTicketOverviewStats returns counts for open (pending/open) and assigned tickets.
func (s *MongoDB) GetTicketOverviewStats(ctx context.Context) (openCount int64, assignedCount int64, err error) {
	openCount, err = s.tickets.CountDocuments(ctx, bson.M{"status": bson.M{"$in": []string{"pending", "open"}}})
	if err != nil {
		return 0, 0, fmt.Errorf("failed to count open tickets: %w", err)
	}
	assignedCount, err = s.tickets.CountDocuments(ctx, bson.M{"status": "assigned"})
	if err != nil {
		return 0, 0, fmt.Errorf("failed to count assigned tickets: %w", err)
	}
	return openCount, assignedCount, nil
}
