package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/project/shared/infra/reviewerauth"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const approvalsCollection = "approval_requests"

// ApprovalLifetime is how long a request waits for a decision.
const ApprovalLifetime = 7 * 24 * time.Hour

// Approval request states. ApprovalExpired is never stored: it is what a
// pending request reads as after ApprovalLifetime.
const (
	ApprovalPending   = "pending"
	ApprovalApproved  = "approved"
	ApprovalRejected  = "rejected"
	ApprovalCancelled = "cancelled"
	ApprovalExpired   = "expired"
)

// ErrNotPending: the approval request was decided, cancelled or has expired,
// or the caller may not decide it.
var ErrNotPending = errors.New("store: approval request is not waiting for this decision")

// ApprovalRequest is a console action waiting for someone above or beside
// the staff member who asked (ADR-0033).
type ApprovalRequest struct {
	ID         string `bson:"_id" json:"id"`
	Action     string `bson:"action" json:"action"`
	TargetType string `bson:"target_type" json:"target_type"`
	TargetID   string `bson:"target_id" json:"target_id"`
	// Params is a JSON object with sorted keys, so equal parameters are equal
	// strings.
	Params string `bson:"params" json:"-"`
	Reason string `bson:"reason" json:"reason"`
	// Level is the lowest level that may decide. A request at the admin level
	// is approved only by carrying out the action.
	Level         reviewerauth.Role `bson:"level" json:"level"`
	RequesterID   string            `bson:"requester_id" json:"requester_id"`
	RequesterName string            `bson:"requester_name" json:"requester_name"`
	Status        string            `bson:"status" json:"status"`
	DecidedBy     string            `bson:"decided_by,omitempty" json:"decided_by,omitempty"`
	DecisionNote  string            `bson:"decision_note,omitempty" json:"decision_note,omitempty"`
	CreatedAt     time.Time         `bson:"created_at" json:"created_at"`
	DecidedAt     *time.Time        `bson:"decided_at,omitempty" json:"decided_at,omitempty"`
}

// MarshalJSON adds the parameters as an object and reports expiry.
func (a ApprovalRequest) MarshalJSON() ([]byte, error) {
	type plain ApprovalRequest
	if a.Status == ApprovalPending && time.Since(a.CreatedAt) >= ApprovalLifetime {
		a.Status = ApprovalExpired
	}
	return json.Marshal(struct {
		plain
		Params    json.RawMessage `json:"params"`
		ExpiresAt time.Time       `json:"expires_at"`
	}{plain(a), json.RawMessage(a.Params), a.CreatedAt.Add(ApprovalLifetime)})
}

func (s *MongoDB) ensureApprovalIndexes(ctx context.Context) error {
	_, err := s.db.Collection(approvalsCollection).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "created_at", Value: -1}}},
		{Keys: bson.D{{Key: "requester_id", Value: 1}, {Key: "created_at", Value: -1}}},
		// The same person cannot have the same thing waiting twice.
		{
			Keys: bson.D{{Key: "requester_id", Value: 1}, {Key: "action", Value: 1}, {Key: "target_id", Value: 1}, {Key: "params", Value: 1}},
			Options: options.Index().SetName("one_pending").SetUnique(true).
				SetPartialFilterExpression(bson.M{"status": ApprovalPending}),
		},
	})
	if err != nil {
		return fmt.Errorf("store: approval_requests indexes: %w", err)
	}
	return nil
}

// AddApproval stores a new pending request. When the requester already has
// the same one waiting, it returns that one and false.
func (s *MongoDB) AddApproval(ctx context.Context, req *ApprovalRequest) (*ApprovalRequest, bool, error) {
	coll := s.db.Collection(approvalsCollection)
	same := bson.M{"requester_id": req.RequesterID, "action": req.Action, "target_id": req.TargetID, "params": req.Params, "status": ApprovalPending}
	// An expired one makes room for the new one.
	expired := bson.M{"created_at": bson.M{"$lte": req.CreatedAt.Add(-ApprovalLifetime)}}
	for k, v := range same {
		expired[k] = v
	}
	if _, err := coll.UpdateMany(ctx, expired, bson.M{"$set": bson.M{"status": ApprovalCancelled}}); err != nil {
		return nil, false, fmt.Errorf("store: close expired approval requests: %w", err)
	}
	_, err := coll.InsertOne(ctx, req)
	if err == nil {
		return req, true, nil
	}
	if !mongo.IsDuplicateKeyError(err) {
		return nil, false, fmt.Errorf("store: insert approval request: %w", err)
	}
	var waiting ApprovalRequest
	if err := coll.FindOne(ctx, same).Decode(&waiting); err != nil {
		return nil, false, fmt.Errorf("store: read waiting approval request: %w", err)
	}
	return &waiting, false, nil
}

// ApprovalDecision is who settles a pending request, and how.
type ApprovalDecision struct {
	Status string
	By     string
	Note   string
	At     time.Time
}

// SettleApproval applies d to request id if it is pending, has not expired
// and matches the extra conditions, in one step. Otherwise it returns
// ErrNotPending.
func (s *MongoDB) SettleApproval(ctx context.Context, id string, match bson.M, d ApprovalDecision) (*ApprovalRequest, error) {
	filter := bson.M{"_id": id, "status": ApprovalPending, "created_at": bson.M{"$gt": d.At.Add(-ApprovalLifetime)}}
	for k, v := range match {
		filter[k] = v
	}
	var req ApprovalRequest
	err := s.db.Collection(approvalsCollection).FindOneAndUpdate(ctx, filter,
		bson.M{"$set": bson.M{"status": d.Status, "decided_by": d.By, "decision_note": d.Note, "decided_at": d.At}},
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&req)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotPending
	}
	if err != nil {
		return nil, fmt.Errorf("store: settle approval request: %w", err)
	}
	return &req, nil
}

// GetApproval returns one request, or mongo.ErrNoDocuments.
func (s *MongoDB) GetApproval(ctx context.Context, id string) (*ApprovalRequest, error) {
	var req ApprovalRequest
	if err := s.db.Collection(approvalsCollection).FindOne(ctx, bson.M{"_id": id}).Decode(&req); err != nil {
		return nil, err
	}
	return &req, nil
}

// ListApprovals returns a page of the requests a reviewer may see, newest
// first: their own, and those whose level is one of levels.
func (s *MongoDB) ListApprovals(ctx context.Context, reviewerID string, levels []reviewerauth.Role, status string, page, limit int64, now time.Time) ([]ApprovalRequest, int64, error) {
	filter := bson.M{"$or": []bson.M{{"requester_id": reviewerID}, {"level": bson.M{"$in": levels}}}}
	cutoff := now.Add(-ApprovalLifetime)
	switch status {
	case "":
	case ApprovalPending:
		filter["status"], filter["created_at"] = ApprovalPending, bson.M{"$gt": cutoff}
	case ApprovalExpired:
		filter["status"], filter["created_at"] = ApprovalPending, bson.M{"$lte": cutoff}
	default:
		filter["status"] = status
	}
	coll := s.db.Collection(approvalsCollection)
	total, err := coll.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("store: count approval requests: %w", err)
	}
	cur, err := coll.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}).SetSkip((page-1)*limit).SetLimit(limit))
	if err != nil {
		return nil, 0, fmt.Errorf("store: find approval requests: %w", err)
	}
	list := []ApprovalRequest{}
	if err := cur.All(ctx, &list); err != nil {
		return nil, 0, fmt.Errorf("store: decode approval requests: %w", err)
	}
	return list, total, nil
}
